package signatures

import (
	"context"
	"testing"
)

func TestServiceCreateOrUpdateGeneratesCreateID(t *testing.T) {
	store := &serviceStore{}
	service := NewService(store)
	service.idGen = func() string { return "generated_1" }

	got, err := service.CreateOrUpdate(context.Background(), "org_1", SignatureRequest{
		Content: "Thanks",
		AutoAdd: true,
	}, "signature_1")
	if err != nil {
		t.Fatalf("create or update: %v", err)
	}
	if got.ID != "signature_1" {
		t.Fatalf("unexpected mutation result: %#v", got)
	}
	if store.savedOrgID != "org_1" || store.saved.ID != "signature_1" || store.saved.CreateID != "generated_1" || !store.saved.AutoAdd {
		t.Fatalf("unexpected saved request: org=%q req=%#v", store.savedOrgID, store.saved)
	}
}

func TestServiceRejectsMissingOrganization(t *testing.T) {
	service := NewService(&serviceStore{})

	_, err := service.CreateOrUpdate(context.Background(), "", SignatureRequest{Content: "Thanks"}, "")
	if err != ErrInvalidSignature {
		t.Fatalf("expected ErrInvalidSignature, got %v", err)
	}
}

type serviceStore struct {
	savedOrgID string
	saved      SaveRequest
}

func (s *serviceStore) List(_ context.Context, _ string) ([]Signature, error) {
	return nil, nil
}

func (s *serviceStore) Default(_ context.Context, _ string) (*Signature, error) {
	return nil, nil
}

func (s *serviceStore) CreateOrUpdate(_ context.Context, orgID string, req SaveRequest) (MutationResult, error) {
	s.savedOrgID = orgID
	s.saved = req
	if req.ID != "" {
		return MutationResult{ID: req.ID}, nil
	}
	return MutationResult{ID: req.CreateID}, nil
}

func (s *serviceStore) Delete(_ context.Context, _ string, _ string) (Signature, error) {
	return Signature{}, nil
}
