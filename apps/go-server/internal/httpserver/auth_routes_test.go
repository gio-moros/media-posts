package httpserver

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/email"
)

func TestAuthCanRegisterRouteReturnsCurrentJSONShape(t *testing.T) {
	store := &authRouteStore{organizationCount: 1}
	service := account.NewService(account.Config{DisableRegistration: true, JWTSecret: "postiz-secret"}, store)
	handler := authRoutesTestHandler(config.Config{}, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/auth/can-register", nil)

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["register"] {
		t.Fatal("expected register=false when local registration is disabled and org exists")
	}
}

func TestAuthLoginRouteSetsReloadAndAuthCookie(t *testing.T) {
	hash, err := authcompat.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	store := &authRouteStore{
		users: map[string]account.User{
			"user@example.com": {
				ID:           "user_1",
				Email:        "user@example.com",
				PasswordHash: hash,
				ProviderName: account.ProviderLocal,
				Activated:    true,
			},
		},
	}
	cfg := config.Config{
		FrontendURL: "https://app.postiz.example",
		JWTSecret:   "postiz-secret",
		NotSecured:  true,
	}
	service := account.NewService(account.Config{JWTSecret: cfg.JWTSecret}, store)
	handler := authRoutesTestHandler(cfg, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{
		"provider": "LOCAL",
		"email": "user@example.com",
		"password": "password123"
	}`))

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("reload") != "true" {
		t.Fatalf("expected reload=true header")
	}
	if response.Header().Get("auth") == "" {
		t.Fatalf("expected auth response header in NOT_SECURED mode")
	}

	cookie := findCookie(response.Result().Cookies(), "auth")
	if cookie == nil {
		t.Fatal("expected auth cookie")
	}
	if !strings.Contains(response.Header().Get("Set-Cookie"), "Domain=.postiz.example") {
		t.Fatalf("expected raw cookie domain .postiz.example, got %q", response.Header().Get("Set-Cookie"))
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["login"] {
		t.Fatal("expected login=true response")
	}
}

func TestAuthRegisterRouteSetsOnboardingAuthAndShowOrg(t *testing.T) {
	store := &authRouteStore{}
	cfg := config.Config{
		FrontendURL: "https://app.postiz.example",
		JWTSecret:   "postiz-secret",
		NotSecured:  true,
	}
	service := account.NewService(account.Config{JWTSecret: cfg.JWTSecret}, store)
	handler := authRoutesTestHandler(cfg, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(`{
		"provider": "LOCAL",
		"email": "USER@example.com",
		"password": "password123",
		"company": "Acme"
	}`))
	request.Header.Set("User-Agent", "test-agent")

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("onboarding") != "true" {
		t.Fatalf("expected onboarding=true header")
	}
	if response.Header().Get("auth") == "" {
		t.Fatalf("expected auth response header in NOT_SECURED mode")
	}
	if response.Header().Get("showorg") != "org_1" {
		t.Fatalf("expected showorg response header org_1, got %q", response.Header().Get("showorg"))
	}
	if store.created.Email != "user@example.com" {
		t.Fatalf("expected lowercase email, got %q", store.created.Email)
	}
	if store.created.UserAgent != "test-agent" {
		t.Fatalf("expected user agent to be forwarded, got %q", store.created.UserAgent)
	}

	if findCookie(response.Result().Cookies(), "auth") == nil {
		t.Fatal("expected auth cookie")
	}
	showOrgCookie := findCookie(response.Result().Cookies(), "showorg")
	if showOrgCookie == nil {
		t.Fatal("expected showorg cookie")
	}
	if showOrgCookie.Value != "org_1" {
		t.Fatalf("expected showorg cookie org_1, got %q", showOrgCookie.Value)
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["register"] {
		t.Fatal("expected register=true response")
	}
}

func TestAuthRegisterRouteReturnsActivationResponseWhenEmailProviderIsConfigured(t *testing.T) {
	store := &authRouteStore{}
	sender := &authRouteEmailSender{hasProvider: true}
	cfg := config.Config{JWTSecret: "postiz-secret", FrontendURL: "https://app.local"}
	service := account.NewService(account.Config{
		JWTSecret:        cfg.JWTSecret,
		FrontendURL:      cfg.FrontendURL,
		HasEmailProvider: true,
		EmailSender:      sender,
	}, store)
	handler := authRoutesTestHandler(cfg, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(`{
		"provider": "LOCAL",
		"email": "user@example.com",
		"password": "password123",
		"company": "Acme"
	}`))

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("activate") != "true" {
		t.Fatalf("expected activate=true header")
	}
	if findCookie(response.Result().Cookies(), "auth") != nil {
		t.Fatal("did not expect auth cookie when activation is required")
	}
	if len(sender.messages) != 1 {
		t.Fatalf("expected one activation email, got %d", len(sender.messages))
	}
	if !strings.Contains(sender.messages[0].HTML, "https://app.local/auth/activate/") {
		t.Fatalf("expected activation link in email, got %q", sender.messages[0].HTML)
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["activate"] {
		t.Fatal("expected activate=true response")
	}
}

func TestAuthLoginRouteReturnsBadRequestTextForInvalidCredentials(t *testing.T) {
	service := account.NewService(account.Config{JWTSecret: "postiz-secret"}, &authRouteStore{})
	handler := authRoutesTestHandler(config.Config{JWTSecret: "postiz-secret"}, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{
		"provider": "LOCAL",
		"email": "missing@example.com",
		"password": "password123"
	}`))

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, response.Code)
	}
	if response.Body.String() != "Invalid user name or password\n" {
		t.Fatalf("expected Nest-compatible error text, got %q", response.Body.String())
	}
}

func TestAuthForgotRoutesReturnCurrentJSONShapes(t *testing.T) {
	service := account.NewService(account.Config{JWTSecret: "postiz-secret"}, &authRouteStore{})
	handler := authRoutesTestHandler(config.Config{JWTSecret: "postiz-secret"}, service)

	for _, tc := range []struct {
		name string
		path string
		body string
		want string
	}{
		{name: "forgot missing user", path: "/auth/forgot", body: `{"email":"user@example.com"}`, want: `{"forgot":true}` + "\n"},
		{name: "forgot-return invalid", path: "/auth/forgot-return", body: `{"token":"reset","password":"new-password","repeatPassword":"new-password"}`, want: `{"reset":false}` + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))

			handler.ServeHTTP(response, request)

			if response.Code != http.StatusOK {
				t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
			}
			if response.Body.String() != tc.want {
				t.Fatalf("expected body %q, got %q", tc.want, response.Body.String())
			}
		})
	}
}

func TestAuthForgotRouteSendsResetEmailForLocalUser(t *testing.T) {
	sender := &authRouteEmailSender{hasProvider: true}
	store := &authRouteStore{
		users: map[string]account.User{
			"user@example.com": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderLocal,
				Activated:    true,
			},
		},
	}
	cfg := config.Config{JWTSecret: "postiz-secret", FrontendURL: "https://app.local"}
	service := account.NewService(account.Config{
		JWTSecret:   cfg.JWTSecret,
		FrontendURL: cfg.FrontendURL,
		EmailSender: sender,
	}, store)
	handler := authRoutesTestHandler(cfg, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/forgot", strings.NewReader(`{"email":"USER@example.com"}`))
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Body.String() != `{"forgot":true}`+"\n" {
		t.Fatalf("unexpected body %q", response.Body.String())
	}
	if len(sender.messages) != 1 {
		t.Fatalf("expected one reset email, got %d", len(sender.messages))
	}
	if sender.messages[0].To != "user@example.com" ||
		sender.messages[0].Subject != "Reset your password" ||
		!strings.Contains(sender.messages[0].HTML, "https://app.local/auth/forgot/") {
		t.Fatalf("unexpected reset message: %#v", sender.messages[0])
	}
}

func TestAuthForgotReturnRouteResetsPasswordForValidToken(t *testing.T) {
	store := &authRouteStore{}
	cfg := config.Config{JWTSecret: "postiz-secret"}
	service := account.NewService(account.Config{JWTSecret: cfg.JWTSecret}, store)
	handler := authRoutesTestHandler(cfg, service)
	token, err := authcompat.SignJWT(map[string]any{
		"id":      "user_1",
		"expires": time.Now().Add(20 * time.Minute).Format("2006-01-02 15:04:05"),
	}, cfg.JWTSecret)
	if err != nil {
		t.Fatalf("sign reset jwt: %v", err)
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/forgot-return", strings.NewReader(`{"token":"`+token+`","password":"new-password","repeatPassword":"new-password"}`))
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.updatedPasswordUserID != "user_1" {
		t.Fatalf("expected updated password user user_1, got %q", store.updatedPasswordUserID)
	}
	if !authcompat.ComparePassword("new-password", store.updatedPasswordHash) {
		t.Fatal("expected password hash to match new password")
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["reset"] {
		t.Fatal("expected reset=true response")
	}
}

func TestAuthOAuthMobileCallbackRedirectsToConfiguredScheme(t *testing.T) {
	service := account.NewService(account.Config{JWTSecret: "postiz-secret"}, &authRouteStore{})
	handler := authRoutesTestHandler(config.Config{JWTSecret: "postiz-secret", MobileAppScheme: "postiz-dev://auth/callback"}, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/auth/oauth-mobile-callback?code=code_1&state=state_1", nil)

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusFound {
		t.Fatalf("expected status %d, got %d", http.StatusFound, response.Code)
	}
	if location := response.Header().Get("Location"); location != "postiz-dev://auth/callback?code=code_1&state=state_1" {
		t.Fatalf("unexpected redirect location %q", location)
	}
}

func TestAuthActivateRouteSetsOnboardingAndAuthCookie(t *testing.T) {
	store := &authRouteStore{
		users: map[string]account.User{
			"user@example.com": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderLocal,
				Activated:    false,
			},
		},
	}
	cfg := config.Config{
		FrontendURL: "https://app.postiz.example",
		JWTSecret:   "postiz-secret",
		NotSecured:  true,
	}
	service := account.NewService(account.Config{JWTSecret: cfg.JWTSecret}, store)
	handler := authRoutesTestHandler(cfg, service)
	code, err := authcompat.SignJWT(map[string]any{
		"id":        "user_1",
		"email":     "user@example.com",
		"activated": false,
	}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign activation jwt: %v", err)
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/activate", strings.NewReader(`{"code":"`+code+`"}`))
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("onboarding") != "true" {
		t.Fatalf("expected onboarding=true header")
	}
	authHeader := response.Header().Get("auth")
	if authHeader == "" {
		t.Fatalf("expected auth response header in NOT_SECURED mode")
	}
	if store.activatedUserID != "user_1" {
		t.Fatalf("expected activated user user_1, got %q", store.activatedUserID)
	}
	if findCookie(response.Result().Cookies(), "auth") == nil {
		t.Fatal("expected auth cookie")
	}

	claims, err := authcompat.VerifyJWT(authHeader, "postiz-secret")
	if err != nil {
		t.Fatalf("verify auth header: %v", err)
	}
	if claims["activated"] != true {
		t.Fatalf("expected activated claim true, got %#v", claims["activated"])
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["can"] {
		t.Fatal("expected can=true response")
	}
}

func TestAuthActivationFallbacksReturnCurrentJSONShapes(t *testing.T) {
	service := account.NewService(account.Config{JWTSecret: "postiz-secret"}, &authRouteStore{})
	handler := authRoutesTestHandler(config.Config{JWTSecret: "postiz-secret"}, service)

	activate := httptest.NewRecorder()
	activateRequest := httptest.NewRequest(http.MethodPost, "/auth/activate", strings.NewReader(`{"code":"activation"}`))
	handler.ServeHTTP(activate, activateRequest)
	if activate.Code != http.StatusOK {
		t.Fatalf("activate: expected status %d, got %d with body %q", http.StatusOK, activate.Code, activate.Body.String())
	}
	if activate.Body.String() != `{"can":false}`+"\n" {
		t.Fatalf("activate: unexpected body %q", activate.Body.String())
	}

	resend := httptest.NewRecorder()
	resendRequest := httptest.NewRequest(http.MethodPost, "/auth/resend-activation", strings.NewReader(`{"email":"user@example.com"}`))
	handler.ServeHTTP(resend, resendRequest)
	if resend.Code != http.StatusOK {
		t.Fatalf("resend: expected status %d, got %d with body %q", http.StatusOK, resend.Code, resend.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(resend.Body).Decode(&body); err != nil {
		t.Fatalf("resend decode: %v", err)
	}
	if body["success"] != false || body["message"] == "" {
		t.Fatalf("resend: unexpected body %#v", body)
	}
}

func TestAuthResendActivationRouteSendsActivationEmail(t *testing.T) {
	sender := &authRouteEmailSender{hasProvider: true}
	store := &authRouteStore{
		users: map[string]account.User{
			"user@example.com": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderLocal,
				Activated:    false,
			},
		},
	}
	cfg := config.Config{JWTSecret: "postiz-secret", FrontendURL: "https://app.local"}
	service := account.NewService(account.Config{
		JWTSecret:   cfg.JWTSecret,
		FrontendURL: cfg.FrontendURL,
		EmailSender: sender,
	}, store)
	handler := authRoutesTestHandler(cfg, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/resend-activation", strings.NewReader(`{"email":"USER@example.com"}`))
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Body.String() != `{"success":true}`+"\n" {
		t.Fatalf("unexpected body %q", response.Body.String())
	}
	if len(sender.messages) != 1 {
		t.Fatalf("expected one activation email, got %d", len(sender.messages))
	}
	if sender.messages[0].To != "user@example.com" ||
		sender.messages[0].Subject != "Activate your account" ||
		!strings.Contains(sender.messages[0].HTML, "https://app.local/auth/activate/") {
		t.Fatalf("unexpected activation message: %#v", sender.messages[0])
	}
}

func TestAuthOAuthProviderLinkRoutesReturnProviderURLs(t *testing.T) {
	service := account.NewService(account.Config{JWTSecret: "postiz-secret"}, &authRouteStore{})
	handler := authRoutesTestHandler(config.Config{
		FrontendURL:         "https://app.local",
		JWTSecret:           "postiz-secret",
		GitHubClientID:      "github-client",
		YouTubeClientID:     "youtube-client",
		PostizOAuthAuthURL:  "https://idp.example/authorize",
		PostizOAuthClientID: "generic-client",
		PostizOAuthSecret:   "generic-secret",
		PostizOAuthTokenURL: "https://idp.example/token",
		PostizOAuthUserURL:  "https://idp.example/userinfo",
	}, service)

	github := httptest.NewRecorder()
	githubRequest := httptest.NewRequest(http.MethodGet, "/auth/oauth/GITHUB", nil)
	handler.ServeHTTP(github, githubRequest)
	if github.Code != http.StatusOK {
		t.Fatalf("github: expected status %d, got %d with body %q", http.StatusOK, github.Code, github.Body.String())
	}
	githubURL := mustParseURL(t, strings.TrimSpace(github.Body.String()))
	if githubURL.Host != "github.com" {
		t.Fatalf("github: expected github.com host, got %q", githubURL.Host)
	}
	if githubURL.Query().Get("client_id") != "github-client" ||
		githubURL.Query().Get("scope") != "user:email" ||
		githubURL.Query().Get("redirect_uri") != "https://app.local/settings" {
		t.Fatalf("github: unexpected query %s", githubURL.RawQuery)
	}

	google := httptest.NewRecorder()
	googleRequest := httptest.NewRequest(http.MethodGet, "/auth/oauth/GOOGLE?redirect_uri=https%3A%2F%2Fapp.local%2Foauth-callback", nil)
	handler.ServeHTTP(google, googleRequest)
	if google.Code != http.StatusOK {
		t.Fatalf("google: expected status %d, got %d with body %q", http.StatusOK, google.Code, google.Body.String())
	}
	googleURL := mustParseURL(t, strings.TrimSpace(google.Body.String()))
	if googleURL.Host != "accounts.google.com" {
		t.Fatalf("google: expected accounts.google.com host, got %q", googleURL.Host)
	}
	if googleURL.Query().Get("client_id") != "youtube-client" ||
		googleURL.Query().Get("redirect_uri") != "https://app.local/oauth-callback" ||
		googleURL.Query().Get("access_type") != "online" ||
		googleURL.Query().Get("prompt") != "consent" ||
		googleURL.Query().Get("state") != "login" ||
		googleURL.Query().Get("response_type") != "code" ||
		!strings.Contains(googleURL.Query().Get("scope"), "userinfo.email") {
		t.Fatalf("google: unexpected query %s", googleURL.RawQuery)
	}

	generic := httptest.NewRecorder()
	genericRequest := httptest.NewRequest(http.MethodGet, "/auth/oauth/GENERIC", nil)
	handler.ServeHTTP(generic, genericRequest)
	if generic.Code != http.StatusOK {
		t.Fatalf("generic: expected status %d, got %d with body %q", http.StatusOK, generic.Code, generic.Body.String())
	}
	genericURL := mustParseURL(t, strings.TrimSpace(generic.Body.String()))
	if genericURL.Host != "idp.example" ||
		genericURL.Query().Get("client_id") != "generic-client" ||
		genericURL.Query().Get("scope") != "openid profile email" ||
		genericURL.Query().Get("response_type") != "code" ||
		genericURL.Query().Get("redirect_uri") != "https://app.local/settings" {
		t.Fatalf("generic: unexpected link %q", generic.Body.String())
	}

	wallet := httptest.NewRecorder()
	walletRequest := httptest.NewRequest(http.MethodGet, "/auth/oauth/WALLET?publicKey=wallet_1", nil)
	handler.ServeHTTP(wallet, walletRequest)
	if wallet.Code != http.StatusOK {
		t.Fatalf("wallet: expected status %d, got %d with body %q", http.StatusOK, wallet.Code, wallet.Body.String())
	}
	if challenge := strings.TrimSpace(wallet.Body.String()); len(challenge) != 64 {
		t.Fatalf("wallet: expected 32-byte hex challenge, got %q", challenge)
	}

	farcaster := httptest.NewRecorder()
	farcasterRequest := httptest.NewRequest(http.MethodGet, "/auth/oauth/FARCASTER", nil)
	handler.ServeHTTP(farcaster, farcasterRequest)
	if farcaster.Code != http.StatusOK {
		t.Fatalf("farcaster: expected status %d, got %d with body %q", http.StatusOK, farcaster.Code, farcaster.Body.String())
	}
	if farcaster.Body.String() != "" {
		t.Fatalf("farcaster: expected empty link, got %q", farcaster.Body.String())
	}
}

func TestAuthWalletOAuthExistsAndRegisterFlow(t *testing.T) {
	store := &authRouteStore{}
	service := account.NewService(account.Config{JWTSecret: "postiz-secret"}, store)
	handler := authRoutesTestHandler(config.Config{
		FrontendURL: "https://app.postiz.example",
		JWTSecret:   "postiz-secret",
		NotSecured:  true,
	}, service)
	publicKey, privateKey := newRouteWalletIdentity(t)

	link := httptest.NewRecorder()
	linkRequest := httptest.NewRequest(http.MethodGet, "/auth/oauth/WALLET?publicKey="+url.QueryEscape(publicKey), nil)
	handler.ServeHTTP(link, linkRequest)
	if link.Code != http.StatusOK {
		t.Fatalf("link: expected status %d, got %d with body %q", http.StatusOK, link.Code, link.Body.String())
	}
	challenge := strings.TrimSpace(link.Body.String())
	if len(challenge) != 64 {
		t.Fatalf("link: expected 32-byte hex challenge, got %q", challenge)
	}

	providerToken := signedRouteWalletProviderToken(t, publicKey, privateKey, challenge)
	existsBody, err := json.Marshal(map[string]string{"code": providerToken})
	if err != nil {
		t.Fatalf("marshal exists body: %v", err)
	}
	exists := httptest.NewRecorder()
	existsRequest := httptest.NewRequest(http.MethodPost, "/auth/oauth/WALLET/exists", strings.NewReader(string(existsBody)))
	handler.ServeHTTP(exists, existsRequest)
	if exists.Code != http.StatusOK {
		t.Fatalf("exists: expected status %d, got %d with body %q", http.StatusOK, exists.Code, exists.Body.String())
	}
	var existsResponse map[string]string
	if err := json.NewDecoder(exists.Body).Decode(&existsResponse); err != nil {
		t.Fatalf("decode exists body: %v", err)
	}
	if existsResponse["token"] != providerToken {
		t.Fatalf("expected wallet token response, got %#v", existsResponse)
	}

	registerBody, err := json.Marshal(map[string]string{
		"provider":      account.ProviderWallet,
		"providerToken": providerToken,
		"company":       "Acme",
	})
	if err != nil {
		t.Fatalf("marshal register body: %v", err)
	}
	register := httptest.NewRecorder()
	registerRequest := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(string(registerBody)))
	registerRequest.Header.Set("User-Agent", "test-agent")
	handler.ServeHTTP(register, registerRequest)
	if register.Code != http.StatusOK {
		t.Fatalf("register: expected status %d, got %d with body %q", http.StatusOK, register.Code, register.Body.String())
	}
	expectedID := "wallet_" + publicKey
	expectedEmail := strings.ToLower(expectedID)
	if store.createdProvider.Provider != account.ProviderWallet ||
		store.createdProvider.ProviderID != expectedID ||
		store.createdProvider.Email != expectedEmail ||
		store.createdProvider.Company != "Acme" ||
		store.createdProvider.UserAgent != "test-agent" {
		t.Fatalf("unexpected wallet provider create payload: %#v", store.createdProvider)
	}
	if register.Header().Get("onboarding") != "true" ||
		register.Header().Get("auth") == "" ||
		register.Header().Get("showorg") != "org_1" {
		t.Fatalf("expected onboarding/auth/showorg headers, got onboarding=%q auth=%q showorg=%q", register.Header().Get("onboarding"), register.Header().Get("auth"), register.Header().Get("showorg"))
	}
}

func TestAuthFarcasterOAuthExistsAndRegisterFlow(t *testing.T) {
	store := &authRouteStore{}
	providerServer := newAuthRouteFarcasterOAuthServer(t, "approved", 12345)
	defer providerServer.Close()
	service := account.NewService(account.Config{
		JWTSecret:        "postiz-secret",
		NeynarSecretKey:  "neynar-secret",
		NeynarAPIBaseURL: providerServer.URL,
	}, store)
	handler := authRoutesTestHandler(config.Config{
		FrontendURL: "https://app.postiz.example",
		JWTSecret:   "postiz-secret",
		NotSecured:  true,
	}, service)

	code := routeFarcasterCode(t, "signer_1")
	existsBody, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		t.Fatalf("marshal exists body: %v", err)
	}
	exists := httptest.NewRecorder()
	existsRequest := httptest.NewRequest(http.MethodPost, "/auth/oauth/FARCASTER/exists", strings.NewReader(string(existsBody)))
	handler.ServeHTTP(exists, existsRequest)
	if exists.Code != http.StatusOK {
		t.Fatalf("exists: expected status %d, got %d with body %q", http.StatusOK, exists.Code, exists.Body.String())
	}
	var existsResponse map[string]string
	if err := json.NewDecoder(exists.Body).Decode(&existsResponse); err != nil {
		t.Fatalf("decode exists body: %v", err)
	}
	if existsResponse["token"] != "signer_1" {
		t.Fatalf("expected Farcaster signer token response, got %#v", existsResponse)
	}

	registerBody, err := json.Marshal(map[string]string{
		"provider":      account.ProviderFarcaster,
		"providerToken": "signer_1",
		"company":       "Acme",
	})
	if err != nil {
		t.Fatalf("marshal register body: %v", err)
	}
	register := httptest.NewRecorder()
	registerRequest := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(string(registerBody)))
	registerRequest.Header.Set("User-Agent", "test-agent")
	handler.ServeHTTP(register, registerRequest)
	if register.Code != http.StatusOK {
		t.Fatalf("register: expected status %d, got %d with body %q", http.StatusOK, register.Code, register.Body.String())
	}
	if store.createdProvider.Provider != account.ProviderFarcaster ||
		store.createdProvider.ProviderID != "farcaster_12345" ||
		store.createdProvider.Email != "farcaster_12345" ||
		store.createdProvider.Company != "Acme" ||
		store.createdProvider.UserAgent != "test-agent" {
		t.Fatalf("unexpected Farcaster provider create payload: %#v", store.createdProvider)
	}
	if register.Header().Get("onboarding") != "true" ||
		register.Header().Get("auth") == "" ||
		register.Header().Get("showorg") != "org_1" {
		t.Fatalf("expected onboarding/auth/showorg headers, got onboarding=%q auth=%q showorg=%q", register.Header().Get("onboarding"), register.Header().Get("auth"), register.Header().Get("showorg"))
	}
}

func TestAuthGitHubOAuthExistsReturnsTokenForNewProviderUser(t *testing.T) {
	service := account.NewService(account.Config{
		JWTSecret:          "postiz-secret",
		FrontendURL:        "https://app.local",
		GitHubClientID:     "github-client",
		GitHubClientSecret: "github-secret",
		HTTPClient: routeHTTPClientFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://github.com/login/oauth/access_token":
				return routeJSONResponse(http.StatusOK, `{"access_token":"gh_access"}`), nil
			case "https://api.github.com/user":
				return routeJSONResponse(http.StatusOK, `{"id":"github_1"}`), nil
			case "https://api.github.com/user/emails":
				return routeJSONResponse(http.StatusOK, `[{"email":"USER@example.com"}]`), nil
			default:
				t.Fatalf("unexpected GitHub request %s", req.URL.String())
				return nil, nil
			}
		}),
	}, &authRouteStore{})
	handler := authRoutesTestHandler(config.Config{JWTSecret: "postiz-secret"}, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/oauth/GITHUB/exists", strings.NewReader(`{"code":"oauth-code"}`))
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]string
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["token"] != "gh_access" {
		t.Fatalf("expected GitHub token, got %#v", body)
	}
}

func TestAuthGoogleOAuthExistsLogsInExistingProviderUser(t *testing.T) {
	store := &authRouteStore{
		providerUsers: map[string]account.User{
			authRouteProviderUserKey(account.ProviderGoogle, "google_1"): {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderGoogle,
				ProviderID:   "google_1",
				Activated:    true,
			},
		},
	}
	service := account.NewService(account.Config{
		JWTSecret:           "postiz-secret",
		FrontendURL:         "https://app.local",
		YouTubeClientID:     "youtube-client",
		YouTubeClientSecret: "youtube-secret",
		HTTPClient: routeHTTPClientFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://oauth2.googleapis.com/token":
				return routeJSONResponse(http.StatusOK, `{"access_token":"google_access"}`), nil
			case "https://www.googleapis.com/oauth2/v2/userinfo":
				return routeJSONResponse(http.StatusOK, `{"id":"google_1","email":"USER@example.com"}`), nil
			default:
				t.Fatalf("unexpected Google request %s", req.URL.String())
				return nil, nil
			}
		}),
	}, store)
	handler := authRoutesTestHandler(config.Config{FrontendURL: "https://app.postiz.example", JWTSecret: "postiz-secret", NotSecured: true}, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/oauth/GOOGLE/exists", strings.NewReader(`{"code":"oauth-code","redirect_uri":"https://app.local/oauth-callback"}`))
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("reload") != "true" || response.Header().Get("auth") == "" {
		t.Fatalf("expected reload and auth headers, got reload=%q auth=%q", response.Header().Get("reload"), response.Header().Get("auth"))
	}
	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["login"] {
		t.Fatalf("expected login body, got %#v", body)
	}
}

func TestAuthGenericOAuthExistsReturnsTokenForNewProviderUser(t *testing.T) {
	store := &authRouteStore{}
	providerServer := newAuthRouteGenericOAuthServer(t)
	defer providerServer.Close()
	cfg := config.Config{FrontendURL: "https://app.local", JWTSecret: "postiz-secret"}
	service := account.NewService(genericOAuthAccountConfig(providerServer.URL), store)
	handler := authRoutesTestHandler(cfg, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/oauth/GENERIC/exists", strings.NewReader(`{"code":"oauth-code"}`))
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]string
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["token"] != "access_1" {
		t.Fatalf("expected token access_1, got %#v", body)
	}
}

func TestAuthGenericOAuthExistsLogsInExistingProviderUser(t *testing.T) {
	store := &authRouteStore{
		providerUsers: map[string]account.User{
			authRouteProviderUserKey(account.ProviderGeneric, "generic_1"): {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderGeneric,
				ProviderID:   "generic_1",
				Activated:    true,
			},
		},
	}
	providerServer := newAuthRouteGenericOAuthServer(t)
	defer providerServer.Close()
	cfg := config.Config{FrontendURL: "https://app.postiz.example", JWTSecret: "postiz-secret", NotSecured: true}
	service := account.NewService(genericOAuthAccountConfig(providerServer.URL), store)
	handler := authRoutesTestHandler(cfg, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/oauth/GENERIC/exists", strings.NewReader(`{"code":"oauth-code"}`))
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("reload") != "true" {
		t.Fatal("expected reload=true header")
	}
	if response.Header().Get("auth") == "" {
		t.Fatal("expected auth header in NOT_SECURED mode")
	}
	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["login"] {
		t.Fatalf("expected login body, got %#v", body)
	}
}

func TestAuthRegisterRouteCreatesGenericProviderUser(t *testing.T) {
	store := &authRouteStore{}
	providerServer := newAuthRouteGenericOAuthServer(t)
	defer providerServer.Close()
	cfg := config.Config{FrontendURL: "https://app.postiz.example", JWTSecret: "postiz-secret", NotSecured: true}
	service := account.NewService(genericOAuthAccountConfig(providerServer.URL), store)
	handler := authRoutesTestHandler(cfg, service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(`{
		"provider": "GENERIC",
		"providerToken": "access_1",
		"company": "Acme"
	}`))
	request.Header.Set("User-Agent", "test-agent")
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if response.Header().Get("onboarding") != "true" {
		t.Fatal("expected onboarding=true header")
	}
	if response.Header().Get("auth") == "" {
		t.Fatal("expected auth header in NOT_SECURED mode")
	}
	if response.Header().Get("showorg") != "org_1" {
		t.Fatalf("expected showorg org_1, got %q", response.Header().Get("showorg"))
	}
	if store.createdProvider.Provider != account.ProviderGeneric ||
		store.createdProvider.ProviderID != "generic_1" ||
		store.createdProvider.Email != "user@example.com" ||
		store.createdProvider.Company != "Acme" ||
		store.createdProvider.UserAgent != "test-agent" {
		t.Fatalf("unexpected provider create payload: %#v", store.createdProvider)
	}
	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["register"] {
		t.Fatalf("expected register body, got %#v", body)
	}
}

func mustParseURL(t *testing.T, value string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(value)
	if err != nil {
		t.Fatalf("parse url %q: %v", value, err)
	}
	return parsed
}

func authRoutesTestHandler(cfg config.Config, service *account.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterAuthRoutes(mux, cfg, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

type authRouteStore struct {
	organizationCount     int
	users                 map[string]account.User
	providerUsers         map[string]account.User
	created               account.CreateLocalOrgUser
	createdProvider       account.CreateProviderOrgUser
	activatedUserID       string
	updatedPasswordUserID string
	updatedPasswordHash   string
}

type authRouteEmailSender struct {
	messages    []email.Message
	hasProvider bool
}

func (s *authRouteEmailSender) SendEmail(_ context.Context, message email.Message) error {
	s.messages = append(s.messages, message)
	return nil
}

func (s *authRouteEmailSender) HasProvider() bool {
	return s.hasProvider
}

func (s *authRouteStore) OrganizationCount(_ context.Context) (int, error) {
	return s.organizationCount, nil
}

func (s *authRouteStore) FindLocalUserByEmail(_ context.Context, email string) (*account.User, error) {
	user, ok := s.users[email]
	if !ok {
		return nil, nil
	}
	return &user, nil
}

func (s *authRouteStore) FindProviderUserByProviderID(_ context.Context, providerID string, provider string) (*account.User, error) {
	user, ok := s.providerUsers[authRouteProviderUserKey(provider, providerID)]
	if !ok {
		return nil, nil
	}
	return &user, nil
}

func (s *authRouteStore) ActivateUser(_ context.Context, id string) error {
	s.activatedUserID = id
	for email, user := range s.users {
		if user.ID == id {
			user.Activated = true
			s.users[email] = user
			break
		}
	}
	return nil
}

func (s *authRouteStore) UpdateLocalUserPassword(_ context.Context, id string, password string) (bool, error) {
	hash, err := authcompat.HashPassword(password)
	if err != nil {
		return false, err
	}
	s.updatedPasswordUserID = id
	s.updatedPasswordHash = hash
	return true, nil
}

func (s *authRouteStore) CreateLocalOrganizationAndUser(_ context.Context, create account.CreateLocalOrgUser) (account.CreatedOrgUser, error) {
	s.created = create
	return account.CreatedOrgUser{
		OrganizationID: "org_1",
		User: account.User{
			ID:           "user_1",
			Email:        create.Email,
			ProviderName: account.ProviderLocal,
			Activated:    create.Activated,
		},
	}, nil
}

func (s *authRouteStore) CreateProviderOrganizationAndUser(_ context.Context, create account.CreateProviderOrgUser) (account.CreatedOrgUser, error) {
	s.createdProvider = create
	return account.CreatedOrgUser{
		OrganizationID: "org_1",
		User: account.User{
			ID:           "user_1",
			Email:        create.Email,
			ProviderName: create.Provider,
			ProviderID:   create.ProviderID,
			Activated:    true,
		},
	}, nil
}

func genericOAuthAccountConfig(serverURL string) account.Config {
	return account.Config{
		JWTSecret:           "postiz-secret",
		FrontendURL:         "https://app.local",
		PostizOAuthClientID: "generic-client",
		PostizOAuthSecret:   "generic-secret",
		PostizOAuthTokenURL: serverURL + "/token",
		PostizOAuthUserURL:  serverURL + "/userinfo",
	}
}

func newAuthRouteGenericOAuthServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if r.Method != http.MethodPost {
				t.Fatalf("expected token POST, got %s", r.Method)
			}
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse token form: %v", err)
			}
			if r.Form.Get("grant_type") != "authorization_code" ||
				r.Form.Get("client_id") != "generic-client" ||
				r.Form.Get("client_secret") != "generic-secret" ||
				r.Form.Get("code") != "oauth-code" ||
				r.Form.Get("redirect_uri") != "https://app.local/settings" {
				t.Fatalf("unexpected token form: %#v", r.Form)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"access_1"}`))
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer access_1" {
				t.Fatalf("expected bearer token, got %q", r.Header.Get("Authorization"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"sub":"generic_1","email":"USER@example.com"}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
}

func authRouteProviderUserKey(provider string, providerID string) string {
	return strings.ToUpper(strings.TrimSpace(provider)) + ":" + providerID
}

type routeHTTPClientFunc func(req *http.Request) (*http.Response, error)

func (f routeHTTPClientFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

func routeJSONResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func newRouteWalletIdentity(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate wallet key: %v", err)
	}
	return encodeRouteTestBase58(publicKey), privateKey
}

func signedRouteWalletProviderToken(t *testing.T, publicKey string, privateKey ed25519.PrivateKey, challenge string) string {
	t.Helper()
	signature := ed25519.Sign(privateKey, []byte(challenge))
	payload, err := json.Marshal(map[string]string{
		"publicKey": publicKey,
		"challenge": challenge,
		"signature": hex.EncodeToString(signature),
	})
	if err != nil {
		t.Fatalf("marshal wallet token: %v", err)
	}
	return base64.StdEncoding.EncodeToString(payload)
}

func encodeRouteTestBase58(value []byte) string {
	x := new(big.Int).SetBytes(value)
	radix := big.NewInt(58)
	zero := big.NewInt(0)
	mod := new(big.Int)
	encoded := make([]byte, 0, len(value))
	for x.Cmp(zero) > 0 {
		x.DivMod(x, radix, mod)
		encoded = append(encoded, "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"[mod.Int64()])
	}
	for _, b := range value {
		if b != 0 {
			break
		}
		encoded = append(encoded, '1')
	}
	for left, right := 0, len(encoded)-1; left < right; left, right = left+1, right-1 {
		encoded[left], encoded[right] = encoded[right], encoded[left]
	}
	return string(encoded)
}

func routeFarcasterCode(t *testing.T, signerUUID string) string {
	t.Helper()
	payload, err := json.Marshal(map[string]string{"signer_uuid": signerUUID})
	if err != nil {
		t.Fatalf("marshal Farcaster code: %v", err)
	}
	return base64.StdEncoding.EncodeToString(payload)
}

func newAuthRouteFarcasterOAuthServer(t *testing.T, status string, fid any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/farcaster/signer/" {
			t.Fatalf("unexpected Farcaster path %s", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Fatalf("expected Farcaster signer GET, got %s", r.Method)
		}
		if r.Header.Get("x-api-key") != "neynar-secret" {
			t.Fatalf("expected Neynar x-api-key header, got %q", r.Header.Get("x-api-key"))
		}
		if r.URL.Query().Get("signer_uuid") != "signer_1" {
			t.Fatalf("expected signer_uuid query signer_1, got %q", r.URL.Query().Get("signer_uuid"))
		}

		body := map[string]any{"status": status}
		if fid != nil {
			body["fid"] = fid
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(body); err != nil {
			t.Fatalf("encode Farcaster response: %v", err)
		}
	}))
}
