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

func TestServiceUsesProviderClientForValidationFunctionsAndImports(t *testing.T) {
	encrypted, err := authcompat.FixedEncryption("secret-api-key", "postiz-secret")
	if err != nil {
		t.Fatalf("encrypt api key: %v", err)
	}
	store := &thirdPartyMemoryStore{
		integration: &Integration{
			ID:             "third_1",
			OrganizationID: "org_1",
			Identifier:     "reelfarm",
			APIKey:         encrypted,
		},
	}
	client := &recordingProviderClient{
		connection: ProviderConnection{Name: "Reel Farm Account", Username: "reelfarm", ID: "acct_1"},
		functionResult: FunctionResponse{
			Results: []any{ProviderMedia{ID: "video_1", URL: "https://cdn.example/video.mp4", Name: "ugc", Type: "video"}},
			Pages:   1,
		},
		importItems: []ImportMediaItem{{URL: "https://cdn.example/video.mp4?token=abc", Name: "UGC"}},
		submitURL:   "https://cdn.example/generated.mp4",
	}
	importer := &recordingMediaImporter{}
	service := NewService(store, "postiz-secret")
	service.RegisterProviderClient("reelfarm", client)
	service.SetMediaImporter(importer)

	added, err := service.AddAPIKey(context.Background(), "org_1", "reelfarm", "secret-api-key")
	if err != nil {
		t.Fatalf("add api key: %v", err)
	}
	if added.ID != "third_1" || store.save.Name != "Reel Farm Account" || store.save.InternalID != "acct_1" {
		t.Fatalf("unexpected saved provider connection: result=%#v save=%#v", added, store.save)
	}

	functionResult, err := service.CallFunction(context.Background(), "org_1", "third_1", "listMedia", map[string]any{"page": float64(2)})
	if err != nil {
		t.Fatalf("call function: %v", err)
	}
	if client.functionAPIKey != "secret-api-key" || client.functionName != "listMedia" {
		t.Fatalf("provider function was not called with decrypted key: %#v", client)
	}
	if response, ok := functionResult.(FunctionResponse); !ok || response.Pages != 1 || len(response.Results) != 1 {
		t.Fatalf("unexpected function response: %#v", functionResult)
	}

	imported, err := service.ImportMedia(context.Background(), "org_1", "third_1", ImportMediaRequest{Items: []ImportMediaItem{{URL: "https://cdn.example/video.mp4", Name: "UGC"}}})
	if err != nil {
		t.Fatalf("import media: %v", err)
	}
	if len(imported) != 1 || importer.url != "https://cdn.example/video.mp4?token=abc" || importer.name != "UGC" {
		t.Fatalf("unexpected import result: imported=%#v importer=%#v", imported, importer)
	}

	submitted, err := service.Submit(context.Background(), "org_1", "third_1", map[string]any{"voice": "hello"})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if submitted["success"] != true || importer.url != "https://cdn.example/generated.mp4" {
		t.Fatalf("unexpected submit result: submitted=%#v importer=%#v", submitted, importer)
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

type recordingProviderClient struct {
	connection     ProviderConnection
	functionResult any
	importItems    []ImportMediaItem
	submitURL      string
	functionAPIKey string
	functionName   string
}

func (c *recordingProviderClient) CheckConnection(_ context.Context, _ string) (ProviderConnection, bool, error) {
	return c.connection, true, nil
}

func (c *recordingProviderClient) Submit(_ context.Context, _ string, _ map[string]any) (string, error) {
	return c.submitURL, nil
}

func (c *recordingProviderClient) CallFunction(_ context.Context, apiKey string, functionName string, _ map[string]any) (any, bool, error) {
	c.functionAPIKey = apiKey
	c.functionName = functionName
	return c.functionResult, true, nil
}

func (c *recordingProviderClient) ImportMedia(_ context.Context, _ string, _ []ImportMediaItem) ([]ImportMediaItem, bool, error) {
	return c.importItems, true, nil
}

type recordingMediaImporter struct {
	orgID string
	url   string
	name  string
}

func (i *recordingMediaImporter) ImportRemoteMedia(_ context.Context, orgID string, rawURL string, name string) (any, error) {
	i.orgID = orgID
	i.url = rawURL
	i.name = name
	return map[string]string{"url": rawURL, "name": name}, nil
}
