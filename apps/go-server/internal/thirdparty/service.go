package thirdparty

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

var (
	ErrInvalidThirdParty = errors.New("invalid third-party integration")
	ErrNotFound          = errors.New("third-party integration not found")
)

type Store interface {
	ListSaved(ctx context.Context, orgID string) ([]SavedIntegration, error)
	GetByID(ctx context.Context, orgID string, id string) (*Integration, error)
	Save(ctx context.Context, orgID string, req SaveRecord) (Integration, error)
	Delete(ctx context.Context, orgID string, id string) (Integration, error)
}

type Service struct {
	store         Store
	jwtSecret     string
	providers     map[string]ProviderClient
	mediaImporter MediaImporter
}

type Provider struct {
	Identifier  string  `json:"identifier"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Position    string  `json:"position,omitempty"`
	Fields      []Field `json:"fields"`
}

type Field struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Placeholder string `json:"placeholder"`
}

type SavedIntegration struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Identifier  string  `json:"identifier"`
	Title       string  `json:"title,omitempty"`
	Description string  `json:"description,omitempty"`
	Position    string  `json:"position,omitempty"`
	Fields      []Field `json:"fields,omitempty"`
}

type Integration struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organizationId"`
	Identifier     string     `json:"identifier"`
	Name           string     `json:"name"`
	InternalID     string     `json:"internalId"`
	APIKey         string     `json:"apiKey"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	DeletedAt      *time.Time `json:"deletedAt"`
}

type SaveRecord struct {
	ID         string
	Identifier string
	Name       string
	InternalID string
	APIKey     string
}

type SaveResponse struct {
	ID string `json:"id"`
}

type ImportMediaRequest struct {
	Items []ImportMediaItem `json:"items"`
}

type ImportMediaItem struct {
	URL  string `json:"url"`
	Name string `json:"name"`
}

type ProviderConnection struct {
	Name     string
	Username string
	ID       string
}

type ProviderMedia struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	Thumbnail string `json:"thumbnail,omitempty"`
	Name      string `json:"name"`
	Type      string `json:"type"`
}

type FunctionResponse struct {
	Results []any `json:"results,omitempty"`
	Pages   int   `json:"pages,omitempty"`
}

type ProviderClient interface {
	CheckConnection(ctx context.Context, apiKey string) (ProviderConnection, bool, error)
	Submit(ctx context.Context, apiKey string, data map[string]any) (string, error)
	CallFunction(ctx context.Context, apiKey string, functionName string, data map[string]any) (any, bool, error)
	ImportMedia(ctx context.Context, apiKey string, items []ImportMediaItem) ([]ImportMediaItem, bool, error)
}

type MediaImporter interface {
	ImportRemoteMedia(ctx context.Context, orgID string, rawURL string, name string) (any, error)
}

type MediaImportFunc func(ctx context.Context, orgID string, rawURL string, name string) (any, error)

func (f MediaImportFunc) ImportRemoteMedia(ctx context.Context, orgID string, rawURL string, name string) (any, error) {
	return f(ctx, orgID, rawURL, name)
}

func NewService(store Store, jwtSecret string) *Service {
	return &Service{store: store, jwtSecret: jwtSecret, providers: map[string]ProviderClient{}}
}

func (s *Service) RegisterProviderClient(identifier string, client ProviderClient) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" || client == nil {
		return
	}
	if s.providers == nil {
		s.providers = map[string]ProviderClient{}
	}
	s.providers[identifier] = client
}

func (s *Service) SetMediaImporter(importer MediaImporter) {
	s.mediaImporter = importer
}

func Providers() []Provider {
	return []Provider{
		{
			Identifier:  "heygen",
			Title:       "HeyGen",
			Description: "HeyGen is a platform for creating AI-generated avatars videos.",
			Position:    "media",
			Fields:      []Field{},
		},
		{
			Identifier:  "reelfarm",
			Title:       "Reel.Farm",
			Description: "Import UGC and greenscreen videos from your Reel.Farm account.",
			Position:    "media-library",
			Fields:      []Field{},
		},
	}
}

func ProviderByIdentifier(identifier string) (Provider, bool) {
	for _, provider := range Providers() {
		if provider.Identifier == identifier {
			return provider, true
		}
	}
	return Provider{}, false
}

func (s *Service) ListProviders(_ context.Context) []Provider {
	return Providers()
}

func (s *Service) ListSaved(ctx context.Context, orgID string) ([]SavedIntegration, error) {
	rows, err := s.store.ListSaved(ctx, orgID)
	if err != nil {
		return nil, err
	}
	result := make([]SavedIntegration, 0, len(rows))
	for _, row := range rows {
		if provider, ok := ProviderByIdentifier(row.Identifier); ok {
			row.Title = provider.Title
			row.Description = provider.Description
			row.Position = provider.Position
			row.Fields = provider.Fields
		}
		result = append(result, row)
	}
	return result, nil
}

func (s *Service) AddAPIKey(ctx context.Context, orgID string, identifier string, apiKey string) (SaveResponse, error) {
	provider, ok := ProviderByIdentifier(identifier)
	if !ok || orgID == "" || strings.TrimSpace(apiKey) == "" {
		return SaveResponse{}, ErrInvalidThirdParty
	}
	connection := ProviderConnection{
		Name:     provider.Title,
		Username: provider.Identifier,
		ID:       lastAPIKeySegment(apiKey),
	}
	if client := s.providerClient(identifier); client != nil {
		loaded, valid, err := client.CheckConnection(ctx, apiKey)
		if err != nil {
			return SaveResponse{}, err
		}
		if !valid {
			return SaveResponse{}, ErrInvalidThirdParty
		}
		connection = loaded
	}
	encrypted, err := authcompat.FixedEncryption(apiKey, s.jwtSecret)
	if err != nil {
		return SaveResponse{}, err
	}
	row, err := s.store.Save(ctx, orgID, SaveRecord{
		Identifier: identifier,
		Name:       valueOrDefault(connection.Name, provider.Title),
		InternalID: valueOrDefault(connection.ID, lastAPIKeySegment(apiKey)),
		APIKey:     encrypted,
	})
	if err != nil {
		return SaveResponse{}, err
	}
	return SaveResponse{ID: row.ID}, nil
}

func (s *Service) Delete(ctx context.Context, orgID string, id string) (Integration, error) {
	if orgID == "" || strings.TrimSpace(id) == "" {
		return Integration{}, ErrInvalidThirdParty
	}
	return s.store.Delete(ctx, orgID, id)
}

func (s *Service) Submit(ctx context.Context, orgID string, id string, data map[string]any) (map[string]any, error) {
	row, err := s.store.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrNotFound
	}
	client := s.providerClient(row.Identifier)
	if client == nil {
		return map[string]any{"success": false, "reason": "third-party provider execution is not available"}, nil
	}
	apiKey, err := s.decryptedAPIKey(row.APIKey)
	if err != nil {
		return nil, err
	}
	remoteURL, err := client.Submit(ctx, apiKey, data)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(remoteURL) == "" {
		return map[string]any{"success": false, "reason": "third-party provider did not return media"}, nil
	}
	if s.mediaImporter == nil {
		return map[string]any{"success": true, "url": remoteURL}, nil
	}
	imported, err := s.mediaImporter.ImportRemoteMedia(ctx, orgID, remoteURL, row.Identifier+"-media")
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "media": imported}, nil
}

func (s *Service) CallFunction(ctx context.Context, orgID string, id string, functionName string, data map[string]any) (any, error) {
	row, err := s.store.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrNotFound
	}
	client := s.providerClient(row.Identifier)
	if client == nil {
		return emptyFunctionFallback(functionName), nil
	}
	apiKey, err := s.decryptedAPIKey(row.APIKey)
	if err != nil {
		return nil, err
	}
	result, ok, err := client.CallFunction(ctx, apiKey, functionName, data)
	if err != nil {
		return nil, err
	}
	if !ok {
		return emptyFunctionFallback(functionName), nil
	}
	return result, nil
}

func (s *Service) ImportMedia(ctx context.Context, orgID string, id string, req ImportMediaRequest) ([]any, error) {
	row, err := s.store.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrNotFound
	}
	client := s.providerClient(row.Identifier)
	if client == nil {
		return []any{}, nil
	}
	apiKey, err := s.decryptedAPIKey(row.APIKey)
	if err != nil {
		return nil, err
	}
	items, ok, err := client.ImportMedia(ctx, apiKey, req.Items)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrInvalidThirdParty
	}
	results := make([]any, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.URL) == "" {
			continue
		}
		if s.mediaImporter == nil {
			results = append(results, item)
			continue
		}
		imported, err := s.mediaImporter.ImportRemoteMedia(ctx, orgID, item.URL, item.Name)
		if err != nil {
			return nil, err
		}
		results = append(results, imported)
	}
	return results, nil
}

func (s *Service) providerClient(identifier string) ProviderClient {
	if s == nil || s.providers == nil {
		return nil
	}
	return s.providers[strings.TrimSpace(identifier)]
}

func (s *Service) decryptedAPIKey(encrypted string) (string, error) {
	apiKey, err := authcompat.FixedDecryption(encrypted, s.jwtSecret)
	if err == nil {
		return apiKey, nil
	}
	return "", err
}

func emptyFunctionFallback(functionName string) any {
	switch functionName {
	case "listMedia":
		return FunctionResponse{Results: []any{}, Pages: 1}
	case "avatars", "voices":
		return []any{}
	default:
		return map[string]any{"success": false, "reason": "third-party provider function is not available"}
	}
}

func lastAPIKeySegment(apiKey string) string {
	apiKey = strings.TrimSpace(apiKey)
	if len(apiKey) > 8 {
		return apiKey[len(apiKey)-8:]
	}
	return apiKey
}

func valueOrDefault(value string, fallback string) string {
	value = strings.TrimSpace(value)
	if value != "" {
		return value
	}
	return fallback
}
