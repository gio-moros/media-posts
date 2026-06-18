package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

func TestPostizCORSAcceptsFrontendOriginAndCustomHeaders(t *testing.T) {
	cfg := config.Config{
		FrontendURL: "https://app.postiz.example",
		MainURL:     "https://postiz.example",
	}

	request := httptest.NewRequest(http.MethodOptions, "/auth/login", nil)
	request.Header.Set("Origin", "https://app.postiz.example")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	response := httptest.NewRecorder()

	handler := WithPostizCORS(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("preflight request must not call next handler")
	}))

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, response.Code)
	}
	if response.Header().Get("Access-Control-Allow-Origin") != "https://app.postiz.example" {
		t.Fatalf("unexpected allowed origin %q", response.Header().Get("Access-Control-Allow-Origin"))
	}
	if response.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("expected credentials to be allowed")
	}

	allowedHeaders := response.Header().Get("Access-Control-Allow-Headers")
	for _, header := range []string{"Content-Type", "Authorization", "auth", "showorg", "impersonate", "x-copilotkit-runtime-client-gql-version"} {
		if !strings.Contains(allowedHeaders, header) {
			t.Fatalf("expected allowed headers %q to include %q", allowedHeaders, header)
		}
	}

	exposedHeaders := response.Header().Get("Access-Control-Expose-Headers")
	for _, header := range []string{"reload", "onboarding", "activate", "x-copilotkit-runtime-version", "x-copilotkit-runtime-client-gql-version"} {
		if !strings.Contains(exposedHeaders, header) {
			t.Fatalf("expected exposed headers %q to include %q", exposedHeaders, header)
		}
	}
}

func TestPostizCORSExposesNonSecuredHeadersWhenConfigured(t *testing.T) {
	cfg := config.Config{
		FrontendURL: "http://localhost:4200",
		NotSecured:  true,
	}

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Origin", "http://localhost:4200")
	response := httptest.NewRecorder()

	handler := WithPostizCORS(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	handler.ServeHTTP(response, request)

	exposedHeaders := response.Header().Get("Access-Control-Expose-Headers")
	for _, header := range []string{"auth", "showorg", "impersonate"} {
		if !strings.Contains(exposedHeaders, header) {
			t.Fatalf("expected non-secured exposed headers %q to include %q", exposedHeaders, header)
		}
	}
}

func TestPostizCORSRejectsUnknownOrigin(t *testing.T) {
	cfg := config.Config{FrontendURL: "https://app.postiz.example"}

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Origin", "https://evil.example")
	response := httptest.NewRecorder()

	handler := WithPostizCORS(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	handler.ServeHTTP(response, request)

	if response.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("expected unknown origin to be omitted, got %q", response.Header().Get("Access-Control-Allow-Origin"))
	}
}
