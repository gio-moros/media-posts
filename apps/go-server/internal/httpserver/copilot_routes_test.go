package httpserver

import (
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

func TestCopilotRuntimeRoutesReturnExplicitNotImplemented(t *testing.T) {
	const secret = "postiz-secret"
	handler := copilotRoutesTestHandler(config.Config{JWTSecret: secret}, copilotRouteResolver(secret), copilot.NewService())

	request := httptest.NewRequest(http.MethodPost, "/copilot/agent", strings.NewReader(`{}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNotImplemented {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusNotImplemented, response.Code, response.Body.String())
	}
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
