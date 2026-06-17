package analytics

import (
	"context"
	"errors"
)

var ErrInvalidIntegration = errors.New("Invalid integration")

type Store interface {
	Integration(ctx context.Context, orgID string, integrationID string) (*Integration, error)
	Post(ctx context.Context, orgID string, postID string) (*Post, error)
}

type Service struct {
	store Store
}

type Integration struct {
	ID                 string
	InternalID         string
	OrganizationID     string
	ProviderIdentifier string
	Type               string
	Token              string
}

type Post struct {
	ID          string
	ReleaseID   *string
	Integration Integration
}

type DataPoint struct {
	Total int    `json:"total"`
	Date  string `json:"date"`
}

type DataSet struct {
	Label            string      `json:"label"`
	Data             []DataPoint `json:"data"`
	PercentageChange float64     `json:"percentageChange"`
	Average          bool        `json:"average,omitempty"`
}

type MissingResponse struct {
	Missing bool `json:"missing"`
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) IntegrationAnalytics(ctx context.Context, orgID string, integrationID string, _ string) ([]DataSet, error) {
	integration, err := s.store.Integration(ctx, orgID, integrationID)
	if err != nil {
		return nil, err
	}
	if integration == nil {
		return nil, ErrInvalidIntegration
	}
	if integration.Type != "social" {
		return []DataSet{}, nil
	}

	return []DataSet{}, nil
}

func (s *Service) PostAnalytics(ctx context.Context, orgID string, postID string, _ int) (any, error) {
	post, err := s.store.Post(ctx, orgID, postID)
	if err != nil {
		return nil, err
	}
	if post == nil || post.ReleaseID == nil || *post.ReleaseID == "" {
		return []DataSet{}, nil
	}
	if *post.ReleaseID == "missing" {
		return MissingResponse{Missing: true}, nil
	}

	return []DataSet{}, nil
}
