package billing

import (
	"context"
	"errors"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

var ErrStripeNotImplemented = errors.New("stripe checkout is not implemented in the Go migration yet")

type Store interface {
	SubscriptionByOrganization(ctx context.Context, orgID string) (*subscriptions.Subscription, error)
}

type Service struct {
	store Store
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
	Eligible bool   `json:"eligible"`
	Reason   string `json:"reason,omitempty"`
}

type ChatbaseRefundResponse struct {
	Refunded bool   `json:"refunded"`
	Reason   string `json:"reason,omitempty"`
}

type LifetimeRequest struct {
	Code string `json:"code"`
}

type LifetimeResponse struct {
	Success bool `json:"success"`
}

func NewService(store Store) *Service {
	return &Service{store: store}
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

func (s *Service) Prorate(_ context.Context, _ SubscribeRequest) ProrateResponse {
	return ProrateResponse{Price: 0}
}

func (s *Service) Lifetime(_ context.Context, _ string, _ LifetimeRequest) LifetimeResponse {
	return LifetimeResponse{Success: false}
}

func (s *Service) Charges(_ context.Context, _ string) []any {
	return []any{}
}

func (s *Service) RefundCharges(_ context.Context, _ string, req RefundChargesRequest) RefundChargesResponse {
	return RefundChargesResponse{Refunded: []string{}, Failed: req.ChargeIDs}
}

func (s *Service) CancelSubscription(_ context.Context, _ string) CancelSubscriptionResponse {
	return CancelSubscriptionResponse{Cancelled: false}
}

func (s *Service) ChatbaseRefundPreview(_ context.Context, _ string) ChatbaseRefundPreview {
	return ChatbaseRefundPreview{Eligible: false, Reason: "Stripe refund flow is not implemented in the Go migration yet"}
}

func (s *Service) ChatbaseRefund(_ context.Context, _ string) ChatbaseRefundResponse {
	return ChatbaseRefundResponse{Refunded: false, Reason: "Stripe refund flow is not implemented in the Go migration yet"}
}
