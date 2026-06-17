package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/users"
)

func TestUserPersonalRouteUsesAuthUser(t *testing.T) {
	const secret = "postiz-secret"
	name := "Ada"
	bio := "Computing pioneer"
	store := &userSettingsRouteStore{
		personal: users.Personal{ID: "user_1", Name: &name, Bio: &bio, Picture: &users.Picture{ID: "media_1", Path: "https://cdn.local/avatar.png"}},
	}
	handler := userSettingsRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), users.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/user/personal", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.personalUserID != "user_1" {
		t.Fatalf("unexpected user id %q", store.personalUserID)
	}
	var body users.Personal
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Picture == nil || body.Picture.ID != "media_1" {
		t.Fatalf("unexpected personal body: %#v", body)
	}
}

func TestUpdateUserPersonalPersistsPayload(t *testing.T) {
	const secret = "postiz-secret"
	store := &userSettingsRouteStore{}
	handler := userSettingsRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), users.NewService(store))

	request := httptest.NewRequest(http.MethodPost, "/user/personal", bytes.NewBufferString(`{"fullname":"Ada Lovelace","bio":"Computing pioneer","picture":{"id":"media_1"}}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.updatedPersonalUserID != "user_1" || store.updatedPersonal.PictureID != "media_1" {
		t.Fatalf("unexpected update request: %#v", store)
	}
}

func TestUserEmailNotificationsRoutesUseAuthUser(t *testing.T) {
	const secret = "postiz-secret"
	store := &userSettingsRouteStore{
		emailNotifications: users.EmailNotifications{
			SendSuccessEmails: true,
			SendFailureEmails: false,
			SendStreakEmails:  true,
		},
	}
	handler := userSettingsRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), users.NewService(store))

	getRequest := httptest.NewRequest(http.MethodGet, "/user/email-notifications", nil)
	getRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	getResponse := httptest.NewRecorder()
	handler.ServeHTTP(getResponse, getRequest)

	if getResponse.Code != http.StatusOK {
		t.Fatalf("get: expected status %d, got %d with body %q", http.StatusOK, getResponse.Code, getResponse.Body.String())
	}
	if store.emailUserID != "user_1" {
		t.Fatalf("unexpected get user id %q", store.emailUserID)
	}

	postRequest := httptest.NewRequest(http.MethodPost, "/user/email-notifications", bytes.NewBufferString(`{"sendSuccessEmails":false,"sendFailureEmails":true,"sendStreakEmails":false}`))
	postRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	postResponse := httptest.NewRecorder()
	handler.ServeHTTP(postResponse, postRequest)

	if postResponse.Code != http.StatusOK {
		t.Fatalf("post: expected status %d, got %d with body %q", http.StatusOK, postResponse.Code, postResponse.Body.String())
	}
	if store.updatedEmailUserID != "user_1" || store.updatedEmail.SendSuccessEmails || !store.updatedEmail.SendFailureEmails {
		t.Fatalf("unexpected email update: %#v", store)
	}
}

func TestOrganizationsRouteAndChangeOrgUseAuthUser(t *testing.T) {
	const secret = "postiz-secret"
	store := &userSettingsRouteStore{
		organizations: []users.Organization{
			{
				ID:    "org_1",
				Name:  "Acme",
				Users: []users.OrganizationUser{{UserID: "user_1", Role: "ADMIN"}},
			},
		},
	}
	cfg := config.Config{JWTSecret: secret, FrontendURL: "https://app.postiz.local", NotSecured: true}
	handler := userSettingsRoutesTestHandler(cfg, integrationRouteResolver(secret), users.NewService(store))

	getRequest := httptest.NewRequest(http.MethodGet, "/user/organizations", nil)
	getRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	getResponse := httptest.NewRecorder()
	handler.ServeHTTP(getResponse, getRequest)

	if getResponse.Code != http.StatusOK {
		t.Fatalf("get: expected status %d, got %d with body %q", http.StatusOK, getResponse.Code, getResponse.Body.String())
	}
	if store.organizationsUserID != "user_1" {
		t.Fatalf("unexpected organizations user id %q", store.organizationsUserID)
	}

	changeRequest := httptest.NewRequest(http.MethodPost, "/user/change-org", bytes.NewBufferString(`{"id":"org_1"}`))
	changeRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	changeResponse := httptest.NewRecorder()
	handler.ServeHTTP(changeResponse, changeRequest)

	if changeResponse.Code != http.StatusOK {
		t.Fatalf("change org: expected status %d, got %d with body %q", http.StatusOK, changeResponse.Code, changeResponse.Body.String())
	}
	if changeResponse.Header().Get("showorg") != "org_1" {
		t.Fatalf("expected showorg header, got %q", changeResponse.Header().Get("showorg"))
	}
	if cookie := changeResponse.Header().Get("Set-Cookie"); cookie == "" || !strings.Contains(cookie, "showorg=org_1") {
		t.Fatalf("expected showorg cookie, got %q", cookie)
	}
}

func TestGetImpersonateRequiresSuperAdminAndReturnsMemberships(t *testing.T) {
	const secret = "postiz-secret"
	name := "Ada"
	store := &userSettingsRouteStore{
		impersonateRows: []users.ImpersonateMembership{
			{
				ID:           "membership_1",
				Organization: users.ImpersonateOrganization{ID: "org_1"},
				User:         users.ImpersonateUser{ID: "user_1", Name: &name, Email: "user@example.com"},
			},
		},
	}
	adminHandler := userSettingsRoutesTestHandler(config.Config{JWTSecret: secret}, userRouteResolverWithUser(t, secret, true), users.NewService(store))
	adminRequest := httptest.NewRequest(http.MethodGet, "/user/impersonate?name=ada", nil)
	adminRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	adminResponse := httptest.NewRecorder()

	adminHandler.ServeHTTP(adminResponse, adminRequest)

	if adminResponse.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, adminResponse.Code, adminResponse.Body.String())
	}
	if store.impersonateName != "ada" {
		t.Fatalf("expected search name ada, got %q", store.impersonateName)
	}
	var body []users.ImpersonateMembership
	if err := json.NewDecoder(adminResponse.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0].ID != "membership_1" || body[0].Organization.ID != "org_1" || body[0].User.Name == nil || *body[0].User.Name != "Ada" {
		t.Fatalf("unexpected impersonate body: %#v", body)
	}

	userHandler := userSettingsRoutesTestHandler(config.Config{JWTSecret: secret}, userRouteResolverWithUser(t, secret, false), users.NewService(&userSettingsRouteStore{}))
	userRequest := httptest.NewRequest(http.MethodGet, "/user/impersonate?name=ada", nil)
	userRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	userResponse := httptest.NewRecorder()
	userHandler.ServeHTTP(userResponse, userRequest)
	if userResponse.Code != http.StatusBadRequest {
		t.Fatalf("expected non-admin status %d, got %d", http.StatusBadRequest, userResponse.Code)
	}
}

func TestJoinOrgReturnsNullForInvalidInvite(t *testing.T) {
	const secret = "postiz-secret"
	store := &userSettingsRouteStore{}
	handler := userSettingsRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), users.NewService(store))

	request := httptest.NewRequest(http.MethodPost, "/user/join-org", bytes.NewBufferString(`{"org":"invalid"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body users.JoinOrganizationResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.ID != nil {
		t.Fatalf("expected nil id for invalid invite, got %#v", body)
	}
	if store.joinUserID != "" {
		t.Fatalf("did not expect store call for invalid invite: %#v", store)
	}
}

func TestJoinOrgAddsValidInviteAndReturnsOrganizationID(t *testing.T) {
	const secret = "postiz-secret"
	joinedID := "org_2"
	store := &userSettingsRouteStore{joinOrgID: &joinedID}
	cfg := config.Config{JWTSecret: secret, StripePublishableKey: "pk_test"}
	handler := userSettingsRoutesTestHandler(cfg, integrationRouteResolver(secret), users.NewService(store))

	invite, err := authcompat.SignJWT(map[string]any{
		"id":        "invite_1",
		"orgId":     "org_2",
		"role":      "USER",
		"timeLimit": time.Now().Add(time.Hour).Format("2006-01-02 15:04:05"),
	}, secret)
	if err != nil {
		t.Fatalf("sign invite: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/user/join-org", bytes.NewBufferString(`{"org":"`+invite+`"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.joinUserID != "user_1" || store.joinRequest.InviteID != "invite_1" || store.joinRequest.OrganizationID != "org_2" || store.joinRequest.Role != "USER" || !store.joinRequest.EnforceStandardLimit {
		t.Fatalf("unexpected join request: %#v", store)
	}
	var body users.JoinOrganizationResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.ID == nil || *body.ID != "org_2" {
		t.Fatalf("unexpected join response: %#v", body)
	}
}

func TestRotateAPIKeyRequiresAdminAndReturnsNewKey(t *testing.T) {
	const secret = "postiz-secret"
	store := &userSettingsRouteStore{apiKey: "rotated-key"}
	handler := userSettingsRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), users.NewService(store))

	request := httptest.NewRequest(http.MethodPost, "/user/api-key/rotate", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.rotateOrgID != "org_1" {
		t.Fatalf("unexpected rotate org id %q", store.rotateOrgID)
	}
	var body users.APIKeyResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.APIKey != "rotated-key" {
		t.Fatalf("unexpected rotate body: %#v", body)
	}
}

func TestLogoutClearsPostizCookies(t *testing.T) {
	const secret = "postiz-secret"
	cfg := config.Config{JWTSecret: secret, FrontendURL: "https://app.postiz.local"}
	handler := userSettingsRoutesTestHandler(cfg, integrationRouteResolver(secret), users.NewService(&userSettingsRouteStore{}))

	request := httptest.NewRequest(http.MethodPost, "/user/logout", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("logout") != "true" {
		t.Fatalf("expected logout header, got %q", response.Header().Get("logout"))
	}
	cookies := response.Header().Values("Set-Cookie")
	if len(cookies) != 3 {
		t.Fatalf("expected three cleared cookies, got %#v", cookies)
	}
	for _, name := range []string{"auth=", "showorg=", "impersonate="} {
		found := false
		for _, cookie := range cookies {
			if strings.Contains(cookie, name) && strings.Contains(cookie, "Max-Age=-1") {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing cleared cookie %s in %#v", name, cookies)
		}
	}
}

func TestUpdateUserPersonalRejectsShortName(t *testing.T) {
	const secret = "postiz-secret"
	handler := userSettingsRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), users.NewService(&userSettingsRouteStore{}))

	request := httptest.NewRequest(http.MethodPost, "/user/personal", bytes.NewBufferString(`{"fullname":"Al"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
}

func userSettingsRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *users.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterUserSettingsRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type userSettingsRouteStore struct {
	personal              users.Personal
	personalUserID        string
	updatedPersonalUserID string
	updatedPersonal       users.PersonalRequest
	emailNotifications    users.EmailNotifications
	emailUserID           string
	updatedEmailUserID    string
	updatedEmail          users.EmailNotifications
	organizations         []users.Organization
	organizationsUserID   string
	impersonateRows       []users.ImpersonateMembership
	impersonateName       string
	apiKey                string
	rotateOrgID           string
	joinUserID            string
	joinRequest           users.JoinOrganizationRequest
	joinOrgID             *string
}

func (s *userSettingsRouteStore) Personal(_ context.Context, userID string) (users.Personal, error) {
	s.personalUserID = userID
	return s.personal, nil
}

func (s *userSettingsRouteStore) UpdatePersonal(_ context.Context, userID string, req users.PersonalRequest) error {
	s.updatedPersonalUserID = userID
	s.updatedPersonal = req
	return nil
}

func (s *userSettingsRouteStore) EmailNotifications(_ context.Context, userID string) (users.EmailNotifications, error) {
	s.emailUserID = userID
	return s.emailNotifications, nil
}

func (s *userSettingsRouteStore) UpdateEmailNotifications(_ context.Context, userID string, req users.EmailNotifications) error {
	s.updatedEmailUserID = userID
	s.updatedEmail = req
	return nil
}

func (s *userSettingsRouteStore) Organizations(_ context.Context, userID string) ([]users.Organization, error) {
	s.organizationsUserID = userID
	return s.organizations, nil
}

func (s *userSettingsRouteStore) ImpersonateUsers(_ context.Context, name string) ([]users.ImpersonateMembership, error) {
	s.impersonateName = name
	return s.impersonateRows, nil
}

func (s *userSettingsRouteStore) RotateAPIKey(_ context.Context, orgID string) (users.APIKeyResponse, error) {
	s.rotateOrgID = orgID
	return users.APIKeyResponse{APIKey: s.apiKey}, nil
}

func (s *userSettingsRouteStore) AddUserToOrg(_ context.Context, userID string, req users.JoinOrganizationRequest) (*string, error) {
	s.joinUserID = userID
	s.joinRequest = req
	return s.joinOrgID, nil
}
