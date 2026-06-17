package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/announcements"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

func TestAnnouncementRoutesListCreateAndDelete(t *testing.T) {
	const secret = "postiz-secret"
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &announcementRouteStore{rows: []announcements.Announcement{{ID: "announcement_1", Title: "Update", Description: "Details", Color: "INFO", CreatedAt: now}}}
	handler := announcementRoutesTestHandler(config.Config{JWTSecret: secret}, announcementRouteResolver(secret, true), announcements.NewService(store))

	list := httptest.NewRequest(http.MethodGet, "/announcements", nil)
	list.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list: expected status %d, got %d with body %q", http.StatusOK, listResponse.Code, listResponse.Body.String())
	}
	var listBody []announcements.Announcement
	if err := json.NewDecoder(listResponse.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listBody) != 1 || listBody[0].ID != "announcement_1" {
		t.Fatalf("unexpected list body: %#v", listBody)
	}

	create := httptest.NewRequest(http.MethodPost, "/announcements", bytes.NewBufferString(`{"title":"Warning","description":"Careful","color":"WARNING"}`))
	create.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	createResponse := httptest.NewRecorder()
	handler.ServeHTTP(createResponse, create)
	if createResponse.Code != http.StatusOK {
		t.Fatalf("create: expected status %d, got %d with body %q", http.StatusOK, createResponse.Code, createResponse.Body.String())
	}
	if store.created.Title != "Warning" || store.created.Color != "WARNING" {
		t.Fatalf("unexpected create record: %#v", store.created)
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/announcements/announcement_1", nil)
	deleteRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteRequest)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete: expected status %d, got %d with body %q", http.StatusOK, deleteResponse.Code, deleteResponse.Body.String())
	}
	if store.deletedID != "announcement_1" {
		t.Fatalf("unexpected deleted id %q", store.deletedID)
	}
}

func TestAnnouncementCreateRequiresSuperAdmin(t *testing.T) {
	const secret = "postiz-secret"
	handler := announcementRoutesTestHandler(config.Config{JWTSecret: secret}, announcementRouteResolver(secret, false), announcements.NewService(&announcementRouteStore{}))

	request := httptest.NewRequest(http.MethodPost, "/announcements", bytes.NewBufferString(`{"title":"Warning","description":"Careful"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
}

func announcementRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *announcements.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterAnnouncementRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func announcementRouteResolver(secret string, superAdmin bool) *account.ContextResolver {
	return account.NewContextResolver(account.ContextConfig{JWTSecret: secret}, &integrationRouteContextStore{
		usersByID: map[string]account.User{
			"user_1": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderLocal,
				Activated:    true,
				IsSuperAdmin: superAdmin,
			},
		},
		orgsByUserID: map[string][]account.Organization{
			"user_1": {
				{ID: "org_1", Name: "Acme", APIKey: "api-key", Users: []account.OrganizationUser{{Role: "ADMIN", UserID: "user_1"}}},
			},
		},
	})
}

type announcementRouteStore struct {
	rows      []announcements.Announcement
	created   announcements.CreateRecord
	deletedID string
}

func (s *announcementRouteStore) List(_ context.Context) ([]announcements.Announcement, error) {
	return s.rows, nil
}

func (s *announcementRouteStore) Create(_ context.Context, req announcements.CreateRecord) (announcements.Announcement, error) {
	s.created = req
	return announcements.Announcement{ID: req.ID, Title: req.Title, Description: req.Description, Color: req.Color, CreatedAt: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)}, nil
}

func (s *announcementRouteStore) Delete(_ context.Context, id string) (announcements.Announcement, error) {
	s.deletedID = id
	return announcements.Announcement{ID: id, Title: "Update", Description: "Details", Color: "INFO", CreatedAt: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)}, nil
}
