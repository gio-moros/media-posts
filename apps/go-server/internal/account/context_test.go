package account

import (
	"context"
	"errors"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

func TestResolveAuthContextReResolvesUserAndSelectsRequestedOrganization(t *testing.T) {
	token, err := authcompat.SignJWT(map[string]any{"id": "user_1", "activated": false}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	store := &contextStore{
		usersByID: map[string]User{
			"user_1": {ID: "user_1", Email: "user@example.com", Activated: true},
		},
		orgsByUserID: map[string][]Organization{
			"user_1": {
				{ID: "org_1", Name: "First", Users: []OrganizationUser{{Role: "USER"}}},
				{ID: "org_2", Name: "Second", APIKey: "api", Users: []OrganizationUser{{Role: "ADMIN"}}},
			},
		},
	}
	resolver := NewContextResolver(ContextConfig{JWTSecret: "postiz-secret"}, store)

	resolved, err := resolver.Resolve(context.Background(), AuthContextRequest{
		Token:              token,
		ShowOrganizationID: "org_2",
	})
	if err != nil {
		t.Fatalf("resolve context: %v", err)
	}

	if resolved.User.ID != "user_1" {
		t.Fatalf("expected user_1, got %q", resolved.User.ID)
	}
	if resolved.Organization.ID != "org_2" {
		t.Fatalf("expected org_2, got %q", resolved.Organization.ID)
	}
	if resolved.Organization.Users[0].Role != "ADMIN" {
		t.Fatalf("expected ADMIN role, got %q", resolved.Organization.Users[0].Role)
	}
}

func TestResolveAuthContextRejectsMissingInactiveOrOrganizationlessUsers(t *testing.T) {
	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}

	noUser := NewContextResolver(ContextConfig{JWTSecret: "postiz-secret"}, &contextStore{})
	if _, err := noUser.Resolve(context.Background(), AuthContextRequest{Token: token}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for missing user, got %v", err)
	}

	inactive := NewContextResolver(ContextConfig{JWTSecret: "postiz-secret"}, &contextStore{
		usersByID: map[string]User{"user_1": {ID: "user_1", Activated: false}},
	})
	if _, err := inactive.Resolve(context.Background(), AuthContextRequest{Token: token}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for inactive user, got %v", err)
	}

	organizationless := NewContextResolver(ContextConfig{JWTSecret: "postiz-secret"}, &contextStore{
		usersByID:    map[string]User{"user_1": {ID: "user_1", Activated: true}},
		orgsByUserID: map[string][]Organization{"user_1": {}},
	})
	if _, err := organizationless.Resolve(context.Background(), AuthContextRequest{Token: token}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for missing org, got %v", err)
	}
}

func TestResolveAuthContextFiltersDisabledMembershipsAndRepairsMissingAPIKey(t *testing.T) {
	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	store := &contextStore{
		usersByID: map[string]User{
			"user_1": {ID: "user_1", Email: "user@example.com", Activated: true},
		},
		orgsByUserID: map[string][]Organization{
			"user_1": {
				{ID: "disabled", Name: "Disabled", Users: []OrganizationUser{{Role: "USER", Disabled: true}}},
				{ID: "enabled", Name: "Enabled", Users: []OrganizationUser{{Role: "SUPERADMIN"}}},
			},
		},
	}
	resolver := NewContextResolver(ContextConfig{JWTSecret: "postiz-secret"}, store)

	resolved, err := resolver.Resolve(context.Background(), AuthContextRequest{Token: token})
	if err != nil {
		t.Fatalf("resolve context: %v", err)
	}

	if resolved.Organization.ID != "enabled" {
		t.Fatalf("expected enabled org, got %q", resolved.Organization.ID)
	}
	if store.updatedAPIKeyFor != "enabled" {
		t.Fatalf("expected missing API key repair for enabled org, got %q", store.updatedAPIKeyFor)
	}
	if resolved.Organization.APIKey != "new-api-key" {
		t.Fatalf("expected repaired API key in resolved org, got %q", resolved.Organization.APIKey)
	}
}

func TestResolvePublicAuthContextFromAPIKeyOrOAuthToken(t *testing.T) {
	store := &contextStore{
		orgsByAPIKey: map[string]Organization{
			"api_key": {ID: "org_api", Name: "API Org"},
		},
		orgsByOAuthToken: map[string]Organization{
			"pos_token": {ID: "org_oauth", Name: "OAuth Org", Subscription: &Subscription{SubscriptionTier: "PRO"}},
		},
	}
	resolver := NewContextResolver(ContextConfig{JWTSecret: "postiz-secret"}, store)

	apiContext, err := resolver.ResolvePublic(context.Background(), "api_key")
	if err != nil {
		t.Fatalf("resolve api key context: %v", err)
	}
	if apiContext.Organization.ID != "org_api" || !apiContext.User.IsSuperAdmin {
		t.Fatalf("unexpected api key context: %#v", apiContext)
	}
	if apiContext.Organization.Users[0].Role != "SUPERADMIN" {
		t.Fatalf("expected synthesized SUPERADMIN role: %#v", apiContext.Organization.Users)
	}

	oauthContext, err := resolver.ResolvePublic(context.Background(), "pos_token")
	if err != nil {
		t.Fatalf("resolve oauth context: %v", err)
	}
	if oauthContext.Organization.ID != "org_oauth" || oauthContext.Organization.Subscription == nil {
		t.Fatalf("unexpected oauth context: %#v", oauthContext)
	}

	if _, err := resolver.ResolvePublic(context.Background(), ""); !errors.Is(err, ErrNoAPIKey) {
		t.Fatalf("expected ErrNoAPIKey, got %v", err)
	}
	if _, err := resolver.ResolvePublic(context.Background(), "missing"); !errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("expected ErrInvalidAPIKey, got %v", err)
	}
	if _, err := resolver.ResolvePublic(context.Background(), "pos_missing"); !errors.Is(err, ErrInvalidOAuthToken) {
		t.Fatalf("expected ErrInvalidOAuthToken, got %v", err)
	}
}

type contextStore struct {
	usersByID        map[string]User
	orgsByUserID     map[string][]Organization
	orgsByAPIKey     map[string]Organization
	orgsByOAuthToken map[string]Organization
	updatedAPIKeyFor string
}

func (s *contextStore) UserByID(_ context.Context, id string) (*User, error) {
	user, ok := s.usersByID[id]
	if !ok {
		return nil, nil
	}
	return &user, nil
}

func (s *contextStore) OrganizationsByUserID(_ context.Context, userID string) ([]Organization, error) {
	return s.orgsByUserID[userID], nil
}

func (s *contextStore) UpdateOrganizationAPIKey(_ context.Context, orgID string) (string, error) {
	s.updatedAPIKeyFor = orgID
	return "new-api-key", nil
}

func (s *contextStore) OrganizationByAPIKey(_ context.Context, apiKey string) (*Organization, error) {
	org, ok := s.orgsByAPIKey[apiKey]
	if !ok {
		return nil, nil
	}
	return &org, nil
}

func (s *contextStore) OrganizationByOAuthToken(_ context.Context, token string) (*Organization, error) {
	org, ok := s.orgsByOAuthToken[token]
	if !ok {
		return nil, nil
	}
	return &org, nil
}
