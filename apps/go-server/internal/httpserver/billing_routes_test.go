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
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/billing"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

func TestBillingRoutesCurrentCheckTrialAndCharges(t *testing.T) {
	const secret = "postiz-secret"
	identifier := "checkout_1"
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &billingRouteStore{
		row: &subscriptions.Subscription{
			ID:               "sub_1",
			OrganizationID:   "org_1",
			SubscriptionTier: "PRO",
			Identifier:       &identifier,
			Period:           "MONTHLY",
			TotalChannels:    30,
			CreatedAt:        now,
			UpdatedAt:        now,
		},
	}
	handler := billingRoutesTestHandler(config.Config{JWTSecret: secret}, billingRouteResolver(secret, true, true), billing.NewService(store))
	token := mustRouteJWT(t, secret, "user_1")

	current := httptest.NewRequest(http.MethodGet, "/billing", nil)
	current.Header.Set("auth", token)
	currentResponse := httptest.NewRecorder()
	handler.ServeHTTP(currentResponse, current)
	if currentResponse.Code != http.StatusOK {
		t.Fatalf("current: expected status %d, got %d with body %q", http.StatusOK, currentResponse.Code, currentResponse.Body.String())
	}
	var currentBody subscriptions.Subscription
	if err := json.NewDecoder(currentResponse.Body).Decode(&currentBody); err != nil {
		t.Fatalf("decode current: %v", err)
	}
	if currentBody.ID != "sub_1" || currentBody.SubscriptionTier != "PRO" {
		t.Fatalf("unexpected current billing body: %#v", currentBody)
	}

	check := httptest.NewRequest(http.MethodGet, "/billing/check/checkout_1", nil)
	check.Header.Set("auth", token)
	checkResponse := httptest.NewRecorder()
	handler.ServeHTTP(checkResponse, check)
	if checkResponse.Code != http.StatusOK {
		t.Fatalf("check: expected status %d, got %d with body %q", http.StatusOK, checkResponse.Code, checkResponse.Body.String())
	}
	var checkBody billing.CheckResponse
	if err := json.NewDecoder(checkResponse.Body).Decode(&checkBody); err != nil {
		t.Fatalf("decode check: %v", err)
	}
	if checkBody.Status != 2 {
		t.Fatalf("unexpected check body: %#v", checkBody)
	}

	trial := httptest.NewRequest(http.MethodGet, "/billing/is-trial-finished", nil)
	trial.Header.Set("auth", token)
	trialResponse := httptest.NewRecorder()
	handler.ServeHTTP(trialResponse, trial)
	if trialResponse.Code != http.StatusOK {
		t.Fatalf("trial: expected status %d, got %d with body %q", http.StatusOK, trialResponse.Code, trialResponse.Body.String())
	}
	var trialBody billing.TrialFinishedResponse
	if err := json.NewDecoder(trialResponse.Body).Decode(&trialBody); err != nil {
		t.Fatalf("decode trial: %v", err)
	}
	if trialBody.Finished {
		t.Fatalf("expected trailing org to have unfinished trial")
	}

	charges := httptest.NewRequest(http.MethodGet, "/billing/charges", nil)
	charges.Header.Set("auth", token)
	chargesResponse := httptest.NewRecorder()
	handler.ServeHTTP(chargesResponse, charges)
	if chargesResponse.Code != http.StatusOK {
		t.Fatalf("charges: expected status %d, got %d with body %q", http.StatusOK, chargesResponse.Code, chargesResponse.Body.String())
	}
	if chargesResponse.Body.String() != "[]\n" {
		t.Fatalf("expected empty charges, got %q", chargesResponse.Body.String())
	}
}

func TestBillingRoutesLocalCompatibilityAndStripeNotImplemented(t *testing.T) {
	const secret = "postiz-secret"
	handler := billingRoutesTestHandler(config.Config{JWTSecret: secret}, billingRouteResolver(secret, false, true), billing.NewService(&billingRouteStore{}))
	token := mustRouteJWT(t, secret, "user_1")

	finishTrial := httptest.NewRequest(http.MethodPost, "/billing/finish-trial", nil)
	finishTrial.Header.Set("auth", token)
	finishTrialResponse := httptest.NewRecorder()
	handler.ServeHTTP(finishTrialResponse, finishTrial)
	if finishTrialResponse.Code != http.StatusOK {
		t.Fatalf("finish trial: expected status %d, got %d with body %q", http.StatusOK, finishTrialResponse.Code, finishTrialResponse.Body.String())
	}

	prorate := httptest.NewRequest(http.MethodPost, "/billing/prorate", bytes.NewBufferString(`{"billing":"PRO","period":"MONTHLY"}`))
	prorate.Header.Set("auth", token)
	prorateResponse := httptest.NewRecorder()
	handler.ServeHTTP(prorateResponse, prorate)
	if prorateResponse.Code != http.StatusOK {
		t.Fatalf("prorate: expected status %d, got %d with body %q", http.StatusOK, prorateResponse.Code, prorateResponse.Body.String())
	}
	var prorateBody billing.ProrateResponse
	if err := json.NewDecoder(prorateResponse.Body).Decode(&prorateBody); err != nil {
		t.Fatalf("decode prorate: %v", err)
	}
	if prorateBody.Price != 0 {
		t.Fatalf("unexpected prorate body: %#v", prorateBody)
	}

	subscribe := httptest.NewRequest(http.MethodPost, "/billing/subscribe", bytes.NewBufferString(`{"billing":"PRO","period":"MONTHLY"}`))
	subscribe.Header.Set("auth", token)
	subscribeResponse := httptest.NewRecorder()
	handler.ServeHTTP(subscribeResponse, subscribe)
	if subscribeResponse.Code != http.StatusNotImplemented {
		t.Fatalf("subscribe: expected status %d, got %d with body %q", http.StatusNotImplemented, subscribeResponse.Code, subscribeResponse.Body.String())
	}
}

func TestBillingSuperAdminRoutesRejectRegularUsers(t *testing.T) {
	const secret = "postiz-secret"
	handler := billingRoutesTestHandler(config.Config{JWTSecret: secret}, billingRouteResolver(secret, false, false), billing.NewService(&billingRouteStore{}))

	request := httptest.NewRequest(http.MethodGet, "/billing/charges", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
}

func billingRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *billing.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterBillingRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func billingRouteResolver(secret string, isTrailing bool, superAdmin bool) *account.ContextResolver {
	return account.NewContextResolver(account.ContextConfig{JWTSecret: secret}, &integrationRouteContextStore{
		usersByID: map[string]account.User{
			"user_1": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderLocal,
				Activated:    true,
				IsSuperAdmin: superAdmin,
			},
		},
		orgsByUserID: map[string][]account.Organization{
			"user_1": {
				{ID: "org_1", Name: "Acme", APIKey: "api-key", IsTrailing: isTrailing, Users: []account.OrganizationUser{{Role: "ADMIN", UserID: "user_1"}}},
			},
		},
	})
}

type billingRouteStore struct {
	row *subscriptions.Subscription
}

func (s *billingRouteStore) SubscriptionByOrganization(_ context.Context, _ string) (*subscriptions.Subscription, error) {
	return s.row, nil
}
