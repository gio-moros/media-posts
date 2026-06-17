package thirdparty

import (
	"context"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

func TestServiceListsProvidersAndSavedMetadata(t *testing.T) {
	service := NewService(&thirdPartyMemoryStore{
		saved: []SavedIntegration{{ID: "third_1", Name: "HeyGen", Identifier: "heygen"}},
	}, "postiz-secret")

	providers := service.ListProviders(context.Background())
	if len(providers) != 2 || providers[0].Identifier != "heygen" || providers[1].Identifier != "reelfarm" {
		t.Fatalf("unexpected providers: %#v", providers)
	}
	saved, err := service.ListSaved(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("list saved: %v", err)
	}
	if len(saved) != 1 || saved[0].Title != "HeyGen" || saved[0].Position != "media" {
		t.Fatalf("saved metadata was not enriched: %#v", saved)
	}
}

func TestServiceAddAPIKeyEncryptsAndSavesIntegration(t *testing.T) {
	store := &thirdPartyMemoryStore{}
	service := NewService(store, "postiz-secret")

	result, err := service.AddAPIKey(context.Background(), "org_1", "reelfarm", "secret-api-key")
	if err != nil {
		t.Fatalf("add api key: %v", err)
	}
	if result.ID != "third_1" {
		t.Fatalf("unexpected result: %#v", result)
	}
	if store.save.Identifier != "reelfarm" || store.save.Name != "Reel.Farm" || store.save.InternalID != "-api-key" {
		t.Fatalf("unexpected save record: %#v", store.save)
	}
	decrypted, err := authcompat.FixedDecryption(store.save.APIKey, "postiz-secret")
	if err != nil {
		t.Fatalf("decrypt saved api key: %v", err)
	}
	if decrypted != "secret-api-key" {
		t.Fatalf("unexpected decrypted key %q", decrypted)
	}
}

func TestServiceProviderFunctionFallbacks(t *testing.T) {
	service := NewService(&thirdPartyMemoryStore{integration: &Integration{ID: "third_1", OrganizationID: "org_1", Identifier: "reelfarm"}}, "postiz-secret")

	result, err := service.CallFunction(context.Background(), "org_1", "third_1", "listMedia", nil)
	if err != nil {
		t.Fatalf("call function: %v", err)
	}
	media, ok := result.(FunctionResponse)
	if !ok || media.Pages != 1 || len(media.Results) != 0 {
		t.Fatalf("unexpected function result: %#v", result)
	}
	imported, err := service.ImportMedia(context.Background(), "org_1", "third_1", ImportMediaRequest{})
	if err != nil {
		t.Fatalf("import media: %v", err)
	}
	if len(imported) != 0 {
		t.Fatalf("expected empty import result, got %#v", imported)
	}
}

type thirdPartyMemoryStore struct {
	saved       []SavedIntegration
	save        SaveRecord
	integration *Integration
	deletedID   string
}

func (s *thirdPartyMemoryStore) ListSaved(_ context.Context, _ string) ([]SavedIntegration, error) {
	return s.saved, nil
}

func (s *thirdPartyMemoryStore) GetByID(_ context.Context, _ string, _ string) (*Integration, error) {
	return s.integration, nil
}

func (s *thirdPartyMemoryStore) Save(_ context.Context, _ string, req SaveRecord) (Integration, error) {
	s.save = req
	return Integration{ID: "third_1", Identifier: req.Identifier, Name: req.Name}, nil
}

func (s *thirdPartyMemoryStore) Delete(_ context.Context, _ string, id string) (Integration, error) {
	s.deletedID = id
	return Integration{ID: id}, nil
}
