package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/analytics"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

func TestAnalyticsRoutesUseAuthOrganization(t *testing.T) {
	const secret = "postiz-secret"
	missing := "missing"
	store := &analyticsRouteStore{
		integration: &analytics.Integration{ID: "integration_1", Type: "social"},
		post:        &analytics.Post{ID: "post_1", ReleaseID: &missing},
	}
	handler := analyticsRoutesTestHandler(config.Config{JWTSecret: secret}, oauthAppRouteResolver(secret, "ADMIN"), analytics.NewService(store))

	integrationRequest := httptest.NewRequest(http.MethodGet, "/analytics/integration_1?date=7", nil)
	integrationRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	integrationResponse := httptest.NewRecorder()
	handler.ServeHTTP(integrationResponse, integrationRequest)
	if integrationResponse.Code != http.StatusOK {
		t.Fatalf("integration: expected status %d, got %d with body %q", http.StatusOK, integrationResponse.Code, integrationResponse.Body.String())
	}
	if store.integrationOrgID != "org_1" || store.integrationID != "integration_1" {
		t.Fatalf("unexpected integration store state: %#v", store)
	}
	var integrationBody []analytics.DataSet
	if err := json.NewDecoder(integrationResponse.Body).Decode(&integrationBody); err != nil {
		t.Fatalf("decode integration: %v", err)
	}
	if len(integrationBody) != 0 {
		t.Fatalf("expected empty integration analytics, got %#v", integrationBody)
	}

	postRequest := httptest.NewRequest(http.MethodGet, "/analytics/post/post_1?date=7", nil)
	postRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	postResponse := httptest.NewRecorder()
	handler.ServeHTTP(postResponse, postRequest)
	if postResponse.Code != http.StatusOK {
		t.Fatalf("post: expected status %d, got %d with body %q", http.StatusOK, postResponse.Code, postResponse.Body.String())
	}
	if store.postOrgID != "org_1" || store.postID != "post_1" {
		t.Fatalf("unexpected post store state: %#v", store)
	}
	var postBody analytics.MissingResponse
	if err := json.NewDecoder(postResponse.Body).Decode(&postBody); err != nil {
		t.Fatalf("decode post: %v", err)
	}
	if !postBody.Missing {
		t.Fatalf("expected missing response, got %#v", postBody)
	}
}

func analyticsRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *analytics.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterAnalyticsRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type analyticsRouteStore struct {
	integration      *analytics.Integration
	integrationOrgID string
	integrationID    string
	post             *analytics.Post
	postOrgID        string
	postID           string
}

func (s *analyticsRouteStore) Integration(_ context.Context, orgID string, integrationID string) (*analytics.Integration, error) {
	s.integrationOrgID = orgID
	s.integrationID = integrationID
	return s.integration, nil
}

func (s *analyticsRouteStore) Post(_ context.Context, orgID string, postID string) (*analytics.Post, error) {
	s.postOrgID = orgID
	s.postID = postID
	return s.post, nil
}
