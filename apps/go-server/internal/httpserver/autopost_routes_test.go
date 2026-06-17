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
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/autopost"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

func TestAutopostRoutesCRUDAndSend(t *testing.T) {
	const secret = "postiz-secret"
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<rss><channel><item><link>https://example.com/new</link><pubDate>Wed, 17 Jun 2026 10:00:00 +0000</pubDate><description><![CDATA[<p>New item</p>]]></description></item></channel></rss>`))
	}))
	defer feed.Close()

	store := &autopostRouteStore{rows: []autopost.AutoPost{sampleRouteAutoPost("autopost_1")}}
	handler := autopostRoutesTestHandler(config.Config{JWTSecret: secret}, autopostRouteResolver(secret), autopost.NewService(store))
	token := mustRouteJWT(t, secret, "user_1")

	list := httptest.NewRequest(http.MethodGet, "/autopost", nil)
	list.Header.Set("auth", token)
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list: expected status %d, got %d with body %q", http.StatusOK, listResponse.Code, listResponse.Body.String())
	}
	var listBody []autopost.AutoPost
	if err := json.NewDecoder(listResponse.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listBody) != 1 || listBody[0].Integrations != `[{"id":"integration_1"}]` {
		t.Fatalf("unexpected list body: %#v", listBody)
	}

	create := httptest.NewRequest(http.MethodPost, "/autopost", bytes.NewBufferString(`{"title":"RSS","url":"https://example.com/feed.xml","active":true,"onSlot":true,"syncLast":false,"addPicture":false,"generateContent":true,"integrations":[{"id":"integration_1"}]}`))
	create.Header.Set("auth", token)
	createResponse := httptest.NewRecorder()
	handler.ServeHTTP(createResponse, create)
	if createResponse.Code != http.StatusOK {
		t.Fatalf("create: expected status %d, got %d with body %q", http.StatusOK, createResponse.Code, createResponse.Body.String())
	}
	if store.created.OrganizationID != "org_1" || store.created.Save.Integrations != `[{"id":"integration_1"}]` {
		t.Fatalf("unexpected create request: %#v", store.created)
	}

	update := httptest.NewRequest(http.MethodPut, "/autopost/autopost_1", bytes.NewBufferString(`{"title":"Updated","url":"https://example.com/feed.xml","active":false,"onSlot":false,"syncLast":true,"addPicture":true,"generateContent":false,"integrations":[]}`))
	update.Header.Set("auth", token)
	updateResponse := httptest.NewRecorder()
	handler.ServeHTTP(updateResponse, update)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update: expected status %d, got %d with body %q", http.StatusOK, updateResponse.Code, updateResponse.Body.String())
	}
	if store.created.Save.ID != "autopost_1" || store.created.Save.Title != "Updated" {
		t.Fatalf("unexpected update request: %#v", store.created)
	}

	active := httptest.NewRequest(http.MethodPost, "/autopost/autopost_1/active", bytes.NewBufferString(`{"active":false}`))
	active.Header.Set("auth", token)
	activeResponse := httptest.NewRecorder()
	handler.ServeHTTP(activeResponse, active)
	if activeResponse.Code != http.StatusOK {
		t.Fatalf("active: expected status %d, got %d with body %q", http.StatusOK, activeResponse.Code, activeResponse.Body.String())
	}
	if store.activeID != "autopost_1" || store.activeValue {
		t.Fatalf("unexpected active request: %#v", store)
	}

	send := httptest.NewRequest(http.MethodPost, "/autopost/send?url="+feed.URL, nil)
	send.Header.Set("auth", token)
	sendResponse := httptest.NewRecorder()
	handler.ServeHTTP(sendResponse, send)
	if sendResponse.Code != http.StatusOK {
		t.Fatalf("send: expected status %d, got %d with body %q", http.StatusOK, sendResponse.Code, sendResponse.Body.String())
	}
	var sendBody autopost.SendResponse
	if err := json.NewDecoder(sendResponse.Body).Decode(&sendBody); err != nil {
		t.Fatalf("decode send: %v", err)
	}
	if !sendBody.Success || sendBody.URL != "https://example.com/new" || sendBody.Description != "New item" {
		t.Fatalf("unexpected send body: %#v", sendBody)
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/autopost/autopost_1", nil)
	deleteRequest.Header.Set("auth", token)
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteRequest)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete: expected status %d, got %d with body %q", http.StatusOK, deleteResponse.Code, deleteResponse.Body.String())
	}
	if store.deletedID != "autopost_1" {
		t.Fatalf("unexpected deleted id %q", store.deletedID)
	}
}

func TestAutopostRoutesRejectInvalidCreatePayload(t *testing.T) {
	const secret = "postiz-secret"
	handler := autopostRoutesTestHandler(config.Config{JWTSecret: secret}, autopostRouteResolver(secret), autopost.NewService(&autopostRouteStore{}))

	request := httptest.NewRequest(http.MethodPost, "/autopost", bytes.NewBufferString(`{"title":"","url":"file:///tmp/feed.xml"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
}

func autopostRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *autopost.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterAutopostRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func autopostRouteResolver(secret string) *account.ContextResolver {
	return account.NewContextResolver(account.ContextConfig{JWTSecret: secret}, &integrationRouteContextStore{
		usersByID: map[string]account.User{
			"user_1": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderLocal,
				Activated:    true,
			},
		},
		orgsByUserID: map[string][]account.Organization{
			"user_1": {
				{ID: "org_1", Name: "Acme", APIKey: "api-key", Users: []account.OrganizationUser{{Role: "ADMIN", UserID: "user_1"}}},
			},
		},
	})
}

type autopostRouteStore struct {
	rows        []autopost.AutoPost
	created     autopostRouteCreate
	deletedID   string
	activeID    string
	activeValue bool
}

type autopostRouteCreate struct {
	OrganizationID string
	Save           autopost.SaveRequest
}

func (s *autopostRouteStore) List(_ context.Context, orgID string) ([]autopost.AutoPost, error) {
	if orgID != "org_1" {
		return nil, nil
	}
	return s.rows, nil
}

func (s *autopostRouteStore) Get(_ context.Context, id string) (*autopost.AutoPost, error) {
	for _, row := range s.rows {
		if row.ID == id {
			return &row, nil
		}
	}
	return nil, nil
}

func (s *autopostRouteStore) Create(_ context.Context, orgID string, req autopost.SaveRequest) (autopost.MutationResult, error) {
	s.created = autopostRouteCreate{OrganizationID: orgID, Save: req}
	id := req.ID
	if id == "" {
		id = "autopost_new"
	}
	return autopost.MutationResult{ID: id, Active: req.Active}, nil
}

func (s *autopostRouteStore) Delete(_ context.Context, _ string, id string) (autopost.AutoPost, error) {
	s.deletedID = id
	return sampleRouteAutoPost(id), nil
}

func (s *autopostRouteStore) ChangeActive(_ context.Context, _ string, id string, active bool) (autopost.AutoPost, error) {
	s.activeID = id
	s.activeValue = active
	row := sampleRouteAutoPost(id)
	row.Active = active
	return row, nil
}

func (s *autopostRouteStore) UpdateLastURL(_ context.Context, _ string, _ string) error {
	return nil
}

func (s *autopostRouteStore) ActiveIntegrations(_ context.Context, _ string) ([]posts.Integration, error) {
	return nil, nil
}

func sampleRouteAutoPost(id string) autopost.AutoPost {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	content := "Content"
	return autopost.AutoPost{
		ID:              id,
		OrganizationID:  "org_1",
		Title:           "RSS",
		Content:         &content,
		OnSlot:          true,
		URL:             "https://example.com/feed.xml",
		LastURL:         "https://example.com/new",
		Active:          true,
		GenerateContent: true,
		Integrations:    `[{"id":"integration_1"}]`,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
}
