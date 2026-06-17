package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/publicagent"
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
	store := &publicAgentRouteStore{}
	handler := publicRoutesTestHandlerWithAgent(config.Config{AgentAPIKey: "agent-secret"}, publicagent.NewService(store))

	wrong := httptest.NewRequest(http.MethodPost, "/public/agent", strings.NewReader(`{"text":"hello","apiKey":"wrong"}`))
	wrongResponse := httptest.NewRecorder()
	handler.ServeHTTP(wrongResponse, wrong)
	if wrongResponse.Code != http.StatusNoContent {
		t.Fatalf("wrong key: expected status %d, got %d with body %q", http.StatusNoContent, wrongResponse.Code, wrongResponse.Body.String())
	}

	valid := httptest.NewRequest(http.MethodPost, "/public/agent", strings.NewReader(`{"text":"hello","apiKey":"agent-secret"}`))
	validResponse := httptest.NewRecorder()
	handler.ServeHTTP(validResponse, valid)
	if validResponse.Code != http.StatusOK {
		t.Fatalf("valid key: expected status %d, got %d with body %q", http.StatusOK, validResponse.Code, validResponse.Body.String())
	}
	if store.created.Content != "hello" || store.created.Hook != "hello" {
		t.Fatalf("expected public agent popular post insert, got %#v", store.created)
	}
	var body publicagent.Response
	if err := json.NewDecoder(validResponse.Body).Decode(&body); err != nil {
		t.Fatalf("decode valid public agent: %v", err)
	}
	if body.Category != "category" || body.Topic != "topic" || body.Hook != "hello" || len(body.Messages) != 1 || body.Messages[0].Content != "hello" {
		t.Fatalf("unexpected public agent body: %#v", body)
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
	if validResponse.Code != http.StatusOK {
		t.Fatalf("valid: expected status %d, got %d with body %q", http.StatusOK, validResponse.Code, validResponse.Body.String())
	}
	var validBody map[string]bool
	if err := json.NewDecoder(validResponse.Body).Decode(&validBody); err != nil {
		t.Fatalf("decode valid no-service: %v", err)
	}
	if validBody["success"] {
		t.Fatalf("expected success=false without subscription service, got %#v", validBody)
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
}

func TestPublicStreamProxiesMP4WithHeaders(t *testing.T) {
	restorePublicStreamClient(t, &http.Client{Transport: &fakePublicStreamRoundTripper{
		responses: []*http.Response{{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header: http.Header{
				"Content-Type":   []string{"video/mp4"},
				"Content-Length": []string{"5"},
				"Accept-Ranges":  []string{"bytes"},
			},
			Body: io.NopCloser(strings.NewReader("video")),
		}},
	}})
	handler := publicRoutesTestHandler(config.Config{})

	valid := httptest.NewRequest(http.MethodGet, "/public/stream?url=https://93.184.216.34/video.mp4", nil)
	validResponse := httptest.NewRecorder()
	handler.ServeHTTP(validResponse, valid)
	if validResponse.Code != http.StatusOK {
		t.Fatalf("valid: expected status %d, got %d with body %q", http.StatusOK, validResponse.Code, validResponse.Body.String())
	}
	if validResponse.Body.String() != "video" {
		t.Fatalf("unexpected proxied body %q", validResponse.Body.String())
	}
	if validResponse.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("expected video/mp4 content type, got %q", validResponse.Header().Get("Content-Type"))
	}
	if validResponse.Header().Get("Content-Length") != "5" {
		t.Fatalf("expected content length 5, got %q", validResponse.Header().Get("Content-Length"))
	}
	if validResponse.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatalf("expected accept-ranges bytes, got %q", validResponse.Header().Get("Accept-Ranges"))
	}
}

func TestPublicStreamBlocksPrivateRedirectTargets(t *testing.T) {
	restorePublicStreamClient(t, &http.Client{Transport: &fakePublicStreamRoundTripper{
		responses: []*http.Response{{
			StatusCode: http.StatusFound,
			Status:     "302 Found",
			Header:     http.Header{"Location": []string{"https://127.0.0.1/video.mp4"}},
			Body:       io.NopCloser(bytes.NewReader(nil)),
		}},
	}})
	handler := publicRoutesTestHandler(config.Config{})

	request := httptest.NewRequest(http.MethodGet, "/public/stream?url=https://93.184.216.34/video.mp4", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
	if response.Body.String() != "Blocked URL\n" {
		t.Fatalf("unexpected body %q", response.Body.String())
	}
}

func TestPublicStreamLimitsRedirects(t *testing.T) {
	responses := make([]*http.Response, 0, publicStreamMaxRedirects+1)
	for i := 0; i <= publicStreamMaxRedirects; i++ {
		responses = append(responses, &http.Response{
			StatusCode: http.StatusFound,
			Status:     "302 Found",
			Header:     http.Header{"Location": []string{"https://93.184.216.34/video.mp4"}},
			Body:       io.NopCloser(bytes.NewReader(nil)),
		})
	}
	restorePublicStreamClient(t, &http.Client{Transport: &fakePublicStreamRoundTripper{responses: responses}})
	handler := publicRoutesTestHandler(config.Config{})

	request := httptest.NewRequest(http.MethodGet, "/public/stream?url=https://93.184.216.34/video.mp4", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusLoopDetected {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusLoopDetected, response.Code, response.Body.String())
	}
}

func publicRoutesTestHandler(cfg config.Config, subscriptionService ...*subscriptions.Service) http.Handler {
	mux := http.NewServeMux()
	var service *subscriptions.Service
	if len(subscriptionService) > 0 {
		service = subscriptionService[0]
	}
	RegisterPublicRoutes(mux, cfg, service, nil)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func publicRoutesTestHandlerWithAgent(cfg config.Config, agentService *publicagent.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterPublicRoutes(mux, cfg, nil, agentService)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type publicAgentRouteStore struct {
	created publicagent.PopularPost
}

func (s *publicAgentRouteStore) CreatePopularPost(_ context.Context, post publicagent.PopularPost) (publicagent.PopularPost, error) {
	s.created = post
	post.ID = "popular_1"
	return post, nil
}

func restorePublicStreamClient(t *testing.T, client *http.Client) {
	t.Helper()
	if client.CheckRedirect == nil {
		client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	previous := publicStreamClient
	publicStreamClient = client
	t.Cleanup(func() {
		publicStreamClient = previous
	})
}

type fakePublicStreamRoundTripper struct {
	responses []*http.Response
}

func (f *fakePublicStreamRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if len(f.responses) == 0 {
		return nil, io.ErrUnexpectedEOF
	}
	resp := f.responses[0]
	f.responses = f.responses[1:]
	resp.Request = req
	return resp, nil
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

func (s *publicSubscriptionStore) SubscriptionByCustomerID(_ context.Context, _ string) (*subscriptions.Subscription, error) {
	return s.row, nil
}

func (s *publicSubscriptionStore) OrganizationIDByCustomerID(_ context.Context, _ string) (string, error) {
	return "org_1", nil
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

func (s *publicSubscriptionStore) UpsertStripeSubscription(_ context.Context, _ subscriptions.StripeSubscriptionMutation) error {
	return nil
}

func (s *publicSubscriptionStore) UpdateOrganizationTrialState(_ context.Context, _ string, _ bool) error {
	return nil
}

func (s *publicSubscriptionStore) DeleteSubscriptionByCustomerID(_ context.Context, _ string) error {
	return nil
}
