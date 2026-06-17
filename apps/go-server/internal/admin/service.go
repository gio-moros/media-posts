package admin

import (
	"context"
	"time"
)

type Store interface {
	ListErrors(ctx context.Context, params ListErrorsParams) (ErrorsResponse, error)
	ListPlatforms(ctx context.Context) ([]string, error)
	Stats(ctx context.Context, params StatsParams) (StatsResponse, error)
}

type Service struct {
	store Store
}

type ListErrorsParams struct {
	Page         int
	Limit        int
	Platform     string
	Email        string
	UnknownFirst bool
}

type ErrorsResponse struct {
	Items   []ErrorRow `json:"items"`
	Total   int        `json:"total"`
	Page    int        `json:"page"`
	Limit   int        `json:"limit"`
	HasMore bool       `json:"hasMore"`
}

type ErrorRow struct {
	ID             string            `json:"id"`
	Message        string            `json:"message"`
	Platform       string            `json:"platform"`
	OrganizationID string            `json:"organizationId"`
	PostID         string            `json:"postId"`
	Body           string            `json:"body"`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
	Organization   ErrorOrganization `json:"organization"`
	Post           ErrorPost         `json:"post"`
}

type ErrorOrganization struct {
	ID    string                  `json:"id"`
	Name  string                  `json:"name"`
	Users []ErrorOrganizationUser `json:"users"`
}

type ErrorOrganizationUser struct {
	User ErrorUser `json:"user"`
}

type ErrorUser struct {
	ID    string  `json:"id"`
	Email string  `json:"email"`
	Name  *string `json:"name"`
}

type ErrorPost struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

type StatsParams struct {
	From        time.Time
	To          time.Time
	UnknownOnly bool
}

type StatsResponse struct {
	From      string     `json:"from"`
	To        string     `json:"to"`
	Errors    StatsBlock `json:"errors"`
	Posts     StatsBlock `json:"posts"`
	Connected StatsBlock `json:"connected"`
}

type StatsBlock struct {
	Total     int         `json:"total"`
	PerSocial []PerSocial `json:"perSocial"`
}

type PerSocial struct {
	Provider string `json:"provider"`
	Count    int    `json:"count"`
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) ListErrors(ctx context.Context, params ListErrorsParams) (ErrorsResponse, error) {
	if params.Page < 0 {
		params.Page = 0
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}
	if params.Limit > 100 {
		params.Limit = 100
	}
	return s.store.ListErrors(ctx, params)
}

func (s *Service) ListPlatforms(ctx context.Context) ([]string, error) {
	rows, err := s.store.ListPlatforms(ctx)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return []string{}, nil
	}
	return rows, nil
}

func (s *Service) Stats(ctx context.Context, params StatsParams) (StatsResponse, error) {
	return s.store.Stats(ctx, params)
}
