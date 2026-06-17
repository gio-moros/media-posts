package subscriptions

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestServiceSubscriptionReturnsEmptyObjectWhenMissing(t *testing.T) {
	service := NewService(&subscriptionMemoryStore{})

	result, err := service.Subscription(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("subscription: %v", err)
	}
	body, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(body) != "{}" {
		t.Fatalf("expected empty object JSON, got %s", body)
	}
}

func TestServiceTiersMatchesStripePackageShape(t *testing.T) {
	service := NewService(&subscriptionMemoryStore{})

	result, err := service.Tiers(context.Background())
	if err != nil {
		t.Fatalf("tiers: %v", err)
	}
	if len(result.Month) != 2 || result.Month[0] != (PricePackage{Name: "Standard", Recurring: "month", Price: 29}) {
		t.Fatalf("unexpected month tiers: %#v", result.Month)
	}
	if len(result.Year) != 2 || result.Year[1] != (PricePackage{Name: "Pro", Recurring: "year", Price: 470}) {
		t.Fatalf("unexpected year tiers: %#v", result.Year)
	}
}

func TestServiceSubscriptionPassesThroughCurrentRecord(t *testing.T) {
	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	service := NewService(&subscriptionMemoryStore{
		row: &Subscription{
			ID:               "sub_1",
			OrganizationID:   "org_1",
			SubscriptionTier: "PRO",
			Period:           "MONTHLY",
			TotalChannels:    30,
			CreatedAt:        createdAt,
			UpdatedAt:        createdAt,
		},
	})

	result, err := service.Subscription(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("subscription: %v", err)
	}
	if result.Subscription == nil || result.Subscription.ID != "sub_1" || result.Subscription.SubscriptionTier != "PRO" {
		t.Fatalf("unexpected subscription: %#v", result)
	}
}

func TestServiceModifySubscriptionByOrgAppliesDowngradeSideEffects(t *testing.T) {
	store := &subscriptionMemoryStore{
		row:         &Subscription{SubscriptionTier: "PRO"},
		activeCount: 7,
	}
	service := NewService(store)

	success, err := service.ModifySubscriptionByOrg(context.Background(), "org_1", "STANDARD")
	if err != nil {
		t.Fatalf("modify subscription: %v", err)
	}
	if !success {
		t.Fatalf("expected success")
	}
	if store.disabledIntegrationCount != 2 || store.teamDisabled == nil || !*store.teamDisabled {
		t.Fatalf("unexpected side effects: %#v", store)
	}
}

func TestServiceModifySubscriptionByOrgRejectsUnknownBilling(t *testing.T) {
	store := &subscriptionMemoryStore{}
	service := NewService(store)

	success, err := service.ModifySubscriptionByOrg(context.Background(), "org_1", "UNKNOWN")
	if err != nil {
		t.Fatalf("modify subscription: %v", err)
	}
	if success || store.subscriptionLookupOrgID != "" {
		t.Fatalf("expected unknown billing to short-circuit, success=%v store=%#v", success, store)
	}
}

func TestServiceCreateOrUpdateStripeSubscriptionAppliesSideEffectsAndUpserts(t *testing.T) {
	cancelAt := time.Date(2026, 6, 18, 10, 0, 0, 0, time.UTC)
	store := &subscriptionMemoryStore{
		orgIDByCustomerID: "org_1",
		row:               &Subscription{SubscriptionTier: "STANDARD"},
		activeCount:       7,
	}
	service := NewService(store)

	ok, err := service.CreateOrUpdateStripeSubscription(context.Background(), StripeSubscriptionMutation{
		Identifier:       "checkout_1",
		CustomerID:       "cus_1",
		SubscriptionTier: "PRO",
		Period:           "MONTHLY",
		IsTrailing:       false,
		CancelAt:         &cancelAt,
	})
	if err != nil {
		t.Fatalf("create or update stripe subscription: %v", err)
	}
	if !ok {
		t.Fatal("expected stripe subscription mutation to succeed")
	}
	if store.upsert.OrganizationID != "org_1" || store.upsert.Identifier != "checkout_1" || store.upsert.TotalChannels != 30 {
		t.Fatalf("unexpected upsert request: %#v", store.upsert)
	}
	if store.trialOrgID != "org_1" || store.trialIsTrailing {
		t.Fatalf("unexpected trial state: org=%q trailing=%v", store.trialOrgID, store.trialIsTrailing)
	}
	if store.teamDisabled == nil || *store.teamDisabled {
		t.Fatalf("expected team members to be enabled for PRO: %#v", store)
	}
}

func TestServiceDeleteStripeSubscriptionDowngradesAndDeletes(t *testing.T) {
	store := &subscriptionMemoryStore{
		orgIDByCustomerID: "org_1",
		row:               &Subscription{SubscriptionTier: "PRO"},
		activeCount:       8,
	}
	service := NewService(store)

	ok, err := service.DeleteStripeSubscription(context.Background(), "cus_1")
	if err != nil {
		t.Fatalf("delete stripe subscription: %v", err)
	}
	if !ok {
		t.Fatal("expected delete to succeed")
	}
	if store.disabledIntegrationCount != 8 || store.teamDisabled == nil || !*store.teamDisabled {
		t.Fatalf("expected FREE downgrade side effects, got %#v", store)
	}
	if store.deletedCustomerID != "cus_1" {
		t.Fatalf("expected deleted customer cus_1, got %q", store.deletedCustomerID)
	}
}

type subscriptionMemoryStore struct {
	row                      *Subscription
	subscriptionLookupOrgID  string
	customerSubscriptionID   string
	orgIDByCustomerID        string
	activeCount              int
	activeCountOrgID         string
	disabledIntegrationOrgID string
	disabledIntegrationCount int
	teamOrgID                string
	teamDisabled             *bool
	upsert                   StripeSubscriptionMutation
	trialOrgID               string
	trialIsTrailing          bool
	deletedCustomerID        string
}

func (s *subscriptionMemoryStore) SubscriptionByOrganization(_ context.Context, orgID string) (*Subscription, error) {
	s.subscriptionLookupOrgID = orgID
	return s.row, nil
}

func (s *subscriptionMemoryStore) SubscriptionByCustomerID(_ context.Context, customerID string) (*Subscription, error) {
	s.customerSubscriptionID = customerID
	return s.row, nil
}

func (s *subscriptionMemoryStore) OrganizationIDByCustomerID(_ context.Context, customerID string) (string, error) {
	s.customerSubscriptionID = customerID
	return s.orgIDByCustomerID, nil
}

func (s *subscriptionMemoryStore) ActiveIntegrationCount(_ context.Context, orgID string) (int, error) {
	s.activeCountOrgID = orgID
	return s.activeCount, nil
}

func (s *subscriptionMemoryStore) DisableIntegrations(_ context.Context, orgID string, count int) error {
	s.disabledIntegrationOrgID = orgID
	s.disabledIntegrationCount = count
	return nil
}

func (s *subscriptionMemoryStore) SetNonSuperAdminUsersDisabled(_ context.Context, orgID string, disabled bool) error {
	s.teamOrgID = orgID
	s.teamDisabled = &disabled
	return nil
}

func (s *subscriptionMemoryStore) UpsertStripeSubscription(_ context.Context, req StripeSubscriptionMutation) error {
	s.upsert = req
	return nil
}

func (s *subscriptionMemoryStore) UpdateOrganizationTrialState(_ context.Context, orgID string, isTrailing bool) error {
	s.trialOrgID = orgID
	s.trialIsTrailing = isTrailing
	return nil
}

func (s *subscriptionMemoryStore) DeleteSubscriptionByCustomerID(_ context.Context, customerID string) error {
	s.deletedCustomerID = customerID
	return nil
}
