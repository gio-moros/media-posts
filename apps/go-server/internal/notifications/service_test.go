package notifications

import (
	"context"
	"testing"
	"time"
)

func TestServiceCountUsesLastReadTimestamp(t *testing.T) {
	lastRead := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	store := &serviceStore{lastRead: lastRead, total: 3}
	service := NewService(store)

	got, err := service.Count(context.Background(), "org_1", "user_1")
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if got.Total != 3 || store.countOrgID != "org_1" || !store.countSince.Equal(lastRead) {
		t.Fatalf("unexpected count result/store state: result=%#v store=%#v", got, store)
	}
}

func TestServiceListUpdatesLastReadAndReturnsPreviousTimestamp(t *testing.T) {
	lastRead := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &serviceStore{
		lastRead: lastRead,
		rows: []Notification{{
			CreatedAt: now,
			Content:   "Posted successfully",
		}},
	}
	service := NewService(store)
	service.now = func() time.Time { return now }

	got, err := service.List(context.Background(), "org_1", "user_1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !got.LastReadNotifications.Equal(lastRead) || len(got.Notifications) != 1 {
		t.Fatalf("unexpected list response: %#v", got)
	}
	if store.updateUserID != "user_1" || !store.updateWhen.Equal(now) || store.listLimit != 10 {
		t.Fatalf("unexpected store state: %#v", store)
	}
}

func TestServiceListPaginatedUsesOrgScopeWithoutReadMarker(t *testing.T) {
	store := &serviceStore{
		paginated: PaginatedResponse{
			Notifications: []PublicNotification{{ID: "notification_1", Content: "Posted successfully"}},
			Total:         1,
			Page:          2,
			Limit:         100,
			HasMore:       false,
		},
	}
	service := NewService(store)

	got, err := service.ListPaginated(context.Background(), "org_1", 2)
	if err != nil {
		t.Fatalf("list paginated: %v", err)
	}
	if got.Total != 1 || got.Page != 2 || store.paginatedOrgID != "org_1" || store.paginatedLimit != 100 {
		t.Fatalf("unexpected paginated result=%#v store=%#v", got, store)
	}
	if store.updateUserID != "" {
		t.Fatalf("public paginated list should not update a user read marker: %#v", store)
	}
}

type serviceStore struct {
	lastRead       time.Time
	total          int
	rows           []Notification
	paginated      PaginatedResponse
	countOrgID     string
	countSince     time.Time
	listOrgID      string
	listLimit      int
	paginatedOrgID string
	paginatedPage  int
	paginatedLimit int
	updateUserID   string
	updateWhen     time.Time
}

func (s *serviceStore) LastRead(_ context.Context, _ string) (time.Time, error) {
	return s.lastRead, nil
}

func (s *serviceStore) CountSince(_ context.Context, orgID string, since time.Time) (int, error) {
	s.countOrgID = orgID
	s.countSince = since
	return s.total, nil
}

func (s *serviceStore) ListRecent(_ context.Context, orgID string, limit int) ([]Notification, error) {
	s.listOrgID = orgID
	s.listLimit = limit
	return s.rows, nil
}

func (s *serviceStore) ListPaginated(_ context.Context, orgID string, page int, limit int) (PaginatedResponse, error) {
	s.paginatedOrgID = orgID
	s.paginatedPage = page
	s.paginatedLimit = limit
	if s.paginated.Notifications == nil {
		return PaginatedResponse{Notifications: []PublicNotification{}, Page: page, Limit: limit}, nil
	}
	return s.paginated, nil
}

func (s *serviceStore) UpdateLastRead(_ context.Context, userID string, when time.Time) error {
	s.updateUserID = userID
	s.updateWhen = when
	return nil
}
