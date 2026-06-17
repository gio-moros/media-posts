package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

func TestServiceCheckReturnsSuccessForMatchingSubscriptionIdentifier(t *testing.T) {
	identifier := "checkout_1"
	service := NewService(&billingMemoryStore{
		row: &subscriptions.Subscription{ID: "sub_1", OrganizationID: "org_1", Identifier: &identifier},
	})

	result, err := service.Check(context.Background(), "org_1", "checkout_1")
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if result.Status != 2 {
		t.Fatalf("expected status 2, got %#v", result)
	}
}

func TestServiceCheckReturnsPendingWhenSubscriptionIsMissing(t *testing.T) {
	service := NewService(&billingMemoryStore{})

	result, err := service.Check(context.Background(), "org_1", "checkout_1")
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if result.Status != 0 {
		t.Fatalf("expected status 0, got %#v", result)
	}
}

func TestServiceTrialAndLocalCompatibilityResponses(t *testing.T) {
	service := NewService(&billingMemoryStore{})

	if service.CheckDiscount(context.Background()).OfferCoupon != false {
		t.Fatalf("expected no local discount coupon")
	}
	if !service.FinishTrial(context.Background()).Finish {
		t.Fatalf("expected finish trial acknowledgement")
	}
	if service.IsTrialFinished(true).Finished {
		t.Fatalf("expected trailing org to report unfinished trial")
	}
	if !service.IsTrialFinished(false).Finished {
		t.Fatalf("expected non-trailing org to report finished trial")
	}
	prorate, err := service.Prorate(context.Background(), CheckoutRequest{
		SubscribeRequest: SubscribeRequest{Billing: "PRO"},
		OrganizationID:   "org_1",
		UserID:           "user_1",
		UserEmail:        "user@example.com",
	})
	if err != nil {
		t.Fatalf("prorate: %v", err)
	}
	if prorate.Price != 0 {
		t.Fatalf("expected local prorate price to be zero")
	}
}

func TestServiceEmbeddedCreatesCustomerPriceAndCheckoutSession(t *testing.T) {
	store := &billingMemoryStore{}
	stripe := &fakeStripeClient{customerID: "cus_1", priceID: "price_1", clientSecret: "cs_1"}
	service := NewServiceWithConfig(store, Config{
		FrontendURL:  "https://app.local",
		StripeClient: stripe,
	})
	service.idGenerator = func() string { return "checkout_1" }

	result, err := service.Embedded(context.Background(), CheckoutRequest{
		SubscribeRequest: SubscribeRequest{
			Billing:           "PRO",
			Period:            "MONTHLY",
			UTM:               "campaign",
			Dub:               "dub_1",
			DatafastVisitorID: "visitor_1",
			DatafastSessionID: "session_1",
		},
		TrackID:          "track_1",
		OrganizationID:   "org_1",
		OrganizationName: "Acme",
		AllowTrial:       true,
		UserID:           "user_1",
		UserEmail:        "user@example.com",
	})
	if err != nil {
		t.Fatalf("embedded: %v", err)
	}
	if result.ClientSecret != "cs_1" {
		t.Fatalf("unexpected embedded result: %#v", result)
	}
	if store.paymentID != "cus_1" {
		t.Fatalf("expected customer id to be stored, got %q", store.paymentID)
	}
	if stripe.customer.Email != "user@example.com" || stripe.customer.Name != "Acme" {
		t.Fatalf("unexpected customer request: %#v", stripe.customer)
	}
	if stripe.priceTier != "PRO" || stripe.pricePeriod != "MONTHLY" || stripe.priceAmount != 4900 {
		t.Fatalf("unexpected price request tier=%q period=%q amount=%d", stripe.priceTier, stripe.pricePeriod, stripe.priceAmount)
	}
	if stripe.embedded.UniqueID != "checkout_1" ||
		stripe.embedded.CustomerID != "cus_1" ||
		stripe.embedded.TrackID != "track_1" ||
		!stripe.embedded.AllowTrial ||
		stripe.embedded.FrontendURL != "https://app.local" {
		t.Fatalf("unexpected embedded checkout request: %#v", stripe.embedded)
	}
}

func TestServiceSubscribeCreatesHostedCheckoutForNewSubscription(t *testing.T) {
	store := &billingMemoryStore{paymentID: "cus_existing"}
	stripe := &fakeStripeClient{priceID: "price_1", hostedURL: "https://checkout.stripe.test/session"}
	service := NewServiceWithConfig(store, Config{
		FrontendURL:  "https://app.local",
		StripeClient: stripe,
	})
	service.idGenerator = func() string { return "checkout_2" }

	result, err := service.Subscribe(context.Background(), CheckoutRequest{
		SubscribeRequest: SubscribeRequest{Billing: "STANDARD", Period: "YEARLY"},
		OrganizationID:   "org_1",
		OrganizationName: "Acme",
		UserID:           "user_1",
		UserEmail:        "user@example.com",
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	if result["url"] != "https://checkout.stripe.test/session" {
		t.Fatalf("unexpected subscribe result: %#v", result)
	}
	if stripe.customer.Email != "" {
		t.Fatalf("did not expect customer creation for existing payment id, got %#v", stripe.customer)
	}
	if stripe.hosted.UniqueID != "checkout_2" || stripe.hosted.CustomerID != "cus_existing" || stripe.priceAmount != 27800 {
		t.Fatalf("unexpected hosted checkout request: %#v amount=%d", stripe.hosted, stripe.priceAmount)
	}
}

func TestServiceSubscribeReturnsPortalForExistingSubscription(t *testing.T) {
	store := &billingMemoryStore{
		paymentID: "cus_existing",
		row:       &subscriptions.Subscription{ID: "sub_1", OrganizationID: "org_1", SubscriptionTier: "PRO"},
	}
	stripe := &fakeStripeClient{portalURL: "https://billing.stripe.test/session"}
	service := NewServiceWithConfig(store, Config{
		FrontendURL:  "https://app.local",
		StripeClient: stripe,
	})

	result, err := service.Subscribe(context.Background(), CheckoutRequest{
		SubscribeRequest: SubscribeRequest{Billing: "PRO", Period: "MONTHLY"},
		OrganizationID:   "org_1",
		UserID:           "user_1",
		UserEmail:        "user@example.com",
	})
	if err != nil {
		t.Fatalf("subscribe existing: %v", err)
	}
	if result["portal"] != "https://billing.stripe.test/session" {
		t.Fatalf("unexpected existing subscription result: %#v", result)
	}
	if stripe.portalCustomerID != "cus_existing" || stripe.portalReturnURL != "https://app.local/billing" {
		t.Fatalf("unexpected portal request customer=%q return=%q", stripe.portalCustomerID, stripe.portalReturnURL)
	}
}

func TestServiceStripeRoutesRequireConfiguredProvider(t *testing.T) {
	service := NewService(&billingMemoryStore{})

	_, err := service.Embedded(context.Background(), CheckoutRequest{
		SubscribeRequest: SubscribeRequest{Billing: "PRO", Period: "MONTHLY"},
		OrganizationID:   "org_1",
		UserID:           "user_1",
	})
	if !errors.Is(err, ErrStripeNotConfigured) {
		t.Fatalf("expected ErrStripeNotConfigured, got %v", err)
	}
}

func TestServiceProrateUsesStripeInvoicePreview(t *testing.T) {
	store := &billingMemoryStore{paymentID: "cus_1"}
	stripe := &fakeStripeClient{
		priceID:          "price_2",
		subscriptions:    []StripeSubscription{{ID: "sub_1", Status: "active", ItemID: "si_1"}},
		prorationPreview: InvoicePreview{AmountRemaining: 1234},
	}
	service := NewServiceWithConfig(store, Config{StripeClient: stripe})
	service.now = func() time.Time { return time.Unix(1781652000, 0) }

	result, err := service.Prorate(context.Background(), CheckoutRequest{
		SubscribeRequest: SubscribeRequest{Billing: "PRO", Period: "MONTHLY"},
		OrganizationID:   "org_1",
		OrganizationName: "Acme",
		UserID:           "user_1",
		UserEmail:        "user@example.com",
	})
	if err != nil {
		t.Fatalf("prorate: %v", err)
	}
	if result.Price != 12.34 {
		t.Fatalf("unexpected prorate result: %#v", result)
	}
	if stripe.priceTier != "PRO" || stripe.pricePeriod != "MONTHLY" || stripe.priceAmount != 4900 {
		t.Fatalf("unexpected price request tier=%q period=%q amount=%d", stripe.priceTier, stripe.pricePeriod, stripe.priceAmount)
	}
	if stripe.proration.CustomerID != "cus_1" ||
		stripe.proration.SubscriptionID != "sub_1" ||
		stripe.proration.SubscriptionItemID != "si_1" ||
		stripe.proration.PriceID != "price_2" ||
		stripe.proration.ProrationDate != 1781652000 {
		t.Fatalf("unexpected proration request: %#v", stripe.proration)
	}
}

func TestServiceChargesListsStripeChargesAndInvoicePDFs(t *testing.T) {
	invoiceID := "in_1"
	pdf := "https://stripe.test/invoice.pdf"
	stripe := &fakeStripeClient{
		charges: []Charge{{
			ID:       "ch_1",
			Amount:   4900,
			Currency: "usd",
			Status:   "succeeded",
			Invoice:  &invoiceID,
		}},
		invoices: map[string]Invoice{"in_1": {ID: "in_1", InvoicePDF: &pdf}},
	}
	service := NewServiceWithConfig(&billingMemoryStore{paymentID: "cus_1"}, Config{StripeClient: stripe})

	charges, err := service.Charges(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("charges: %v", err)
	}
	if len(charges) != 1 || charges[0].ID != "ch_1" || charges[0].InvoicePDF == nil || *charges[0].InvoicePDF != pdf {
		t.Fatalf("unexpected charges: %#v", charges)
	}
	if stripe.chargesCustomerID != "cus_1" || stripe.chargesLimit != 100 || stripe.retrievedInvoiceID != "in_1" {
		t.Fatalf("unexpected stripe charge calls customer=%q limit=%d invoice=%q", stripe.chargesCustomerID, stripe.chargesLimit, stripe.retrievedInvoiceID)
	}
}

func TestServiceRefundChargesSplitsRefundedAndFailed(t *testing.T) {
	stripe := &fakeStripeClient{refundFailures: map[string]error{"ch_bad": errors.New("refund failed")}}
	service := NewServiceWithConfig(&billingMemoryStore{paymentID: "cus_1"}, Config{StripeClient: stripe})

	result, err := service.RefundCharges(context.Background(), "org_1", RefundChargesRequest{ChargeIDs: []string{"ch_ok", "ch_bad"}})
	if err != nil {
		t.Fatalf("refund charges: %v", err)
	}
	if len(result.Refunded) != 1 || result.Refunded[0] != "ch_ok" ||
		len(result.Failed) != 1 || result.Failed[0] != "ch_bad" {
		t.Fatalf("unexpected refund result: %#v", result)
	}
	if len(stripe.refundedChargeIDs) != 2 || stripe.refundedChargeIDs[0] != "ch_ok" || stripe.refundedChargeIDs[1] != "ch_bad" {
		t.Fatalf("unexpected refunded calls: %#v", stripe.refundedChargeIDs)
	}
}

func TestServiceChatbaseRefundPreviewsRefundsAndCancelsSubscription(t *testing.T) {
	invoiceID := "in_year"
	subscriptionID := "sub_year"
	store := &billingMemoryStore{
		paymentID: "cus_1",
		row: &subscriptions.Subscription{
			ID:               "local_sub_1",
			OrganizationID:   "org_1",
			SubscriptionTier: "PRO",
			Period:           "YEARLY",
		},
	}
	stripe := &fakeStripeClient{
		subscriptions: []StripeSubscription{
			{ID: "sub_canceled", Status: "canceled"},
			{ID: "sub_year", Status: "active", Interval: "year"},
		},
		charges: []Charge{{
			ID:       "ch_year",
			Amount:   47000,
			Currency: "usd",
			Created:  1781652000 - 30*24*60*60,
			Status:   "succeeded",
			Invoice:  &invoiceID,
		}},
		invoices: map[string]Invoice{"in_year": {ID: "in_year", SubscriptionID: &subscriptionID}},
	}
	service := NewServiceWithConfig(store, Config{StripeClient: stripe})
	service.now = func() time.Time { return time.Unix(1781652000, 0) }

	preview, err := service.ChatbaseRefundPreview(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("chatbase preview: %v", err)
	}
	if !preview.Eligible || preview.ChargeID != "ch_year" || preview.Amount != 39.16 || preview.Currency != "usd" {
		t.Fatalf("unexpected preview: %#v", preview)
	}
	if preview.Tier == nil || *preview.Tier != "PRO" || preview.Period == nil || *preview.Period != "YEARLY" {
		t.Fatalf("unexpected preview subscription fields: %#v", preview)
	}
	if len(preview.SubscriptionIDs) != 1 || preview.SubscriptionIDs[0] != "sub_year" {
		t.Fatalf("unexpected preview subscription ids: %#v", preview.SubscriptionIDs)
	}

	result, err := service.ChatbaseRefund(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("chatbase refund: %v", err)
	}
	if !result.Refunded || result.Amount != 39.16 || result.Currency != "usd" || !result.SubscriptionCancelled {
		t.Fatalf("unexpected refund result: %#v", result)
	}
	if len(stripe.refunds) != 1 ||
		stripe.refunds[0].ChargeID != "ch_year" ||
		stripe.refunds[0].AmountCents != 3916 ||
		stripe.refunds[0].Metadata["reason"] != "chatbase_refund" ||
		stripe.refunds[0].Metadata["organizationId"] != "org_1" {
		t.Fatalf("unexpected refund request: %#v", stripe.refunds)
	}
	if len(stripe.cancelledSubscriptionIDs) != 1 || stripe.cancelledSubscriptionIDs[0] != "sub_year" {
		t.Fatalf("unexpected canceled subscriptions: %#v", stripe.cancelledSubscriptionIDs)
	}
	if store.deletedCustomerID != "cus_1" {
		t.Fatalf("expected local subscription delete for cus_1, got %q", store.deletedCustomerID)
	}
}

func TestServiceCancelSubscriptionCancelsStripeAndDeletesLocalSubscription(t *testing.T) {
	store := &billingMemoryStore{paymentID: "cus_1"}
	stripe := &fakeStripeClient{subscriptions: []StripeSubscription{
		{ID: "sub_canceled", Status: "canceled"},
		{ID: "sub_active", Status: "active"},
	}}
	service := NewServiceWithConfig(store, Config{StripeClient: stripe})

	result, err := service.CancelSubscription(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("cancel subscription: %v", err)
	}
	if !result.Cancelled {
		t.Fatalf("expected cancelled response, got %#v", result)
	}
	if stripe.subscriptionsCustomerID != "cus_1" || stripe.cancelledSubscriptionID != "sub_active" {
		t.Fatalf("unexpected stripe cancel calls customer=%q subscription=%q", stripe.subscriptionsCustomerID, stripe.cancelledSubscriptionID)
	}
	if store.deletedCustomerID != "cus_1" {
		t.Fatalf("expected local subscription delete for cus_1, got %q", store.deletedCustomerID)
	}
}

type billingMemoryStore struct {
	row               *subscriptions.Subscription
	paymentID         string
	deletedCustomerID string
}

func (s *billingMemoryStore) SubscriptionByOrganization(_ context.Context, _ string) (*subscriptions.Subscription, error) {
	return s.row, nil
}

func (s *billingMemoryStore) OrganizationPaymentID(_ context.Context, _ string) (string, error) {
	return s.paymentID, nil
}

func (s *billingMemoryStore) UpdateOrganizationPaymentID(_ context.Context, _ string, paymentID string) error {
	s.paymentID = paymentID
	return nil
}

func (s *billingMemoryStore) DeleteSubscriptionByCustomerID(_ context.Context, customerID string) error {
	s.deletedCustomerID = customerID
	return nil
}

type fakeStripeClient struct {
	customerID   string
	priceID      string
	clientSecret string
	hostedURL    string
	portalURL    string

	customer         CustomerRequest
	priceTier        string
	pricePeriod      string
	priceAmount      int64
	embedded         CheckoutSessionRequest
	hosted           CheckoutSessionRequest
	portalCustomerID string
	portalReturnURL  string

	charges                  []Charge
	chargesCustomerID        string
	chargesLimit             int
	invoices                 map[string]Invoice
	retrievedInvoiceID       string
	refundFailures           map[string]error
	refundedChargeIDs        []string
	refunds                  []RefundRequest
	subscriptions            []StripeSubscription
	subscriptionsCustomerID  string
	cancelledSubscriptionID  string
	cancelledSubscriptionIDs []string
	proration                ProrationPreviewRequest
	prorationPreview         InvoicePreview
}

func (f *fakeStripeClient) EnsurePrice(_ context.Context, tier string, period string, amountCents int64) (string, error) {
	f.priceTier = tier
	f.pricePeriod = period
	f.priceAmount = amountCents
	return f.priceID, nil
}

func (f *fakeStripeClient) CreateCustomer(_ context.Context, req CustomerRequest) (CustomerResponse, error) {
	f.customer = req
	return CustomerResponse{ID: f.customerID}, nil
}

func (f *fakeStripeClient) CreateEmbeddedCheckout(_ context.Context, req CheckoutSessionRequest) (EmbeddedCheckoutResponse, error) {
	f.embedded = req
	return EmbeddedCheckoutResponse{ClientSecret: f.clientSecret}, nil
}

func (f *fakeStripeClient) CreateHostedCheckout(_ context.Context, req CheckoutSessionRequest) (HostedCheckoutResponse, error) {
	f.hosted = req
	return HostedCheckoutResponse{URL: f.hostedURL}, nil
}

func (f *fakeStripeClient) CreatePortal(_ context.Context, customerID string, returnURL string) (PortalResponse, error) {
	f.portalCustomerID = customerID
	f.portalReturnURL = returnURL
	return PortalResponse{Portal: f.portalURL}, nil
}

func (f *fakeStripeClient) ListCharges(_ context.Context, customerID string, limit int) ([]Charge, error) {
	f.chargesCustomerID = customerID
	f.chargesLimit = limit
	return f.charges, nil
}

func (f *fakeStripeClient) CreateRefund(_ context.Context, req RefundRequest) error {
	f.refundedChargeIDs = append(f.refundedChargeIDs, req.ChargeID)
	f.refunds = append(f.refunds, req)
	if f.refundFailures != nil {
		return f.refundFailures[req.ChargeID]
	}
	return nil
}

func (f *fakeStripeClient) ListSubscriptions(_ context.Context, customerID string) ([]StripeSubscription, error) {
	f.subscriptionsCustomerID = customerID
	return f.subscriptions, nil
}

func (f *fakeStripeClient) CancelSubscription(_ context.Context, subscriptionID string) error {
	f.cancelledSubscriptionID = subscriptionID
	f.cancelledSubscriptionIDs = append(f.cancelledSubscriptionIDs, subscriptionID)
	return nil
}

func (f *fakeStripeClient) CreateProrationPreview(_ context.Context, req ProrationPreviewRequest) (InvoicePreview, error) {
	f.proration = req
	return f.prorationPreview, nil
}

func (f *fakeStripeClient) RetrieveInvoice(_ context.Context, invoiceID string) (Invoice, error) {
	f.retrievedInvoiceID = invoiceID
	if f.invoices != nil {
		return f.invoices[invoiceID], nil
	}
	return Invoice{}, nil
}
