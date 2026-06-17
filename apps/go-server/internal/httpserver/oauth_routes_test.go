package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/oauthapps"
)

func TestOAuthAuthorizeReturnsAppInfoWithoutAuth(t *testing.T) {
	const secret = "postiz-secret"
	description := "Client app"
	store := &oauthAppRouteStore{app: &oauthapps.App{
		ID:          "oauth_app_1",
		Name:        "Client",
		Description: &description,
		RedirectURL: "https://client.local/callback",
		ClientID:    "pca_client",
		Picture:     &oauthapps.Picture{ID: "media_1", Path: "/uploads/client.png"},
	}}
	handler := oauthRoutesTestHandler(config.Config{JWTSecret: secret}, nil, oauthapps.NewService(store, secret))

	request := httptest.NewRequest(http.MethodGet, "/oauth/authorize?client_id=pca_client&response_type=code&state=state_1", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body oauthapps.AuthorizeResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.App.Name != "Client" || body.App.ClientID != "pca_client" || body.App.Picture.Path != "/uploads/client.png" || body.State != "state_1" {
		t.Fatalf("unexpected authorize body: %#v", body)
	}
}

func TestOAuthAuthorizeReturnsFrontendFriendlyInvalidClientError(t *testing.T) {
	const secret = "postiz-secret"
	handler := oauthRoutesTestHandler(config.Config{JWTSecret: secret}, nil, oauthapps.NewService(&oauthAppRouteStore{}, secret))

	request := httptest.NewRequest(http.MethodGet, "/oauth/authorize?client_id=missing&response_type=code", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["message"] != "Invalid client_id" {
		t.Fatalf("unexpected error body: %#v", body)
	}
}

func TestOAuthApproveCreatesCodeRedirectWithAuthContext(t *testing.T) {
	const secret = "postiz-secret"
	store := &oauthAppRouteStore{app: &oauthapps.App{ID: "oauth_app_1", RedirectURL: "https://client.local/callback", ClientID: "pca_client"}}
	handler := oauthRoutesTestHandler(config.Config{JWTSecret: secret}, oauthAppRouteResolver(secret, "ADMIN"), oauthapps.NewService(store, secret))

	request := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(`{"client_id":"pca_client","state":"state_1","action":"approve"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body oauthapps.RedirectResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	redirectURL, err := url.Parse(body.Redirect)
	if err != nil {
		t.Fatalf("parse redirect: %v", err)
	}
	if redirectURL.Query().Get("code") == "" || redirectURL.Query().Get("state") != "state_1" {
		t.Fatalf("unexpected redirect: %q", body.Redirect)
	}
	if store.createdAuthorization.OAuthAppID != "oauth_app_1" || store.createdAuthorization.UserID != "user_1" || store.createdAuthorization.OrganizationID != "org_1" {
		t.Fatalf("unexpected authorization record: %#v", store.createdAuthorization)
	}
}

func TestOAuthTokenExchangesFormEncodedCode(t *testing.T) {
	const secret = "postiz-secret"
	clientSecret := "pcs_secret"
	encryptedSecret, err := authcompat.FixedEncryption(clientSecret, secret)
	if err != nil {
		t.Fatalf("encrypt secret: %v", err)
	}
	expiresAt := time.Now().Add(10 * time.Minute)
	store := &oauthAppRouteStore{
		app: &oauthapps.App{ID: "oauth_app_1", ClientID: "pca_client", EncryptedClientSecret: encryptedSecret},
		authorization: &oauthapps.Authorization{
			ID:             "authorization_1",
			OAuthAppID:     "oauth_app_1",
			OrganizationID: "org_1",
			CodeExpiresAt:  &expiresAt,
		},
		exchangeRecord: oauthapps.TokenExchangeRecord{OrganizationID: "org_1"},
	}
	handler := oauthRoutesTestHandler(config.Config{JWTSecret: secret}, nil, oauthapps.NewService(store, secret))

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", "code_1")
	form.Set("client_id", "pca_client")
	form.Set("client_secret", clientSecret)
	request := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body oauthapps.TokenResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.ID != "org_1" || !strings.HasPrefix(body.AccessToken, "pos_") || body.TokenType != "bearer" {
		t.Fatalf("unexpected token body: %#v", body)
	}
	if store.exchangedAuthorizationID != "authorization_1" || store.exchangedToken == "" {
		t.Fatalf("unexpected exchange store state: %#v", store)
	}
}

func TestOAuthTokenRejectsUnsupportedGrantType(t *testing.T) {
	handler := oauthRoutesTestHandler(config.Config{}, nil, oauthapps.NewService(&oauthAppRouteStore{}, "postiz-secret"))

	request := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(`{"grant_type":"client_credentials"}`))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
	var body map[string]string
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["error"] != "unsupported_grant_type" {
		t.Fatalf("unexpected body: %#v", body)
	}
}

func oauthRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *oauthapps.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterOAuthRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

var _ oauthapps.Store = (*oauthAppRouteStore)(nil)

func (s *oauthAppRouteStore) CreateAuthorization(_ context.Context, req oauthapps.AuthorizationRecord) error {
	s.createdAuthorization = req
	return nil
}

func (s *oauthAppRouteStore) FindByCode(_ context.Context, encryptedCode string) (*oauthapps.Authorization, error) {
	s.findCode = encryptedCode
	return s.authorization, nil
}

func (s *oauthAppRouteStore) ExchangeCodeForToken(_ context.Context, authorizationID string, encryptedToken string) (oauthapps.TokenExchangeRecord, error) {
	s.exchangedAuthorizationID = authorizationID
	s.exchangedToken = encryptedToken
	return s.exchangeRecord, nil
}
