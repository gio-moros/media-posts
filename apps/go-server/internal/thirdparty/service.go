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
	store     Store
	jwtSecret string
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

type FunctionResponse struct {
	Results []any `json:"results,omitempty"`
	Pages   int   `json:"pages,omitempty"`
}

func NewService(store Store, jwtSecret string) *Service {
	return &Service{store: store, jwtSecret: jwtSecret}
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
	encrypted, err := authcompat.FixedEncryption(apiKey, s.jwtSecret)
	if err != nil {
		return SaveResponse{}, err
	}
	internalID := apiKey
	if len(apiKey) > 8 {
		internalID = apiKey[len(apiKey)-8:]
	}
	row, err := s.store.Save(ctx, orgID, SaveRecord{
		Identifier: identifier,
		Name:       provider.Title,
		InternalID: internalID,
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

func (s *Service) Submit(ctx context.Context, orgID string, id string, _ map[string]any) (map[string]any, error) {
	row, err := s.store.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrNotFound
	}
	return map[string]any{"success": false, "reason": "third-party provider execution is not implemented in the Go migration yet"}, nil
}

func (s *Service) CallFunction(ctx context.Context, orgID string, id string, functionName string, _ map[string]any) (any, error) {
	row, err := s.store.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrNotFound
	}
	switch functionName {
	case "listMedia":
		return FunctionResponse{Results: []any{}, Pages: 1}, nil
	case "avatars", "voices":
		return []any{}, nil
	default:
		return map[string]any{"success": false, "reason": "third-party provider function is not implemented in the Go migration yet"}, nil
	}
}

func (s *Service) ImportMedia(ctx context.Context, orgID string, id string, _ ImportMediaRequest) ([]any, error) {
	row, err := s.store.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrNotFound
	}
	return []any{}, nil
}
