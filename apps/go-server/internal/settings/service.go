package settings

import (
	"context"
	"errors"
	"time"
)

var ErrInvalidShortlinkPreference = errors.New("invalid shortlink preference")

const (
	ShortlinkAsk = "ASK"
	ShortlinkYes = "YES"
	ShortlinkNo  = "NO"
)

type Store interface {
	Shortlink(ctx context.Context, orgID string) (ShortlinkResponse, error)
	UpdateShortlink(ctx context.Context, orgID string, shortlink string) (Organization, error)
}

type Service struct {
	store Store
}

type ShortlinkResponse struct {
	Shortlink string `json:"shortlink"`
}

type Organization struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	APIKey      *string    `json:"apiKey"`
	PaymentID   *string    `json:"paymentId"`
	StreakSince *time.Time `json:"streakSince"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	AllowTrial  bool       `json:"allowTrial"`
	IsTrailing  bool       `json:"isTrailing"`
	Shortlink   string     `json:"shortlink"`
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Shortlink(ctx context.Context, orgID string) (ShortlinkResponse, error) {
	return s.store.Shortlink(ctx, orgID)
}

func (s *Service) UpdateShortlink(ctx context.Context, orgID string, shortlink string) (Organization, error) {
	if !ValidShortlinkPreference(shortlink) {
		return Organization{}, ErrInvalidShortlinkPreference
	}
	return s.store.UpdateShortlink(ctx, orgID, shortlink)
}

func ValidShortlinkPreference(value string) bool {
	switch value {
	case ShortlinkAsk, ShortlinkYes, ShortlinkNo:
		return true
	default:
		return false
	}
}
