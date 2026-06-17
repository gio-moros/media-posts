package httpserver

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

func TestHealthReportsDegradedWhenRequiredRuntimeConfigIsMissing(t *testing.T) {
	server := New(config.Config{}, slog.Default())
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	response := httptest.NewRecorder()

	server.routes().ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status %d, got %d", http.StatusServiceUnavailable, response.Code)
	}
}

func TestRootMatchesNestJSRootContract(t *testing.T) {
	server := New(config.Config{}, slog.Default())
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	server.routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}
	if response.Body.String() != "App is running!" {
		t.Fatalf("unexpected root body %q", response.Body.String())
	}
}

func TestQueueMonitorMatchesNestJSMonitorContract(t *testing.T) {
	server := New(config.Config{}, slog.Default())
	request := httptest.NewRequest(http.MethodGet, "/monitor/queue/main", nil)
	response := httptest.NewRecorder()

	server.routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}
	if response.Body.String() != "{\"message\":\"Queue main is healthy.\",\"status\":\"success\"}\n" {
		t.Fatalf("unexpected monitor body %q", response.Body.String())
	}
}
