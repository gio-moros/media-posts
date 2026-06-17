package webhooks

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

var ErrInvalidWebhook = errors.New("invalid webhook")

type Store interface {
	List(ctx context.Context, orgID string) ([]Webhook, error)
	Create(ctx context.Context, orgID string, req SaveRequest) (MutationResult, error)
	Delete(ctx context.Context, orgID string, id string) (Webhook, error)
}

type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

type Service struct {
	store  Store
	client HTTPClient
	idGen  func() string
}

type Webhook struct {
	ID             string               `json:"id"`
	Name           string               `json:"name"`
	OrganizationID string               `json:"organizationId"`
	URL            string               `json:"url"`
	DeletedAt      *time.Time           `json:"deletedAt"`
	CreatedAt      time.Time            `json:"createdAt"`
	UpdatedAt      time.Time            `json:"updatedAt"`
	Integrations   []WebhookIntegration `json:"integrations"`
}

type WebhookIntegration struct {
	Integration Integration `json:"integration"`
}

type Integration struct {
	ID      string  `json:"id"`
	Picture *string `json:"picture"`
	Name    string  `json:"name"`
}

type IntegrationRequest struct {
	ID string `json:"id"`
}

type WebhookRequest struct {
	ID           string
	Name         string
	URL          string
	Integrations []IntegrationRequest
}

type SaveRequest struct {
	ID           string
	CreateID     string
	Name         string
	URL          string
	Integrations []IntegrationRequest
}

type MutationResult struct {
	ID string `json:"id"`
}

type SendResponse struct {
	Send bool `json:"send"`
}

func NewService(store Store) *Service {
	return &Service{
		store:  store,
		client: http.DefaultClient,
		idGen:  randomUUID,
	}
}

func (s *Service) List(ctx context.Context, orgID string) ([]Webhook, error) {
	return s.store.List(ctx, orgID)
}

func (s *Service) Create(ctx context.Context, orgID string, req WebhookRequest) (MutationResult, error) {
	if orgID == "" || req.Name == "" || !validWebhookURL(req.URL) {
		return MutationResult{}, ErrInvalidWebhook
	}
	createID := req.ID
	if createID == "" {
		createID = s.idGen()
	}
	return s.store.Create(ctx, orgID, SaveRequest{
		ID:           req.ID,
		CreateID:     createID,
		Name:         req.Name,
		URL:          req.URL,
		Integrations: req.Integrations,
	})
}

func (s *Service) Delete(ctx context.Context, orgID string, id string) (Webhook, error) {
	if orgID == "" || id == "" {
		return Webhook{}, ErrInvalidWebhook
	}
	return s.store.Delete(ctx, orgID, id)
}

func (s *Service) Send(ctx context.Context, target string, payload any) SendResponse {
	if !validWebhookURL(target) {
		return SendResponse{Send: true}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return SendResponse{Send: true}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return SendResponse{Send: true}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
	return SendResponse{Send: true}
}

func validWebhookURL(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return false
	}
	return true
}

func randomUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
