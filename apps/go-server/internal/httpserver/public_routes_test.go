package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

func TestPublicTrackReturnsTrackIDAndCookies(t *testing.T) {
	handler := publicRoutesTestHandler(config.Config{NotSecured: true})

	request := httptest.NewRequest(http.MethodPost, "/public/t", strings.NewReader(`{"tt":"page","fbclid":"fb_1","additional":{"path":"/"}}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]string
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["track"] == "" {
		t.Fatalf("expected generated track id, got %#v", body)
	}
	if len(response.Result().Cookies()) != 2 {
		t.Fatalf("expected track and fbclid cookies, got %#v", response.Result().Cookies())
	}
}

func TestPublicAgentChecksConfiguredAPIKey(t *testing.T) {
	handler := publicRoutesTestHandler(config.Config{AgentAPIKey: "agent-secret"})

	wrong := httptest.NewRequest(http.MethodPost, "/public/agent", strings.NewReader(`{"text":"hello","apiKey":"wrong"}`))
	wrongResponse := httptest.NewRecorder()
	handler.ServeHTTP(wrongResponse, wrong)
	if wrongResponse.Code != http.StatusNoContent {
		t.Fatalf("wrong key: expected status %d, got %d with body %q", http.StatusNoContent, wrongResponse.Code, wrongResponse.Body.String())
	}

	valid := httptest.NewRequest(http.MethodPost, "/public/agent", strings.NewReader(`{"text":"hello","apiKey":"agent-secret"}`))
	validResponse := httptest.NewRecorder()
	handler.ServeHTTP(validResponse, valid)
	if validResponse.Code != http.StatusNotImplemented {
		t.Fatalf("valid key: expected status %d, got %d with body %q", http.StatusNotImplemented, validResponse.Code, validResponse.Body.String())
	}
}

func TestPublicModifySubscriptionValidatesSignedParams(t *testing.T) {
	handler := publicRoutesTestHandler(config.Config{JWTSecret: "postiz-secret"})

	invalid := httptest.NewRequest(http.MethodPost, "/public/modify-subscription", strings.NewReader(`{"params":"bad-token"}`))
	invalidResponse := httptest.NewRecorder()
	handler.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusOK {
		t.Fatalf("invalid: expected status %d, got %d with body %q", http.StatusOK, invalidResponse.Code, invalidResponse.Body.String())
	}
	var invalidBody map[string]bool
	if err := json.NewDecoder(invalidResponse.Body).Decode(&invalidBody); err != nil {
		t.Fatalf("decode invalid: %v", err)
	}
	if invalidBody["success"] {
		t.Fatalf("expected success=false, got %#v", invalidBody)
	}

	params, err := authcompat.SignJWT(map[string]any{"orgId": "org_1", "billing": "PRO"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign params: %v", err)
	}
	valid := httptest.NewRequest(http.MethodPost, "/public/modify-subscription", strings.NewReader(`{"params":"`+params+`"}`))
	validResponse := httptest.NewRecorder()
	handler.ServeHTTP(validResponse, valid)
	if validResponse.Code != http.StatusNotImplemented {
		t.Fatalf("valid: expected status %d, got %d with body %q", http.StatusNotImplemented, validResponse.Code, validResponse.Body.String())
	}
}

func TestPublicModifySubscriptionUsesSubscriptionService(t *testing.T) {
	store := &publicSubscriptionStore{
		row:         &subscriptions.Subscription{SubscriptionTier: "PRO"},
		activeCount: 31,
	}
	handler := publicRoutesTestHandler(config.Config{JWTSecret: "postiz-secret"}, subscriptions.NewService(store))

	params, err := authcompat.SignJWT(map[string]any{"orgId": "org_1", "billing": "STANDARD"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign params: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/public/modify-subscription", strings.NewReader(`{"params":"`+params+`"}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["success"] || store.disabledIntegrationCount != 26 || store.teamDisabled == nil || !*store.teamDisabled {
		t.Fatalf("unexpected modify subscription result body=%#v store=%#v", body, store)
	}
}

func TestPublicStreamValidatesVideoURLBeforeProxying(t *testing.T) {
	handler := publicRoutesTestHandler(config.Config{})

	invalid := httptest.NewRequest(http.MethodGet, "/public/stream?url=https://example.com/video.mov", nil)
	invalidResponse := httptest.NewRecorder()
	handler.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid: expected status %d, got %d with body %q", http.StatusBadRequest, invalidResponse.Code, invalidResponse.Body.String())
	}

	valid := httptest.NewRequest(http.MethodGet, "/public/stream?url=https://example.com/video.mp4", nil)
	validResponse := httptest.NewRecorder()
	handler.ServeHTTP(validResponse, valid)
	if validResponse.Code != http.StatusNotImplemented {
		t.Fatalf("valid: expected status %d, got %d with body %q", http.StatusNotImplemented, validResponse.Code, validResponse.Body.String())
	}
}

func publicRoutesTestHandler(cfg config.Config, subscriptionService ...*subscriptions.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterPublicRoutes(mux, cfg, subscriptionService...)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type publicSubscriptionStore struct {
	row                      *subscriptions.Subscription
	activeCount              int
	disabledIntegrationCount int
	teamDisabled             *bool
}

func (s *publicSubscriptionStore) SubscriptionByOrganization(_ context.Context, _ string) (*subscriptions.Subscription, error) {
	return s.row, nil
}

func (s *publicSubscriptionStore) ActiveIntegrationCount(_ context.Context, _ string) (int, error) {
	return s.activeCount, nil
}

func (s *publicSubscriptionStore) DisableIntegrations(_ context.Context, _ string, count int) error {
	s.disabledIntegrationCount = count
	return nil
}

func (s *publicSubscriptionStore) SetNonSuperAdminUsersDisabled(_ context.Context, _ string, disabled bool) error {
	s.teamDisabled = &disabled
	return nil
}
