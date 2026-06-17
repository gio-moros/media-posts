package stripehook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

func TestServiceAcknowledgesIrrelevantStripeEvents(t *testing.T) {
	service := NewService()

	result, err := service.Handle(context.Background(), strings.NewReader(`{"type":"customer.created","data":{"object":{"metadata":{"service":"other"}}}}`))
	if err != nil {
		t.Fatalf("handle event: %v", err)
	}
	if !result.OK {
		t.Fatalf("expected ok acknowledgement, got %#v", result)
	}
}

func TestServiceReturnsFalseForGitroomMutationEventsWithoutStore(t *testing.T) {
	service := NewService()

	result, err := service.Handle(context.Background(), strings.NewReader(`{"type":"customer.subscription.updated","data":{"object":{"metadata":{"service":"gitroom"}}}}`))
	if err != nil {
		t.Fatalf("handle mutation without store: %v", err)
	}
	if result.OK {
		t.Fatalf("expected ok=false without subscription store, got %#v", result)
	}
}

func TestServiceVerifiesStripeSignatureWhenSigningKeyConfigured(t *testing.T) {
	const secret = "whsec_test"
	payload := `{"type":"customer.created","data":{"object":{"metadata":{"service":"other"}}}}`
	service := NewServiceWithSigningKey(secret)

	result, err := service.Handle(context.Background(), strings.NewReader(payload), testStripeSignature(payload, secret, time.Now()))
	if err != nil {
		t.Fatalf("handle signed event: %v", err)
	}
	if !result.OK {
		t.Fatalf("expected signed event acknowledgement, got %#v", result)
	}

	if _, err := service.Handle(context.Background(), strings.NewReader(payload), ""); !errors.Is(err, ErrMissingSignature) {
		t.Fatalf("expected missing signature error, got %v", err)
	}
	if _, err := service.Handle(context.Background(), strings.NewReader(payload), testStripeSignature(payload, "wrong", time.Now())); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected invalid signature error, got %v", err)
	}
	if _, err := service.Handle(context.Background(), strings.NewReader(payload), testStripeSignature(payload, secret, time.Now().Add(-10*time.Minute))); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected expired signature error, got %v", err)
	}
}

func TestServiceMutatesSubscriptionEventsWithStore(t *testing.T) {
	store := &stripeSubscriptionStore{
		orgID:       "org_1",
		current:     &subscriptions.Subscription{SubscriptionTier: "STANDARD"},
		activeCount: 7,
	}
	service := NewServiceWithSubscriptions(subscriptions.NewService(store))

	result, err := service.Handle(context.Background(), strings.NewReader(`{
		"type":"customer.subscription.updated",
		"data":{"object":{
			"customer":"cus_1",
			"status":"active",
			"cancel_at":1781767200,
			"metadata":{"service":"gitroom","uniqueId":"checkout_1","billing":"PRO","period":"MONTHLY"}
		}}
	}`))
	if err != nil {
		t.Fatalf("handle subscription update: %v", err)
	}
	if !result.OK {
		t.Fatalf("expected ok result, got %#v", result)
	}
	if store.upsert.OrganizationID != "org_1" || store.upsert.Identifier != "checkout_1" || store.upsert.TotalChannels != 30 {
		t.Fatalf("unexpected upsert request: %#v", store.upsert)
	}
	if store.teamDisabled == nil || *store.teamDisabled {
		t.Fatalf("expected team users enabled for PRO update: %#v", store)
	}
}

func TestServiceDeletesSubscriptionEventsWithStore(t *testing.T) {
	store := &stripeSubscriptionStore{
		orgID:       "org_1",
		current:     &subscriptions.Subscription{SubscriptionTier: "PRO"},
		activeCount: 8,
	}
	service := NewServiceWithSubscriptions(subscriptions.NewService(store))

	result, err := service.Handle(context.Background(), strings.NewReader(`{
		"type":"customer.subscription.deleted",
		"data":{"object":{
			"customer":"cus_1",
			"status":"canceled",
			"metadata":{"service":"gitroom"}
		}}
	}`))
	if err != nil {
		t.Fatalf("handle subscription delete: %v", err)
	}
	if !result.OK {
		t.Fatalf("expected ok result, got %#v", result)
	}
	if store.deletedCustomerID != "cus_1" || store.disabledIntegrationCount != 8 || store.teamDisabled == nil || !*store.teamDisabled {
		t.Fatalf("unexpected delete side effects: %#v", store)
	}
}

func TestServiceReturnsFalseForIncompleteSubscriptionEvents(t *testing.T) {
	service := NewServiceWithSubscriptions(subscriptions.NewService(&stripeSubscriptionStore{orgID: "org_1"}))

	result, err := service.Handle(context.Background(), strings.NewReader(`{
		"type":"customer.subscription.created",
		"data":{"object":{
			"customer":"cus_1",
			"status":"incomplete",
			"metadata":{"service":"gitroom","uniqueId":"checkout_1","billing":"PRO","period":"MONTHLY"}
		}}
	}`))
	if err != nil {
		t.Fatalf("handle incomplete subscription: %v", err)
	}
	if result.OK {
		t.Fatalf("expected ok=false result, got %#v", result)
	}
}

func TestServiceRejectsMalformedWebhookJSON(t *testing.T) {
	service := NewService()

	if _, err := service.Handle(context.Background(), strings.NewReader(`not-json`)); err == nil {
		t.Fatal("expected malformed JSON error")
	}
}

type stripeSubscriptionStore struct {
	orgID                    string
	current                  *subscriptions.Subscription
	activeCount              int
	disabledIntegrationCount int
	teamDisabled             *bool
	upsert                   subscriptions.StripeSubscriptionMutation
	deletedCustomerID        string
}

func (s *stripeSubscriptionStore) SubscriptionByOrganization(_ context.Context, _ string) (*subscriptions.Subscription, error) {
	return s.current, nil
}

func (s *stripeSubscriptionStore) SubscriptionByCustomerID(_ context.Context, _ string) (*subscriptions.Subscription, error) {
	return s.current, nil
}

func (s *stripeSubscriptionStore) OrganizationIDByCustomerID(_ context.Context, _ string) (string, error) {
	return s.orgID, nil
}

func (s *stripeSubscriptionStore) ActiveIntegrationCount(_ context.Context, _ string) (int, error) {
	return s.activeCount, nil
}

func (s *stripeSubscriptionStore) DisableIntegrations(_ context.Context, _ string, count int) error {
	s.disabledIntegrationCount = count
	return nil
}

func (s *stripeSubscriptionStore) SetNonSuperAdminUsersDisabled(_ context.Context, _ string, disabled bool) error {
	s.teamDisabled = &disabled
	return nil
}

func (s *stripeSubscriptionStore) UpsertStripeSubscription(_ context.Context, req subscriptions.StripeSubscriptionMutation) error {
	s.upsert = req
	return nil
}

func (s *stripeSubscriptionStore) UpdateOrganizationTrialState(_ context.Context, _ string, _ bool) error {
	return nil
}

func (s *stripeSubscriptionStore) DeleteSubscriptionByCustomerID(_ context.Context, customerID string) error {
	s.deletedCustomerID = customerID
	return nil
}

func testStripeSignature(payload string, secret string, timestamp time.Time) string {
	t := timestamp.Unix()
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(fmt.Sprintf("%d.%s", t, payload)))
	return fmt.Sprintf("t=%d,v1=%s", t, hex.EncodeToString(mac.Sum(nil)))
}
