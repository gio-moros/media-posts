package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultStripeBaseURL = "https://api.stripe.com"

type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

type StripeHTTPConfig struct {
	SecretKey string
	BaseURL   string
	Client    HTTPDoer
}

type StripeHTTPClient struct {
	secretKey string
	baseURL   string
	client    HTTPDoer
}

func NewStripeHTTPClient(cfg StripeHTTPConfig) *StripeHTTPClient {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultStripeBaseURL
	}
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &StripeHTTPClient{
		secretKey: strings.TrimSpace(cfg.SecretKey),
		baseURL:   baseURL,
		client:    client,
	}
}

func (c *StripeHTTPClient) CreateCustomer(ctx context.Context, req CustomerRequest) (CustomerResponse, error) {
	if c.secretKey == "" {
		return CustomerResponse{}, ErrStripeNotConfigured
	}
	form := url.Values{}
	form.Set("email", req.Email)
	form.Set("name", req.Name)

	var customer struct {
		ID string `json:"id"`
	}
	if err := c.doForm(ctx, http.MethodPost, "/v1/customers", form, &customer); err != nil {
		return CustomerResponse{}, err
	}
	return CustomerResponse{ID: customer.ID}, nil
}

func (c *StripeHTTPClient) EnsurePrice(ctx context.Context, tier string, period string, amountCents int64) (string, error) {
	if c.secretKey == "" {
		return "", ErrStripeNotConfigured
	}
	productID, err := c.ensureProduct(ctx, tier)
	if err != nil {
		return "", err
	}

	interval := stripeInterval(period)
	form := url.Values{}
	form.Set("active", "true")
	form.Set("product", productID)

	var prices struct {
		Data []struct {
			ID         string `json:"id"`
			UnitAmount int64  `json:"unit_amount"`
			Recurring  struct {
				Interval string `json:"interval"`
			} `json:"recurring"`
		} `json:"data"`
	}
	if err := c.doForm(ctx, http.MethodGet, "/v1/prices", form, &prices); err != nil {
		return "", err
	}
	for _, price := range prices.Data {
		if price.UnitAmount == amountCents && strings.EqualFold(price.Recurring.Interval, interval) {
			return price.ID, nil
		}
	}

	create := url.Values{}
	create.Set("active", "true")
	create.Set("product", productID)
	create.Set("currency", "usd")
	create.Set("nickname", tier+" "+period)
	create.Set("unit_amount", strconv.FormatInt(amountCents, 10))
	create.Set("recurring[interval]", interval)

	var created struct {
		ID string `json:"id"`
	}
	if err := c.doForm(ctx, http.MethodPost, "/v1/prices", create, &created); err != nil {
		return "", err
	}
	return created.ID, nil
}

func (c *StripeHTTPClient) CreateEmbeddedCheckout(ctx context.Context, req CheckoutSessionRequest) (EmbeddedCheckoutResponse, error) {
	if c.secretKey == "" {
		return EmbeddedCheckoutResponse{}, ErrStripeNotConfigured
	}
	form := checkoutForm(req)
	form.Set("ui_mode", "custom")
	form.Set("return_url", req.FrontendURL+"/launches?onboarding=true&check="+url.QueryEscape(req.UniqueID)+utmSuffix(req.UTM))

	var response struct {
		ClientSecret string `json:"client_secret"`
	}
	if err := c.doForm(ctx, http.MethodPost, "/v1/checkout/sessions", form, &response); err != nil {
		return EmbeddedCheckoutResponse{}, err
	}
	return EmbeddedCheckoutResponse{ClientSecret: response.ClientSecret}, nil
}

func (c *StripeHTTPClient) CreateHostedCheckout(ctx context.Context, req CheckoutSessionRequest) (HostedCheckoutResponse, error) {
	if c.secretKey == "" {
		return HostedCheckoutResponse{}, ErrStripeNotConfigured
	}
	form := checkoutForm(req)
	form.Set("cancel_url", req.FrontendURL+"/billing?cancel=true"+utmSuffix(req.UTM))
	form.Set("success_url", req.FrontendURL+"/launches?onboarding=true&check="+url.QueryEscape(req.UniqueID)+utmSuffix(req.UTM))

	var response struct {
		URL string `json:"url"`
	}
	if err := c.doForm(ctx, http.MethodPost, "/v1/checkout/sessions", form, &response); err != nil {
		return HostedCheckoutResponse{}, err
	}
	return HostedCheckoutResponse{URL: response.URL}, nil
}

func (c *StripeHTTPClient) CreatePortal(ctx context.Context, customerID string, returnURL string) (PortalResponse, error) {
	if c.secretKey == "" {
		return PortalResponse{}, ErrStripeNotConfigured
	}
	form := url.Values{}
	form.Set("customer", customerID)
	form.Set("return_url", returnURL)

	var response struct {
		URL string `json:"url"`
	}
	if err := c.doForm(ctx, http.MethodPost, "/v1/billing_portal/sessions", form, &response); err != nil {
		return PortalResponse{}, err
	}
	return PortalResponse{Portal: response.URL}, nil
}

func (c *StripeHTTPClient) ListCharges(ctx context.Context, customerID string, limit int) ([]Charge, error) {
	if c.secretKey == "" {
		return nil, ErrStripeNotConfigured
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	form := url.Values{}
	form.Set("customer", customerID)
	form.Set("limit", strconv.Itoa(limit))

	var response struct {
		Data []struct {
			ID             string  `json:"id"`
			Amount         int64   `json:"amount"`
			Currency       string  `json:"currency"`
			Created        int64   `json:"created"`
			Status         string  `json:"status"`
			Refunded       bool    `json:"refunded"`
			AmountRefunded int64   `json:"amount_refunded"`
			Description    *string `json:"description"`
			ReceiptURL     *string `json:"receipt_url"`
			Invoice        any     `json:"invoice"`
		} `json:"data"`
	}
	if err := c.doForm(ctx, http.MethodGet, "/v1/charges", form, &response); err != nil {
		return nil, err
	}

	charges := make([]Charge, 0, len(response.Data))
	for _, row := range response.Data {
		charges = append(charges, Charge{
			ID:             row.ID,
			Amount:         row.Amount,
			Currency:       row.Currency,
			Created:        row.Created,
			Status:         row.Status,
			Refunded:       row.Refunded,
			AmountRefunded: row.AmountRefunded,
			Description:    row.Description,
			ReceiptURL:     row.ReceiptURL,
			Invoice:        stripeID(row.Invoice),
		})
	}
	return charges, nil
}

func (c *StripeHTTPClient) RefundCharge(ctx context.Context, chargeID string) error {
	return c.CreateRefund(ctx, RefundRequest{ChargeID: chargeID})
}

func (c *StripeHTTPClient) CreateRefund(ctx context.Context, req RefundRequest) error {
	if c.secretKey == "" {
		return ErrStripeNotConfigured
	}
	form := url.Values{}
	form.Set("charge", req.ChargeID)
	if req.AmountCents > 0 {
		form.Set("amount", strconv.FormatInt(req.AmountCents, 10))
	}
	for key, value := range req.Metadata {
		form.Set("metadata["+key+"]", value)
	}
	return c.doForm(ctx, http.MethodPost, "/v1/refunds", form, nil)
}

func (c *StripeHTTPClient) ListSubscriptions(ctx context.Context, customerID string) ([]StripeSubscription, error) {
	if c.secretKey == "" {
		return nil, ErrStripeNotConfigured
	}
	form := url.Values{}
	form.Set("customer", customerID)
	form.Set("status", "all")

	var response struct {
		Data []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Items  struct {
				Data []struct {
					ID    string `json:"id"`
					Price struct {
						Recurring struct {
							Interval string `json:"interval"`
						} `json:"recurring"`
					} `json:"price"`
				} `json:"data"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := c.doForm(ctx, http.MethodGet, "/v1/subscriptions", form, &response); err != nil {
		return nil, err
	}
	subscriptions := make([]StripeSubscription, 0, len(response.Data))
	for _, row := range response.Data {
		itemID := ""
		interval := ""
		if len(row.Items.Data) > 0 {
			itemID = row.Items.Data[0].ID
			interval = row.Items.Data[0].Price.Recurring.Interval
		}
		subscriptions = append(subscriptions, StripeSubscription{ID: row.ID, Status: row.Status, ItemID: itemID, Interval: interval})
	}
	return subscriptions, nil
}

func (c *StripeHTTPClient) CancelSubscription(ctx context.Context, subscriptionID string) error {
	if c.secretKey == "" {
		return ErrStripeNotConfigured
	}
	return c.doForm(ctx, http.MethodDelete, "/v1/subscriptions/"+url.PathEscape(subscriptionID), url.Values{}, nil)
}

func (c *StripeHTTPClient) CreateProrationPreview(ctx context.Context, req ProrationPreviewRequest) (InvoicePreview, error) {
	if c.secretKey == "" {
		return InvoicePreview{}, ErrStripeNotConfigured
	}
	form := url.Values{}
	form.Set("customer", req.CustomerID)
	form.Set("subscription", req.SubscriptionID)
	form.Set("subscription_details[proration_behavior]", "create_prorations")
	form.Set("subscription_details[billing_cycle_anchor]", "now")
	form.Set("subscription_details[items][0][id]", req.SubscriptionItemID)
	form.Set("subscription_details[items][0][price]", req.PriceID)
	form.Set("subscription_details[items][0][quantity]", "1")
	form.Set("subscription_details[proration_date]", strconv.FormatInt(req.ProrationDate, 10))

	var response struct {
		AmountRemaining int64 `json:"amount_remaining"`
	}
	if err := c.doForm(ctx, http.MethodPost, "/v1/invoices/create_preview", form, &response); err != nil {
		return InvoicePreview{}, err
	}
	return InvoicePreview{AmountRemaining: response.AmountRemaining}, nil
}

func (c *StripeHTTPClient) RetrieveInvoice(ctx context.Context, invoiceID string) (Invoice, error) {
	if c.secretKey == "" {
		return Invoice{}, ErrStripeNotConfigured
	}
	var response struct {
		ID         string  `json:"id"`
		InvoicePDF *string `json:"invoice_pdf"`
		Parent     struct {
			SubscriptionDetails struct {
				Subscription any `json:"subscription"`
			} `json:"subscription_details"`
		} `json:"parent"`
		Subscription any `json:"subscription"`
	}
	if err := c.doForm(ctx, http.MethodGet, "/v1/invoices/"+url.PathEscape(invoiceID), url.Values{}, &response); err != nil {
		return Invoice{}, err
	}
	subscriptionID := stripeID(response.Parent.SubscriptionDetails.Subscription)
	if subscriptionID == nil {
		subscriptionID = stripeID(response.Subscription)
	}
	return Invoice{ID: response.ID, InvoicePDF: response.InvoicePDF, SubscriptionID: subscriptionID}, nil
}

func (c *StripeHTTPClient) ensureProduct(ctx context.Context, tier string) (string, error) {
	form := url.Values{}
	form.Set("active", "true")

	var products struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := c.doForm(ctx, http.MethodGet, "/v1/products", form, &products); err != nil {
		return "", err
	}
	for _, product := range products.Data {
		if strings.EqualFold(product.Name, tier) {
			return product.ID, nil
		}
	}

	create := url.Values{}
	create.Set("active", "true")
	create.Set("name", tier)
	var created struct {
		ID string `json:"id"`
	}
	if err := c.doForm(ctx, http.MethodPost, "/v1/products", create, &created); err != nil {
		return "", err
	}
	return created.ID, nil
}

func (c *StripeHTTPClient) doForm(ctx context.Context, method string, path string, form url.Values, out any) error {
	endpoint := c.baseURL + path
	var body io.Reader
	if method == http.MethodGet {
		if encoded := form.Encode(); encoded != "" {
			endpoint += "?" + encoded
		}
	} else if len(form) > 0 {
		body = strings.NewReader(form.Encode())
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.secretKey)
	if method != http.MethodGet && len(form) > 0 {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return stripeStatusError(resp.StatusCode, payload)
	}
	if out == nil || len(payload) == 0 {
		return nil
	}
	return json.Unmarshal(payload, out)
}

func checkoutForm(req CheckoutSessionRequest) url.Values {
	form := url.Values{}
	form.Set("customer", req.CustomerID)
	form.Set("mode", "subscription")
	form.Set("subscription_data[metadata][service]", "gitroom")
	form.Set("subscription_data[metadata][billing]", req.Billing)
	form.Set("subscription_data[metadata][period]", req.Period)
	form.Set("subscription_data[metadata][userId]", req.UserID)
	form.Set("subscription_data[metadata][uniqueId]", req.UniqueID)
	form.Set("subscription_data[metadata][ud]", req.TrackID)
	form.Set("subscription_data[metadata][utm]", req.UTM)
	form.Set("subscription_data[metadata][dub]", req.Dub)
	form.Set("subscription_data[metadata][datafast_visitor_id]", req.DatafastVisitorID)
	form.Set("subscription_data[metadata][datafast_session_id]", req.DatafastSessionID)
	form.Set("subscription_data[metadata][subscriptionModifier]", strconv.Itoa(req.SubscriptionModifier))
	if req.AllowTrial {
		form.Set("subscription_data[trial_period_days]", "7")
	}
	if req.DatafastSessionID != "" && req.DatafastVisitorID != "" {
		form.Set("metadata[datafast_visitor_id]", req.DatafastVisitorID)
		form.Set("metadata[datafast_session_id]", req.DatafastSessionID)
	}
	form.Set("allow_promotion_codes", strconv.FormatBool(req.Period == "MONTHLY"))
	form.Set("line_items[0][price]", req.PriceID)
	form.Set("line_items[0][quantity]", "1")
	return form
}

func stripeInterval(period string) string {
	if strings.EqualFold(period, "MONTHLY") {
		return "month"
	}
	return "year"
}

func utmSuffix(utm string) string {
	if strings.TrimSpace(utm) == "" {
		return ""
	}
	return "&utm_source=" + url.QueryEscape(strings.TrimSpace(utm))
}

func stripeStatusError(status int, payload []byte) error {
	var decoded struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(payload, &decoded); err == nil && decoded.Error.Message != "" {
		return fmt.Errorf("stripe API error %d: %s", status, decoded.Error.Message)
	}
	if len(payload) == 0 {
		return fmt.Errorf("stripe API error %d", status)
	}
	return errors.New("stripe API error " + strconv.Itoa(status) + ": " + string(payload))
}

func stripeID(value any) *string {
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			return nil
		}
		return &typed
	case map[string]any:
		id, _ := typed["id"].(string)
		if strings.TrimSpace(id) == "" {
			return nil
		}
		return &id
	default:
		return nil
	}
}
