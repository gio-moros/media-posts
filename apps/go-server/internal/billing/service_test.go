package billing

import (
	"context"
	"testing"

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
	if service.Prorate(context.Background(), SubscribeRequest{Billing: "PRO"}).Price != 0 {
		t.Fatalf("expected local prorate price to be zero")
	}
}

type billingMemoryStore struct {
	row *subscriptions.Subscription
}

func (s *billingMemoryStore) SubscriptionByOrganization(_ context.Context, _ string) (*subscriptions.Subscription, error) {
	return s.row, nil
}
