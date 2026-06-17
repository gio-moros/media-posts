package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

func TestSubscriptionRoutesReadCurrentSubscriptionAndTiers(t *testing.T) {
	const secret = "postiz-secret"
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &subscriptionRouteStore{
		row: &subscriptions.Subscription{
			ID:               "sub_1",
			OrganizationID:   "org_1",
			SubscriptionTier: "PRO",
			Period:           "MONTHLY",
			TotalChannels:    30,
			CreatedAt:        now,
			UpdatedAt:        now,
		},
	}
	handler := subscriptionRoutesTestHandler(config.Config{JWTSecret: secret}, subscriptionRouteResolver(secret, "ADMIN"), subscriptions.NewService(store))
	token := mustRouteJWT(t, secret, "user_1")

	request := httptest.NewRequest(http.MethodGet, "/user/subscription", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("subscription: expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body subscriptions.Response
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode subscription: %v", err)
	}
	if store.orgID != "org_1" || body.Subscription == nil || body.Subscription.SubscriptionTier != "PRO" {
		t.Fatalf("unexpected subscription result: store=%#v body=%#v", store, body)
	}

	tiersRequest := httptest.NewRequest(http.MethodGet, "/user/subscription/tiers", nil)
	tiersRequest.Header.Set("auth", token)
	tiersResponse := httptest.NewRecorder()
	handler.ServeHTTP(tiersResponse, tiersRequest)
	if tiersResponse.Code != http.StatusOK {
		t.Fatalf("tiers: expected status %d, got %d with body %q", http.StatusOK, tiersResponse.Code, tiersResponse.Body.String())
	}
	var tiers subscriptions.Tiers
	if err := json.NewDecoder(tiersResponse.Body).Decode(&tiers); err != nil {
		t.Fatalf("decode tiers: %v", err)
	}
	if len(tiers.Month) != 2 || tiers.Month[0].Recurring != "month" || tiers.Year[1].Price != 470 {
		t.Fatalf("unexpected tiers: %#v", tiers)
	}
}

func TestSubscriptionRoutesOmitMissingSubscription(t *testing.T) {
	const secret = "postiz-secret"
	handler := subscriptionRoutesTestHandler(config.Config{JWTSecret: secret}, subscriptionRouteResolver(secret, "ADMIN"), subscriptions.NewService(&subscriptionRouteStore{}))

	request := httptest.NewRequest(http.MethodGet, "/user/subscription", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Body.String() != "{}\n" {
		t.Fatalf("expected empty object body, got %q", response.Body.String())
	}
}

func TestSubscriptionRoutesRequireAdminRole(t *testing.T) {
	const secret = "postiz-secret"
	handler := subscriptionRoutesTestHandler(config.Config{JWTSecret: secret}, subscriptionRouteResolver(secret, "USER"), subscriptions.NewService(&subscriptionRouteStore{}))

	request := httptest.NewRequest(http.MethodGet, "/user/subscription", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusForbidden, response.Code, response.Body.String())
	}
}

func subscriptionRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *subscriptions.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterSubscriptionRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func subscriptionRouteResolver(secret string, role string) *account.ContextResolver {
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
				{ID: "org_1", Name: "Acme", APIKey: "api-key", Users: []account.OrganizationUser{{Role: role, UserID: "user_1"}}},
			},
		},
	})
}

type subscriptionRouteStore struct {
	orgID string
	row   *subscriptions.Subscription
}

func (s *subscriptionRouteStore) SubscriptionByOrganization(_ context.Context, orgID string) (*subscriptions.Subscription, error) {
	s.orgID = orgID
	return s.row, nil
}

func (s *subscriptionRouteStore) SubscriptionByCustomerID(_ context.Context, _ string) (*subscriptions.Subscription, error) {
	return s.row, nil
}

func (s *subscriptionRouteStore) OrganizationIDByCustomerID(_ context.Context, _ string) (string, error) {
	return "org_1", nil
}

func (s *subscriptionRouteStore) ActiveIntegrationCount(_ context.Context, _ string) (int, error) {
	return 0, nil
}

func (s *subscriptionRouteStore) DisableIntegrations(_ context.Context, _ string, _ int) error {
	return nil
}

func (s *subscriptionRouteStore) SetNonSuperAdminUsersDisabled(_ context.Context, _ string, _ bool) error {
	return nil
}

func (s *subscriptionRouteStore) UpsertStripeSubscription(_ context.Context, _ subscriptions.StripeSubscriptionMutation) error {
	return nil
}

func (s *subscriptionRouteStore) UpdateOrganizationTrialState(_ context.Context, _ string, _ bool) error {
	return nil
}

func (s *subscriptionRouteStore) DeleteSubscriptionByCustomerID(_ context.Context, _ string) error {
	return nil
}
