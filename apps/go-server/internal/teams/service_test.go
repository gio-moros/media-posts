package teams

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

func TestServiceInviteBuildsSignedFrontendURL(t *testing.T) {
	store := &serviceStore{}
	service := NewService(store, "https://frontend.local/", "postiz-secret")
	service.idGen = func(int) (string, error) { return "abc12", nil }
	service.now = func() time.Time { return time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC) }

	got, err := service.Invite(context.Background(), "org_1", InviteRequest{
		Email:     "member@example.com",
		Role:      "ADMIN",
		SendEmail: true,
	})
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	parsed, err := url.Parse(got.URL)
	if err != nil {
		t.Fatalf("parse invite url: %v", err)
	}
	if parsed.Scheme != "https" || parsed.Host != "frontend.local" || parsed.Query().Get("org") == "" {
		t.Fatalf("unexpected invite url: %q", got.URL)
	}
	claims, err := authcompat.VerifyJWT(parsed.Query().Get("org"), "postiz-secret")
	if err != nil {
		t.Fatalf("verify invite jwt: %v", err)
	}
	if claims["email"] != "member@example.com" || claims["role"] != "ADMIN" || claims["orgId"] != "org_1" || claims["timeLimit"] != "2026-06-17 11:00:00" || claims["id"] != "abc12" {
		t.Fatalf("unexpected invite claims: %#v", claims)
	}
	if sendEmail, ok := claims["sendEmail"].(bool); !ok || !sendEmail {
		t.Fatalf("unexpected sendEmail claim: %#v", claims["sendEmail"])
	}
}

func TestServiceInviteAllowsCopyLinkWithoutEmail(t *testing.T) {
	service := NewService(&serviceStore{}, "https://frontend.local", "postiz-secret")
	service.idGen = func(int) (string, error) { return "abc12", nil }

	got, err := service.Invite(context.Background(), "org_1", InviteRequest{Role: "USER", SendEmail: false})
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	if got.URL == "" {
		t.Fatalf("expected invite url, got %#v", got)
	}
}

func TestServiceInviteValidatesRoleAndEmail(t *testing.T) {
	service := NewService(&serviceStore{}, "https://frontend.local", "postiz-secret")

	_, err := service.Invite(context.Background(), "org_1", InviteRequest{Email: "bad", Role: "ADMIN", SendEmail: true})
	if !errors.Is(err, ErrInvalidInvite) {
		t.Fatalf("expected ErrInvalidInvite for bad email, got %v", err)
	}
	_, err = service.Invite(context.Background(), "org_1", InviteRequest{Role: "SUPERADMIN", SendEmail: false})
	if !errors.Is(err, ErrInvalidInvite) {
		t.Fatalf("expected ErrInvalidInvite for bad role, got %v", err)
	}
}

func TestServiceDeleteRejectsHigherRoleAndDeletesPeerOrLower(t *testing.T) {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &serviceStore{
		membership: &UserOrganization{
			ID:             "membership_1",
			UserID:         "user_2",
			OrganizationID: "org_1",
			Role:           "SUPERADMIN",
			CreatedAt:      now,
			UpdatedAt:      now,
		},
	}
	service := NewService(store, "https://frontend.local", "postiz-secret")

	_, err := service.Delete(context.Background(), "org_1", "ADMIN", "user_2")
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	store.membership.Role = "USER"
	got, err := service.Delete(context.Background(), "org_1", "ADMIN", "user_2")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got.UserID != "user_2" || store.deletedUserID != "user_2" || store.deletedOrgID != "org_1" {
		t.Fatalf("unexpected delete result: %#v store=%#v", got, store)
	}
}

type serviceStore struct {
	response      TeamResponse
	membership    *UserOrganization
	deleted       UserOrganization
	deletedOrgID  string
	deletedUserID string
}

func (s *serviceStore) List(_ context.Context, _ string) (TeamResponse, error) {
	return s.response, nil
}

func (s *serviceStore) Membership(_ context.Context, _ string, _ string) (*UserOrganization, error) {
	return s.membership, nil
}

func (s *serviceStore) DeleteMember(_ context.Context, orgID string, userID string) (UserOrganization, error) {
	s.deletedOrgID = orgID
	s.deletedUserID = userID
	if s.deleted.ID != "" {
		return s.deleted, nil
	}
	return *s.membership, nil
}
