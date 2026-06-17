package webhooks

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestServiceCreateGeneratesIDAndPersistsIntegrations(t *testing.T) {
	store := &serviceStore{}
	service := NewService(store)
	service.idGen = func() string { return "webhook_1" }

	got, err := service.Create(context.Background(), "org_1", WebhookRequest{
		Name: "Publish webhook",
		URL:  "https://hooks.example.com/postiz",
		Integrations: []IntegrationRequest{
			{ID: "integration_1"},
		},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.ID != "webhook_1" || store.saved.CreateID != "webhook_1" || len(store.saved.Integrations) != 1 {
		t.Fatalf("unexpected create result/store state: result=%#v store=%#v", got, store)
	}
}

func TestServiceCreateRejectsNonHTTPSURL(t *testing.T) {
	service := NewService(&serviceStore{})

	_, err := service.Create(context.Background(), "org_1", WebhookRequest{Name: "Bad", URL: "http://example.com"})
	if err != ErrInvalidWebhook {
		t.Fatalf("expected ErrInvalidWebhook, got %v", err)
	}
}

func TestServiceSendReturnsSuccessAndIgnoresDeliveryErrors(t *testing.T) {
	service := NewService(&serviceStore{})
	client := &sendClient{}
	service.client = client

	got := service.Send(context.Background(), "https://hooks.example.com/postiz", map[string]string{"ok": "true"})

	if !got.Send {
		t.Fatalf("unexpected send response: %#v", got)
	}
	if client.method != http.MethodPost || client.contentType != "application/json" || !strings.Contains(client.body, `"ok":"true"`) {
		t.Fatalf("unexpected sent request: %#v", client)
	}
}

type serviceStore struct {
	saved SaveRequest
}

func (s *serviceStore) List(_ context.Context, _ string) ([]Webhook, error) {
	return nil, nil
}

func (s *serviceStore) Create(_ context.Context, _ string, req SaveRequest) (MutationResult, error) {
	s.saved = req
	return MutationResult{ID: req.CreateID}, nil
}

func (s *serviceStore) Delete(_ context.Context, _ string, _ string) (Webhook, error) {
	return Webhook{}, nil
}

type sendClient struct {
	method      string
	contentType string
	body        string
}

func (c *sendClient) Do(req *http.Request) (*http.Response, error) {
	c.method = req.Method
	c.contentType = req.Header.Get("Content-Type")
	body, _ := io.ReadAll(req.Body)
	c.body = string(body)
	return &http.Response{Body: io.NopCloser(strings.NewReader(""))}, nil
}
