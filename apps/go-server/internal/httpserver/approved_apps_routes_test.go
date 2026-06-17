package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/approvedapps"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

func TestApprovedAppsListUsesAuthUser(t *testing.T) {
	const secret = "postiz-secret"
	store := &approvedAppsRouteStore{
		rows: []approvedapps.Authorization{approvedAppRouteRow()},
	}
	handler := approvedAppsRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), approvedapps.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/user/approved-apps", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.listUserID != "user_1" {
		t.Fatalf("unexpected user id %q", store.listUserID)
	}
	var body []approvedapps.Authorization
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0].OAuthApp.Picture == nil {
		t.Fatalf("unexpected approved apps body: %#v", body)
	}
}

func TestApprovedAppsRevokeUsesAuthUser(t *testing.T) {
	const secret = "postiz-secret"
	store := &approvedAppsRouteStore{}
	handler := approvedAppsRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), approvedapps.NewService(store))

	request := httptest.NewRequest(http.MethodDelete, "/user/approved-apps/auth_1", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.revokeUserID != "user_1" || store.revokeID != "auth_1" {
		t.Fatalf("unexpected revoke target: %#v", store)
	}
	var body approvedapps.RevokeResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body.Success {
		t.Fatalf("unexpected revoke body: %#v", body)
	}
}

func approvedAppsRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *approvedapps.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterApprovedAppsRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type approvedAppsRouteStore struct {
	rows         []approvedapps.Authorization
	listUserID   string
	revokeUserID string
	revokeID     string
}

func (s *approvedAppsRouteStore) List(_ context.Context, userID string) ([]approvedapps.Authorization, error) {
	s.listUserID = userID
	return s.rows, nil
}

func (s *approvedAppsRouteStore) Revoke(_ context.Context, userID string, id string) error {
	s.revokeUserID = userID
	s.revokeID = id
	return nil
}

func approvedAppRouteRow() approvedapps.Authorization {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	token := "token"
	description := "Description"
	pictureID := "media_1"
	return approvedapps.Authorization{
		ID:             "auth_1",
		OAuthAppID:     "app_1",
		UserID:         "user_1",
		OrganizationID: "org_1",
		AccessToken:    &token,
		CreatedAt:      now,
		UpdatedAt:      now,
		OAuthApp: approvedapps.OAuthApp{
			ID:             "app_1",
			OrganizationID: "org_2",
			Name:           "Client App",
			Description:    &description,
			PictureID:      &pictureID,
			RedirectURL:    "https://client.local/callback",
			ClientID:       "client-id",
			ClientSecret:   "client-secret",
			CreatedAt:      now,
			UpdatedAt:      now,
			Picture:        &approvedapps.Picture{ID: "media_1", Path: "https://cdn.local/app.png"},
		},
	}
}
