package approvedapps

import (
	"context"
	"time"
)

type Store interface {
	List(ctx context.Context, userID string) ([]Authorization, error)
	Revoke(ctx context.Context, userID string, id string) error
}

type Service struct {
	store Store
}

type Authorization struct {
	ID                string     `json:"id"`
	OAuthAppID        string     `json:"oauthAppId"`
	UserID            string     `json:"userId"`
	OrganizationID    string     `json:"organizationId"`
	AccessToken       *string    `json:"accessToken"`
	AuthorizationCode *string    `json:"authorizationCode"`
	CodeExpiresAt     *time.Time `json:"codeExpiresAt"`
	RevokedAt         *time.Time `json:"revokedAt"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
	OAuthApp          OAuthApp   `json:"oauthApp"`
}

type OAuthApp struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organizationId"`
	Name           string     `json:"name"`
	Description    *string    `json:"description"`
	PictureID      *string    `json:"pictureId"`
	RedirectURL    string     `json:"redirectUrl"`
	ClientID       string     `json:"clientId"`
	ClientSecret   string     `json:"clientSecret"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	DeletedAt      *time.Time `json:"deletedAt"`
	Picture        *Picture   `json:"picture"`
}

type Picture struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

type RevokeResponse struct {
	Success bool `json:"success"`
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) List(ctx context.Context, userID string) ([]Authorization, error) {
	return s.store.List(ctx, userID)
}

func (s *Service) Revoke(ctx context.Context, userID string, id string) (RevokeResponse, error) {
	if err := s.store.Revoke(ctx, userID, id); err != nil {
		return RevokeResponse{}, err
	}
	return RevokeResponse{Success: true}, nil
}
