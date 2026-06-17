package account

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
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
	created               CreateLocalOrgUser
	activatedUserID       string
	updatedPasswordUserID string
	updatedPasswordHash   string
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

func mustSignJWT(t *testing.T, payload any) string {
	t.Helper()
	token, err := authcompat.SignJWT(payload, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return token
}
