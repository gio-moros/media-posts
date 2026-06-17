package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/notifications"
)

func TestNotificationCountUsesAuthContext(t *testing.T) {
	const secret = "postiz-secret"
	store := &notificationRouteStore{
		lastRead: time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC),
		total:    2,
	}
	handler := notificationRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), notifications.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/notifications", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.lastReadUserID != "user_1" || store.countOrgID != "org_1" {
		t.Fatalf("unexpected store state: %#v", store)
	}
	var body notifications.CountResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Total != 2 {
		t.Fatalf("unexpected count body: %#v", body)
	}
}

func TestNotificationListUpdatesLastRead(t *testing.T) {
	const secret = "postiz-secret"
	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &notificationRouteStore{
		lastRead: time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC),
		rows: []notifications.Notification{{
			CreatedAt: createdAt,
			Content:   "Posted successfully",
		}},
	}
	handler := notificationRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), notifications.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/notifications/list", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.updateUserID != "user_1" || store.listOrgID != "org_1" || store.listLimit != 10 {
		t.Fatalf("unexpected store state: %#v", store)
	}
	var body notifications.ListResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body.Notifications) != 1 || body.Notifications[0].Content != "Posted successfully" {
		t.Fatalf("unexpected list body: %#v", body)
	}
}

func notificationRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *notifications.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterNotificationRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type notificationRouteStore struct {
	lastRead       time.Time
	total          int
	rows           []notifications.Notification
	paginated      notifications.PaginatedResponse
	lastReadUserID string
	countOrgID     string
	countSince     time.Time
	listOrgID      string
	listLimit      int
	updateUserID   string
	updateWhen     time.Time
}

func (s *notificationRouteStore) LastRead(_ context.Context, userID string) (time.Time, error) {
	s.lastReadUserID = userID
	return s.lastRead, nil
}

func (s *notificationRouteStore) CountSince(_ context.Context, orgID string, since time.Time) (int, error) {
	s.countOrgID = orgID
	s.countSince = since
	return s.total, nil
}

func (s *notificationRouteStore) ListRecent(_ context.Context, orgID string, limit int) ([]notifications.Notification, error) {
	s.listOrgID = orgID
	s.listLimit = limit
	return s.rows, nil
}

func (s *notificationRouteStore) ListPaginated(_ context.Context, orgID string, page int, limit int) (notifications.PaginatedResponse, error) {
	s.listOrgID = orgID
	s.listLimit = limit
	if s.paginated.Notifications == nil {
		return notifications.PaginatedResponse{Notifications: []notifications.PublicNotification{}, Page: page, Limit: limit}, nil
	}
	return s.paginated, nil
}

func (s *notificationRouteStore) UpdateLastRead(_ context.Context, userID string, when time.Time) error {
	s.updateUserID = userID
	s.updateWhen = when
	return nil
}
