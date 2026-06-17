package sets

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"
)

var ErrInvalidSet = errors.New("invalid set")

type Store interface {
	List(ctx context.Context, orgID string) ([]Set, error)
	Create(ctx context.Context, orgID string, req SaveRequest) (MutationResult, error)
	Delete(ctx context.Context, orgID string, id string) (Set, error)
}

type Service struct {
	store Store
	idGen func() string
}

type Set struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organizationId"`
	Name           string    `json:"name"`
	Content        string    `json:"content"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type SetRequest struct {
	ID      string
	Name    string
	Content string
}

type SaveRequest struct {
	ID       string
	CreateID string
	Name     string
	Content  string
}

type MutationResult struct {
	ID string `json:"id"`
}

func NewService(store Store) *Service {
	return &Service{
		store: store,
		idGen: randomUUID,
	}
}

func (s *Service) List(ctx context.Context, orgID string) ([]Set, error) {
	if orgID == "" {
		return nil, ErrInvalidSet
	}
	return s.store.List(ctx, orgID)
}

func (s *Service) Create(ctx context.Context, orgID string, req SetRequest) (MutationResult, error) {
	if orgID == "" {
		return MutationResult{}, ErrInvalidSet
	}
	createID := req.ID
	if createID == "" {
		createID = s.idGen()
	}
	return s.store.Create(ctx, orgID, SaveRequest{
		ID:       req.ID,
		CreateID: createID,
		Name:     req.Name,
		Content:  req.Content,
	})
}

func (s *Service) Delete(ctx context.Context, orgID string, id string) (Set, error) {
	if orgID == "" || id == "" {
		return Set{}, ErrInvalidSet
	}
	return s.store.Delete(ctx, orgID, id)
}

func randomUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
