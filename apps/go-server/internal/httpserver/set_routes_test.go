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
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/sets"
)

func TestSetListUsesAuthOrganization(t *testing.T) {
	const secret = "postiz-secret"
	store := &setRouteStore{rows: []sets.Set{setRouteRow("set_1", "org_1", "Launch set", `[]`)}}
	handler := setRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), sets.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/sets", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.listOrgID != "org_1" {
		t.Fatalf("unexpected org id %q", store.listOrgID)
	}
	var body []sets.Set
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0].ID != "set_1" {
		t.Fatalf("unexpected sets body: %#v", body)
	}
}

func TestCreateSetPersistsPayload(t *testing.T) {
	const secret = "postiz-secret"
	store := &setRouteStore{}
	handler := setRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), sets.NewService(store))

	request := httptest.NewRequest(http.MethodPost, "/sets", bytes.NewBufferString(`{"name":"Launch set","content":"[]"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.savedOrgID != "org_1" || store.saved.Name != "Launch set" || store.saved.Content != "[]" || store.saved.CreateID == "" {
		t.Fatalf("unexpected saved set: org=%q req=%#v", store.savedOrgID, store.saved)
	}
}

func TestUpdateSetRequiresBodyIDAndDeleteUsesPathID(t *testing.T) {
	const secret = "postiz-secret"
	store := &setRouteStore{deleted: setRouteRow("set_1", "org_1", "Launch set", `[]`)}
	handler := setRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), sets.NewService(store))

	updateRequest := httptest.NewRequest(http.MethodPut, "/sets", bytes.NewBufferString(`{"id":"set_1","name":"Updated","content":"[]"}`))
	updateRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	updateResponse := httptest.NewRecorder()
	handler.ServeHTTP(updateResponse, updateRequest)

	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update: expected status %d, got %d with body %q", http.StatusOK, updateResponse.Code, updateResponse.Body.String())
	}
	if store.saved.ID != "set_1" || store.saved.CreateID != "set_1" || store.saved.Name != "Updated" {
		t.Fatalf("unexpected update request: %#v", store.saved)
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/sets/set_1", nil)
	deleteRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteRequest)

	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete: expected status %d, got %d with body %q", http.StatusOK, deleteResponse.Code, deleteResponse.Body.String())
	}
	if store.deletedOrgID != "org_1" || store.deletedID != "set_1" {
		t.Fatalf("unexpected delete target: org=%q id=%q", store.deletedOrgID, store.deletedID)
	}
}

func TestUpdateSetRejectsMissingID(t *testing.T) {
	const secret = "postiz-secret"
	handler := setRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), sets.NewService(&setRouteStore{}))

	request := httptest.NewRequest(http.MethodPut, "/sets", bytes.NewBufferString(`{"name":"Updated","content":"[]"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
}

func setRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *sets.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterSetRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type setRouteStore struct {
	rows         []sets.Set
	listOrgID    string
	savedOrgID   string
	saved        sets.SaveRequest
	deletedOrgID string
	deletedID    string
	deleted      sets.Set
}

func (s *setRouteStore) List(_ context.Context, orgID string) ([]sets.Set, error) {
	s.listOrgID = orgID
	return s.rows, nil
}

func (s *setRouteStore) Create(_ context.Context, orgID string, req sets.SaveRequest) (sets.MutationResult, error) {
	s.savedOrgID = orgID
	s.saved = req
	return sets.MutationResult{ID: req.CreateID}, nil
}

func (s *setRouteStore) Delete(_ context.Context, orgID string, id string) (sets.Set, error) {
	s.deletedOrgID = orgID
	s.deletedID = id
	return s.deleted, nil
}

func setRouteRow(id string, orgID string, name string, content string) sets.Set {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	return sets.Set{
		ID:             id,
		OrganizationID: orgID,
		Name:           name,
		Content:        content,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
}
