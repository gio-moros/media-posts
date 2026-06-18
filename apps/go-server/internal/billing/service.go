package billing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

var ErrStripeNotConfigured = errors.New("stripe checkout is not configured")
var ErrInvalidCheckoutRequest = errors.New("invalid checkout request")

type Store interface {
	SubscriptionByOrganization(ctx context.Context, orgID string) (*subscriptions.Subscription, error)
}

type PaymentStore interface {
	OrganizationPaymentID(ctx context.Context, orgID string) (string, error)
	UpdateOrganizationPaymentID(ctx context.Context, orgID string, paymentID string) error
}

type SubscriptionMutationStore interface {
	DeleteSubscriptionByCustomerID(ctx context.Context, customerID string) error
}

type Service struct {
	store       Store
	cfg         Config
	idGenerator func() string
	now         func() time.Time
}

type Config struct {
	FrontendURL     string
	StripeSecretKey string
	StripeClient    StripeClient
}

type StripeClient interface {
	EnsurePrice(ctx context.Context, tier string, period string, amountCents int64) (string, error)
	CreateCustomer(ctx context.Context, req CustomerRequest) (CustomerResponse, error)
	CreateEmbeddedCheckout(ctx context.Context, req CheckoutSessionRequest) (EmbeddedCheckoutResponse, error)
	CreateHostedCheckout(ctx context.Context, req CheckoutSessionRequest) (HostedCheckoutResponse, error)
	CreatePortal(ctx context.Context, customerID string, returnURL string) (PortalResponse, error)
	ListCharges(ctx context.Context, customerID string, limit int) ([]Charge, error)
	CreateRefund(ctx context.Context, req RefundRequest) error
	ListSubscriptions(ctx context.Context, customerID string) ([]StripeSubscription, error)
	CancelSubscription(ctx context.Context, subscriptionID string) error
	RetrieveInvoice(ctx context.Context, invoiceID string) (Invoice, error)
	CreateProrationPreview(ctx context.Context, req ProrationPreviewRequest) (InvoicePreview, error)
}

type CustomerRequest struct {
	Email string
	Name  string
}

type CustomerResponse struct {
	ID string
}

type CheckoutSessionRequest struct {
	TrackID              string
	UniqueID             string
	CustomerID           string
	UserID               string
	Billing              string
	Period               string
	PriceID              string
	AllowTrial           bool
	FrontendURL          string
	UTM                  string
	Dub                  string
	DatafastVisitorID    string
	DatafastSessionID    string
	SubscriptionModifier int
}

type EmbeddedCheckoutResponse struct {
	ClientSecret    string `json:"client_secret"`
	AutoApplyCoupon string `json:"auto_apply_coupon,omitempty"`
}

type HostedCheckoutResponse struct {
	URL string `json:"url"`
}

type PortalResponse struct {
	Portal string `json:"portal"`
}

type Charge struct {
	ID             string  `json:"id"`
	Amount         int64   `json:"amount"`
	Currency       string  `json:"currency"`
	Created        int64   `json:"created"`
	Status         string  `json:"status"`
	Refunded       bool    `json:"refunded"`
	AmountRefunded int64   `json:"amount_refunded"`
	Description    *string `json:"description"`
	ReceiptURL     *string `json:"receipt_url"`
	Invoice        *string `json:"invoice"`
	InvoicePDF     *string `json:"invoice_pdf"`
}

type StripeSubscription struct {
	ID       string
	Status   string
	ItemID   string
	Interval string
}

type Invoice struct {
	ID             string
	InvoicePDF     *string
	SubscriptionID *string
}

type RefundRequest struct {
	ChargeID    string
	AmountCents int64
	Metadata    map[string]string
}

type ProrationPreviewRequest struct {
	CustomerID         string
	SubscriptionID     string
	SubscriptionItemID string
	PriceID            string
	ProrationDate      int64
}

type InvoicePreview struct {
	AmountRemaining int64
}

type SubscribeRequest struct {
	Billing              string `json:"billing"`
	Period               string `json:"period"`
	UTM                  string `json:"utm"`
	Dub                  string `json:"dub"`
	DatafastVisitorID    string `json:"datafast_visitor_id"`
	DatafastSessionID    string `json:"datafast_session_id"`
	SubscriptionModifier int    `json:"subscriptionModifier"`
}

type CancelRequest struct {
	Feedback string `json:"feedback"`
}

type CheckResponse struct {
	Status int `json:"status"`
}

type DiscountResponse struct {
	OfferCoupon any `json:"offerCoupon"`
}

type FinishTrialResponse struct {
	Finish bool `json:"finish"`
}

type TrialFinishedResponse struct {
	Finished bool `json:"finished"`
}

type CancelResponse struct {
	ID       string `json:"id"`
	CancelAt any    `json:"cancel_at,omitempty"`
}

type ProrateResponse struct {
	Price float64 `json:"price"`
}

type CheckoutRequest struct {
	SubscribeRequest
	TrackID          string
	OrganizationID   string
	OrganizationName string
	AllowTrial       bool
	UserID           string
	UserEmail        string
}

type RefundChargesRequest struct {
	ChargeIDs []string `json:"chargeIds"`
}

type RefundChargesResponse struct {
	Refunded []string `json:"refunded"`
	Failed   []string `json:"failed"`
}

type CancelSubscriptionResponse struct {
	Cancelled bool `json:"cancelled"`
}

type ChatbaseRefundPreview struct {
	Eligible        bool     `json:"eligible"`
	Reason          string   `json:"reason,omitempty"`
	ChargeID        string   `json:"chargeId,omitempty"`
	Amount          float64  `json:"amount,omitempty"`
	Currency        string   `json:"currency,omitempty"`
	Tier            *string  `json:"tier,omitempty"`
	Period          *string  `json:"period,omitempty"`
	SubscriptionIDs []string `json:"subscriptionIds,omitempty"`
}

type ChatbaseRefundResponse struct {
	Refunded              bool    `json:"refunded"`
	Reason                string  `json:"reason,omitempty"`
	Amount                float64 `json:"amount,omitempty"`
	Currency              string  `json:"currency,omitempty"`
	SubscriptionCancelled bool    `json:"subscriptionCancelled,omitempty"`
}

type LifetimeRequest struct {
	Code string `json:"code"`
}

type LifetimeResponse struct {
	Success bool `json:"success"`
}

func NewService(store Store) *Service {
	return NewServiceWithConfig(store, Config{})
}

func NewServiceWithConfig(store Store, cfg Config) *Service {
	if cfg.StripeClient == nil && strings.TrimSpace(cfg.StripeSecretKey) != "" {
		cfg.StripeClient = NewStripeHTTPClient(StripeHTTPConfig{SecretKey: cfg.StripeSecretKey})
	}
	return &Service{
		store:       store,
		cfg:         cfg,
		idGenerator: newCheckoutID,
		now:         time.Now,
	}
}

func (s *Service) Current(ctx context.Context, orgID string) (*subscriptions.Subscription, error) {
	return s.store.SubscriptionByOrganization(ctx, orgID)
}

func (s *Service) Check(ctx context.Context, orgID string, checkID string) (CheckResponse, error) {
	row, err := s.store.SubscriptionByOrganization(ctx, orgID)
	if err != nil {
		return CheckResponse{}, err
	}
	if row != nil && row.Identifier != nil && *row.Identifier == checkID {
		return CheckResponse{Status: 2}, nil
	}
	return CheckResponse{Status: 0}, nil
}

func (s *Service) CheckDiscount(_ context.Context) DiscountResponse {
	return DiscountResponse{OfferCoupon: false}
}

func (s *Service) FinishTrial(_ context.Context) FinishTrialResponse {
	return FinishTrialResponse{Finish: true}
}

func (s *Service) IsTrialFinished(isTrailing bool) TrialFinishedResponse {
	return TrialFinishedResponse{Finished: !isTrailing}
}

func (s *Service) Cancel(_ context.Context, orgID string, _ CancelRequest) CancelResponse {
	return CancelResponse{ID: orgID}
}

func (s *Service) Prorate(ctx context.Context, req CheckoutRequest) (ProrateResponse, error) {
	client := s.stripeClient()
	if client == nil {
		return ProrateResponse{Price: 0}, nil
	}
	billing := strings.ToUpper(strings.TrimSpace(req.Billing))
	period := strings.ToUpper(strings.TrimSpace(req.Period))
	price, ok := checkoutPriceCents(billing, period)
	if !ok {
		return ProrateResponse{}, ErrInvalidCheckoutRequest
	}

	customerID, err := s.ensureCustomer(ctx, req)
	if err != nil {
		return ProrateResponse{}, err
	}
	priceID, err := client.EnsurePrice(ctx, billing, period, price)
	if err != nil {
		return ProrateResponse{}, err
	}
	subscriptions, err := client.ListSubscriptions(ctx, customerID)
	if err != nil {
		return ProrateResponse{}, err
	}

	var current StripeSubscription
	for _, sub := range subscriptions {
		if strings.EqualFold(sub.Status, "active") || strings.EqualFold(sub.Status, "trialing") {
			current = sub
			break
		}
	}
	if current.ID == "" || current.ItemID == "" {
		return ProrateResponse{Price: 0}, nil
	}

	preview, err := client.CreateProrationPreview(ctx, ProrationPreviewRequest{
		CustomerID:         customerID,
		SubscriptionID:     current.ID,
		SubscriptionItemID: current.ItemID,
		PriceID:            priceID,
		ProrationDate:      s.now().Unix(),
	})
	if err != nil {
		return ProrateResponse{Price: 0}, nil
	}
	return ProrateResponse{Price: float64(preview.AmountRemaining) / 100}, nil
}

func (s *Service) Embedded(ctx context.Context, req CheckoutRequest) (EmbeddedCheckoutResponse, error) {
	session, err := s.checkoutSession(ctx, req)
	if err != nil {
		return EmbeddedCheckoutResponse{}, err
	}
	return s.stripeClient().CreateEmbeddedCheckout(ctx, session)
}

func (s *Service) Subscribe(ctx context.Context, req CheckoutRequest) (map[string]any, error) {
	current, err := s.store.SubscriptionByOrganization(ctx, req.OrganizationID)
	if err != nil {
		return nil, err
	}
	if current != nil {
		portal, err := s.Portal(ctx, req.OrganizationID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"portal": portal.Portal}, nil
	}

	session, err := s.checkoutSession(ctx, req)
	if err != nil {
		return nil, err
	}
	hosted, err := s.stripeClient().CreateHostedCheckout(ctx, session)
	if err != nil {
		return nil, err
	}
	return map[string]any{"url": hosted.URL}, nil
}

func (s *Service) Portal(ctx context.Context, orgID string) (PortalResponse, error) {
	client := s.stripeClient()
	if client == nil {
		return PortalResponse{}, ErrStripeNotConfigured
	}
	paymentID, err := s.paymentID(ctx, orgID)
	if err != nil {
		return PortalResponse{}, err
	}
	if strings.TrimSpace(paymentID) == "" {
		return PortalResponse{}, ErrStripeNotConfigured
	}
	return client.CreatePortal(ctx, paymentID, strings.TrimRight(s.cfg.FrontendURL, "/")+"/billing")
}

func (s *Service) Lifetime(_ context.Context, _ string, _ LifetimeRequest) LifetimeResponse {
	return LifetimeResponse{Success: false}
}

func (s *Service) Charges(ctx context.Context, orgID string) ([]Charge, error) {
	client := s.stripeClient()
	if client == nil {
		return []Charge{}, nil
	}
	paymentID, err := s.paymentID(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(paymentID) == "" {
		return []Charge{}, nil
	}
	charges, err := client.ListCharges(ctx, paymentID, 100)
	if err != nil {
		return nil, err
	}
	for index, charge := range charges {
		if charge.Invoice == nil || strings.TrimSpace(*charge.Invoice) == "" {
			continue
		}
		invoice, err := client.RetrieveInvoice(ctx, *charge.Invoice)
		if err == nil {
			charges[index].InvoicePDF = invoice.InvoicePDF
		}
	}
	return charges, nil
}

func (s *Service) RefundCharges(ctx context.Context, orgID string, req RefundChargesRequest) (RefundChargesResponse, error) {
	client := s.stripeClient()
	if client == nil {
		return RefundChargesResponse{Refunded: []string{}, Failed: req.ChargeIDs}, nil
	}
	paymentID, err := s.paymentID(ctx, orgID)
	if err != nil {
		return RefundChargesResponse{}, err
	}
	if strings.TrimSpace(paymentID) == "" {
		return RefundChargesResponse{}, ErrStripeNotConfigured
	}

	response := RefundChargesResponse{Refunded: []string{}, Failed: []string{}}
	for _, chargeID := range req.ChargeIDs {
		chargeID = strings.TrimSpace(chargeID)
		if chargeID == "" {
			continue
		}
		if err := client.CreateRefund(ctx, RefundRequest{ChargeID: chargeID}); err != nil {
			response.Failed = append(response.Failed, chargeID)
			continue
		}
		response.Refunded = append(response.Refunded, chargeID)
	}
	return response, nil
}

func (s *Service) CancelSubscription(ctx context.Context, orgID string) (CancelSubscriptionResponse, error) {
	client := s.stripeClient()
	if client == nil {
		return CancelSubscriptionResponse{Cancelled: false}, nil
	}
	paymentID, err := s.paymentID(ctx, orgID)
	if err != nil {
		return CancelSubscriptionResponse{}, err
	}
	if strings.TrimSpace(paymentID) == "" {
		return CancelSubscriptionResponse{}, ErrStripeNotConfigured
	}

	list, err := client.ListSubscriptions(ctx, paymentID)
	if err != nil {
		return CancelSubscriptionResponse{}, err
	}
	var subscriptionID string
	for _, sub := range list {
		if !strings.EqualFold(sub.Status, "canceled") {
			subscriptionID = sub.ID
			break
		}
	}
	if subscriptionID == "" {
		return CancelSubscriptionResponse{}, ErrStripeNotConfigured
	}
	if err := client.CancelSubscription(ctx, subscriptionID); err != nil {
		return CancelSubscriptionResponse{}, err
	}
	if mutationStore, ok := s.store.(SubscriptionMutationStore); ok {
		if err := mutationStore.DeleteSubscriptionByCustomerID(ctx, paymentID); err != nil {
			return CancelSubscriptionResponse{}, err
		}
	}
	return CancelSubscriptionResponse{Cancelled: true}, nil
}

func (s *Service) ChatbaseRefundPreview(ctx context.Context, orgID string) (ChatbaseRefundPreview, error) {
	client := s.stripeClient()
	if client == nil {
		return ChatbaseRefundPreview{Eligible: false, Reason: ErrStripeNotConfigured.Error()}, nil
	}
	paymentID, err := s.paymentID(ctx, orgID)
	if err != nil {
		return ChatbaseRefundPreview{}, err
	}
	if strings.TrimSpace(paymentID) == "" {
		return ChatbaseRefundPreview{Eligible: false, Reason: "No payment customer found for this organization"}, nil
	}

	subscriptions, err := client.ListSubscriptions(ctx, paymentID)
	if err != nil {
		return ChatbaseRefundPreview{}, err
	}
	activeSubscriptions := make([]StripeSubscription, 0, len(subscriptions))
	for _, sub := range subscriptions {
		if !strings.EqualFold(sub.Status, "canceled") {
			activeSubscriptions = append(activeSubscriptions, sub)
		}
	}
	if len(activeSubscriptions) == 0 {
		return ChatbaseRefundPreview{Eligible: false, Reason: "No active subscription found for this customer"}, nil
	}

	charges, err := client.ListCharges(ctx, paymentID, 100)
	if err != nil {
		return ChatbaseRefundPreview{}, err
	}
	succeededCharges := make([]Charge, 0, len(charges))
	for _, charge := range charges {
		if strings.EqualFold(charge.Status, "succeeded") {
			succeededCharges = append(succeededCharges, charge)
		}
	}
	for _, charge := range succeededCharges {
		if charge.Refunded || charge.AmountRefunded > 0 {
			return ChatbaseRefundPreview{Eligible: false, Reason: "A refund was already issued for this customer"}, nil
		}
	}

	var lastCharge Charge
	var chargeSubscription StripeSubscription
	for _, charge := range succeededCharges {
		if charge.Invoice == nil || strings.TrimSpace(*charge.Invoice) == "" {
			continue
		}
		invoice, err := client.RetrieveInvoice(ctx, *charge.Invoice)
		if err != nil || invoice.SubscriptionID == nil || strings.TrimSpace(*invoice.SubscriptionID) == "" {
			continue
		}
		for _, sub := range activeSubscriptions {
			if sub.ID == *invoice.SubscriptionID {
				lastCharge = charge
				chargeSubscription = sub
				break
			}
		}
		if lastCharge.ID != "" {
			break
		}
	}
	if lastCharge.ID == "" || chargeSubscription.ID == "" {
		return ChatbaseRefundPreview{Eligible: false, Reason: "No subscription payment found for this customer"}, nil
	}

	sixtyDaysAgo := s.now().Unix() - 60*24*60*60
	if lastCharge.Created < sixtyDaysAgo {
		return ChatbaseRefundPreview{Eligible: false, Reason: "The last subscription payment is older than 60 days"}, nil
	}

	amount := lastCharge.Amount
	if strings.EqualFold(chargeSubscription.Interval, "year") {
		amount = lastCharge.Amount / 12
	}

	currentSubscription, err := s.store.SubscriptionByOrganization(ctx, orgID)
	if err != nil {
		return ChatbaseRefundPreview{}, err
	}
	var tier *string
	var period *string
	if currentSubscription != nil {
		tier = &currentSubscription.SubscriptionTier
		period = &currentSubscription.Period
	}

	subscriptionIDs := make([]string, 0, len(activeSubscriptions))
	for _, sub := range activeSubscriptions {
		subscriptionIDs = append(subscriptionIDs, sub.ID)
	}
	return ChatbaseRefundPreview{
		Eligible:        true,
		ChargeID:        lastCharge.ID,
		Amount:          float64(amount) / 100,
		Currency:        lastCharge.Currency,
		Tier:            tier,
		Period:          period,
		SubscriptionIDs: subscriptionIDs,
	}, nil
}

func (s *Service) ChatbaseRefund(ctx context.Context, orgID string) (ChatbaseRefundResponse, error) {
	preview, err := s.ChatbaseRefundPreview(ctx, orgID)
	if err != nil {
		return ChatbaseRefundResponse{}, err
	}
	if !preview.Eligible {
		return ChatbaseRefundResponse{Refunded: false, Reason: preview.Reason}, nil
	}

	client := s.stripeClient()
	if client == nil {
		return ChatbaseRefundResponse{Refunded: false, Reason: ErrStripeNotConfigured.Error()}, nil
	}
	if err := client.CreateRefund(ctx, RefundRequest{
		ChargeID:    preview.ChargeID,
		AmountCents: int64(math.Round(preview.Amount * 100)),
		Metadata: map[string]string{
			"reason":         "chatbase_refund",
			"organizationId": orgID,
		},
	}); err != nil {
		return ChatbaseRefundResponse{}, err
	}

	for _, subscriptionID := range preview.SubscriptionIDs {
		if err := client.CancelSubscription(ctx, subscriptionID); err != nil {
			return ChatbaseRefundResponse{}, err
		}
	}
	if len(preview.SubscriptionIDs) > 0 {
		paymentID, err := s.paymentID(ctx, orgID)
		if err != nil {
			return ChatbaseRefundResponse{}, err
		}
		if mutationStore, ok := s.store.(SubscriptionMutationStore); ok && strings.TrimSpace(paymentID) != "" {
			if err := mutationStore.DeleteSubscriptionByCustomerID(ctx, paymentID); err != nil {
				return ChatbaseRefundResponse{}, err
			}
		}
	}

	return ChatbaseRefundResponse{
		Refunded:              true,
		Amount:                preview.Amount,
		Currency:              preview.Currency,
		SubscriptionCancelled: len(preview.SubscriptionIDs) > 0,
	}, nil
}

func (s *Service) checkoutSession(ctx context.Context, req CheckoutRequest) (CheckoutSessionRequest, error) {
	client := s.stripeClient()
	if client == nil {
		return CheckoutSessionRequest{}, ErrStripeNotConfigured
	}
	billing := strings.ToUpper(strings.TrimSpace(req.Billing))
	period := strings.ToUpper(strings.TrimSpace(req.Period))
	price, ok := checkoutPriceCents(billing, period)
	if !ok || strings.TrimSpace(req.OrganizationID) == "" || strings.TrimSpace(req.UserID) == "" {
		return CheckoutSessionRequest{}, ErrInvalidCheckoutRequest
	}
	if strings.TrimSpace(s.cfg.FrontendURL) == "" {
		return CheckoutSessionRequest{}, ErrStripeNotConfigured
	}

	customerID, err := s.ensureCustomer(ctx, req)
	if err != nil {
		return CheckoutSessionRequest{}, err
	}
	priceID, err := client.EnsurePrice(ctx, billing, period, price)
	if err != nil {
		return CheckoutSessionRequest{}, err
	}

	return CheckoutSessionRequest{
		TrackID:              strings.TrimSpace(req.TrackID),
		UniqueID:             s.idGenerator(),
		CustomerID:           customerID,
		UserID:               req.UserID,
		Billing:              billing,
		Period:               period,
		PriceID:              priceID,
		AllowTrial:           req.AllowTrial,
		FrontendURL:          strings.TrimRight(s.cfg.FrontendURL, "/"),
		UTM:                  strings.TrimSpace(req.UTM),
		Dub:                  strings.TrimSpace(req.Dub),
		DatafastVisitorID:    strings.TrimSpace(req.DatafastVisitorID),
		DatafastSessionID:    strings.TrimSpace(req.DatafastSessionID),
		SubscriptionModifier: req.SubscriptionModifier,
	}, nil
}

func (s *Service) ensureCustomer(ctx context.Context, req CheckoutRequest) (string, error) {
	paymentID, err := s.paymentID(ctx, req.OrganizationID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(paymentID) != "" {
		return strings.TrimSpace(paymentID), nil
	}

	paymentStore, ok := s.store.(PaymentStore)
	if !ok {
		return "", ErrStripeNotConfigured
	}
	customer, err := s.stripeClient().CreateCustomer(ctx, CustomerRequest{
		Email: customerEmail(req.UserEmail),
		Name:  req.OrganizationName,
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(customer.ID) == "" {
		return "", ErrStripeNotConfigured
	}
	if err := paymentStore.UpdateOrganizationPaymentID(ctx, req.OrganizationID, customer.ID); err != nil {
		return "", err
	}
	return customer.ID, nil
}

func (s *Service) paymentID(ctx context.Context, orgID string) (string, error) {
	paymentStore, ok := s.store.(PaymentStore)
	if !ok {
		return "", nil
	}
	return paymentStore.OrganizationPaymentID(ctx, orgID)
}

func (s *Service) stripeClient() StripeClient {
	if s.cfg.StripeClient != nil {
		return s.cfg.StripeClient
	}
	return nil
}

func checkoutPriceCents(tier string, period string) (int64, bool) {
	prices := map[string]map[string]int64{
		"STANDARD": {"MONTHLY": 2900, "YEARLY": 27800},
		"TEAM":     {"MONTHLY": 3900, "YEARLY": 37400},
		"PRO":      {"MONTHLY": 4900, "YEARLY": 47000},
		"ULTIMATE": {"MONTHLY": 9900, "YEARLY": 95000},
	}
	periods, ok := prices[tier]
	if !ok {
		return 0, false
	}
	price, ok := periods[period]
	return price, ok
}

func customerEmail(email string) string {
	email = strings.TrimSpace(email)
	if strings.Contains(email, "@") {
		return email
	}
	if email == "" {
		return "billing@gomposter.com"
	}
	return email + "@gomposter.com"
}

func newCheckoutID() string {
	var value [5]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "checkout"
	}
	return hex.EncodeToString(value[:])
}
