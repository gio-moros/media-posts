package billing

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestStripeHTTPClientEnsuresPriceAndCreatesSessions(t *testing.T) {
	var checkoutFormValues url.Values
	var portalFormValues url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk_test" {
			t.Fatalf("unexpected authorization header %q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/v1/products":
			if r.Method != http.MethodGet || r.URL.Query().Get("active") != "true" {
				t.Fatalf("unexpected products request method=%s query=%s", r.Method, r.URL.RawQuery)
			}
			writeStripeJSON(t, w, map[string]any{"data": []map[string]any{{"id": "prod_1", "name": "PRO"}}})
		case "/v1/prices":
			if r.Method != http.MethodGet ||
				r.URL.Query().Get("active") != "true" ||
				r.URL.Query().Get("product") != "prod_1" {
				t.Fatalf("unexpected prices request method=%s query=%s", r.Method, r.URL.RawQuery)
			}
			writeStripeJSON(t, w, map[string]any{"data": []map[string]any{{
				"id":          "price_1",
				"unit_amount": 4900,
				"recurring":   map[string]any{"interval": "month"},
			}}})
		case "/v1/checkout/sessions":
			if r.Method != http.MethodPost {
				t.Fatalf("expected checkout POST, got %s", r.Method)
			}
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse checkout form: %v", err)
			}
			checkoutFormValues = r.PostForm
			writeStripeJSON(t, w, map[string]any{"client_secret": "cs_1"})
		case "/v1/billing_portal/sessions":
			if r.Method != http.MethodPost {
				t.Fatalf("expected portal POST, got %s", r.Method)
			}
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse portal form: %v", err)
			}
			portalFormValues = r.PostForm
			writeStripeJSON(t, w, map[string]any{"url": "https://billing.stripe.test/session"})
		default:
			t.Fatalf("unexpected Stripe path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewStripeHTTPClient(StripeHTTPConfig{SecretKey: "sk_test", BaseURL: server.URL})
	priceID, err := client.EnsurePrice(context.Background(), "PRO", "MONTHLY", 4900)
	if err != nil {
		t.Fatalf("ensure price: %v", err)
	}
	if priceID != "price_1" {
		t.Fatalf("expected price_1, got %q", priceID)
	}

	embedded, err := client.CreateEmbeddedCheckout(context.Background(), CheckoutSessionRequest{
		TrackID:           "track_1",
		UniqueID:          "checkout_1",
		CustomerID:        "cus_1",
		UserID:            "user_1",
		Billing:           "PRO",
		Period:            "MONTHLY",
		PriceID:           "price_1",
		AllowTrial:        true,
		FrontendURL:       "https://app.local",
		UTM:               "campaign",
		Dub:               "dub_1",
		DatafastVisitorID: "visitor_1",
		DatafastSessionID: "session_1",
	})
	if err != nil {
		t.Fatalf("create embedded checkout: %v", err)
	}
	if embedded.ClientSecret != "cs_1" {
		t.Fatalf("unexpected embedded response: %#v", embedded)
	}
	if checkoutFormValues.Get("ui_mode") != "custom" ||
		checkoutFormValues.Get("customer") != "cus_1" ||
		checkoutFormValues.Get("mode") != "subscription" ||
		checkoutFormValues.Get("subscription_data[trial_period_days]") != "7" ||
		checkoutFormValues.Get("subscription_data[metadata][uniqueId]") != "checkout_1" ||
		checkoutFormValues.Get("subscription_data[metadata][ud]") != "track_1" ||
		checkoutFormValues.Get("subscription_data[metadata][service]") != "gitroom" ||
		checkoutFormValues.Get("line_items[0][price]") != "price_1" ||
		checkoutFormValues.Get("allow_promotion_codes") != "true" {
		t.Fatalf("unexpected checkout form: %#v", checkoutFormValues)
	}

	portal, err := client.CreatePortal(context.Background(), "cus_1", "https://app.local/billing")
	if err != nil {
		t.Fatalf("create portal: %v", err)
	}
	if portal.Portal != "https://billing.stripe.test/session" {
		t.Fatalf("unexpected portal response: %#v", portal)
	}
	if portalFormValues.Get("customer") != "cus_1" || portalFormValues.Get("return_url") != "https://app.local/billing" {
		t.Fatalf("unexpected portal form: %#v", portalFormValues)
	}
}

func TestStripeHTTPClientCreatesMissingProductAndPrice(t *testing.T) {
	var createdProduct bool
	var createdPrice bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/products":
			if r.Method == http.MethodGet {
				writeStripeJSON(t, w, map[string]any{"data": []map[string]any{}})
				return
			}
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse product form: %v", err)
			}
			if r.PostForm.Get("name") != "TEAM" || r.PostForm.Get("active") != "true" {
				t.Fatalf("unexpected product form: %#v", r.PostForm)
			}
			createdProduct = true
			writeStripeJSON(t, w, map[string]any{"id": "prod_new"})
		case "/v1/prices":
			if r.Method == http.MethodGet {
				writeStripeJSON(t, w, map[string]any{"data": []map[string]any{}})
				return
			}
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse price form: %v", err)
			}
			if r.PostForm.Get("product") != "prod_new" ||
				r.PostForm.Get("unit_amount") != "37400" ||
				r.PostForm.Get("recurring[interval]") != "year" {
				t.Fatalf("unexpected price form: %#v", r.PostForm)
			}
			createdPrice = true
			writeStripeJSON(t, w, map[string]any{"id": "price_new"})
		default:
			t.Fatalf("unexpected Stripe path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewStripeHTTPClient(StripeHTTPConfig{SecretKey: "sk_test", BaseURL: server.URL})
	priceID, err := client.EnsurePrice(context.Background(), "TEAM", "YEARLY", 37400)
	if err != nil {
		t.Fatalf("ensure price: %v", err)
	}
	if priceID != "price_new" || !createdProduct || !createdPrice {
		t.Fatalf("unexpected ensure price result id=%q createdProduct=%v createdPrice=%v", priceID, createdProduct, createdPrice)
	}
}

func TestStripeHTTPClientAdminBillingCalls(t *testing.T) {
	var refundForm url.Values
	var prorationForm url.Values
	var cancelledSubscriptionPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk_test" {
			t.Fatalf("unexpected authorization header %q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/v1/charges":
			if r.Method != http.MethodGet ||
				r.URL.Query().Get("customer") != "cus_1" ||
				r.URL.Query().Get("limit") != "100" {
				t.Fatalf("unexpected charges request method=%s query=%s", r.Method, r.URL.RawQuery)
			}
			writeStripeJSON(t, w, map[string]any{"data": []map[string]any{{
				"id":              "ch_1",
				"amount":          4900,
				"currency":        "usd",
				"created":         1781652000,
				"status":          "succeeded",
				"refunded":        false,
				"amount_refunded": 0,
				"description":     "Gomposter subscription",
				"receipt_url":     "https://stripe.test/receipt",
				"invoice":         "in_1",
			}}})
		case "/v1/invoices/in_1":
			if r.Method != http.MethodGet {
				t.Fatalf("expected invoice GET, got %s", r.Method)
			}
			writeStripeJSON(t, w, map[string]any{
				"id":          "in_1",
				"invoice_pdf": "https://stripe.test/invoice.pdf",
				"parent": map[string]any{
					"subscription_details": map[string]any{"subscription": "sub_active"},
				},
			})
		case "/v1/refunds":
			if r.Method != http.MethodPost {
				t.Fatalf("expected refund POST, got %s", r.Method)
			}
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse refund form: %v", err)
			}
			refundForm = r.PostForm
			writeStripeJSON(t, w, map[string]any{"id": "re_1"})
		case "/v1/subscriptions":
			if r.Method != http.MethodGet ||
				r.URL.Query().Get("customer") != "cus_1" ||
				r.URL.Query().Get("status") != "all" {
				t.Fatalf("unexpected subscriptions request method=%s query=%s", r.Method, r.URL.RawQuery)
			}
			writeStripeJSON(t, w, map[string]any{"data": []map[string]any{
				{"id": "sub_canceled", "status": "canceled"},
				{"id": "sub_active", "status": "active", "items": map[string]any{
					"data": []map[string]any{{"id": "si_1", "price": map[string]any{
						"recurring": map[string]any{"interval": "year"},
					}}},
				}},
			}})
		case "/v1/subscriptions/sub_active":
			if r.Method != http.MethodDelete {
				t.Fatalf("expected subscription DELETE, got %s", r.Method)
			}
			cancelledSubscriptionPath = r.URL.Path
			writeStripeJSON(t, w, map[string]any{"id": "sub_active", "status": "canceled"})
		case "/v1/invoices/create_preview":
			if r.Method != http.MethodPost {
				t.Fatalf("expected proration POST, got %s", r.Method)
			}
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse proration form: %v", err)
			}
			prorationForm = r.PostForm
			writeStripeJSON(t, w, map[string]any{"amount_remaining": 1234})
		default:
			t.Fatalf("unexpected Stripe path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewStripeHTTPClient(StripeHTTPConfig{SecretKey: "sk_test", BaseURL: server.URL})
	charges, err := client.ListCharges(context.Background(), "cus_1", 100)
	if err != nil {
		t.Fatalf("list charges: %v", err)
	}
	if len(charges) != 1 || charges[0].ID != "ch_1" || charges[0].Invoice == nil || *charges[0].Invoice != "in_1" {
		t.Fatalf("unexpected charges: %#v", charges)
	}
	invoice, err := client.RetrieveInvoice(context.Background(), "in_1")
	if err != nil {
		t.Fatalf("retrieve invoice: %v", err)
	}
	if invoice.InvoicePDF == nil || *invoice.InvoicePDF != "https://stripe.test/invoice.pdf" ||
		invoice.SubscriptionID == nil || *invoice.SubscriptionID != "sub_active" {
		t.Fatalf("unexpected invoice: %#v", invoice)
	}
	if err := client.CreateRefund(context.Background(), RefundRequest{
		ChargeID:    "ch_1",
		AmountCents: 3916,
		Metadata: map[string]string{
			"reason":         "chatbase_refund",
			"organizationId": "org_1",
		},
	}); err != nil {
		t.Fatalf("refund charge: %v", err)
	}
	if refundForm.Get("charge") != "ch_1" ||
		refundForm.Get("amount") != "3916" ||
		refundForm.Get("metadata[reason]") != "chatbase_refund" ||
		refundForm.Get("metadata[organizationId]") != "org_1" {
		t.Fatalf("unexpected refund form: %#v", refundForm)
	}
	subscriptions, err := client.ListSubscriptions(context.Background(), "cus_1")
	if err != nil {
		t.Fatalf("list subscriptions: %v", err)
	}
	if len(subscriptions) != 2 ||
		subscriptions[1].ID != "sub_active" ||
		subscriptions[1].ItemID != "si_1" ||
		subscriptions[1].Interval != "year" {
		t.Fatalf("unexpected subscriptions: %#v", subscriptions)
	}
	if err := client.CancelSubscription(context.Background(), "sub_active"); err != nil {
		t.Fatalf("cancel subscription: %v", err)
	}
	if cancelledSubscriptionPath != "/v1/subscriptions/sub_active" {
		t.Fatalf("unexpected cancelled subscription path %q", cancelledSubscriptionPath)
	}
	preview, err := client.CreateProrationPreview(context.Background(), ProrationPreviewRequest{
		CustomerID:         "cus_1",
		SubscriptionID:     "sub_active",
		SubscriptionItemID: "si_1",
		PriceID:            "price_2",
		ProrationDate:      1781652000,
	})
	if err != nil {
		t.Fatalf("create proration preview: %v", err)
	}
	if preview.AmountRemaining != 1234 {
		t.Fatalf("unexpected proration preview: %#v", preview)
	}
	if prorationForm.Get("customer") != "cus_1" ||
		prorationForm.Get("subscription") != "sub_active" ||
		prorationForm.Get("subscription_details[proration_behavior]") != "create_prorations" ||
		prorationForm.Get("subscription_details[billing_cycle_anchor]") != "now" ||
		prorationForm.Get("subscription_details[items][0][id]") != "si_1" ||
		prorationForm.Get("subscription_details[items][0][price]") != "price_2" ||
		prorationForm.Get("subscription_details[items][0][quantity]") != "1" ||
		prorationForm.Get("subscription_details[proration_date]") != "1781652000" {
		t.Fatalf("unexpected proration form: %#v", prorationForm)
	}
}

func writeStripeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Fatalf("encode stripe json: %v", err)
	}
}
