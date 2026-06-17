package oauthapps

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

func TestServiceCreateGeneratesAndEncryptsCredentials(t *testing.T) {
	store := &serviceStore{}
	service := NewService(store, "postiz-secret")
	service.idGen = func() string { return "oauth_app_1" }
	service.keyGen = func(length int) (string, error) {
		if length == 32 {
			return strings.Repeat("A", length), nil
		}
		return strings.Repeat("B", length), nil
	}

	description := "Developer app"
	pictureID := "media_1"
	got, err := service.Create(context.Background(), "org_1", CreateRequest{
		Name:        "  My App  ",
		Description: &description,
		PictureID:   &pictureID,
		RedirectURL: " https://example.com/callback ",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.ID != "oauth_app_1" || got.ClientID != "pca_"+strings.Repeat("A", 32) {
		t.Fatalf("unexpected created app: %#v", got)
	}
	if got.ClientSecret != "pcs_"+strings.Repeat("B", 48) {
		t.Fatalf("unexpected client secret: %q", got.ClientSecret)
	}
	decrypted, err := authcompat.FixedDecryption(store.created.EncryptedClientSecret, "postiz-secret")
	if err != nil {
		t.Fatalf("decrypt secret: %v", err)
	}
	if decrypted != got.ClientSecret {
		t.Fatalf("encrypted secret decrypted to %q, want %q", decrypted, got.ClientSecret)
	}
	if store.created.Name != "My App" || store.created.RedirectURL != "https://example.com/callback" {
		t.Fatalf("unexpected create record: %#v", store.created)
	}
}

func TestServiceCreateRejectsExistingApp(t *testing.T) {
	store := &serviceStore{app: &App{ID: "oauth_app_1"}}
	service := NewService(store, "postiz-secret")

	_, err := service.Create(context.Background(), "org_1", CreateRequest{Name: "App", RedirectURL: "https://example.com/callback"})
	if !errors.Is(err, ErrOnlyOneApp) {
		t.Fatalf("expected ErrOnlyOneApp, got %v", err)
	}
}

func TestServiceUpdateMatchesNestPartialUpdateRules(t *testing.T) {
	store := &serviceStore{}
	service := NewService(store, "postiz-secret")
	description := ""
	name := ""
	redirectURL := ""

	got, err := service.Update(context.Background(), "org_1", UpdateRequest{
		Name:        &name,
		Description: &description,
		RedirectURL: &redirectURL,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if got.ID != "oauth_app_1" {
		t.Fatalf("unexpected update result: %#v", got)
	}
	if store.updated.Name != nil || store.updated.RedirectURL != nil {
		t.Fatalf("empty name/redirect should be ignored: %#v", store.updated)
	}
	if !store.updated.HasDescription || store.updated.Description == nil || *store.updated.Description != "" {
		t.Fatalf("description should be explicitly updated to empty string: %#v", store.updated)
	}
}

func TestServiceDeleteRevokesAuthorizationsThenSoftDeletesApp(t *testing.T) {
	store := &serviceStore{app: &App{ID: "oauth_app_1"}}
	service := NewService(store, "postiz-secret")

	got, err := service.Delete(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if !got.Success || store.revokedAppID != "oauth_app_1" || store.deletedOrgID != "org_1" {
		t.Fatalf("unexpected delete side effects: response=%#v store=%#v", got, store)
	}
}

func TestServiceRotateSecretEncryptsNewSecret(t *testing.T) {
	store := &serviceStore{app: &App{ID: "oauth_app_1"}}
	service := NewService(store, "postiz-secret")
	service.keyGen = func(length int) (string, error) { return strings.Repeat("C", length), nil }

	got, err := service.RotateSecret(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if got.ClientSecret != "pcs_"+strings.Repeat("C", 48) {
		t.Fatalf("unexpected rotated secret: %#v", got)
	}
	decrypted, err := authcompat.FixedDecryption(store.rotatedSecret, "postiz-secret")
	if err != nil {
		t.Fatalf("decrypt rotated secret: %v", err)
	}
	if decrypted != got.ClientSecret {
		t.Fatalf("rotated secret decrypted to %q, want %q", decrypted, got.ClientSecret)
	}
}

func TestServiceRotateSecretRequiresExistingApp(t *testing.T) {
	service := NewService(&serviceStore{}, "postiz-secret")

	_, err := service.RotateSecret(context.Background(), "org_1")
	if !errors.Is(err, ErrNoApp) {
		t.Fatalf("expected ErrNoApp, got %v", err)
	}
}

func TestServiceAuthorizeReturnsAppDisplayInfo(t *testing.T) {
	description := "Client app"
	store := &serviceStore{app: &App{
		ID:          "oauth_app_1",
		Name:        "Client",
		Description: &description,
		RedirectURL: "https://client.local/callback",
		ClientID:    "pca_client",
		Picture:     &Picture{ID: "media_1", Path: "/uploads/client.png"},
	}}
	service := NewService(store, "postiz-secret")

	got, err := service.Authorize(context.Background(), "pca_client", "code", "state_1")
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}
	if got.App.Name != "Client" || got.App.ClientID != "pca_client" || got.App.Picture.Path != "/uploads/client.png" || got.State != "state_1" {
		t.Fatalf("unexpected authorize response: %#v", got)
	}
}

func TestServiceApproveDenyBuildsAccessDeniedRedirect(t *testing.T) {
	store := &serviceStore{app: &App{ID: "oauth_app_1", RedirectURL: "https://client.local/callback?existing=1", ClientID: "pca_client"}}
	service := NewService(store, "postiz-secret")

	got, err := service.Approve(context.Background(), "user_1", "org_1", ApproveRequest{ClientID: "pca_client", State: "state_1", Action: "deny"})
	if err != nil {
		t.Fatalf("deny: %v", err)
	}
	if got.Redirect != "https://client.local/callback?error=access_denied&existing=1&state=state_1" {
		t.Fatalf("unexpected deny redirect: %q", got.Redirect)
	}
	if store.createdAuthorization.ID != "" {
		t.Fatalf("deny should not create authorization: %#v", store.createdAuthorization)
	}
}

func TestServiceApproveCreatesEncryptedAuthorizationCode(t *testing.T) {
	store := &serviceStore{app: &App{ID: "oauth_app_1", RedirectURL: "https://client.local/callback", ClientID: "pca_client"}}
	service := NewService(store, "postiz-secret")
	service.idGen = func() string { return "authorization_1" }
	service.keyGen = func(length int) (string, error) { return strings.Repeat("D", length), nil }
	service.now = func() time.Time { return time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC) }

	got, err := service.Approve(context.Background(), "user_1", "org_1", ApproveRequest{ClientID: "pca_client", State: "state_1", Action: "approve"})
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if got.Redirect != "https://client.local/callback?code="+strings.Repeat("D", 32)+"&state=state_1" {
		t.Fatalf("unexpected approve redirect: %q", got.Redirect)
	}
	if store.createdAuthorization.ID != "authorization_1" || store.createdAuthorization.OAuthAppID != "oauth_app_1" || store.createdAuthorization.UserID != "user_1" || store.createdAuthorization.OrganizationID != "org_1" {
		t.Fatalf("unexpected authorization record: %#v", store.createdAuthorization)
	}
	decrypted, err := authcompat.FixedDecryption(store.createdAuthorization.EncryptedCode, "postiz-secret")
	if err != nil {
		t.Fatalf("decrypt code: %v", err)
	}
	if decrypted != strings.Repeat("D", 32) {
		t.Fatalf("unexpected encrypted code plaintext %q", decrypted)
	}
	if !store.createdAuthorization.CodeExpiresAt.Equal(service.now().Add(10 * time.Minute)) {
		t.Fatalf("unexpected code expiry: %s", store.createdAuthorization.CodeExpiresAt)
	}
}

func TestServiceExchangeCodeForToken(t *testing.T) {
	clientSecret := "pcs_" + strings.Repeat("S", 48)
	encryptedSecret, err := authcompat.FixedEncryption(clientSecret, "postiz-secret")
	if err != nil {
		t.Fatalf("encrypt client secret: %v", err)
	}
	code := strings.Repeat("C", 32)
	encryptedCode, err := authcompat.FixedEncryption(code, "postiz-secret")
	if err != nil {
		t.Fatalf("encrypt code: %v", err)
	}
	expiresAt := time.Date(2026, 6, 17, 10, 10, 0, 0, time.UTC)
	paymentID := "cus_123"
	store := &serviceStore{
		app: &App{ID: "oauth_app_1", ClientID: "pca_client", EncryptedClientSecret: encryptedSecret},
		authorization: &Authorization{
			ID:                "authorization_1",
			OAuthAppID:        "oauth_app_1",
			OrganizationID:    "org_1",
			AuthorizationCode: &encryptedCode,
			CodeExpiresAt:     &expiresAt,
		},
		exchangeRecord: TokenExchangeRecord{OrganizationID: "org_1", PaymentID: &paymentID},
	}
	service := NewService(store, "postiz-secret")
	service.keyGen = func(length int) (string, error) { return strings.Repeat("T", length), nil }
	service.now = func() time.Time { return time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC) }

	got, err := service.ExchangeCodeForToken(context.Background(), TokenRequest{
		Code:         code,
		ClientID:     "pca_client",
		ClientSecret: clientSecret,
	})
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if got.ID != "org_1" || got.Cus == nil || *got.Cus != paymentID || got.AccessToken != "pos_"+strings.Repeat("T", 40) || got.TokenType != "bearer" {
		t.Fatalf("unexpected token response: %#v", got)
	}
	if store.findCode != encryptedCode || store.exchangedAuthorizationID != "authorization_1" {
		t.Fatalf("unexpected store state: %#v", store)
	}
	decryptedToken, err := authcompat.FixedDecryption(store.exchangedToken, "postiz-secret")
	if err != nil {
		t.Fatalf("decrypt token: %v", err)
	}
	if decryptedToken != got.AccessToken {
		t.Fatalf("unexpected token plaintext: %q", decryptedToken)
	}
}

func TestServiceExchangeCodeRejectsExpiredCode(t *testing.T) {
	clientSecret := "pcs_secret"
	encryptedSecret, err := authcompat.FixedEncryption(clientSecret, "postiz-secret")
	if err != nil {
		t.Fatalf("encrypt client secret: %v", err)
	}
	expiresAt := time.Date(2026, 6, 17, 9, 59, 0, 0, time.UTC)
	store := &serviceStore{
		app:           &App{ID: "oauth_app_1", ClientID: "pca_client", EncryptedClientSecret: encryptedSecret},
		authorization: &Authorization{ID: "authorization_1", OAuthAppID: "oauth_app_1", CodeExpiresAt: &expiresAt},
	}
	service := NewService(store, "postiz-secret")
	service.now = func() time.Time { return time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC) }

	_, err = service.ExchangeCodeForToken(context.Background(), TokenRequest{Code: "code", ClientID: "pca_client", ClientSecret: clientSecret})
	if !errors.Is(err, ErrExpiredGrant) {
		t.Fatalf("expected ErrExpiredGrant, got %v", err)
	}
}

type serviceStore struct {
	app                      *App
	created                  CreateRecord
	updated                  UpdateRecord
	deletedOrgID             string
	rotatedOrgID             string
	rotatedSecret            string
	revokedAppID             string
	createdAuthorization     AuthorizationRecord
	authorization            *Authorization
	findCode                 string
	exchangedAuthorizationID string
	exchangedToken           string
	exchangeRecord           TokenExchangeRecord
}

func (s *serviceStore) GetByOrgID(_ context.Context, _ string) (*App, error) {
	return s.app, nil
}

func (s *serviceStore) GetByClientID(_ context.Context, clientID string) (*App, error) {
	if s.app == nil || s.app.ClientID != clientID {
		return nil, nil
	}
	return s.app, nil
}

func (s *serviceStore) Create(_ context.Context, orgID string, req CreateRecord) (App, error) {
	s.created = req
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	return App{
		ID:                    req.ID,
		OrganizationID:        orgID,
		Name:                  req.Name,
		Description:           req.Description,
		PictureID:             req.PictureID,
		RedirectURL:           req.RedirectURL,
		ClientID:              req.ClientID,
		EncryptedClientSecret: req.EncryptedClientSecret,
		CreatedAt:             now,
		UpdatedAt:             now,
	}, nil
}

func (s *serviceStore) Update(_ context.Context, orgID string, req UpdateRecord) (*App, error) {
	s.updated = req
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	return &App{ID: "oauth_app_1", OrganizationID: orgID, Name: "App", RedirectURL: "https://example.com/callback", CreatedAt: now, UpdatedAt: now}, nil
}

func (s *serviceStore) Delete(_ context.Context, orgID string) error {
	s.deletedOrgID = orgID
	return nil
}

func (s *serviceStore) RotateSecret(_ context.Context, orgID string, encryptedSecret string) error {
	s.rotatedOrgID = orgID
	s.rotatedSecret = encryptedSecret
	return nil
}

func (s *serviceStore) RevokeAllForApp(_ context.Context, appID string) error {
	s.revokedAppID = appID
	return nil
}

func (s *serviceStore) CreateAuthorization(_ context.Context, req AuthorizationRecord) error {
	s.createdAuthorization = req
	return nil
}

func (s *serviceStore) FindByCode(_ context.Context, encryptedCode string) (*Authorization, error) {
	s.findCode = encryptedCode
	return s.authorization, nil
}

func (s *serviceStore) ExchangeCodeForToken(_ context.Context, authorizationID string, encryptedToken string) (TokenExchangeRecord, error) {
	s.exchangedAuthorizationID = authorizationID
	s.exchangedToken = encryptedToken
	return s.exchangeRecord, nil
}
