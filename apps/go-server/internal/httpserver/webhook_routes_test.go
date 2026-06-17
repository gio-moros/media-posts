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
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/webhooks"
)

func TestWebhookListUsesAuthOrganization(t *testing.T) {
	const secret = "postiz-secret"
	store := &webhookRouteStore{rows: []webhooks.Webhook{webhookRouteRow("webhook_1", "org_1")}}
	handler := webhookRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), webhooks.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/webhooks", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.listOrgID != "org_1" {
		t.Fatalf("unexpected org id %q", store.listOrgID)
	}
	var body []webhooks.Webhook
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0].ID != "webhook_1" {
		t.Fatalf("unexpected webhooks body: %#v", body)
	}
}

func TestCreateUpdateAndDeleteWebhookUseAuthOrganization(t *testing.T) {
	const secret = "postiz-secret"
	store := &webhookRouteStore{deleted: webhookRouteRow("webhook_1", "org_1")}
	handler := webhookRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), webhooks.NewService(store))

	createRequest := httptest.NewRequest(http.MethodPost, "/webhooks", bytes.NewBufferString(`{"name":"Publish webhook","url":"https://hooks.example.com/postiz","integrations":[{"id":"integration_1"}]}`))
	createRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	createResponse := httptest.NewRecorder()
	handler.ServeHTTP(createResponse, createRequest)

	if createResponse.Code != http.StatusOK {
		t.Fatalf("create: expected status %d, got %d with body %q", http.StatusOK, createResponse.Code, createResponse.Body.String())
	}
	if store.savedOrgID != "org_1" || store.saved.CreateID == "" || len(store.saved.Integrations) != 1 {
		t.Fatalf("unexpected create request: %#v", store)
	}

	updateRequest := httptest.NewRequest(http.MethodPut, "/webhooks", bytes.NewBufferString(`{"id":"webhook_1","name":"Updated webhook","url":"https://hooks.example.com/updated","integrations":[]}`))
	updateRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	updateResponse := httptest.NewRecorder()
	handler.ServeHTTP(updateResponse, updateRequest)

	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update: expected status %d, got %d with body %q", http.StatusOK, updateResponse.Code, updateResponse.Body.String())
	}
	if store.saved.ID != "webhook_1" || store.saved.CreateID != "webhook_1" {
		t.Fatalf("unexpected update request: %#v", store.saved)
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/webhooks/webhook_1", nil)
	deleteRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteRequest)

	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete: expected status %d, got %d with body %q", http.StatusOK, deleteResponse.Code, deleteResponse.Body.String())
	}
	if store.deletedOrgID != "org_1" || store.deletedID != "webhook_1" {
		t.Fatalf("unexpected delete target: %#v", store)
	}
}

func TestWebhookSendReturnsSendTrueWithoutAuth(t *testing.T) {
	handler := webhookRoutesTestHandler(config.Config{}, nil, webhooks.NewService(&webhookRouteStore{}))

	request := httptest.NewRequest(http.MethodPost, "/webhooks/send?url=not-a-url", bytes.NewBufferString(`{"ok":true}`))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body webhooks.SendResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body.Send {
		t.Fatalf("unexpected send body: %#v", body)
	}
}

func webhookRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *webhooks.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterWebhookRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type webhookRouteStore struct {
	rows         []webhooks.Webhook
	listOrgID    string
	savedOrgID   string
	saved        webhooks.SaveRequest
	deletedOrgID string
	deletedID    string
	deleted      webhooks.Webhook
}

func (s *webhookRouteStore) List(_ context.Context, orgID string) ([]webhooks.Webhook, error) {
	s.listOrgID = orgID
	return s.rows, nil
}

func (s *webhookRouteStore) Create(_ context.Context, orgID string, req webhooks.SaveRequest) (webhooks.MutationResult, error) {
	s.savedOrgID = orgID
	s.saved = req
	return webhooks.MutationResult{ID: req.CreateID}, nil
}

func (s *webhookRouteStore) Delete(_ context.Context, orgID string, id string) (webhooks.Webhook, error) {
	s.deletedOrgID = orgID
	s.deletedID = id
	return s.deleted, nil
}

func webhookRouteRow(id string, orgID string) webhooks.Webhook {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	return webhooks.Webhook{
		ID:             id,
		Name:           "Publish webhook",
		OrganizationID: orgID,
		URL:            "https://hooks.example.com/postiz",
		CreatedAt:      now,
		UpdatedAt:      now,
		Integrations: []webhooks.WebhookIntegration{
			{Integration: webhooks.Integration{ID: "integration_1", Name: "Mock Channel"}},
		},
	}
}
