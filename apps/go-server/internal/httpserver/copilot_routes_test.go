package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/copilot"
)

func TestCopilotCreditsAndThreadFallbacksUseAuthContext(t *testing.T) {
	const secret = "postiz-secret"
	handler := copilotRoutesTestHandler(config.Config{JWTSecret: secret}, copilotRouteResolver(secret), copilot.NewService())
	token := mustRouteJWT(t, secret, "user_1")

	credits := httptest.NewRequest(http.MethodGet, "/copilot/credits?type=ai_videos", nil)
	credits.Header.Set("auth", token)
	creditsResponse := httptest.NewRecorder()
	handler.ServeHTTP(creditsResponse, credits)
	if creditsResponse.Code != http.StatusOK {
		t.Fatalf("credits: expected status %d, got %d with body %q", http.StatusOK, creditsResponse.Code, creditsResponse.Body.String())
	}
	var creditsBody copilot.CreditsResponse
	if err := json.NewDecoder(creditsResponse.Body).Decode(&creditsBody); err != nil {
		t.Fatalf("decode credits: %v", err)
	}
	if creditsBody.Credits != 30 {
		t.Fatalf("expected PRO video credits 30, got %#v", creditsBody)
	}

	list := httptest.NewRequest(http.MethodGet, "/copilot/list", nil)
	list.Header.Set("auth", token)
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list: expected status %d, got %d with body %q", http.StatusOK, listResponse.Code, listResponse.Body.String())
	}
	var listBody copilot.ThreadsResponse
	if err := json.NewDecoder(listResponse.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listBody.Threads) != 0 {
		t.Fatalf("expected empty thread fallback, got %#v", listBody)
	}

	messages := httptest.NewRequest(http.MethodGet, "/copilot/thread_1/list", nil)
	messages.Header.Set("auth", token)
	messagesResponse := httptest.NewRecorder()
	handler.ServeHTTP(messagesResponse, messages)
	if messagesResponse.Code != http.StatusOK {
		t.Fatalf("messages: expected status %d, got %d with body %q", http.StatusOK, messagesResponse.Code, messagesResponse.Body.String())
	}
	var messagesBody copilot.MessagesResponse
	if err := json.NewDecoder(messagesResponse.Body).Decode(&messagesBody); err != nil {
		t.Fatalf("decode messages: %v", err)
	}
	if len(messagesBody.Messages) != 0 {
		t.Fatalf("expected empty message fallback, got %#v", messagesBody)
	}
}

func TestCopilotThreadRoutesReturnStoreBackedMastraMemory(t *testing.T) {
	const secret = "postiz-secret"
	store := &copilotRouteStore{
		threads: []copilot.ThreadSummary{{ID: "thread_1", Title: "Launch plan"}},
		messages: []copilot.Message{{
			ID:      "message_1",
			Role:    "assistant",
			Type:    "text",
			Content: copilot.MessageContent{Content: "Draft a useful launch post."},
		}},
	}
	handler := copilotRoutesTestHandler(config.Config{JWTSecret: secret}, copilotRouteResolver(secret), copilot.NewServiceWithStore(store))
	token := mustRouteJWT(t, secret, "user_1")

	list := httptest.NewRequest(http.MethodGet, "/copilot/list", nil)
	list.Header.Set("auth", token)
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list: expected status %d, got %d with body %q", http.StatusOK, listResponse.Code, listResponse.Body.String())
	}
	var listBody copilot.ThreadsResponse
	if err := json.NewDecoder(listResponse.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listBody.Threads) != 1 || listBody.Threads[0].ID != "thread_1" {
		t.Fatalf("unexpected list body: %#v", listBody)
	}

	messages := httptest.NewRequest(http.MethodGet, "/copilot/thread_1/list", nil)
	messages.Header.Set("auth", token)
	messagesResponse := httptest.NewRecorder()
	handler.ServeHTTP(messagesResponse, messages)
	if messagesResponse.Code != http.StatusOK {
		t.Fatalf("messages: expected status %d, got %d with body %q", http.StatusOK, messagesResponse.Code, messagesResponse.Body.String())
	}
	var messagesBody copilot.MessagesResponse
	if err := json.NewDecoder(messagesResponse.Body).Decode(&messagesBody); err != nil {
		t.Fatalf("decode messages: %v", err)
	}
	if len(messagesBody.Messages) != 1 || messagesBody.Messages[0].Content.Content != "Draft a useful launch post." {
		t.Fatalf("unexpected messages body: %#v", messagesBody)
	}
	if store.threadOrgID != "org_1" || store.messageOrgID != "org_1" || store.messageThreadID != "thread_1" {
		t.Fatalf("unexpected store calls: %#v", store)
	}
}

func TestCopilotRuntimeRoutesReturnExplicitUnavailableWhenUnconfigured(t *testing.T) {
	const secret = "postiz-secret"
	handler := copilotRoutesTestHandler(config.Config{JWTSecret: secret}, copilotRouteResolver(secret), copilot.NewService())

	request := httptest.NewRequest(http.MethodPost, "/copilot/agent", strings.NewReader(`{
		"operationName":"generateCopilotResponse",
		"query":"mutation generateCopilotResponse { generateCopilotResponse { threadId } }",
		"variables":{"data":{"messages":[]}}
	}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNotImplemented {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusNotImplemented, response.Code, response.Body.String())
	}
}

func TestCopilotRuntimeRouteReturnsCopilotKitGraphQLResponse(t *testing.T) {
	const secret = "postiz-secret"
	service := copilot.NewServiceWithStoreAndRuntime(nil, &copilotRouteCompleter{response: "Generated launch copy."})
	handler := copilotRoutesTestHandler(config.Config{JWTSecret: secret}, copilotRouteResolver(secret), service)
	token := mustRouteJWT(t, secret, "user_1")

	body := `{
		"operationName":"generateCopilotResponse",
		"query":"mutation generateCopilotResponse { generateCopilotResponse { threadId messages { __typename } } }",
		"variables":{
			"data":{
				"threadId":"thread_1",
				"runId":"run_1",
				"messages":[{
					"id":"message_1",
					"createdAt":"2026-06-17T10:00:00Z",
					"textMessage":{"role":"user","content":"Write launch copy","parentMessageId":null}
				}]
			},
			"properties":{"integrations":[]}
		}
	}`
	request := httptest.NewRequest(http.MethodPost, "/copilot/agent", strings.NewReader(body))
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("X-CopilotKit-Runtime-Version") != "1.10.6" {
		t.Fatalf("expected CopilotKit runtime version header, got %q", response.Header().Get("X-CopilotKit-Runtime-Version"))
	}
	var decoded struct {
		Data struct {
			GenerateCopilotResponse struct {
				ThreadID string `json:"threadId"`
				RunID    string `json:"runId"`
				Messages []struct {
					TypeName        string   `json:"__typename"`
					Role            string   `json:"role"`
					Content         []string `json:"content"`
					ParentMessageID string   `json:"parentMessageId"`
				} `json:"messages"`
			} `json:"generateCopilotResponse"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&decoded); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	graph := decoded.Data.GenerateCopilotResponse
	if graph.ThreadID != "thread_1" || graph.RunID != "run_1" {
		t.Fatalf("unexpected graph metadata: %#v", graph)
	}
	if len(graph.Messages) != 1 || graph.Messages[0].TypeName != "TextMessageOutput" || graph.Messages[0].Role != "assistant" || graph.Messages[0].Content[0] != "Generated launch copy." {
		t.Fatalf("unexpected graph messages: %#v", graph.Messages)
	}
}

type copilotRouteStore struct {
	threads         []copilot.ThreadSummary
	messages        []copilot.Message
	threadOrgID     string
	messageOrgID    string
	messageThreadID string
}

func (s *copilotRouteStore) Threads(_ context.Context, orgID string) ([]copilot.ThreadSummary, error) {
	s.threadOrgID = orgID
	return s.threads, nil
}

func (s *copilotRouteStore) Messages(_ context.Context, orgID string, threadID string) ([]copilot.Message, error) {
	s.messageOrgID = orgID
	s.messageThreadID = threadID
	return s.messages, nil
}

type copilotRouteCompleter struct {
	response string
}

func (c *copilotRouteCompleter) Complete(_ context.Context, _ copilot.RuntimeCompletionRequest) (string, error) {
	return c.response, nil
}

func copilotRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *copilot.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterCopilotRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func copilotRouteResolver(secret string) *account.ContextResolver {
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
				{
					ID:     "org_1",
					Name:   "Acme",
					APIKey: "api-key",
					Users:  []account.OrganizationUser{{Role: "ADMIN", UserID: "user_1"}},
					Subscription: &account.Subscription{
						SubscriptionTier: "PRO",
						TotalChannels:    30,
					},
				},
			},
		},
	})
}
