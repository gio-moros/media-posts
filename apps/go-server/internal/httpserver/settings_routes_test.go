package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/settings"
)

func TestShortlinkRouteUsesAuthOrganization(t *testing.T) {
	const secret = "postiz-secret"
	store := &settingsRouteStore{shortlink: settings.ShortlinkAsk}
	handler := settingsRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), settings.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/settings/shortlink", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.shortlinkOrgID != "org_1" {
		t.Fatalf("unexpected org id %q", store.shortlinkOrgID)
	}
	var body settings.ShortlinkResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Shortlink != settings.ShortlinkAsk {
		t.Fatalf("unexpected shortlink body: %#v", body)
	}
}

func TestUpdateShortlinkPersistsPreference(t *testing.T) {
	const secret = "postiz-secret"
	store := &settingsRouteStore{shortlink: settings.ShortlinkAsk}
	handler := settingsRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), settings.NewService(store))

	request := httptest.NewRequest(http.MethodPost, "/settings/shortlink", bytes.NewBufferString(`{"shortlink":"YES"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.updatedOrgID != "org_1" || store.updatedShortlink != settings.ShortlinkYes {
		t.Fatalf("unexpected update target: %#v", store)
	}
	var body settings.Organization
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Shortlink != settings.ShortlinkYes {
		t.Fatalf("unexpected organization body: %#v", body)
	}
}

func TestUpdateShortlinkRejectsInvalidPreference(t *testing.T) {
	const secret = "postiz-secret"
	handler := settingsRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), settings.NewService(&settingsRouteStore{}))

	request := httptest.NewRequest(http.MethodPost, "/settings/shortlink", bytes.NewBufferString(`{"shortlink":"MAYBE"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
}

func settingsRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *settings.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterSettingsRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type settingsRouteStore struct {
	shortlink        string
	shortlinkOrgID   string
	updatedOrgID     string
	updatedShortlink string
}

func (s *settingsRouteStore) Shortlink(_ context.Context, orgID string) (settings.ShortlinkResponse, error) {
	s.shortlinkOrgID = orgID
	return settings.ShortlinkResponse{Shortlink: s.shortlink}, nil
}

func (s *settingsRouteStore) UpdateShortlink(_ context.Context, orgID string, shortlink string) (settings.Organization, error) {
	s.updatedOrgID = orgID
	s.updatedShortlink = shortlink
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	return settings.Organization{
		ID:         orgID,
		Name:       "Acme",
		CreatedAt:  now,
		UpdatedAt:  now,
		AllowTrial: true,
		Shortlink:  shortlink,
	}, nil
}
