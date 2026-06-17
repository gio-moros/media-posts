package users

import (
	"context"
	"testing"
)

func TestServiceUpdatePersonalRejectsShortName(t *testing.T) {
	service := NewService(&serviceStore{})

	err := service.UpdatePersonal(context.Background(), "user_1", PersonalRequest{Fullname: "Al"})
	if err != ErrInvalidUserDetails {
		t.Fatalf("expected ErrInvalidUserDetails, got %v", err)
	}
}

func TestServiceUpdatePersonalPersistsValidRequest(t *testing.T) {
	store := &serviceStore{}
	service := NewService(store)

	err := service.UpdatePersonal(context.Background(), "user_1", PersonalRequest{
		Fullname:  "Ada Lovelace",
		Bio:       "Computing pioneer",
		PictureID: "media_1",
	})
	if err != nil {
		t.Fatalf("update personal: %v", err)
	}
	if store.personalUserID != "user_1" || store.personalReq.PictureID != "media_1" {
		t.Fatalf("unexpected store state: %#v", store)
	}
}

func TestServiceOrganizationsFiltersDisabledMemberships(t *testing.T) {
	store := &serviceStore{
		orgs: []Organization{
			{ID: "org_1", Users: []OrganizationUser{{UserID: "user_1", Disabled: false}}},
			{ID: "org_2", Users: []OrganizationUser{{UserID: "user_1", Disabled: true}}},
		},
	}
	service := NewService(store)

	got, err := service.Organizations(context.Background(), "user_1")
	if err != nil {
		t.Fatalf("organizations: %v", err)
	}
	if len(got) != 1 || got[0].ID != "org_1" {
		t.Fatalf("unexpected organizations: %#v", got)
	}
}

func TestServiceRotateAPIKeyDelegatesToStore(t *testing.T) {
	store := &serviceStore{apiKey: "rotated-key"}
	service := NewService(store)

	got, err := service.RotateAPIKey(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("rotate api key: %v", err)
	}
	if got.APIKey != "rotated-key" || store.rotateOrgID != "org_1" {
		t.Fatalf("unexpected rotate result/store state: result=%#v store=%#v", got, store)
	}
}

func TestServiceImpersonateUsersDelegatesToStore(t *testing.T) {
	store := &serviceStore{
		impersonateRows: []ImpersonateMembership{{ID: "membership_1"}},
	}
	service := NewService(store)

	got, err := service.ImpersonateUsers(context.Background(), "ada")
	if err != nil {
		t.Fatalf("impersonate users: %v", err)
	}
	if len(got) != 1 || got[0].ID != "membership_1" || store.impersonateName != "ada" {
		t.Fatalf("unexpected impersonate result/store: result=%#v store=%#v", got, store)
	}
}

func TestServiceJoinOrganizationRejectsInvalidRequestWithoutStoreCall(t *testing.T) {
	store := &serviceStore{}
	service := NewService(store)

	got, err := service.JoinOrganization(context.Background(), "user_1", JoinOrganizationRequest{
		InviteID:       "invite_1",
		OrganizationID: "org_2",
		Role:           "OWNER",
	})
	if err != nil {
		t.Fatalf("join organization: %v", err)
	}
	if got.ID != nil {
		t.Fatalf("expected nil id, got %#v", got)
	}
	if store.joinUserID != "" {
		t.Fatalf("did not expect store call: %#v", store)
	}
}

func TestServiceJoinOrganizationDelegatesToStore(t *testing.T) {
	joinedID := "org_2"
	store := &serviceStore{joinOrgID: &joinedID}
	service := NewService(store)

	got, err := service.JoinOrganization(context.Background(), "user_1", JoinOrganizationRequest{
		InviteID:             "invite_1",
		OrganizationID:       "org_2",
		Role:                 "USER",
		EnforceStandardLimit: true,
	})
	if err != nil {
		t.Fatalf("join organization: %v", err)
	}
	if got.ID == nil || *got.ID != "org_2" {
		t.Fatalf("unexpected response: %#v", got)
	}
	if store.joinUserID != "user_1" || store.joinRequest.InviteID != "invite_1" || !store.joinRequest.EnforceStandardLimit {
		t.Fatalf("unexpected store call: %#v", store)
	}
}

type serviceStore struct {
	personalUserID  string
	personalReq     PersonalRequest
	orgs            []Organization
	impersonateRows []ImpersonateMembership
	impersonateName string
	apiKey          string
	rotateOrgID     string
	joinUserID      string
	joinRequest     JoinOrganizationRequest
	joinOrgID       *string
}

func (s *serviceStore) Personal(_ context.Context, _ string) (Personal, error) {
	return Personal{}, nil
}

func (s *serviceStore) UpdatePersonal(_ context.Context, userID string, req PersonalRequest) error {
	s.personalUserID = userID
	s.personalReq = req
	return nil
}

func (s *serviceStore) EmailNotifications(_ context.Context, _ string) (EmailNotifications, error) {
	return EmailNotifications{}, nil
}

func (s *serviceStore) UpdateEmailNotifications(_ context.Context, _ string, _ EmailNotifications) error {
	return nil
}

func (s *serviceStore) Organizations(_ context.Context, _ string) ([]Organization, error) {
	return s.orgs, nil
}

func (s *serviceStore) ImpersonateUsers(_ context.Context, name string) ([]ImpersonateMembership, error) {
	s.impersonateName = name
	return s.impersonateRows, nil
}

func (s *serviceStore) RotateAPIKey(_ context.Context, orgID string) (APIKeyResponse, error) {
	s.rotateOrgID = orgID
	return APIKeyResponse{APIKey: s.apiKey}, nil
}

func (s *serviceStore) AddUserToOrg(_ context.Context, userID string, req JoinOrganizationRequest) (*string, error) {
	s.joinUserID = userID
	s.joinRequest = req
	return s.joinOrgID, nil
}
