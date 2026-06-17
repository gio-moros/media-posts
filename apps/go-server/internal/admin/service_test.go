package admin

import (
	"context"
	"testing"
)

func TestServiceClampsListErrorPagination(t *testing.T) {
	store := &adminMemoryStore{}
	service := NewService(store)

	_, err := service.ListErrors(context.Background(), ListErrorsParams{Page: -3, Limit: 500})
	if err != nil {
		t.Fatalf("list errors: %v", err)
	}
	if store.params.Page != 0 || store.params.Limit != 100 {
		t.Fatalf("pagination was not clamped: %#v", store.params)
	}
}

func TestServiceListPlatformsReturnsEmptySlice(t *testing.T) {
	service := NewService(&adminMemoryStore{})

	got, err := service.ListPlatforms(context.Background())
	if err != nil {
		t.Fatalf("list platforms: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("expected empty slice, got %#v", got)
	}
}

type adminMemoryStore struct {
	params ListErrorsParams
}

func (s *adminMemoryStore) ListErrors(_ context.Context, params ListErrorsParams) (ErrorsResponse, error) {
	s.params = params
	return ErrorsResponse{}, nil
}

func (s *adminMemoryStore) ListPlatforms(_ context.Context) ([]string, error) {
	return nil, nil
}

func (s *adminMemoryStore) Stats(_ context.Context, params StatsParams) (StatsResponse, error) {
	return StatsResponse{From: params.From.Format("2006-01-02"), To: params.To.Format("2006-01-02")}, nil
}
