package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/stripehook"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

func TestStripeRouteAcknowledgesIrrelevantEvents(t *testing.T) {
	handler := stripeRoutesTestHandler()

	request := httptest.NewRequest(http.MethodPost, "/stripe", strings.NewReader(`{"type":"customer.created","data":{"object":{"metadata":{"service":"other"}}}}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body stripehook.Response
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body.OK {
		t.Fatalf("expected ok body, got %#v", body)
	}
}

func TestStripeRouteReturnsNotImplementedForMutationEvents(t *testing.T) {
	handler := stripeRoutesTestHandler()

	request := httptest.NewRequest(http.MethodPost, "/stripe/", strings.NewReader(`{"type":"customer.subscription.created","data":{"object":{"metadata":{"service":"gitroom"}}}}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNotImplemented {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusNotImplemented, response.Code, response.Body.String())
	}
}

func TestStripeRouteHandlesMutationEventsWithSubscriptionStore(t *testing.T) {
	store := &stripeRouteSubscriptionStore{
		orgID:       "org_1",
		current:     &subscriptions.Subscription{SubscriptionTier: "STANDARD"},
		activeCount: 7,
	}
	handler := stripeRoutesTestHandler(stripehook.NewServiceWithSubscriptions(subscriptions.NewService(store)))

	request := httptest.NewRequest(http.MethodPost, "/stripe/", strings.NewReader(`{
		"type":"customer.subscription.updated",
		"data":{"object":{
			"customer":"cus_1",
			"status":"active",
			"metadata":{"service":"gitroom","uniqueId":"checkout_1","billing":"PRO","period":"MONTHLY"}
		}}
	}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body stripehook.Response
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body.OK || store.upsert.Identifier != "checkout_1" {
		t.Fatalf("unexpected route result body=%#v store=%#v", body, store)
	}
}

func stripeRoutesTestHandler(service ...*stripehook.Service) http.Handler {
	mux := http.NewServeMux()
	stripeService := stripehook.NewService()
	if len(service) > 0 {
		stripeService = service[0]
	}
	RegisterStripeRoutes(mux, stripeService)
	return withCommonHeaders(WithPostizCORS(config.Config{}, mux))
}

type stripeRouteSubscriptionStore struct {
	orgID       string
	current     *subscriptions.Subscription
	activeCount int
	upsert      subscriptions.StripeSubscriptionMutation
}

func (s *stripeRouteSubscriptionStore) SubscriptionByOrganization(_ context.Context, _ string) (*subscriptions.Subscription, error) {
	return s.current, nil
}

func (s *stripeRouteSubscriptionStore) SubscriptionByCustomerID(_ context.Context, _ string) (*subscriptions.Subscription, error) {
	return s.current, nil
}

func (s *stripeRouteSubscriptionStore) OrganizationIDByCustomerID(_ context.Context, _ string) (string, error) {
	return s.orgID, nil
}

func (s *stripeRouteSubscriptionStore) ActiveIntegrationCount(_ context.Context, _ string) (int, error) {
	return s.activeCount, nil
}

func (s *stripeRouteSubscriptionStore) DisableIntegrations(_ context.Context, _ string, _ int) error {
	return nil
}

func (s *stripeRouteSubscriptionStore) SetNonSuperAdminUsersDisabled(_ context.Context, _ string, _ bool) error {
	return nil
}

func (s *stripeRouteSubscriptionStore) UpsertStripeSubscription(_ context.Context, req subscriptions.StripeSubscriptionMutation) error {
	s.upsert = req
	return nil
}

func (s *stripeRouteSubscriptionStore) UpdateOrganizationTrialState(_ context.Context, _ string, _ bool) error {
	return nil
}

func (s *stripeRouteSubscriptionStore) DeleteSubscriptionByCustomerID(_ context.Context, _ string) error {
	return nil
}
