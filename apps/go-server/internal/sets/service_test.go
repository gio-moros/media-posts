package sets

import (
	"context"
	"testing"
)

func TestServiceCreateGeneratesIDWhenMissing(t *testing.T) {
	store := &serviceStore{}
	service := NewService(store)
	service.idGen = func() string { return "generated_1" }

	got, err := service.Create(context.Background(), "org_1", SetRequest{
		Name:    "Launch set",
		Content: `[{"content":"Hello"}]`,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.ID != "generated_1" {
		t.Fatalf("unexpected mutation result: %#v", got)
	}
	if store.saved.CreateID != "generated_1" || store.saved.ID != "" || store.saved.Name != "Launch set" {
		t.Fatalf("unexpected saved request: %#v", store.saved)
	}
}

func TestServiceCreateKeepsProvidedIDForUpsertCreate(t *testing.T) {
	store := &serviceStore{}
	service := NewService(store)
	service.idGen = func() string { return "generated_1" }

	got, err := service.Create(context.Background(), "org_1", SetRequest{
		ID:      "set_1",
		Name:    "Launch set",
		Content: `[]`,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.ID != "set_1" || store.saved.CreateID != "set_1" {
		t.Fatalf("expected provided id to be reused, got result=%#v req=%#v", got, store.saved)
	}
}

type serviceStore struct {
	saved SaveRequest
}

func (s *serviceStore) List(_ context.Context, _ string) ([]Set, error) {
	return nil, nil
}

func (s *serviceStore) Create(_ context.Context, _ string, req SaveRequest) (MutationResult, error) {
	s.saved = req
	return MutationResult{ID: req.CreateID}, nil
}

func (s *serviceStore) Delete(_ context.Context, _ string, _ string) (Set, error) {
	return Set{}, nil
}
