package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/enterprise"
)

func TestEnterpriseCreateUserReturnsSafeFailureShapes(t *testing.T) {
	handler := enterpriseRoutesTestHandler()

	invalid := httptest.NewRequest(http.MethodPost, "/enterprise/create-user", strings.NewReader(`{"params":"bad-token"}`))
	invalidResponse := httptest.NewRecorder()
	handler.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusOK {
		t.Fatalf("invalid: expected status %d, got %d with body %q", http.StatusOK, invalidResponse.Code, invalidResponse.Body.String())
	}
	var invalidBody enterprise.CreateUserResponse
	if err := json.NewDecoder(invalidResponse.Body).Decode(&invalidBody); err != nil {
		t.Fatalf("decode invalid: %v", err)
	}
	if invalidBody.Success == nil || *invalidBody.Success {
		t.Fatalf("expected success=false, got %#v", invalidBody)
	}

	params, err := authcompat.SignJWT(map[string]any{"id": "external_1", "name": "Ada", "saasName": "acme", "email": "ada@example.com"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign params: %v", err)
	}
	valid := httptest.NewRequest(http.MethodPost, "/enterprise/create-user", strings.NewReader(`{"params":"`+params+`"}`))
	validResponse := httptest.NewRecorder()
	handler.ServeHTTP(validResponse, valid)
	if validResponse.Code != http.StatusOK {
		t.Fatalf("valid: expected status %d, got %d with body %q", http.StatusOK, validResponse.Code, validResponse.Body.String())
	}
	var validBody enterprise.CreateUserResponse
	if err := json.NewDecoder(validResponse.Body).Decode(&validBody); err != nil {
		t.Fatalf("decode valid: %v", err)
	}
	if validBody.Create == nil || *validBody.Create {
		t.Fatalf("expected create=false fallback, got %#v", validBody)
	}
}

func TestEnterpriseValidHandoffRoutesReturnNotImplemented(t *testing.T) {
	handler := enterpriseRoutesTestHandler()

	urlParams, err := authcompat.SignJWT(map[string]any{"redirectUrl": "https://app.example.com", "apiKey": "api-key", "provider": "mock"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign url params: %v", err)
	}
	urlRequest := httptest.NewRequest(http.MethodPost, "/enterprise/url", strings.NewReader(`{"params":"`+urlParams+`"}`))
	urlResponse := httptest.NewRecorder()
	handler.ServeHTTP(urlResponse, urlRequest)
	if urlResponse.Code != http.StatusNotImplemented {
		t.Fatalf("url: expected status %d, got %d with body %q", http.StatusNotImplemented, urlResponse.Code, urlResponse.Body.String())
	}

	deleteParams, err := authcompat.SignJWT(map[string]any{"apiKey": "api-key", "id": "integration_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign delete params: %v", err)
	}
	deleteRequest := httptest.NewRequest(http.MethodPost, "/enterprise/delete-channel", strings.NewReader(`{"params":"`+deleteParams+`"}`))
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteRequest)
	if deleteResponse.Code != http.StatusNotImplemented {
		t.Fatalf("delete: expected status %d, got %d with body %q", http.StatusNotImplemented, deleteResponse.Code, deleteResponse.Body.String())
	}
}

func enterpriseRoutesTestHandler() http.Handler {
	mux := http.NewServeMux()
	RegisterEnterpriseRoutes(mux, config.Config{JWTSecret: "postiz-secret"})
	return withCommonHeaders(WithPostizCORS(config.Config{}, mux))
}
