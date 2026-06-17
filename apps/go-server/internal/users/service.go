package users

import (
	"context"
	"errors"
)

var ErrInvalidUserDetails = errors.New("invalid user details")

type Store interface {
	Personal(ctx context.Context, userID string) (Personal, error)
	UpdatePersonal(ctx context.Context, userID string, req PersonalRequest) error
	EmailNotifications(ctx context.Context, userID string) (EmailNotifications, error)
	UpdateEmailNotifications(ctx context.Context, userID string, req EmailNotifications) error
	Organizations(ctx context.Context, userID string) ([]Organization, error)
	ImpersonateUsers(ctx context.Context, name string) ([]ImpersonateMembership, error)
	RotateAPIKey(ctx context.Context, orgID string) (APIKeyResponse, error)
	AddUserToOrg(ctx context.Context, userID string, req JoinOrganizationRequest) (*string, error)
}

type Service struct {
	store Store
}

type Picture struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

type Personal struct {
	ID      string   `json:"id"`
	Name    *string  `json:"name"`
	Bio     *string  `json:"bio"`
	Picture *Picture `json:"picture"`
}

type PersonalRequest struct {
	Fullname  string
	Bio       string
	PictureID string
}

type EmailNotifications struct {
	SendSuccessEmails bool `json:"sendSuccessEmails"`
	SendFailureEmails bool `json:"sendFailureEmails"`
	SendStreakEmails  bool `json:"sendStreakEmails"`
}

type Organization struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	APIKey       string             `json:"apiKey"`
	IsTrailing   bool               `json:"isTrailing"`
	AllowTrial   bool               `json:"allowTrial"`
	Users        []OrganizationUser `json:"users"`
	Subscription *Subscription      `json:"subscription"`
}

type OrganizationUser struct {
	Role     string `json:"role"`
	Disabled bool   `json:"disabled"`
	UserID   string `json:"userId"`
}

type Subscription struct {
	SubscriptionTier string `json:"subscriptionTier"`
	TotalChannels    int    `json:"totalChannels"`
	IsLifetime       bool   `json:"isLifetime"`
}

type APIKeyResponse struct {
	APIKey string `json:"apiKey"`
}

type ImpersonateMembership struct {
	ID           string                  `json:"id"`
	Organization ImpersonateOrganization `json:"organization"`
	User         ImpersonateUser         `json:"user"`
}

type ImpersonateOrganization struct {
	ID string `json:"id"`
}

type ImpersonateUser struct {
	ID    string  `json:"id"`
	Name  *string `json:"name"`
	Email string  `json:"email"`
}

type JoinOrganizationRequest struct {
	InviteID             string
	OrganizationID       string
	Role                 string
	EnforceStandardLimit bool
}

type JoinOrganizationResponse struct {
	ID *string `json:"id"`
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Personal(ctx context.Context, userID string) (Personal, error) {
	return s.store.Personal(ctx, userID)
}

func (s *Service) UpdatePersonal(ctx context.Context, userID string, req PersonalRequest) error {
	if len(req.Fullname) < 3 {
		return ErrInvalidUserDetails
	}
	return s.store.UpdatePersonal(ctx, userID, req)
}

func (s *Service) EmailNotifications(ctx context.Context, userID string) (EmailNotifications, error) {
	return s.store.EmailNotifications(ctx, userID)
}

func (s *Service) UpdateEmailNotifications(ctx context.Context, userID string, req EmailNotifications) error {
	return s.store.UpdateEmailNotifications(ctx, userID, req)
}

func (s *Service) Organizations(ctx context.Context, userID string) ([]Organization, error) {
	orgs, err := s.store.Organizations(ctx, userID)
	if err != nil {
		return nil, err
	}
	enabled := make([]Organization, 0, len(orgs))
	for _, org := range orgs {
		if len(org.Users) > 0 && org.Users[0].Disabled {
			continue
		}
		enabled = append(enabled, org)
	}
	return enabled, nil
}

func (s *Service) ImpersonateUsers(ctx context.Context, name string) ([]ImpersonateMembership, error) {
	return s.store.ImpersonateUsers(ctx, name)
}

func (s *Service) RotateAPIKey(ctx context.Context, orgID string) (APIKeyResponse, error) {
	return s.store.RotateAPIKey(ctx, orgID)
}

func (s *Service) JoinOrganization(ctx context.Context, userID string, req JoinOrganizationRequest) (JoinOrganizationResponse, error) {
	if userID == "" || req.InviteID == "" || req.OrganizationID == "" || (req.Role != "USER" && req.Role != "ADMIN") {
		return JoinOrganizationResponse{}, nil
	}
	id, err := s.store.AddUserToOrg(ctx, userID, req)
	if err != nil {
		return JoinOrganizationResponse{}, err
	}
	return JoinOrganizationResponse{ID: id}, nil
}
