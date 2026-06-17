package account

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/email"
)

func TestCanRegisterMatchesCurrentDisableRegistrationRules(t *testing.T) {
	ctx := context.Background()

	openStore := &memoryStore{organizationCount: 10}
	openService := NewService(Config{DisableRegistration: false}, openStore)
	can, err := openService.CanRegister(ctx, ProviderLocal)
	if err != nil {
		t.Fatalf("can register: %v", err)
	}
	if !can {
		t.Fatal("expected registration to be allowed when registration is not disabled")
	}

	disabledWithOrg := NewService(Config{DisableRegistration: true}, &memoryStore{organizationCount: 1})
	can, err = disabledWithOrg.CanRegister(ctx, ProviderLocal)
	if err != nil {
		t.Fatalf("can register disabled with org: %v", err)
	}
	if can {
		t.Fatal("expected registration to be disabled once an organization exists")
	}

	disabledEmpty := NewService(Config{DisableRegistration: true}, &memoryStore{organizationCount: 0})
	can, err = disabledEmpty.CanRegister(ctx, ProviderLocal)
	if err != nil {
		t.Fatalf("can register disabled empty: %v", err)
	}
	if !can {
		t.Fatal("expected first organization registration to be allowed")
	}

	genericService := NewService(Config{DisableRegistration: true}, &memoryStore{organizationCount: 1})
	can, err = genericService.CanRegister(ctx, ProviderGeneric)
	if err != nil {
		t.Fatalf("can register generic: %v", err)
	}
	if !can {
		t.Fatal("expected generic provider registration to bypass disabled local registration")
	}
}

func TestRegisterLocalCreatesLowercaseUserAndJWT(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{}
	service := NewService(Config{JWTSecret: "postiz-secret"}, store)

	result, err := service.RegisterLocal(ctx, RegisterLocalRequest{
		Email:     "USER@Example.COM",
		Password:  "password123",
		Company:   "Acme",
		IPAddress: "127.0.0.1",
		UserAgent: "test-agent",
	})
	if err != nil {
		t.Fatalf("register local: %v", err)
	}

	if result.ActivationRequired {
		t.Fatal("did not expect activation when no email provider is configured")
	}
	if result.OrganizationID != "org_1" {
		t.Fatalf("expected organization id org_1, got %q", result.OrganizationID)
	}
	if store.created.Email != "user@example.com" {
		t.Fatalf("expected lowercase email, got %q", store.created.Email)
	}
	if store.created.Company != "Acme" {
		t.Fatalf("expected company Acme, got %q", store.created.Company)
	}
	if store.created.IPAddress != "127.0.0.1" {
		t.Fatalf("expected IP address to be stored, got %q", store.created.IPAddress)
	}

	claims, err := authcompat.VerifyJWT(result.JWT, "postiz-secret")
	if err != nil {
		t.Fatalf("verify jwt: %v", err)
	}
	if claims["id"] != "user_1" {
		t.Fatalf("expected jwt id user_1, got %#v", claims["id"])
	}
}

func TestRegisterLocalSendsActivationEmailWhenProviderConfigured(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{}
	sender := &memoryEmailSender{hasProvider: true}
	service := NewService(Config{
		JWTSecret:        "postiz-secret",
		FrontendURL:      "https://app.local",
		HasEmailProvider: true,
		EmailSender:      sender,
	}, store)

	result, err := service.RegisterLocal(ctx, RegisterLocalRequest{
		Email:    "USER@example.com",
		Password: "password123",
		Company:  "Acme",
	})
	if err != nil {
		t.Fatalf("register local: %v", err)
	}
	if !result.ActivationRequired {
		t.Fatal("expected activation requirement when email provider is configured")
	}
	if store.created.Activated {
		t.Fatal("expected created user to remain inactive until activation link is consumed")
	}
	if len(sender.messages) != 1 {
		t.Fatalf("expected one activation email, got %d", len(sender.messages))
	}
	message := sender.messages[0]
	if message.To != "user@example.com" || message.Subject != "Activate your account" {
		t.Fatalf("unexpected activation message: %#v", message)
	}

	token := tokenFromEmailLink(t, message.HTML, "/auth/activate/")
	claims, err := authcompat.VerifyJWT(token, "postiz-secret")
	if err != nil {
		t.Fatalf("verify activation jwt: %v", err)
	}
	if claims["id"] != "user_1" || claims["email"] != "user@example.com" || claims["activated"] != false {
		t.Fatalf("unexpected activation claims: %#v", claims)
	}
}

func TestRegisterLocalRejectsDuplicateEmail(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{
		users: map[string]User{
			"user@example.com": {ID: "user_1", Email: "user@example.com", ProviderName: ProviderLocal},
		},
	}
	service := NewService(Config{JWTSecret: "postiz-secret"}, store)

	_, err := service.RegisterLocal(ctx, RegisterLocalRequest{
		Email:    "USER@example.com",
		Password: "password123",
		Company:  "Acme",
	})
	if !errors.Is(err, ErrEmailAlreadyExists) {
		t.Fatalf("expected ErrEmailAlreadyExists, got %v", err)
	}
}

func TestRegisterLocalRejectsPlusEmailWhenConfigured(t *testing.T) {
	ctx := context.Background()
	service := NewService(Config{JWTSecret: "postiz-secret", DisallowPlus: true}, &memoryStore{})

	_, err := service.RegisterLocal(ctx, RegisterLocalRequest{
		Email:    "user+test@example.com",
		Password: "password123",
		Company:  "Acme",
	})
	if !errors.Is(err, ErrPlusEmailNotAllowed) {
		t.Fatalf("expected ErrPlusEmailNotAllowed, got %v", err)
	}
}

func TestLoginLocalReturnsJWTForActivatedUser(t *testing.T) {
	ctx := context.Background()
	hash, err := authcompat.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	store := &memoryStore{
		users: map[string]User{
			"user@example.com": {
				ID:           "user_1",
				Email:        "user@example.com",
				PasswordHash: hash,
				ProviderName: ProviderLocal,
				Activated:    true,
			},
		},
	}
	service := NewService(Config{JWTSecret: "postiz-secret"}, store)

	result, err := service.LoginLocal(ctx, LoginLocalRequest{
		Email:    "user@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("login local: %v", err)
	}

	claims, err := authcompat.VerifyJWT(result.JWT, "postiz-secret")
	if err != nil {
		t.Fatalf("verify jwt: %v", err)
	}
	if claims["id"] != "user_1" {
		t.Fatalf("expected jwt id user_1, got %#v", claims["id"])
	}
	if _, hasPassword := claims["password"]; hasPassword {
		t.Fatal("expected jwt claims to omit password")
	}
}

func TestLoginLocalRejectsWrongPasswordAndInactiveUsers(t *testing.T) {
	ctx := context.Background()
	hash, err := authcompat.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	service := NewService(Config{JWTSecret: "postiz-secret"}, &memoryStore{
		users: map[string]User{
			"active@example.com": {
				ID:           "user_1",
				Email:        "active@example.com",
				PasswordHash: hash,
				ProviderName: ProviderLocal,
				Activated:    true,
			},
			"inactive@example.com": {
				ID:           "user_2",
				Email:        "inactive@example.com",
				PasswordHash: hash,
				ProviderName: ProviderLocal,
				Activated:    false,
			},
		},
	})

	_, err = service.LoginLocal(ctx, LoginLocalRequest{Email: "active@example.com", Password: "wrong"})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	_, err = service.LoginLocal(ctx, LoginLocalRequest{Email: "inactive@example.com", Password: "password123"})
	if !errors.Is(err, ErrUserNotActivated) {
		t.Fatalf("expected ErrUserNotActivated, got %v", err)
	}
}

func TestCheckOAuthExistsReturnsTokenForNewGenericProviderUser(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{}
	server := newGenericOAuthServer(t)
	defer server.Close()
	service := NewService(genericOAuthServiceConfig(server.URL), store)

	result, err := service.CheckOAuthExists(ctx, ProviderGeneric, "oauth-code", "")
	if err != nil {
		t.Fatalf("check oauth exists: %v", err)
	}
	if result.Token != "access_1" {
		t.Fatalf("expected access token for new user, got %#v", result)
	}
	if result.JWT != "" {
		t.Fatalf("did not expect jwt for new provider user, got %#v", result)
	}
}

func TestCheckOAuthExistsReturnsJWTForExistingGenericProviderUser(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{
		providerUsers: map[string]User{
			providerUserKey(ProviderGeneric, "generic_1"): {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: ProviderGeneric,
				ProviderID:   "generic_1",
				Activated:    true,
			},
		},
	}
	server := newGenericOAuthServer(t)
	defer server.Close()
	service := NewService(genericOAuthServiceConfig(server.URL), store)

	result, err := service.CheckOAuthExists(ctx, ProviderGeneric, "oauth-code", "")
	if err != nil {
		t.Fatalf("check oauth exists: %v", err)
	}
	if result.Token != "" {
		t.Fatalf("did not expect token for existing user, got %#v", result)
	}
	claims, err := authcompat.VerifyJWT(result.JWT, "postiz-secret")
	if err != nil {
		t.Fatalf("verify jwt: %v", err)
	}
	if claims["id"] != "user_1" || claims["providerName"] != ProviderGeneric {
		t.Fatalf("unexpected jwt claims: %#v", claims)
	}
}

func TestCheckOAuthExistsReturnsTokenForNewGitHubProviderUser(t *testing.T) {
	ctx := context.Background()
	service := NewService(Config{
		JWTSecret:          "postiz-secret",
		FrontendURL:        "https://app.local",
		GitHubClientID:     "github-client",
		GitHubClientSecret: "github-secret",
		HTTPClient: httpClientFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://github.com/login/oauth/access_token":
				if req.Method != http.MethodPost || req.Header.Get("Content-Type") != "application/json" || req.Header.Get("Accept") != "application/json" {
					t.Fatalf("unexpected GitHub token request headers: method=%s headers=%v", req.Method, req.Header)
				}
				var body map[string]string
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Fatalf("decode GitHub token request: %v", err)
				}
				if body["client_id"] != "github-client" ||
					body["client_secret"] != "github-secret" ||
					body["code"] != "oauth-code" ||
					body["redirect_uri"] != "https://app.local/settings" {
					t.Fatalf("unexpected GitHub token payload: %#v", body)
				}
				return jsonResponse(http.StatusOK, `{"access_token":"gh_access"}`), nil
			case "https://api.github.com/user":
				if req.Header.Get("Authorization") != "token gh_access" {
					t.Fatalf("unexpected GitHub user auth header %q", req.Header.Get("Authorization"))
				}
				return jsonResponse(http.StatusOK, `{"id":12345}`), nil
			case "https://api.github.com/user/emails":
				if req.Header.Get("Authorization") != "token gh_access" {
					t.Fatalf("unexpected GitHub email auth header %q", req.Header.Get("Authorization"))
				}
				return jsonResponse(http.StatusOK, `[{"email":"USER@example.com"}]`), nil
			default:
				t.Fatalf("unexpected GitHub request %s", req.URL.String())
				return nil, nil
			}
		}),
	}, &memoryStore{})

	result, err := service.CheckOAuthExists(ctx, ProviderGitHub, "oauth-code", "")
	if err != nil {
		t.Fatalf("check GitHub oauth exists: %v", err)
	}
	if result.Token != "gh_access" {
		t.Fatalf("expected GitHub access token for new user, got %#v", result)
	}
}

func TestCheckOAuthExistsReturnsJWTForExistingGoogleProviderUser(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{
		providerUsers: map[string]User{
			providerUserKey(ProviderGoogle, "google_1"): {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: ProviderGoogle,
				ProviderID:   "google_1",
				Activated:    true,
			},
		},
	}
	service := NewService(Config{
		JWTSecret:           "postiz-secret",
		FrontendURL:         "https://app.local",
		YouTubeClientID:     "youtube-client",
		YouTubeClientSecret: "youtube-secret",
		HTTPClient: httpClientFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://oauth2.googleapis.com/token":
				if req.Method != http.MethodPost || req.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
					t.Fatalf("unexpected Google token request headers: method=%s headers=%v", req.Method, req.Header)
				}
				form, err := url.ParseQuery(readRequestBody(t, req))
				if err != nil {
					t.Fatalf("parse Google token form: %v", err)
				}
				if form.Get("grant_type") != "authorization_code" ||
					form.Get("client_id") != "youtube-client" ||
					form.Get("client_secret") != "youtube-secret" ||
					form.Get("code") != "oauth-code" ||
					form.Get("redirect_uri") != "https://app.local/oauth-callback" {
					t.Fatalf("unexpected Google token form: %#v", form)
				}
				return jsonResponse(http.StatusOK, `{"access_token":"google_access"}`), nil
			case "https://www.googleapis.com/oauth2/v2/userinfo":
				if req.Header.Get("Authorization") != "Bearer google_access" {
					t.Fatalf("unexpected Google userinfo auth header %q", req.Header.Get("Authorization"))
				}
				return jsonResponse(http.StatusOK, `{"id":"google_1","email":"USER@example.com"}`), nil
			default:
				t.Fatalf("unexpected Google request %s", req.URL.String())
				return nil, nil
			}
		}),
	}, store)

	result, err := service.CheckOAuthExists(ctx, ProviderGoogle, "oauth-code", "https://app.local/oauth-callback")
	if err != nil {
		t.Fatalf("check Google oauth exists: %v", err)
	}
	if result.Token != "" {
		t.Fatalf("did not expect token for existing user, got %#v", result)
	}
	claims, err := authcompat.VerifyJWT(result.JWT, "postiz-secret")
	if err != nil {
		t.Fatalf("verify jwt: %v", err)
	}
	if claims["id"] != "user_1" || claims["providerName"] != ProviderGoogle {
		t.Fatalf("unexpected Google jwt claims: %#v", claims)
	}
}

func TestCheckOAuthExistsReturnsTokenForNewFarcasterProviderUser(t *testing.T) {
	ctx := context.Background()
	server := newFarcasterOAuthServer(t, "approved", 12345)
	defer server.Close()
	service := NewService(Config{
		JWTSecret:        "postiz-secret",
		NeynarSecretKey:  "neynar-secret",
		NeynarAPIBaseURL: server.URL,
	}, &memoryStore{})

	result, err := service.CheckOAuthExists(ctx, ProviderFarcaster, farcasterCode(t, "signer_1"), "")
	if err != nil {
		t.Fatalf("check Farcaster oauth exists: %v", err)
	}
	if result.Token != "signer_1" {
		t.Fatalf("expected Farcaster signer token for new user, got %#v", result)
	}
	if result.JWT != "" {
		t.Fatalf("did not expect jwt for new Farcaster user, got %#v", result)
	}
}

func TestRegisterProviderCreatesFarcasterOrganizationAndJWT(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{}
	server := newFarcasterOAuthServer(t, "approved", 987)
	defer server.Close()
	service := NewService(Config{
		JWTSecret:        "postiz-secret",
		NeynarSecretKey:  "neynar-secret",
		NeynarAPIBaseURL: server.URL,
	}, store)

	result, err := service.RegisterProvider(ctx, RegisterProviderRequest{
		Provider:      ProviderFarcaster,
		ProviderToken: "signer_1",
		Company:       "Acme",
		IPAddress:     "127.0.0.1",
		UserAgent:     "test-agent",
	})
	if err != nil {
		t.Fatalf("register Farcaster provider: %v", err)
	}
	if result.OrganizationID != "org_1" {
		t.Fatalf("expected org_1, got %q", result.OrganizationID)
	}
	if store.createdProvider.Provider != ProviderFarcaster ||
		store.createdProvider.ProviderID != "farcaster_987" ||
		store.createdProvider.Email != "farcaster_987" ||
		store.createdProvider.Company != "Acme" ||
		store.createdProvider.IPAddress != "127.0.0.1" ||
		store.createdProvider.UserAgent != "test-agent" {
		t.Fatalf("unexpected Farcaster provider create payload: %#v", store.createdProvider)
	}

	claims, err := authcompat.VerifyJWT(result.JWT, "postiz-secret")
	if err != nil {
		t.Fatalf("verify jwt: %v", err)
	}
	if claims["providerName"] != ProviderFarcaster || claims["email"] != "farcaster_987" {
		t.Fatalf("unexpected Farcaster jwt claims: %#v", claims)
	}
}

func TestFarcasterOAuthRejectsUnapprovedSigner(t *testing.T) {
	ctx := context.Background()
	server := newFarcasterOAuthServer(t, "pending_approval", nil)
	defer server.Close()
	service := NewService(Config{
		JWTSecret:        "postiz-secret",
		NeynarSecretKey:  "neynar-secret",
		NeynarAPIBaseURL: server.URL,
	}, &memoryStore{})

	_, err := service.CheckOAuthExists(ctx, ProviderFarcaster, farcasterCode(t, "signer_1"), "")
	if !errors.Is(err, ErrInvalidProviderToken) {
		t.Fatalf("expected ErrInvalidProviderToken for unapproved signer, got %v", err)
	}
}

func TestWalletChallengeAndOAuthExistsReturnTokenForNewWalletUser(t *testing.T) {
	ctx := context.Background()
	publicKey, privateKey := newWalletIdentity(t)
	service := NewService(Config{JWTSecret: "postiz-secret"}, &memoryStore{})

	challenge, err := service.CreateWalletChallenge(ctx, publicKey)
	if err != nil {
		t.Fatalf("create wallet challenge: %v", err)
	}
	if len(challenge) != 64 {
		t.Fatalf("expected 32-byte hex challenge, got %q", challenge)
	}

	providerToken := signedWalletProviderToken(t, publicKey, privateKey, challenge)
	result, err := service.CheckOAuthExists(ctx, ProviderWallet, providerToken, "")
	if err != nil {
		t.Fatalf("check wallet oauth exists: %v", err)
	}
	if result.Token != providerToken {
		t.Fatalf("expected wallet provider token for new user, got %#v", result)
	}
	if result.JWT != "" {
		t.Fatalf("did not expect jwt for new wallet user, got %#v", result)
	}
}

func TestWalletRegisterProviderCreatesWalletUser(t *testing.T) {
	ctx := context.Background()
	publicKey, privateKey := newWalletIdentity(t)
	store := &memoryStore{}
	service := NewService(Config{JWTSecret: "postiz-secret"}, store)

	challenge, err := service.CreateWalletChallenge(ctx, publicKey)
	if err != nil {
		t.Fatalf("create wallet challenge: %v", err)
	}
	providerToken := signedWalletProviderToken(t, publicKey, privateKey, challenge)

	result, err := service.RegisterProvider(ctx, RegisterProviderRequest{
		Provider:      ProviderWallet,
		ProviderToken: providerToken,
		Company:       "Acme",
		IPAddress:     "127.0.0.1",
		UserAgent:     "test-agent",
	})
	if err != nil {
		t.Fatalf("register wallet provider: %v", err)
	}
	if result.OrganizationID != "org_1" {
		t.Fatalf("expected org_1, got %q", result.OrganizationID)
	}

	expectedID := "wallet_" + publicKey
	expectedEmail := strings.ToLower(expectedID)
	if store.createdProvider.Provider != ProviderWallet ||
		store.createdProvider.ProviderID != expectedID ||
		store.createdProvider.Email != expectedEmail ||
		store.createdProvider.Company != "Acme" ||
		store.createdProvider.IPAddress != "127.0.0.1" ||
		store.createdProvider.UserAgent != "test-agent" {
		t.Fatalf("unexpected wallet provider create payload: %#v", store.createdProvider)
	}

	claims, err := authcompat.VerifyJWT(result.JWT, "postiz-secret")
	if err != nil {
		t.Fatalf("verify jwt: %v", err)
	}
	if claims["providerName"] != ProviderWallet || claims["email"] != expectedEmail {
		t.Fatalf("unexpected wallet jwt claims: %#v", claims)
	}
}

func TestWalletOAuthRejectsInvalidChallengeOrSignature(t *testing.T) {
	ctx := context.Background()
	publicKey, privateKey := newWalletIdentity(t)
	service := NewService(Config{JWTSecret: "postiz-secret"}, &memoryStore{})

	challenge, err := service.CreateWalletChallenge(ctx, publicKey)
	if err != nil {
		t.Fatalf("create wallet challenge: %v", err)
	}

	tamperedChallengeToken := signedWalletProviderToken(t, publicKey, privateKey, "bad-"+challenge)
	_, err = service.CheckOAuthExists(ctx, ProviderWallet, tamperedChallengeToken, "")
	if !errors.Is(err, ErrInvalidProviderToken) {
		t.Fatalf("expected ErrInvalidProviderToken for tampered challenge, got %v", err)
	}

	_, otherPrivateKey := newWalletIdentity(t)
	invalidSignatureToken := signedWalletProviderToken(t, publicKey, otherPrivateKey, challenge)
	_, err = service.CheckOAuthExists(ctx, ProviderWallet, invalidSignatureToken, "")
	if !errors.Is(err, ErrInvalidProviderToken) {
		t.Fatalf("expected ErrInvalidProviderToken for invalid signature, got %v", err)
	}
}

func TestRegisterProviderCreatesGenericOrganizationAndJWT(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{}
	server := newGenericOAuthServer(t)
	defer server.Close()
	service := NewService(genericOAuthServiceConfig(server.URL), store)

	result, err := service.RegisterProvider(ctx, RegisterProviderRequest{
		Provider:      ProviderGeneric,
		ProviderToken: "access_1",
		Company:       "Acme",
		IPAddress:     "127.0.0.1",
		UserAgent:     "test-agent",
	})
	if err != nil {
		t.Fatalf("register provider: %v", err)
	}
	if result.OrganizationID != "org_1" {
		t.Fatalf("expected org_1, got %q", result.OrganizationID)
	}
	if store.createdProvider.Email != "user@example.com" ||
		store.createdProvider.Provider != ProviderGeneric ||
		store.createdProvider.ProviderID != "generic_1" ||
		store.createdProvider.Company != "Acme" ||
		store.createdProvider.IPAddress != "127.0.0.1" ||
		store.createdProvider.UserAgent != "test-agent" {
		t.Fatalf("unexpected provider create payload: %#v", store.createdProvider)
	}
	claims, err := authcompat.VerifyJWT(result.JWT, "postiz-secret")
	if err != nil {
		t.Fatalf("verify jwt: %v", err)
	}
	if claims["providerName"] != ProviderGeneric || claims["email"] != "user@example.com" {
		t.Fatalf("unexpected jwt claims: %#v", claims)
	}
}

func TestActivateMarksInactiveUserAndReturnsJWT(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{
		users: map[string]User{
			"user@example.com": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: ProviderLocal,
				Activated:    false,
				Name:         "Ada",
			},
		},
	}
	service := NewService(Config{JWTSecret: "postiz-secret"}, store)
	code, err := authcompat.SignJWT(map[string]any{
		"id":        "user_1",
		"email":     "USER@example.com",
		"activated": false,
	}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign activation jwt: %v", err)
	}

	result, ok, err := service.Activate(ctx, code)
	if err != nil {
		t.Fatalf("activate: %v", err)
	}
	if !ok {
		t.Fatal("expected activation to succeed")
	}
	if store.activatedUserID != "user_1" {
		t.Fatalf("expected activated user user_1, got %q", store.activatedUserID)
	}

	claims, err := authcompat.VerifyJWT(result.JWT, "postiz-secret")
	if err != nil {
		t.Fatalf("verify jwt: %v", err)
	}
	if claims["id"] != "user_1" || claims["activated"] != true {
		t.Fatalf("unexpected activation claims: %#v", claims)
	}
}

func TestActivateReturnsFalseForInvalidOrAlreadyActivatedCodes(t *testing.T) {
	ctx := context.Background()
	service := NewService(Config{JWTSecret: "postiz-secret"}, &memoryStore{
		users: map[string]User{
			"user@example.com": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: ProviderLocal,
				Activated:    false,
			},
		},
	})

	for _, tc := range []struct {
		name string
		code string
	}{
		{name: "invalid", code: "not-a-jwt"},
		{name: "already active", code: mustSignJWT(t, map[string]any{"id": "user_1", "email": "user@example.com", "activated": true})},
		{name: "missing email", code: mustSignJWT(t, map[string]any{"id": "user_1", "activated": false})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, ok, err := service.Activate(ctx, tc.code)
			if err != nil {
				t.Fatalf("activate: %v", err)
			}
			if ok {
				t.Fatal("expected activation to return false")
			}
		})
	}
}

func TestForgotPasswordSendsResetEmailForLocalUser(t *testing.T) {
	ctx := context.Background()
	sender := &memoryEmailSender{hasProvider: true}
	service := NewService(Config{
		JWTSecret:   "postiz-secret",
		FrontendURL: "https://app.local",
		EmailSender: sender,
	}, &memoryStore{
		users: map[string]User{
			"user@example.com": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: ProviderLocal,
				Activated:    true,
			},
		},
	})
	service.now = func() time.Time {
		return time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	}

	ok, err := service.ForgotPassword(ctx, "USER@example.com")
	if err != nil {
		t.Fatalf("forgot password: %v", err)
	}
	if !ok {
		t.Fatal("expected forgot password to return true")
	}
	if len(sender.messages) != 1 {
		t.Fatalf("expected one reset email, got %d", len(sender.messages))
	}
	message := sender.messages[0]
	if message.To != "user@example.com" || message.Subject != "Reset your password" {
		t.Fatalf("unexpected reset message: %#v", message)
	}
	if !strings.Contains(message.HTML, "passsord") {
		t.Fatalf("expected Nest-compatible reset body text, got %q", message.HTML)
	}

	token := tokenFromEmailLink(t, message.HTML, "/auth/forgot/")
	claims, err := authcompat.VerifyJWT(token, "postiz-secret")
	if err != nil {
		t.Fatalf("verify reset jwt: %v", err)
	}
	if claims["id"] != "user_1" || claims["expires"] != "2026-06-17 10:20:00" {
		t.Fatalf("unexpected reset claims: %#v", claims)
	}
}

func TestForgotPasswordDoesNotSendForMissingOrProviderUsers(t *testing.T) {
	ctx := context.Background()
	sender := &memoryEmailSender{hasProvider: true}
	service := NewService(Config{
		JWTSecret:   "postiz-secret",
		FrontendURL: "https://app.local",
		EmailSender: sender,
	}, &memoryStore{
		users: map[string]User{
			"github@example.com": {
				ID:           "user_2",
				Email:        "github@example.com",
				ProviderName: ProviderGitHub,
				Activated:    true,
			},
		},
	})

	for _, address := range []string{"missing@example.com", "github@example.com"} {
		ok, err := service.ForgotPassword(ctx, address)
		if err != nil {
			t.Fatalf("forgot password %s: %v", address, err)
		}
		if !ok {
			t.Fatalf("expected forgot password to return true for %s", address)
		}
	}
	if len(sender.messages) != 0 {
		t.Fatalf("expected no reset emails, got %d", len(sender.messages))
	}
}

func TestResendActivationEmailSendsActivationForInactiveUser(t *testing.T) {
	ctx := context.Background()
	sender := &memoryEmailSender{hasProvider: true}
	service := NewService(Config{
		JWTSecret:   "postiz-secret",
		FrontendURL: "https://app.local",
		EmailSender: sender,
	}, &memoryStore{
		users: map[string]User{
			"user@example.com": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: ProviderLocal,
				Activated:    false,
			},
		},
	})

	success, message, err := service.ResendActivationEmail(ctx, "USER@example.com")
	if err != nil {
		t.Fatalf("resend activation: %v", err)
	}
	if !success || message != "" {
		t.Fatalf("expected successful resend with empty message, got success=%v message=%q", success, message)
	}
	if len(sender.messages) != 1 {
		t.Fatalf("expected one activation email, got %d", len(sender.messages))
	}
	token := tokenFromEmailLink(t, sender.messages[0].HTML, "/auth/activate/")
	claims, err := authcompat.VerifyJWT(token, "postiz-secret")
	if err != nil {
		t.Fatalf("verify activation jwt: %v", err)
	}
	if claims["id"] != "user_1" || claims["activated"] != false {
		t.Fatalf("unexpected activation claims: %#v", claims)
	}
}

func TestResendActivationEmailReturnsMessagesForMissingOrActivatedUsers(t *testing.T) {
	ctx := context.Background()
	service := NewService(Config{JWTSecret: "postiz-secret"}, &memoryStore{
		users: map[string]User{
			"user@example.com": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: ProviderLocal,
				Activated:    true,
			},
		},
	})

	success, message, err := service.ResendActivationEmail(ctx, "missing@example.com")
	if err != nil {
		t.Fatalf("missing user resend activation: %v", err)
	}
	if success || message != "User not found" {
		t.Fatalf("expected missing-user message, got success=%v message=%q", success, message)
	}

	success, message, err = service.ResendActivationEmail(ctx, "user@example.com")
	if err != nil {
		t.Fatalf("activated user resend activation: %v", err)
	}
	if success || message != "Account is already activated" {
		t.Fatalf("expected activated-user message, got success=%v message=%q", success, message)
	}
}

func TestResetPasswordUpdatesLocalPasswordForValidToken(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{}
	service := NewService(Config{JWTSecret: "postiz-secret"}, store)
	token := mustSignJWT(t, map[string]any{
		"id":      "user_1",
		"expires": time.Now().Add(20 * time.Minute).Format("2006-01-02 15:04:05"),
	})

	ok, err := service.ResetPassword(ctx, token, "new-password", "new-password")
	if err != nil {
		t.Fatalf("reset password: %v", err)
	}
	if !ok {
		t.Fatal("expected reset to succeed")
	}
	if store.updatedPasswordUserID != "user_1" {
		t.Fatalf("expected updated user user_1, got %q", store.updatedPasswordUserID)
	}
	if !authcompat.ComparePassword("new-password", store.updatedPasswordHash) {
		t.Fatal("expected stored password hash to match new password")
	}
}

func TestResetPasswordReturnsFalseForInvalidInputs(t *testing.T) {
	ctx := context.Background()
	service := NewService(Config{JWTSecret: "postiz-secret"}, &memoryStore{})
	expiredToken := mustSignJWT(t, map[string]any{
		"id":      "user_1",
		"expires": time.Now().Add(-time.Minute).Format("2006-01-02 15:04:05"),
	})
	validToken := mustSignJWT(t, map[string]any{
		"id":      "user_1",
		"expires": time.Now().Add(20 * time.Minute).Format(time.RFC3339),
	})

	for _, tc := range []struct {
		name           string
		token          string
		password       string
		repeatPassword string
	}{
		{name: "bad token", token: "bad-token", password: "new-password", repeatPassword: "new-password"},
		{name: "expired", token: expiredToken, password: "new-password", repeatPassword: "new-password"},
		{name: "mismatch", token: validToken, password: "new-password", repeatPassword: "other-password"},
		{name: "too short", token: validToken, password: "pw", repeatPassword: "pw"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ok, err := service.ResetPassword(ctx, tc.token, tc.password, tc.repeatPassword)
			if err != nil {
				t.Fatalf("reset password: %v", err)
			}
			if ok {
				t.Fatal("expected reset to return false")
			}
		})
	}
}

type memoryStore struct {
	organizationCount     int
	users                 map[string]User
	providerUsers         map[string]User
	created               CreateLocalOrgUser
	createdProvider       CreateProviderOrgUser
	activatedUserID       string
	updatedPasswordUserID string
	updatedPasswordHash   string
}

type memoryEmailSender struct {
	messages    []email.Message
	hasProvider bool
}

func (m *memoryEmailSender) SendEmail(_ context.Context, message email.Message) error {
	m.messages = append(m.messages, message)
	return nil
}

func (m *memoryEmailSender) HasProvider() bool {
	return m.hasProvider
}

func (m *memoryStore) OrganizationCount(_ context.Context) (int, error) {
	return m.organizationCount, nil
}

func (m *memoryStore) FindLocalUserByEmail(_ context.Context, email string) (*User, error) {
	user, ok := m.users[email]
	if !ok {
		return nil, nil
	}

	return &user, nil
}

func (m *memoryStore) FindProviderUserByProviderID(_ context.Context, providerID string, provider string) (*User, error) {
	user, ok := m.providerUsers[providerUserKey(provider, providerID)]
	if !ok {
		return nil, nil
	}

	return &user, nil
}

func (m *memoryStore) ActivateUser(_ context.Context, id string) error {
	m.activatedUserID = id
	for email, user := range m.users {
		if user.ID == id {
			user.Activated = true
			m.users[email] = user
			break
		}
	}
	return nil
}

func (m *memoryStore) UpdateLocalUserPassword(_ context.Context, id string, password string) (bool, error) {
	hash, err := authcompat.HashPassword(password)
	if err != nil {
		return false, err
	}
	m.updatedPasswordUserID = id
	m.updatedPasswordHash = hash
	return true, nil
}

func (m *memoryStore) CreateLocalOrganizationAndUser(_ context.Context, create CreateLocalOrgUser) (CreatedOrgUser, error) {
	m.created = create

	return CreatedOrgUser{
		OrganizationID: "org_1",
		User: User{
			ID:           "user_1",
			Email:        create.Email,
			ProviderName: ProviderLocal,
			Activated:    create.Activated,
		},
	}, nil
}

func (m *memoryStore) CreateProviderOrganizationAndUser(_ context.Context, create CreateProviderOrgUser) (CreatedOrgUser, error) {
	m.createdProvider = create
	return CreatedOrgUser{
		OrganizationID: "org_1",
		User: User{
			ID:           "user_1",
			Email:        create.Email,
			ProviderName: create.Provider,
			ProviderID:   create.ProviderID,
			Activated:    true,
		},
	}, nil
}

func mustSignJWT(t *testing.T, payload any) string {
	t.Helper()
	token, err := authcompat.SignJWT(payload, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return token
}

func tokenFromEmailLink(t *testing.T, html string, path string) string {
	t.Helper()
	index := strings.Index(html, path)
	if index == -1 {
		t.Fatalf("expected email body to contain %q, got %q", path, html)
	}

	start := index + len(path)
	end := strings.Index(html[start:], `"`)
	if end == -1 {
		t.Fatalf("expected quoted link token in %q", html)
	}
	return html[start : start+end]
}

func providerUserKey(provider string, providerID string) string {
	return normalizeProvider(provider) + ":" + providerID
}

func genericOAuthServiceConfig(serverURL string) Config {
	return Config{
		JWTSecret:           "postiz-secret",
		FrontendURL:         "https://app.local",
		PostizOAuthClientID: "generic-client",
		PostizOAuthSecret:   "generic-secret",
		PostizOAuthTokenURL: serverURL + "/token",
		PostizOAuthUserURL:  serverURL + "/userinfo",
	}
}

func newGenericOAuthServer(t *testing.T) *httptest.Server {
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

type httpClientFunc func(req *http.Request) (*http.Response, error)

func (f httpClientFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func readRequestBody(t *testing.T, req *http.Request) string {
	t.Helper()
	body, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("read request body: %v", err)
	}
	return string(body)
}

func newWalletIdentity(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate wallet key: %v", err)
	}
	return encodeTestBase58(publicKey), privateKey
}

func signedWalletProviderToken(t *testing.T, publicKey string, privateKey ed25519.PrivateKey, challenge string) string {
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

func encodeTestBase58(value []byte) string {
	x := new(big.Int).SetBytes(value)
	radix := big.NewInt(58)
	zero := big.NewInt(0)
	mod := new(big.Int)
	encoded := make([]byte, 0, len(value))
	for x.Cmp(zero) > 0 {
		x.DivMod(x, radix, mod)
		encoded = append(encoded, base58Alphabet[mod.Int64()])
	}
	for _, b := range value {
		if b != 0 {
			break
		}
		encoded = append(encoded, base58Alphabet[0])
	}
	for left, right := 0, len(encoded)-1; left < right; left, right = left+1, right-1 {
		encoded[left], encoded[right] = encoded[right], encoded[left]
	}
	return string(encoded)
}

func farcasterCode(t *testing.T, signerUUID string) string {
	t.Helper()
	payload, err := json.Marshal(map[string]string{"signer_uuid": signerUUID})
	if err != nil {
		t.Fatalf("marshal Farcaster code: %v", err)
	}
	return base64.StdEncoding.EncodeToString(payload)
}

func newFarcasterOAuthServer(t *testing.T, status string, fid any) *httptest.Server {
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
