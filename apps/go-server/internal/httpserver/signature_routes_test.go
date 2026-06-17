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
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/signatures"
)

func TestSignatureListUsesAuthOrganization(t *testing.T) {
	const secret = "postiz-secret"
	store := &signatureRouteStore{
		rows: []signatures.Signature{signatureRouteRow("signature_1", "org_1", "Thanks", true)},
	}
	handler := signatureRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), signatures.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/signatures", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.listOrgID != "org_1" {
		t.Fatalf("unexpected list org id %q", store.listOrgID)
	}
	var body []signatures.Signature
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0].ID != "signature_1" {
		t.Fatalf("unexpected signatures body: %#v", body)
	}
}

func TestDefaultSignatureReturnsEmptyObjectWhenMissing(t *testing.T) {
	const secret = "postiz-secret"
	handler := signatureRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), signatures.NewService(&signatureRouteStore{}))

	request := httptest.NewRequest(http.MethodGet, "/signatures/default", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 0 {
		t.Fatalf("expected empty object, got %#v", body)
	}
}

func TestCreateSignatureValidatesAndPersistsPayload(t *testing.T) {
	const secret = "postiz-secret"
	store := &signatureRouteStore{}
	handler := signatureRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), signatures.NewService(store))
	body := bytes.NewBufferString(`{"content":"Thanks","autoAdd":true}`)

	request := httptest.NewRequest(http.MethodPost, "/signatures", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.savedOrgID != "org_1" || store.saved.Content != "Thanks" || !store.saved.AutoAdd || store.saved.CreateID == "" {
		t.Fatalf("unexpected saved signature: org=%q req=%#v", store.savedOrgID, store.saved)
	}
	var result signatures.MutationResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if result.ID != store.saved.CreateID {
		t.Fatalf("expected generated id %q, got %#v", store.saved.CreateID, result)
	}
}

func TestUpdateAndDeleteSignatureUsePathID(t *testing.T) {
	const secret = "postiz-secret"
	store := &signatureRouteStore{deleted: signatureRouteRow("signature_1", "org_1", "Thanks", false)}
	handler := signatureRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), signatures.NewService(store))

	updateRequest := httptest.NewRequest(http.MethodPut, "/signatures/signature_1", bytes.NewBufferString(`{"content":"Updated","autoAdd":false}`))
	updateRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	updateResponse := httptest.NewRecorder()
	handler.ServeHTTP(updateResponse, updateRequest)

	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update: expected status %d, got %d with body %q", http.StatusOK, updateResponse.Code, updateResponse.Body.String())
	}
	if store.saved.ID != "signature_1" || store.saved.Content != "Updated" || store.saved.AutoAdd {
		t.Fatalf("unexpected update request: %#v", store.saved)
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/signatures/signature_1", nil)
	deleteRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteRequest)

	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete: expected status %d, got %d with body %q", http.StatusOK, deleteResponse.Code, deleteResponse.Body.String())
	}
	if store.deletedOrgID != "org_1" || store.deletedID != "signature_1" {
		t.Fatalf("unexpected delete target: org=%q id=%q", store.deletedOrgID, store.deletedID)
	}
}

func TestCreateSignatureRejectsMissingAutoAdd(t *testing.T) {
	const secret = "postiz-secret"
	handler := signatureRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), signatures.NewService(&signatureRouteStore{}))

	request := httptest.NewRequest(http.MethodPost, "/signatures", bytes.NewBufferString(`{"content":"Thanks"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
}

func signatureRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *signatures.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterSignatureRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type signatureRouteStore struct {
	rows         []signatures.Signature
	defaultRow   *signatures.Signature
	listOrgID    string
	defaultOrgID string
	savedOrgID   string
	saved        signatures.SaveRequest
	deletedOrgID string
	deletedID    string
	deleted      signatures.Signature
}

func (s *signatureRouteStore) List(_ context.Context, orgID string) ([]signatures.Signature, error) {
	s.listOrgID = orgID
	return s.rows, nil
}

func (s *signatureRouteStore) Default(_ context.Context, orgID string) (*signatures.Signature, error) {
	s.defaultOrgID = orgID
	return s.defaultRow, nil
}

func (s *signatureRouteStore) CreateOrUpdate(_ context.Context, orgID string, req signatures.SaveRequest) (signatures.MutationResult, error) {
	s.savedOrgID = orgID
	s.saved = req
	if req.ID != "" {
		return signatures.MutationResult{ID: req.ID}, nil
	}
	return signatures.MutationResult{ID: req.CreateID}, nil
}

func (s *signatureRouteStore) Delete(_ context.Context, orgID string, id string) (signatures.Signature, error) {
	s.deletedOrgID = orgID
	s.deletedID = id
	return s.deleted, nil
}

func signatureRouteRow(id string, orgID string, content string, autoAdd bool) signatures.Signature {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	return signatures.Signature{
		ID:             id,
		OrganizationID: orgID,
		Content:        content,
		AutoAdd:        autoAdd,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
}
