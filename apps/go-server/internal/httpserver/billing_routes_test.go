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

func TestBillingRoutesLocalCompatibilityAndStripeNotConfigured(t *testing.T) {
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

func TestBillingCheckoutAndPortalRoutesUseConfiguredStripeClient(t *testing.T) {
	const secret = "postiz-secret"
	store := &billingRouteStore{paymentID: "cus_1"}
	stripe := &billingRouteStripeClient{
		priceID:          "price_1",
		clientSecret:     "cs_1",
		hostedURL:        "https://checkout.stripe.test/session",
		portalURL:        "https://billing.stripe.test/session",
		subscriptions:    []billing.StripeSubscription{{ID: "sub_1", Status: "active", ItemID: "si_1"}},
		prorationPreview: billing.InvoicePreview{AmountRemaining: 2500},
	}
	service := billing.NewServiceWithConfig(store, billing.Config{
		FrontendURL:  "https://app.local",
		StripeClient: stripe,
	})
	handler := billingRoutesTestHandler(config.Config{JWTSecret: secret}, billingRouteResolver(secret, true, true), service)
	token := mustRouteJWT(t, secret, "user_1")

	embedded := httptest.NewRequest(http.MethodPost, "/billing/embedded", bytes.NewBufferString(`{"billing":"PRO","period":"MONTHLY","utm":"campaign"}`))
	embedded.Header.Set("auth", token)
	embedded.AddCookie(&http.Cookie{Name: "track", Value: "track_1"})
	embeddedResponse := httptest.NewRecorder()
	handler.ServeHTTP(embeddedResponse, embedded)
	if embeddedResponse.Code != http.StatusOK {
		t.Fatalf("embedded: expected status %d, got %d with body %q", http.StatusOK, embeddedResponse.Code, embeddedResponse.Body.String())
	}
	var embeddedBody billing.EmbeddedCheckoutResponse
	if err := json.NewDecoder(embeddedResponse.Body).Decode(&embeddedBody); err != nil {
		t.Fatalf("decode embedded: %v", err)
	}
	if embeddedBody.ClientSecret != "cs_1" {
		t.Fatalf("unexpected embedded body: %#v", embeddedBody)
	}
	if stripe.embedded.TrackID != "track_1" || stripe.embedded.Billing != "PRO" || stripe.embedded.Period != "MONTHLY" || !stripe.embedded.AllowTrial {
		t.Fatalf("unexpected embedded checkout request: %#v", stripe.embedded)
	}

	subscribe := httptest.NewRequest(http.MethodPost, "/billing/subscribe", bytes.NewBufferString(`{"billing":"STANDARD","period":"YEARLY"}`))
	subscribe.Header.Set("auth", token)
	subscribeResponse := httptest.NewRecorder()
	handler.ServeHTTP(subscribeResponse, subscribe)
	if subscribeResponse.Code != http.StatusOK {
		t.Fatalf("subscribe: expected status %d, got %d with body %q", http.StatusOK, subscribeResponse.Code, subscribeResponse.Body.String())
	}
	var subscribeBody map[string]string
	if err := json.NewDecoder(subscribeResponse.Body).Decode(&subscribeBody); err != nil {
		t.Fatalf("decode subscribe: %v", err)
	}
	if subscribeBody["url"] != "https://checkout.stripe.test/session" {
		t.Fatalf("unexpected subscribe body: %#v", subscribeBody)
	}
	if stripe.hosted.CustomerID != "cus_1" || stripe.hosted.Billing != "STANDARD" || stripe.hosted.Period != "YEARLY" {
		t.Fatalf("unexpected hosted checkout request: %#v", stripe.hosted)
	}

	portal := httptest.NewRequest(http.MethodGet, "/billing/portal", nil)
	portal.Header.Set("auth", token)
	portalResponse := httptest.NewRecorder()
	handler.ServeHTTP(portalResponse, portal)
	if portalResponse.Code != http.StatusOK {
		t.Fatalf("portal: expected status %d, got %d with body %q", http.StatusOK, portalResponse.Code, portalResponse.Body.String())
	}
	var portalBody billing.PortalResponse
	if err := json.NewDecoder(portalResponse.Body).Decode(&portalBody); err != nil {
		t.Fatalf("decode portal: %v", err)
	}
	if portalBody.Portal != "https://billing.stripe.test/session" {
		t.Fatalf("unexpected portal body: %#v", portalBody)
	}
	if stripe.portalCustomerID != "cus_1" || stripe.portalReturnURL != "https://app.local/billing" {
		t.Fatalf("unexpected portal request customer=%q return=%q", stripe.portalCustomerID, stripe.portalReturnURL)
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
	if prorateBody.Price != 25 {
		t.Fatalf("unexpected prorate body: %#v", prorateBody)
	}
	if stripe.proration.CustomerID != "cus_1" ||
		stripe.proration.SubscriptionID != "sub_1" ||
		stripe.proration.SubscriptionItemID != "si_1" ||
		stripe.proration.PriceID != "price_1" {
		t.Fatalf("unexpected proration request: %#v", stripe.proration)
	}
}

func TestBillingSuperAdminStripeRoutesUseConfiguredStripeClient(t *testing.T) {
	const secret = "postiz-secret"
	invoiceID := "in_1"
	invoicePDF := "https://stripe.test/invoice.pdf"
	store := &billingRouteStore{paymentID: "cus_1"}
	stripe := &billingRouteStripeClient{
		charges:       []billing.Charge{{ID: "ch_1", Amount: 4900, Currency: "usd", Status: "succeeded", Invoice: &invoiceID}},
		invoices:      map[string]billing.Invoice{"in_1": {ID: "in_1", InvoicePDF: &invoicePDF}},
		subscriptions: []billing.StripeSubscription{{ID: "sub_1", Status: "active"}},
	}
	service := billing.NewServiceWithConfig(store, billing.Config{StripeClient: stripe})
	handler := billingRoutesTestHandler(config.Config{JWTSecret: secret}, billingRouteResolver(secret, false, true), service)
	token := mustRouteJWT(t, secret, "user_1")

	charges := httptest.NewRequest(http.MethodGet, "/billing/charges", nil)
	charges.Header.Set("auth", token)
	chargesResponse := httptest.NewRecorder()
	handler.ServeHTTP(chargesResponse, charges)
	if chargesResponse.Code != http.StatusOK {
		t.Fatalf("charges: expected status %d, got %d with body %q", http.StatusOK, chargesResponse.Code, chargesResponse.Body.String())
	}
	var chargesBody []billing.Charge
	if err := json.NewDecoder(chargesResponse.Body).Decode(&chargesBody); err != nil {
		t.Fatalf("decode charges: %v", err)
	}
	if len(chargesBody) != 1 || chargesBody[0].ID != "ch_1" || chargesBody[0].InvoicePDF == nil || *chargesBody[0].InvoicePDF != invoicePDF {
		t.Fatalf("unexpected charges body: %#v", chargesBody)
	}

	refund := httptest.NewRequest(http.MethodPost, "/billing/refund-charges", bytes.NewBufferString(`{"chargeIds":["ch_1"]}`))
	refund.Header.Set("auth", token)
	refundResponse := httptest.NewRecorder()
	handler.ServeHTTP(refundResponse, refund)
	if refundResponse.Code != http.StatusOK {
		t.Fatalf("refund: expected status %d, got %d with body %q", http.StatusOK, refundResponse.Code, refundResponse.Body.String())
	}
	var refundBody billing.RefundChargesResponse
	if err := json.NewDecoder(refundResponse.Body).Decode(&refundBody); err != nil {
		t.Fatalf("decode refund: %v", err)
	}
	if len(refundBody.Refunded) != 1 || refundBody.Refunded[0] != "ch_1" || len(refundBody.Failed) != 0 {
		t.Fatalf("unexpected refund body: %#v", refundBody)
	}

	cancel := httptest.NewRequest(http.MethodPost, "/billing/cancel-subscription", nil)
	cancel.Header.Set("auth", token)
	cancelResponse := httptest.NewRecorder()
	handler.ServeHTTP(cancelResponse, cancel)
	if cancelResponse.Code != http.StatusOK {
		t.Fatalf("cancel: expected status %d, got %d with body %q", http.StatusOK, cancelResponse.Code, cancelResponse.Body.String())
	}
	var cancelBody billing.CancelSubscriptionResponse
	if err := json.NewDecoder(cancelResponse.Body).Decode(&cancelBody); err != nil {
		t.Fatalf("decode cancel: %v", err)
	}
	if !cancelBody.Cancelled || stripe.cancelledSubscriptionID != "sub_1" || store.deletedCustomerID != "cus_1" {
		t.Fatalf("unexpected cancel state body=%#v stripe=%q store=%q", cancelBody, stripe.cancelledSubscriptionID, store.deletedCustomerID)
	}
}

func TestBillingChatbaseRefundRoutesUseConfiguredStripeClient(t *testing.T) {
	const secret = "postiz-secret"
	invoiceID := "in_1"
	subscriptionID := "sub_1"
	store := &billingRouteStore{
		paymentID: "cus_1",
		row: &subscriptions.Subscription{
			ID:               "local_sub_1",
			OrganizationID:   "org_1",
			SubscriptionTier: "PRO",
			Period:           "MONTHLY",
		},
	}
	stripe := &billingRouteStripeClient{
		subscriptions: []billing.StripeSubscription{{ID: "sub_1", Status: "active", Interval: "month"}},
		charges: []billing.Charge{{
			ID:       "ch_1",
			Amount:   4900,
			Currency: "usd",
			Created:  time.Now().Unix(),
			Status:   "succeeded",
			Invoice:  &invoiceID,
		}},
		invoices: map[string]billing.Invoice{"in_1": {ID: "in_1", SubscriptionID: &subscriptionID}},
	}
	service := billing.NewServiceWithConfig(store, billing.Config{StripeClient: stripe})
	handler := billingRoutesTestHandler(config.Config{JWTSecret: secret}, billingRouteResolver(secret, false, false), service)
	token := mustRouteJWT(t, secret, "user_1")

	preview := httptest.NewRequest(http.MethodGet, "/billing/chatbase-refund/preview", nil)
	preview.Header.Set("auth", token)
	previewResponse := httptest.NewRecorder()
	handler.ServeHTTP(previewResponse, preview)
	if previewResponse.Code != http.StatusOK {
		t.Fatalf("preview: expected status %d, got %d with body %q", http.StatusOK, previewResponse.Code, previewResponse.Body.String())
	}
	var previewBody billing.ChatbaseRefundPreview
	if err := json.NewDecoder(previewResponse.Body).Decode(&previewBody); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if !previewBody.Eligible || previewBody.ChargeID != "ch_1" || previewBody.Amount != 49 || previewBody.Currency != "usd" {
		t.Fatalf("unexpected preview body: %#v", previewBody)
	}

	refund := httptest.NewRequest(http.MethodPost, "/billing/chatbase-refund", nil)
	refund.Header.Set("auth", token)
	refundResponse := httptest.NewRecorder()
	handler.ServeHTTP(refundResponse, refund)
	if refundResponse.Code != http.StatusOK {
		t.Fatalf("refund: expected status %d, got %d with body %q", http.StatusOK, refundResponse.Code, refundResponse.Body.String())
	}
	var refundBody billing.ChatbaseRefundResponse
	if err := json.NewDecoder(refundResponse.Body).Decode(&refundBody); err != nil {
		t.Fatalf("decode refund: %v", err)
	}
	if !refundBody.Refunded || refundBody.Amount != 49 || refundBody.Currency != "usd" || !refundBody.SubscriptionCancelled {
		t.Fatalf("unexpected refund body: %#v", refundBody)
	}
	if len(stripe.refunds) != 1 ||
		stripe.refunds[0].ChargeID != "ch_1" ||
		stripe.refunds[0].AmountCents != 4900 ||
		stripe.refunds[0].Metadata["reason"] != "chatbase_refund" {
		t.Fatalf("unexpected refund requests: %#v", stripe.refunds)
	}
	if stripe.cancelledSubscriptionID != "sub_1" || store.deletedCustomerID != "cus_1" {
		t.Fatalf("unexpected cancellation state stripe=%q store=%q", stripe.cancelledSubscriptionID, store.deletedCustomerID)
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
				{ID: "org_1", Name: "Acme", APIKey: "api-key", IsTrailing: isTrailing, AllowTrial: true, Users: []account.OrganizationUser{{Role: "ADMIN", UserID: "user_1"}}},
			},
		},
	})
}

type billingRouteStore struct {
	row               *subscriptions.Subscription
	paymentID         string
	deletedCustomerID string
}

func (s *billingRouteStore) SubscriptionByOrganization(_ context.Context, _ string) (*subscriptions.Subscription, error) {
	return s.row, nil
}

func (s *billingRouteStore) OrganizationPaymentID(_ context.Context, _ string) (string, error) {
	return s.paymentID, nil
}

func (s *billingRouteStore) UpdateOrganizationPaymentID(_ context.Context, _ string, paymentID string) error {
	s.paymentID = paymentID
	return nil
}

func (s *billingRouteStore) DeleteSubscriptionByCustomerID(_ context.Context, customerID string) error {
	s.deletedCustomerID = customerID
	return nil
}

type billingRouteStripeClient struct {
	priceID      string
	clientSecret string
	hostedURL    string
	portalURL    string

	embedded         billing.CheckoutSessionRequest
	hosted           billing.CheckoutSessionRequest
	portalCustomerID string
	portalReturnURL  string

	charges                 []billing.Charge
	invoices                map[string]billing.Invoice
	subscriptions           []billing.StripeSubscription
	refundedChargeIDs       []string
	refunds                 []billing.RefundRequest
	cancelledSubscriptionID string
	proration               billing.ProrationPreviewRequest
	prorationPreview        billing.InvoicePreview
}

func (c *billingRouteStripeClient) EnsurePrice(_ context.Context, _ string, _ string, _ int64) (string, error) {
	return c.priceID, nil
}

func (c *billingRouteStripeClient) CreateCustomer(_ context.Context, _ billing.CustomerRequest) (billing.CustomerResponse, error) {
	return billing.CustomerResponse{ID: "cus_created"}, nil
}

func (c *billingRouteStripeClient) CreateEmbeddedCheckout(_ context.Context, req billing.CheckoutSessionRequest) (billing.EmbeddedCheckoutResponse, error) {
	c.embedded = req
	return billing.EmbeddedCheckoutResponse{ClientSecret: c.clientSecret}, nil
}

func (c *billingRouteStripeClient) CreateHostedCheckout(_ context.Context, req billing.CheckoutSessionRequest) (billing.HostedCheckoutResponse, error) {
	c.hosted = req
	return billing.HostedCheckoutResponse{URL: c.hostedURL}, nil
}

func (c *billingRouteStripeClient) CreatePortal(_ context.Context, customerID string, returnURL string) (billing.PortalResponse, error) {
	c.portalCustomerID = customerID
	c.portalReturnURL = returnURL
	return billing.PortalResponse{Portal: c.portalURL}, nil
}

func (c *billingRouteStripeClient) ListCharges(_ context.Context, _ string, _ int) ([]billing.Charge, error) {
	return c.charges, nil
}

func (c *billingRouteStripeClient) CreateRefund(_ context.Context, req billing.RefundRequest) error {
	c.refundedChargeIDs = append(c.refundedChargeIDs, req.ChargeID)
	c.refunds = append(c.refunds, req)
	return nil
}

func (c *billingRouteStripeClient) ListSubscriptions(_ context.Context, _ string) ([]billing.StripeSubscription, error) {
	return c.subscriptions, nil
}

func (c *billingRouteStripeClient) CancelSubscription(_ context.Context, subscriptionID string) error {
	c.cancelledSubscriptionID = subscriptionID
	return nil
}

func (c *billingRouteStripeClient) CreateProrationPreview(_ context.Context, req billing.ProrationPreviewRequest) (billing.InvoicePreview, error) {
	c.proration = req
	return c.prorationPreview, nil
}

func (c *billingRouteStripeClient) RetrieveInvoice(_ context.Context, invoiceID string) (billing.Invoice, error) {
	return c.invoices[invoiceID], nil
}
