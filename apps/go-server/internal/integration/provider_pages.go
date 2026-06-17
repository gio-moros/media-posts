package integration

import (
	"context"
	"errors"
	"strings"
)

var (
	ErrProviderPageInvalidRequest = errors.New("Invalid request")
	ErrProviderPageNotSupported   = errors.New("Provider does not support page selection")
)

type ProviderPageFetcher interface {
	FetchPageInformation(ctx context.Context, token string, data map[string]any) (ProviderPageInformation, error)
}

type ProviderPageInformation struct {
	ID          string
	Picture     string
	Name        string
	AccessToken string
	Username    string
}

type ProviderPageConnectResponse struct {
	Success bool `json:"success"`
}

type providerPageSaver interface {
	SaveProviderPage(ctx context.Context, orgID string, integrationID string, page ProviderPageInformation) error
}

func (s *Service) RegisterProviderPageFetcher(provider string, fetcher ProviderPageFetcher) {
	provider = strings.TrimSpace(provider)
	if provider == "" || fetcher == nil {
		return
	}
	if s.pageFetchers == nil {
		s.pageFetchers = map[string]ProviderPageFetcher{}
	}
	s.pageFetchers[provider] = fetcher
}

func (s *Service) SaveProviderPage(ctx context.Context, orgID string, integrationID string, data map[string]any) (ProviderPageConnectResponse, error) {
	if s.store == nil {
		return ProviderPageConnectResponse{}, ErrStoreUnavailable
	}
	existing, err := s.store.IntegrationByID(ctx, orgID, integrationID)
	if err != nil {
		return ProviderPageConnectResponse{}, err
	}
	if existing == nil {
		return ProviderPageConnectResponse{}, ErrIntegrationNotFound
	}
	if !existing.InBetweenSteps {
		return ProviderPageConnectResponse{}, ErrProviderPageInvalidRequest
	}
	fetcher := s.pageFetchers[existing.ProviderIdentifier]
	if fetcher == nil {
		return ProviderPageConnectResponse{}, ErrProviderPageNotSupported
	}
	page, err := fetcher.FetchPageInformation(ctx, existing.Token, data)
	if err != nil {
		return ProviderPageConnectResponse{}, err
	}
	page.ID = strings.TrimSpace(page.ID)
	if page.ID == "" {
		return ProviderPageConnectResponse{}, ErrProviderPageInvalidRequest
	}
	saver, ok := s.store.(providerPageSaver)
	if !ok {
		return ProviderPageConnectResponse{}, ErrStoreUnavailable
	}
	if err := saver.SaveProviderPage(ctx, orgID, integrationID, page); err != nil {
		return ProviderPageConnectResponse{}, err
	}
	return ProviderPageConnectResponse{Success: true}, nil
}
