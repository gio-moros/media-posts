package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

func TestUserSelfReturnsCurrentNoStripeJSONShape(t *testing.T) {
	const secret = "postiz-secret"
	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, secret)
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	store := &userRouteContextStore{
		usersByID: map[string]account.User{
			"user_1": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderLocal,
				Activated:    true,
				IsSuperAdmin: true,
				Name:         "Ada",
				Timezone:     0,
			},
		},
		orgsByUserID: map[string][]account.Organization{
			"user_1": {
				{
					ID:         "org_1",
					Name:       "Acme",
					APIKey:     "api-key",
					IsTrailing: true,
					AllowTrial: true,
					Users:      []account.OrganizationUser{{Role: "SUPERADMIN", UserID: "user_1"}},
				},
			},
		},
	}
	resolver := account.NewContextResolver(account.ContextConfig{JWTSecret: secret}, store)
	handler := userRoutesTestHandler(config.Config{JWTSecret: secret}, resolver)

	request := httptest.NewRequest(http.MethodGet, "/user/self", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}

	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}

	expected := map[string]any{
		"id":            "user_1",
		"email":         "user@example.com",
		"orgId":         "org_1",
		"tier":          "ULTIMATE",
		"role":          "SUPERADMIN",
		"admin":         true,
		"impersonate":   false,
		"isTrailing":    false,
		"allowTrial":    true,
		"publicApi":     "api-key",
		"totalChannels": float64(10000),
		"isLifetime":    false,
	}
	for key, value := range expected {
		if body[key] != value {
			t.Fatalf("expected %s=%#v, got %#v in %#v", key, value, body[key], body)
		}
	}
	if body["streakSince"] != nil {
		t.Fatalf("expected streakSince null, got %#v", body["streakSince"])
	}
	if _, hasPassword := body["password"]; hasPassword {
		t.Fatal("expected /user/self to omit password")
	}
}

func TestUserSelfReturnsUnauthorizedWithoutAuth(t *testing.T) {
	resolver := account.NewContextResolver(account.ContextConfig{JWTSecret: "postiz-secret"}, &userRouteContextStore{})
	handler := userRoutesTestHandler(config.Config{JWTSecret: "postiz-secret"}, resolver)

	request := httptest.NewRequest(http.MethodGet, "/user/self", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, response.Code)
	}
	if response.Header().Get("logout") != "true" {
		t.Fatal("expected logout=true header when auth context is forbidden")
	}
}

func TestUserSSORoutesReturnConfigurationErrors(t *testing.T) {
	const secret = "postiz-secret"
	handler := userRoutesTestHandler(config.Config{JWTSecret: secret}, userRouteResolverWithUser(t, secret, true))
	token := mustUserRouteJWT(t, secret, "user_1")

	for _, tc := range []struct {
		name string
		path string
		want string
	}{
		{name: "chatbase", path: "/user/chatbase-token", want: "Chatbase SSO is not configured\n"},
		{name: "agent media", path: "/user/agent-media-sso", want: "Agent Media SSO is not configured\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, tc.path, nil)
			request.Header.Set("auth", token)

			handler.ServeHTTP(response, request)

			if response.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d", http.StatusBadRequest, response.Code)
			}
			if response.Body.String() != tc.want {
				t.Fatalf("expected body %q, got %q", tc.want, response.Body.String())
			}
		})
	}
}

func TestUserSSORoutesReturnSignedArtifactsWhenConfigured(t *testing.T) {
	const secret = "postiz-secret"
	cfg := config.Config{
		JWTSecret:        secret,
		ChatbaseToken:    "chatbase-secret",
		AgentMediaSSOKey: "agent-media-secret",
	}
	handler := userRoutesTestHandler(cfg, userRouteResolverWithUser(t, secret, true))
	token := mustUserRouteJWT(t, secret, "user_1")

	chatbase := httptest.NewRecorder()
	chatbaseRequest := httptest.NewRequest(http.MethodGet, "/user/chatbase-token", nil)
	chatbaseRequest.Header.Set("auth", token)
	handler.ServeHTTP(chatbase, chatbaseRequest)
	if chatbase.Code != http.StatusOK {
		t.Fatalf("chatbase: expected status %d, got %d with body %q", http.StatusOK, chatbase.Code, chatbase.Body.String())
	}
	var chatbaseBody map[string]string
	if err := json.NewDecoder(chatbase.Body).Decode(&chatbaseBody); err != nil {
		t.Fatalf("chatbase decode: %v", err)
	}
	chatbaseClaims, err := authcompat.VerifyJWT(chatbaseBody["token"], "chatbase-secret")
	if err != nil {
		t.Fatalf("verify chatbase token: %v", err)
	}
	if chatbaseClaims["user_id"] != "org_1" || chatbaseClaims["email"] != "user@example.com" {
		t.Fatalf("unexpected chatbase claims: %#v", chatbaseClaims)
	}

	agent := httptest.NewRecorder()
	agentRequest := httptest.NewRequest(http.MethodGet, "/user/agent-media-sso", nil)
	agentRequest.Header.Set("auth", token)
	handler.ServeHTTP(agent, agentRequest)
	if agent.Code != http.StatusOK {
		t.Fatalf("agent: expected status %d, got %d with body %q", http.StatusOK, agent.Code, agent.Body.String())
	}
	var agentBody map[string]string
	if err := json.NewDecoder(agent.Body).Decode(&agentBody); err != nil {
		t.Fatalf("agent decode: %v", err)
	}
	agentToken := strings.TrimPrefix(agentBody["url"], "https://agent-media.ai/sso/")
	agentClaims, err := authcompat.VerifyJWT(agentToken, "agent-media-secret")
	if err != nil {
		t.Fatalf("verify agent token: %v", err)
	}
	if agentClaims["id"] != "org_1" || agentClaims["displayName"] != "Acme" {
		t.Fatalf("unexpected agent claims: %#v", agentClaims)
	}
}

func TestSetUserImpersonationRouteMatchesAuthorizationAndCookieBehavior(t *testing.T) {
	const secret = "postiz-secret"
	adminHandler := userRoutesTestHandler(config.Config{JWTSecret: secret, FrontendURL: "https://app.postiz.local", NotSecured: true}, userRouteResolverWithUser(t, secret, true))
	adminToken := mustUserRouteJWT(t, secret, "user_1")

	set := httptest.NewRecorder()
	setRequest := httptest.NewRequest(http.MethodPost, "/user/impersonate", strings.NewReader(`{"id":"impersonated_user"}`))
	setRequest.Header.Set("auth", adminToken)
	adminHandler.ServeHTTP(set, setRequest)
	if set.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, set.Code, set.Body.String())
	}
	if set.Header().Get("impersonate") != "impersonated_user" {
		t.Fatalf("expected impersonate response header, got %q", set.Header().Get("impersonate"))
	}
	if cookie := set.Header().Get("Set-Cookie"); !strings.Contains(cookie, "impersonate=impersonated_user") {
		t.Fatalf("expected impersonate cookie, got %q", cookie)
	}

	userHandler := userRoutesTestHandler(config.Config{JWTSecret: secret}, userRouteResolverWithUser(t, secret, false))
	userToken := mustUserRouteJWT(t, secret, "user_1")
	denied := httptest.NewRecorder()
	deniedRequest := httptest.NewRequest(http.MethodPost, "/user/impersonate", strings.NewReader(`{"id":"impersonated_user"}`))
	deniedRequest.Header.Set("auth", userToken)
	userHandler.ServeHTTP(denied, deniedRequest)
	if denied.Code != http.StatusBadRequest {
		t.Fatalf("expected non-admin status %d, got %d", http.StatusBadRequest, denied.Code)
	}
}

func TestUserTrackRouteReturnsTrackCookie(t *testing.T) {
	const secret = "postiz-secret"
	cfg := config.Config{JWTSecret: secret, FrontendURL: "https://app.postiz.local", NotSecured: true}
	handler := userRoutesTestHandler(cfg, userRouteResolverWithUser(t, secret, true))
	token := mustUserRouteJWT(t, secret, "user_1")

	track := httptest.NewRecorder()
	trackRequest := httptest.NewRequest(http.MethodPost, "/user/t", strings.NewReader(`{"tt":"post_created","additional":{"post":"post_1"}}`))
	trackRequest.Header.Set("auth", token)
	handler.ServeHTTP(track, trackRequest)
	if track.Code != http.StatusOK {
		t.Fatalf("track: expected status %d, got %d with body %q", http.StatusOK, track.Code, track.Body.String())
	}
	var trackBody map[string]string
	if err := json.NewDecoder(track.Body).Decode(&trackBody); err != nil {
		t.Fatalf("track decode: %v", err)
	}
	if trackBody["track"] == "" {
		t.Fatalf("expected generated track id, got %#v", trackBody)
	}
	if cookie := track.Header().Get("Set-Cookie"); !strings.Contains(cookie, "track="+trackBody["track"]) {
		t.Fatalf("expected track cookie, got %q", cookie)
	}
}

func userRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver) http.Handler {
	mux := http.NewServeMux()
	RegisterUserRoutes(mux, cfg, resolver)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func userRouteResolverWithUser(t *testing.T, secret string, superAdmin bool) *account.ContextResolver {
	t.Helper()
	store := &userRouteContextStore{
		usersByID: map[string]account.User{
			"user_1": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderLocal,
				Activated:    true,
				IsSuperAdmin: superAdmin,
				Name:         "Ada",
				Timezone:     0,
			},
		},
		orgsByUserID: map[string][]account.Organization{
			"user_1": {
				{
					ID:         "org_1",
					Name:       "Acme",
					APIKey:     "api-key",
					IsTrailing: true,
					AllowTrial: true,
					Users:      []account.OrganizationUser{{Role: "SUPERADMIN", UserID: "user_1"}},
				},
			},
		},
	}
	return account.NewContextResolver(account.ContextConfig{JWTSecret: secret}, store)
}

func mustUserRouteJWT(t *testing.T, secret string, userID string) string {
	t.Helper()
	token, err := authcompat.SignJWT(map[string]any{"id": userID}, secret)
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return token
}

type userRouteContextStore struct {
	usersByID        map[string]account.User
	orgsByUserID     map[string][]account.Organization
	updatedAPIKeyFor string
}

func (s *userRouteContextStore) UserByID(_ context.Context, id string) (*account.User, error) {
	user, ok := s.usersByID[id]
	if !ok {
		return nil, nil
	}
	return &user, nil
}

func (s *userRouteContextStore) OrganizationsByUserID(_ context.Context, userID string) ([]account.Organization, error) {
	return s.orgsByUserID[userID], nil
}

func (s *userRouteContextStore) UpdateOrganizationAPIKey(_ context.Context, orgID string) (string, error) {
	s.updatedAPIKeyFor = orgID
	return "new-api-key", nil
}
