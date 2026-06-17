package announcements

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidAnnouncement = errors.New("invalid announcement")

type Store interface {
	List(ctx context.Context) ([]Announcement, error)
	Create(ctx context.Context, req CreateRecord) (Announcement, error)
	Delete(ctx context.Context, id string) (Announcement, error)
}

type Service struct {
	store Store
	idGen func() string
}

type Announcement struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Color       string    `json:"color"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Request struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Color       string `json:"color"`
}

type CreateRecord struct {
	ID          string
	Title       string
	Description string
	Color       string
}

func NewService(store Store) *Service {
	return &Service{store: store, idGen: randomUUID}
}

func (s *Service) List(ctx context.Context) ([]Announcement, error) {
	rows, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return []Announcement{}, nil
	}
	return rows, nil
}

func (s *Service) Create(ctx context.Context, req Request) (Announcement, error) {
	title := strings.TrimSpace(req.Title)
	description := strings.TrimSpace(req.Description)
	if title == "" || description == "" {
		return Announcement{}, ErrInvalidAnnouncement
	}
	color := req.Color
	if color != "INFO" && color != "WARNING" && color != "ERROR" {
		color = "INFO"
	}
	return s.store.Create(ctx, CreateRecord{
		ID:          s.idGen(),
		Title:       title,
		Description: description,
		Color:       color,
	})
}

func (s *Service) Delete(ctx context.Context, id string) (Announcement, error) {
	if strings.TrimSpace(id) == "" {
		return Announcement{}, ErrInvalidAnnouncement
	}
	return s.store.Delete(ctx, id)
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
