package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/stripehook"
)

func TestStripeRouteAcknowledgesIrrelevantEvents(t *testing.T) {
	handler := stripeRoutesTestHandler()

	request := httptest.NewRequest(http.MethodPost, "/stripe", strings.NewReader(`{"type":"customer.created","data":{"object":{"metadata":{"service":"other"}}}}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body stripehook.Response
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body.OK {
		t.Fatalf("expected ok body, got %#v", body)
	}
}

func TestStripeRouteReturnsNotImplementedForMutationEvents(t *testing.T) {
	handler := stripeRoutesTestHandler()

	request := httptest.NewRequest(http.MethodPost, "/stripe/", strings.NewReader(`{"type":"customer.subscription.created","data":{"object":{"metadata":{"service":"gitroom"}}}}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNotImplemented {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusNotImplemented, response.Code, response.Body.String())
	}
}

func stripeRoutesTestHandler() http.Handler {
	mux := http.NewServeMux()
	RegisterStripeRoutes(mux, stripehook.NewService())
	return withCommonHeaders(WithPostizCORS(config.Config{}, mux))
}
