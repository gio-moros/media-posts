package comments

import (
	"context"
	"time"
)

type Store interface {
	CommentsByPost(ctx context.Context, postID string) ([]Comment, error)
	CreateComment(ctx context.Context, req CreateComment) (Comment, error)
}

type Service struct {
	store Store
}

type Comment struct {
	ID             string     `json:"id"`
	Content        string     `json:"content"`
	OrganizationID string     `json:"organizationId"`
	PostID         string     `json:"postId"`
	UserID         string     `json:"userId"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	DeletedAt      *time.Time `json:"deletedAt"`
}

type CreateComment struct {
	OrganizationID string
	PostID         string
	UserID         string
	Content        string
}

type ListResponse struct {
	Comments []Comment `json:"comments"`
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) ListByPost(ctx context.Context, postID string) (ListResponse, error) {
	comments, err := s.store.CommentsByPost(ctx, postID)
	if err != nil {
		return ListResponse{}, err
	}
	return ListResponse{Comments: comments}, nil
}

func (s *Service) Create(ctx context.Context, req CreateComment) (Comment, error) {
	return s.store.CreateComment(ctx, req)
}
