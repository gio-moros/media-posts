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
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/oauthapps"
)

func TestOAuthAppGetReturnsFalseWhenNoAppExists(t *testing.T) {
	const secret = "postiz-secret"
	store := &oauthAppRouteStore{}
	handler := oauthAppRoutesTestHandler(config.Config{JWTSecret: secret}, oauthAppRouteResolver(secret, "ADMIN"), oauthapps.NewService(store, secret))

	request := httptest.NewRequest(http.MethodGet, "/user/oauth-app", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if strings.TrimSpace(response.Body.String()) != "false" {
		t.Fatalf("expected false body, got %q", response.Body.String())
	}
}

func TestOAuthAppCreateUpdateRotateAndDeleteUseAuthOrganization(t *testing.T) {
	const secret = "postiz-secret"
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &oauthAppRouteStore{
		app: &oauthapps.App{
			ID:                    "oauth_app_1",
			OrganizationID:        "org_1",
			Name:                  "My App",
			RedirectURL:           "https://example.com/callback",
			ClientID:              "pca_client",
			EncryptedClientSecret: "encrypted",
			CreatedAt:             now,
			UpdatedAt:             now,
		},
	}
	service := oauthapps.NewService(store, secret)
	handler := oauthAppRoutesTestHandler(config.Config{JWTSecret: secret}, oauthAppRouteResolver(secret, "ADMIN"), service)

	store.app = nil
	createRequest := httptest.NewRequest(http.MethodPost, "/user/oauth-app", bytes.NewBufferString(`{"name":"My App","redirectUrl":"https://example.com/callback"}`))
	createRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	createResponse := httptest.NewRecorder()
	handler.ServeHTTP(createResponse, createRequest)
	if createResponse.Code != http.StatusOK {
		t.Fatalf("create: expected status %d, got %d with body %q", http.StatusOK, createResponse.Code, createResponse.Body.String())
	}
	if store.createdOrgID != "org_1" || store.created.ClientID == "" {
		t.Fatalf("unexpected create store state: %#v", store)
	}
	var created oauthapps.AppWithSecret
	if err := json.NewDecoder(createResponse.Body).Decode(&created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if !strings.HasPrefix(created.ClientID, "pca_") || !strings.HasPrefix(created.ClientSecret, "pcs_") {
		t.Fatalf("unexpected credentials in create response: %#v", created)
	}

	description := "Updated"
	store.app = &oauthapps.App{ID: "oauth_app_1", OrganizationID: "org_1", Name: "My App", RedirectURL: "https://example.com/callback", CreatedAt: now, UpdatedAt: now}
	updateRequest := httptest.NewRequest(http.MethodPut, "/user/oauth-app", bytes.NewBufferString(`{"description":"Updated","redirectUrl":"https://example.com/updated"}`))
	updateRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	updateResponse := httptest.NewRecorder()
	handler.ServeHTTP(updateResponse, updateRequest)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update: expected status %d, got %d with body %q", http.StatusOK, updateResponse.Code, updateResponse.Body.String())
	}
	if store.updatedOrgID != "org_1" || store.updated.Description == nil || *store.updated.Description != description {
		t.Fatalf("unexpected update store state: %#v", store)
	}

	rotateRequest := httptest.NewRequest(http.MethodPost, "/user/oauth-app/rotate-secret", nil)
	rotateRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	rotateResponse := httptest.NewRecorder()
	handler.ServeHTTP(rotateResponse, rotateRequest)
	if rotateResponse.Code != http.StatusOK {
		t.Fatalf("rotate: expected status %d, got %d with body %q", http.StatusOK, rotateResponse.Code, rotateResponse.Body.String())
	}
	if store.rotatedOrgID != "org_1" || store.rotatedSecret == "" {
		t.Fatalf("unexpected rotate store state: %#v", store)
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/user/oauth-app", nil)
	deleteRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteRequest)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete: expected status %d, got %d with body %q", http.StatusOK, deleteResponse.Code, deleteResponse.Body.String())
	}
	if store.revokedAppID != "oauth_app_1" || store.deletedOrgID != "org_1" {
		t.Fatalf("unexpected delete store state: %#v", store)
	}
}

func TestOAuthAppRoutesRequireAdminRole(t *testing.T) {
	const secret = "postiz-secret"
	handler := oauthAppRoutesTestHandler(config.Config{JWTSecret: secret}, oauthAppRouteResolver(secret, "USER"), oauthapps.NewService(&oauthAppRouteStore{}, secret))

	request := httptest.NewRequest(http.MethodGet, "/user/oauth-app", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusForbidden, response.Code, response.Body.String())
	}
}

func oauthAppRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *oauthapps.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterOAuthAppRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func oauthAppRouteResolver(secret string, role string) *account.ContextResolver {
	return account.NewContextResolver(account.ContextConfig{JWTSecret: secret}, &integrationRouteContextStore{
		usersByID: map[string]account.User{
			"user_1": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderLocal,
				Activated:    true,
			},
		},
		orgsByUserID: map[string][]account.Organization{
			"user_1": {
				{
					ID:     "org_1",
					Name:   "Acme",
					APIKey: "api-key",
					Users:  []account.OrganizationUser{{Role: role, UserID: "user_1"}},
				},
			},
		},
	})
}

type oauthAppRouteStore struct {
	app                      *oauthapps.App
	createdOrgID             string
	created                  oauthapps.CreateRecord
	updatedOrgID             string
	updated                  oauthapps.UpdateRecord
	deletedOrgID             string
	rotatedOrgID             string
	rotatedSecret            string
	revokedAppID             string
	createdAuthorization     oauthapps.AuthorizationRecord
	authorization            *oauthapps.Authorization
	findCode                 string
	exchangedAuthorizationID string
	exchangedToken           string
	exchangeRecord           oauthapps.TokenExchangeRecord
}

func (s *oauthAppRouteStore) GetByOrgID(_ context.Context, _ string) (*oauthapps.App, error) {
	return s.app, nil
}

func (s *oauthAppRouteStore) GetByClientID(_ context.Context, clientID string) (*oauthapps.App, error) {
	if s.app == nil || s.app.ClientID != clientID {
		return nil, nil
	}
	return s.app, nil
}

func (s *oauthAppRouteStore) Create(_ context.Context, orgID string, req oauthapps.CreateRecord) (oauthapps.App, error) {
	s.createdOrgID = orgID
	s.created = req
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	app := oauthapps.App{
		ID:                    req.ID,
		OrganizationID:        orgID,
		Name:                  req.Name,
		Description:           req.Description,
		PictureID:             req.PictureID,
		RedirectURL:           req.RedirectURL,
		ClientID:              req.ClientID,
		EncryptedClientSecret: req.EncryptedClientSecret,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	s.app = &app
	return app, nil
}

func (s *oauthAppRouteStore) Update(_ context.Context, orgID string, req oauthapps.UpdateRecord) (*oauthapps.App, error) {
	s.updatedOrgID = orgID
	s.updated = req
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	app := oauthapps.App{ID: "oauth_app_1", OrganizationID: orgID, Name: "My App", RedirectURL: "https://example.com/updated", CreatedAt: now, UpdatedAt: now}
	s.app = &app
	return &app, nil
}

func (s *oauthAppRouteStore) Delete(_ context.Context, orgID string) error {
	s.deletedOrgID = orgID
	return nil
}

func (s *oauthAppRouteStore) RotateSecret(_ context.Context, orgID string, encryptedSecret string) error {
	s.rotatedOrgID = orgID
	s.rotatedSecret = encryptedSecret
	return nil
}

func (s *oauthAppRouteStore) RevokeAllForApp(_ context.Context, appID string) error {
	s.revokedAppID = appID
	return nil
}
