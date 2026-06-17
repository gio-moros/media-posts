package notifications

import (
	"context"
	"time"
)

type Store interface {
	LastRead(ctx context.Context, userID string) (time.Time, error)
	CountSince(ctx context.Context, orgID string, since time.Time) (int, error)
	ListRecent(ctx context.Context, orgID string, limit int) ([]Notification, error)
	UpdateLastRead(ctx context.Context, userID string, when time.Time) error
}

type Service struct {
	store Store
	now   func() time.Time
}

type Notification struct {
	CreatedAt time.Time `json:"createdAt"`
	Content   string    `json:"content"`
}

type CountResponse struct {
	Total int `json:"total"`
}

type ListResponse struct {
	LastReadNotifications time.Time      `json:"lastReadNotifications"`
	Notifications         []Notification `json:"notifications"`
}

func NewService(store Store) *Service {
	return &Service{
		store: store,
		now:   time.Now,
	}
}

func (s *Service) Count(ctx context.Context, orgID string, userID string) (CountResponse, error) {
	lastRead, err := s.store.LastRead(ctx, userID)
	if err != nil {
		return CountResponse{}, err
	}
	total, err := s.store.CountSince(ctx, orgID, lastRead)
	if err != nil {
		return CountResponse{}, err
	}
	return CountResponse{Total: total}, nil
}

func (s *Service) List(ctx context.Context, orgID string, userID string) (ListResponse, error) {
	lastRead, err := s.store.LastRead(ctx, userID)
	if err != nil {
		return ListResponse{}, err
	}
	if err := s.store.UpdateLastRead(ctx, userID, s.now().UTC()); err != nil {
		return ListResponse{}, err
	}
	rows, err := s.store.ListRecent(ctx, orgID, 10)
	if err != nil {
		return ListResponse{}, err
	}
	return ListResponse{
		LastReadNotifications: lastRead,
		Notifications:         rows,
	}, nil
}
