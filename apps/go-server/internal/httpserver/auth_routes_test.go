package httpserver

import (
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
)

func TestAuthCanRegisterRouteReturnsCurrentJSONShape(t *testing.T) {
	store := &authRouteStore{organizationCount: 1}
	service := account.NewService(account.Config{DisableRegistration: true, JWTSecret: "postiz-secret"}, store)
	handler := authRoutesTestHandler(config.Config{}, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/auth/can-register", nil)

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["register"] {
		t.Fatal("expected register=false when local registration is disabled and org exists")
	}
}

func TestAuthLoginRouteSetsReloadAndAuthCookie(t *testing.T) {
	hash, err := authcompat.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	store := &authRouteStore{
		users: map[string]account.User{
			"user@example.com": {
				ID:           "user_1",
				Email:        "user@example.com",
				PasswordHash: hash,
				ProviderName: account.ProviderLocal,
				Activated:    true,
			},
		},
	}
	cfg := config.Config{
		FrontendURL: "https://app.postiz.example",
		JWTSecret:   "postiz-secret",
		NotSecured:  true,
	}
	service := account.NewService(account.Config{JWTSecret: cfg.JWTSecret}, store)
	handler := authRoutesTestHandler(cfg, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{
		"provider": "LOCAL",
		"email": "user@example.com",
		"password": "password123"
	}`))

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("reload") != "true" {
		t.Fatalf("expected reload=true header")
	}
	if response.Header().Get("auth") == "" {
		t.Fatalf("expected auth response header in NOT_SECURED mode")
	}

	cookie := findCookie(response.Result().Cookies(), "auth")
	if cookie == nil {
		t.Fatal("expected auth cookie")
	}
	if !strings.Contains(response.Header().Get("Set-Cookie"), "Domain=.postiz.example") {
		t.Fatalf("expected raw cookie domain .postiz.example, got %q", response.Header().Get("Set-Cookie"))
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["login"] {
		t.Fatal("expected login=true response")
	}
}

func TestAuthRegisterRouteSetsOnboardingAuthAndShowOrg(t *testing.T) {
	store := &authRouteStore{}
	cfg := config.Config{
		FrontendURL: "https://app.postiz.example",
		JWTSecret:   "postiz-secret",
		NotSecured:  true,
	}
	service := account.NewService(account.Config{JWTSecret: cfg.JWTSecret}, store)
	handler := authRoutesTestHandler(cfg, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(`{
		"provider": "LOCAL",
		"email": "USER@example.com",
		"password": "password123",
		"company": "Acme"
	}`))
	request.Header.Set("User-Agent", "test-agent")

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("onboarding") != "true" {
		t.Fatalf("expected onboarding=true header")
	}
	if response.Header().Get("auth") == "" {
		t.Fatalf("expected auth response header in NOT_SECURED mode")
	}
	if response.Header().Get("showorg") != "org_1" {
		t.Fatalf("expected showorg response header org_1, got %q", response.Header().Get("showorg"))
	}
	if store.created.Email != "user@example.com" {
		t.Fatalf("expected lowercase email, got %q", store.created.Email)
	}
	if store.created.UserAgent != "test-agent" {
		t.Fatalf("expected user agent to be forwarded, got %q", store.created.UserAgent)
	}

	if findCookie(response.Result().Cookies(), "auth") == nil {
		t.Fatal("expected auth cookie")
	}
	showOrgCookie := findCookie(response.Result().Cookies(), "showorg")
	if showOrgCookie == nil {
		t.Fatal("expected showorg cookie")
	}
	if showOrgCookie.Value != "org_1" {
		t.Fatalf("expected showorg cookie org_1, got %q", showOrgCookie.Value)
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["register"] {
		t.Fatal("expected register=true response")
	}
}

func TestAuthRegisterRouteReturnsActivationResponseWhenEmailProviderIsConfigured(t *testing.T) {
	store := &authRouteStore{}
	cfg := config.Config{JWTSecret: "postiz-secret"}
	service := account.NewService(account.Config{JWTSecret: cfg.JWTSecret, HasEmailProvider: true}, store)
	handler := authRoutesTestHandler(cfg, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(`{
		"provider": "LOCAL",
		"email": "user@example.com",
		"password": "password123",
		"company": "Acme"
	}`))

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("activate") != "true" {
		t.Fatalf("expected activate=true header")
	}
	if findCookie(response.Result().Cookies(), "auth") != nil {
		t.Fatal("did not expect auth cookie when activation is required")
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["activate"] {
		t.Fatal("expected activate=true response")
	}
}

func TestAuthLoginRouteReturnsBadRequestTextForInvalidCredentials(t *testing.T) {
	service := account.NewService(account.Config{JWTSecret: "postiz-secret"}, &authRouteStore{})
	handler := authRoutesTestHandler(config.Config{JWTSecret: "postiz-secret"}, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{
		"provider": "LOCAL",
		"email": "missing@example.com",
		"password": "password123"
	}`))

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, response.Code)
	}
	if response.Body.String() != "Invalid user name or password\n" {
		t.Fatalf("expected Nest-compatible error text, got %q", response.Body.String())
	}
}

func TestAuthForgotRoutesReturnFalseFallbacks(t *testing.T) {
	service := account.NewService(account.Config{JWTSecret: "postiz-secret"}, &authRouteStore{})
	handler := authRoutesTestHandler(config.Config{JWTSecret: "postiz-secret"}, service)

	for _, tc := range []struct {
		name string
		path string
		body string
		want string
	}{
		{name: "forgot", path: "/auth/forgot", body: `{"email":"user@example.com"}`, want: `{"forgot":false}` + "\n"},
		{name: "forgot-return invalid", path: "/auth/forgot-return", body: `{"token":"reset","password":"new-password","repeatPassword":"new-password"}`, want: `{"reset":false}` + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))

			handler.ServeHTTP(response, request)

			if response.Code != http.StatusOK {
				t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
			}
			if response.Body.String() != tc.want {
				t.Fatalf("expected body %q, got %q", tc.want, response.Body.String())
			}
		})
	}
}

func TestAuthForgotReturnRouteResetsPasswordForValidToken(t *testing.T) {
	store := &authRouteStore{}
	cfg := config.Config{JWTSecret: "postiz-secret"}
	service := account.NewService(account.Config{JWTSecret: cfg.JWTSecret}, store)
	handler := authRoutesTestHandler(cfg, service)
	token, err := authcompat.SignJWT(map[string]any{
		"id":      "user_1",
		"expires": time.Now().Add(20 * time.Minute).Format("2006-01-02 15:04:05"),
	}, cfg.JWTSecret)
	if err != nil {
		t.Fatalf("sign reset jwt: %v", err)
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/forgot-return", strings.NewReader(`{"token":"`+token+`","password":"new-password","repeatPassword":"new-password"}`))
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.updatedPasswordUserID != "user_1" {
		t.Fatalf("expected updated password user user_1, got %q", store.updatedPasswordUserID)
	}
	if !authcompat.ComparePassword("new-password", store.updatedPasswordHash) {
		t.Fatal("expected password hash to match new password")
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["reset"] {
		t.Fatal("expected reset=true response")
	}
}

func TestAuthOAuthMobileCallbackRedirectsToConfiguredScheme(t *testing.T) {
	service := account.NewService(account.Config{JWTSecret: "postiz-secret"}, &authRouteStore{})
	handler := authRoutesTestHandler(config.Config{JWTSecret: "postiz-secret", MobileAppScheme: "postiz-dev://auth/callback"}, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/auth/oauth-mobile-callback?code=code_1&state=state_1", nil)

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusFound {
		t.Fatalf("expected status %d, got %d", http.StatusFound, response.Code)
	}
	if location := response.Header().Get("Location"); location != "postiz-dev://auth/callback?code=code_1&state=state_1" {
		t.Fatalf("unexpected redirect location %q", location)
	}
}

func TestAuthActivateRouteSetsOnboardingAndAuthCookie(t *testing.T) {
	store := &authRouteStore{
		users: map[string]account.User{
			"user@example.com": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderLocal,
				Activated:    false,
			},
		},
	}
	cfg := config.Config{
		FrontendURL: "https://app.postiz.example",
		JWTSecret:   "postiz-secret",
		NotSecured:  true,
	}
	service := account.NewService(account.Config{JWTSecret: cfg.JWTSecret}, store)
	handler := authRoutesTestHandler(cfg, service)
	code, err := authcompat.SignJWT(map[string]any{
		"id":        "user_1",
		"email":     "user@example.com",
		"activated": false,
	}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign activation jwt: %v", err)
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/activate", strings.NewReader(`{"code":"`+code+`"}`))
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("onboarding") != "true" {
		t.Fatalf("expected onboarding=true header")
	}
	authHeader := response.Header().Get("auth")
	if authHeader == "" {
		t.Fatalf("expected auth response header in NOT_SECURED mode")
	}
	if store.activatedUserID != "user_1" {
		t.Fatalf("expected activated user user_1, got %q", store.activatedUserID)
	}
	if findCookie(response.Result().Cookies(), "auth") == nil {
		t.Fatal("expected auth cookie")
	}

	claims, err := authcompat.VerifyJWT(authHeader, "postiz-secret")
	if err != nil {
		t.Fatalf("verify auth header: %v", err)
	}
	if claims["activated"] != true {
		t.Fatalf("expected activated claim true, got %#v", claims["activated"])
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["can"] {
		t.Fatal("expected can=true response")
	}
}

func TestAuthActivationFallbacksReturnCurrentJSONShapes(t *testing.T) {
	service := account.NewService(account.Config{JWTSecret: "postiz-secret"}, &authRouteStore{})
	handler := authRoutesTestHandler(config.Config{JWTSecret: "postiz-secret"}, service)

	activate := httptest.NewRecorder()
	activateRequest := httptest.NewRequest(http.MethodPost, "/auth/activate", strings.NewReader(`{"code":"activation"}`))
	handler.ServeHTTP(activate, activateRequest)
	if activate.Code != http.StatusOK {
		t.Fatalf("activate: expected status %d, got %d with body %q", http.StatusOK, activate.Code, activate.Body.String())
	}
	if activate.Body.String() != `{"can":false}`+"\n" {
		t.Fatalf("activate: unexpected body %q", activate.Body.String())
	}

	resend := httptest.NewRecorder()
	resendRequest := httptest.NewRequest(http.MethodPost, "/auth/resend-activation", strings.NewReader(`{"email":"user@example.com"}`))
	handler.ServeHTTP(resend, resendRequest)
	if resend.Code != http.StatusOK {
		t.Fatalf("resend: expected status %d, got %d with body %q", http.StatusOK, resend.Code, resend.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(resend.Body).Decode(&body); err != nil {
		t.Fatalf("resend decode: %v", err)
	}
	if body["success"] != false || body["message"] == "" {
		t.Fatalf("resend: unexpected body %#v", body)
	}
}

func TestAuthOAuthProviderRoutesReturnExplicitAdapterGaps(t *testing.T) {
	service := account.NewService(account.Config{JWTSecret: "postiz-secret"}, &authRouteStore{})
	handler := authRoutesTestHandler(config.Config{JWTSecret: "postiz-secret"}, service)

	link := httptest.NewRecorder()
	linkRequest := httptest.NewRequest(http.MethodGet, "/auth/oauth/github?redirect_uri=https://app.local", nil)
	handler.ServeHTTP(link, linkRequest)
	if link.Code != http.StatusNotImplemented {
		t.Fatalf("link: expected status %d, got %d with body %q", http.StatusNotImplemented, link.Code, link.Body.String())
	}

	exists := httptest.NewRecorder()
	existsRequest := httptest.NewRequest(http.MethodPost, "/auth/oauth/github/exists", strings.NewReader(`{"code":"oauth-code","redirect_uri":"https://app.local"}`))
	handler.ServeHTTP(exists, existsRequest)
	if exists.Code != http.StatusNotImplemented {
		t.Fatalf("exists: expected status %d, got %d with body %q", http.StatusNotImplemented, exists.Code, exists.Body.String())
	}
}

func authRoutesTestHandler(cfg config.Config, service *account.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterAuthRoutes(mux, cfg, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

type authRouteStore struct {
	organizationCount     int
	users                 map[string]account.User
	created               account.CreateLocalOrgUser
	activatedUserID       string
	updatedPasswordUserID string
	updatedPasswordHash   string
}

func (s *authRouteStore) OrganizationCount(_ context.Context) (int, error) {
	return s.organizationCount, nil
}

func (s *authRouteStore) FindLocalUserByEmail(_ context.Context, email string) (*account.User, error) {
	user, ok := s.users[email]
	if !ok {
		return nil, nil
	}
	return &user, nil
}

func (s *authRouteStore) ActivateUser(_ context.Context, id string) error {
	s.activatedUserID = id
	for email, user := range s.users {
		if user.ID == id {
			user.Activated = true
			s.users[email] = user
			break
		}
	}
	return nil
}

func (s *authRouteStore) UpdateLocalUserPassword(_ context.Context, id string, password string) (bool, error) {
	hash, err := authcompat.HashPassword(password)
	if err != nil {
		return false, err
	}
	s.updatedPasswordUserID = id
	s.updatedPasswordHash = hash
	return true, nil
}

func (s *authRouteStore) CreateLocalOrganizationAndUser(_ context.Context, create account.CreateLocalOrgUser) (account.CreatedOrgUser, error) {
	s.created = create
	return account.CreatedOrgUser{
		OrganizationID: "org_1",
		User: account.User{
			ID:           "user_1",
			Email:        create.Email,
			ProviderName: account.ProviderLocal,
			Activated:    create.Activated,
		},
	}, nil
}
