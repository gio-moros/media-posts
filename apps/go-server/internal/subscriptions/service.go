package subscriptions

import (
	"context"
	"time"
)

type Store interface {
	SubscriptionByOrganization(ctx context.Context, orgID string) (*Subscription, error)
	SubscriptionByCustomerID(ctx context.Context, customerID string) (*Subscription, error)
	OrganizationIDByCustomerID(ctx context.Context, customerID string) (string, error)
	ActiveIntegrationCount(ctx context.Context, orgID string) (int, error)
	DisableIntegrations(ctx context.Context, orgID string, count int) error
	SetNonSuperAdminUsersDisabled(ctx context.Context, orgID string, disabled bool) error
	UpsertStripeSubscription(ctx context.Context, req StripeSubscriptionMutation) error
	UpdateOrganizationTrialState(ctx context.Context, orgID string, isTrailing bool) error
	DeleteSubscriptionByCustomerID(ctx context.Context, customerID string) error
}

type Service struct {
	store Store
}

type Subscription struct {
	ID               string     `json:"id"`
	OrganizationID   string     `json:"organizationId"`
	SubscriptionTier string     `json:"subscriptionTier"`
	Identifier       *string    `json:"identifier"`
	CancelAt         *time.Time `json:"cancelAt"`
	Period           string     `json:"period"`
	TotalChannels    int        `json:"totalChannels"`
	IsLifetime       bool       `json:"isLifetime"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	DeletedAt        *time.Time `json:"deletedAt"`
}

type StripeSubscriptionMutation struct {
	OrganizationID   string
	Identifier       string
	CustomerID       string
	SubscriptionTier string
	Period           string
	TotalChannels    int
	IsTrailing       bool
	CancelAt         *time.Time
	UpdatedAt        time.Time
}

type Response struct {
	Subscription *Subscription `json:"subscription,omitempty"`
}

type PricePackage struct {
	Name      string  `json:"name"`
	Recurring string  `json:"recurring"`
	Price     float64 `json:"price"`
}

type Tiers struct {
	Month []PricePackage `json:"month"`
	Year  []PricePackage `json:"year"`
}

type tierLimits struct {
	Channels    int
	TeamMembers bool
}

var pricing = map[string]tierLimits{
	"FREE":     {Channels: 0, TeamMembers: false},
	"STANDARD": {Channels: 5, TeamMembers: false},
	"TEAM":     {Channels: 10, TeamMembers: true},
	"PRO":      {Channels: 30, TeamMembers: true},
	"ULTIMATE": {Channels: 100, TeamMembers: true},
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Subscription(ctx context.Context, orgID string) (Response, error) {
	row, err := s.store.SubscriptionByOrganization(ctx, orgID)
	if err != nil {
		return Response{}, err
	}
	return Response{Subscription: row}, nil
}

func (s *Service) Tiers(_ context.Context) (Tiers, error) {
	return Tiers{
		Month: []PricePackage{
			{Name: "Standard", Recurring: "month", Price: 29},
			{Name: "Pro", Recurring: "month", Price: 49},
		},
		Year: []PricePackage{
			{Name: "Standard", Recurring: "year", Price: 278},
			{Name: "Pro", Recurring: "year", Price: 470},
		},
	}, nil
}

func (s *Service) ModifySubscriptionByOrg(ctx context.Context, orgID string, billing string) (bool, error) {
	if orgID == "" {
		return false, nil
	}
	to, ok := pricing[billing]
	if !ok {
		return false, nil
	}

	current, err := s.store.SubscriptionByOrganization(ctx, orgID)
	if err != nil {
		return false, err
	}
	from := pricing["FREE"]
	if current != nil {
		if currentTier, ok := pricing[current.SubscriptionTier]; ok {
			from = currentTier
		}
	}

	return s.applySubscriptionSideEffects(ctx, orgID, from, to)
}

func (s *Service) ModifySubscriptionByCustomer(ctx context.Context, customerID string, billing string) (bool, error) {
	if customerID == "" {
		return false, nil
	}
	to, ok := pricing[billing]
	if !ok {
		return false, nil
	}
	orgID, err := s.store.OrganizationIDByCustomerID(ctx, customerID)
	if err != nil {
		return false, err
	}
	if orgID == "" {
		return false, nil
	}
	current, err := s.store.SubscriptionByCustomerID(ctx, customerID)
	if err != nil {
		return false, err
	}
	if current != nil && current.IsLifetime {
		return false, nil
	}
	from := pricing["FREE"]
	if current != nil {
		if currentTier, ok := pricing[current.SubscriptionTier]; ok {
			from = currentTier
		}
	}

	return s.applySubscriptionSideEffects(ctx, orgID, from, to)
}

func (s *Service) CreateOrUpdateStripeSubscription(ctx context.Context, req StripeSubscriptionMutation) (bool, error) {
	if req.CustomerID == "" || req.Identifier == "" || req.SubscriptionTier == "" || req.Period == "" {
		return false, nil
	}
	channels, ok := ChannelLimitForTier(req.SubscriptionTier)
	if !ok || req.SubscriptionTier == "FREE" {
		return false, nil
	}
	req.TotalChannels = channels

	changed, err := s.ModifySubscriptionByCustomer(ctx, req.CustomerID, req.SubscriptionTier)
	if err != nil || !changed {
		return changed, err
	}
	orgID, err := s.store.OrganizationIDByCustomerID(ctx, req.CustomerID)
	if err != nil {
		return false, err
	}
	if orgID == "" {
		return false, nil
	}
	req.OrganizationID = orgID
	if req.UpdatedAt.IsZero() {
		req.UpdatedAt = time.Now().UTC()
	}
	if err := s.store.UpsertStripeSubscription(ctx, req); err != nil {
		return false, err
	}
	if err := s.store.UpdateOrganizationTrialState(ctx, orgID, req.IsTrailing); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) DeleteStripeSubscription(ctx context.Context, customerID string) (bool, error) {
	if customerID == "" {
		return false, nil
	}
	if _, err := s.ModifySubscriptionByCustomer(ctx, customerID, "FREE"); err != nil {
		return false, err
	}
	if err := s.store.DeleteSubscriptionByCustomerID(ctx, customerID); err != nil {
		return false, err
	}
	return true, nil
}

func ChannelLimitForTier(tier string) (int, bool) {
	limits, ok := pricing[tier]
	return limits.Channels, ok
}

func (s *Service) applySubscriptionSideEffects(ctx context.Context, orgID string, from tierLimits, to tierLimits) (bool, error) {
	activeChannels, err := s.store.ActiveIntegrationCount(ctx, orgID)
	if err != nil {
		return false, err
	}
	if activeChannels > to.Channels {
		if err := s.store.DisableIntegrations(ctx, orgID, activeChannels-to.Channels); err != nil {
			return false, err
		}
	}

	if from.TeamMembers && !to.TeamMembers {
		if err := s.store.SetNonSuperAdminUsersDisabled(ctx, orgID, true); err != nil {
			return false, err
		}
	}
	if !from.TeamMembers && to.TeamMembers {
		if err := s.store.SetNonSuperAdminUsersDisabled(ctx, orgID, false); err != nil {
			return false, err
		}
	}

	return true, nil
}
