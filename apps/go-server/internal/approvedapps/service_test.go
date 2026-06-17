package approvedapps

import (
	"context"
	"testing"
)

func TestServiceRevokeReturnsSuccess(t *testing.T) {
	store := &serviceStore{}
	service := NewService(store)

	got, err := service.Revoke(context.Background(), "user_1", "auth_1")
	if err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if !got.Success || store.userID != "user_1" || store.id != "auth_1" {
		t.Fatalf("unexpected result/store state: result=%#v store=%#v", got, store)
	}
}

type serviceStore struct {
	userID string
	id     string
}

func (s *serviceStore) List(_ context.Context, _ string) ([]Authorization, error) {
	return nil, nil
}

func (s *serviceStore) Revoke(_ context.Context, userID string, id string) error {
	s.userID = userID
	s.id = id
	return nil
}
