package subscriptions

import (
	"context"
	"time"
)

type Store interface {
	SubscriptionByOrganization(ctx context.Context, orgID string) (*Subscription, error)
	ActiveIntegrationCount(ctx context.Context, orgID string) (int, error)
	DisableIntegrations(ctx context.Context, orgID string, count int) error
	SetNonSuperAdminUsersDisabled(ctx context.Context, orgID string, disabled bool) error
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
