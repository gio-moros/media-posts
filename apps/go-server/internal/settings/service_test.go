package settings

import (
	"context"
	"testing"
	"time"
)

func TestServiceUpdateShortlinkRejectsInvalidPreference(t *testing.T) {
	service := NewService(&serviceStore{})

	_, err := service.UpdateShortlink(context.Background(), "org_1", "MAYBE")
	if err != ErrInvalidShortlinkPreference {
		t.Fatalf("expected ErrInvalidShortlinkPreference, got %v", err)
	}
}

func TestServiceUpdateShortlinkAcceptsKnownPreference(t *testing.T) {
	store := &serviceStore{}
	service := NewService(store)

	got, err := service.UpdateShortlink(context.Background(), "org_1", ShortlinkYes)
	if err != nil {
		t.Fatalf("update shortlink: %v", err)
	}
	if got.Shortlink != ShortlinkYes || store.updatedOrgID != "org_1" || store.updatedShortlink != ShortlinkYes {
		t.Fatalf("unexpected result/store state: result=%#v store=%#v", got, store)
	}
}

type serviceStore struct {
	updatedOrgID     string
	updatedShortlink string
}

func (s *serviceStore) Shortlink(_ context.Context, _ string) (ShortlinkResponse, error) {
	return ShortlinkResponse{Shortlink: ShortlinkAsk}, nil
}

func (s *serviceStore) UpdateShortlink(_ context.Context, orgID string, shortlink string) (Organization, error) {
	s.updatedOrgID = orgID
	s.updatedShortlink = shortlink
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	return Organization{ID: orgID, Name: "Acme", CreatedAt: now, UpdatedAt: now, Shortlink: shortlink}, nil
}
