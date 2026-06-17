package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

func TestAuthMiddlewareAcceptsAuthHeaderAndStoresClaims(t *testing.T) {
	const secret = "postiz-secret"
	token := mustSignTestJWT(t, secret, map[string]any{"id": "user_1", "email": "user@example.com"})

	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler := WithVerifiedAuth(secret, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := ClaimsFromContext(r.Context())
		if !ok {
			t.Fatal("expected claims in request context")
		}
		if claims.UserID != "user_1" {
			t.Fatalf("expected user id user_1, got %q", claims.UserID)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, response.Code)
	}
}

func TestAuthMiddlewareFallsBackToAuthCookie(t *testing.T) {
	const secret = "postiz-secret"
	token := mustSignTestJWT(t, secret, map[string]any{"id": "user_1"})

	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	request.AddCookie(&http.Cookie{Name: "auth", Value: token})
	response := httptest.NewRecorder()

	handler := WithVerifiedAuth(secret, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := ClaimsFromContext(r.Context())
		if !ok {
			t.Fatal("expected claims in request context")
		}
		if claims.UserID != "user_1" {
			t.Fatalf("expected user id user_1, got %q", claims.UserID)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, response.Code)
	}
}

func TestAuthMiddlewareRejectsMissingAuth(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	response := httptest.NewRecorder()

	handler := WithVerifiedAuth("postiz-secret", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler must not be called without auth")
	}))

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, response.Code)
	}
}

func TestAuthMiddlewareRejectsTokenWithoutUserID(t *testing.T) {
	const secret = "postiz-secret"
	token := mustSignTestJWT(t, secret, map[string]any{"email": "user@example.com"})

	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler := WithVerifiedAuth(secret, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler must not be called without id claim")
	}))

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, response.Code)
	}
}

func mustSignTestJWT(t *testing.T, secret string, payload map[string]any) string {
	t.Helper()

	token, err := authcompat.SignJWT(payload, secret)
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}

	return token
}
