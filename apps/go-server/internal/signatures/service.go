package signatures

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"
)

var ErrInvalidSignature = errors.New("invalid signature")

type Store interface {
	List(ctx context.Context, orgID string) ([]Signature, error)
	Default(ctx context.Context, orgID string) (*Signature, error)
	CreateOrUpdate(ctx context.Context, orgID string, req SaveRequest) (MutationResult, error)
	Delete(ctx context.Context, orgID string, id string) (Signature, error)
}

type Service struct {
	store Store
	idGen func() string
}

type Signature struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organizationId"`
	Content        string     `json:"content"`
	AutoAdd        bool       `json:"autoAdd"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	DeletedAt      *time.Time `json:"deletedAt"`
}

type SignatureRequest struct {
	Content string
	AutoAdd bool
}

type SaveRequest struct {
	ID       string
	CreateID string
	Content  string
	AutoAdd  bool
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

func (s *Service) List(ctx context.Context, orgID string) ([]Signature, error) {
	return s.store.List(ctx, orgID)
}

func (s *Service) Default(ctx context.Context, orgID string) (*Signature, error) {
	return s.store.Default(ctx, orgID)
}

func (s *Service) CreateOrUpdate(ctx context.Context, orgID string, req SignatureRequest, id string) (MutationResult, error) {
	if orgID == "" {
		return MutationResult{}, ErrInvalidSignature
	}
	return s.store.CreateOrUpdate(ctx, orgID, SaveRequest{
		ID:       id,
		CreateID: s.idGen(),
		Content:  req.Content,
		AutoAdd:  req.AutoAdd,
	})
}

func (s *Service) Delete(ctx context.Context, orgID string, id string) (Signature, error) {
	if orgID == "" || id == "" {
		return Signature{}, ErrInvalidSignature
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
