package announcements

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestServiceListNormalizesEmptyRows(t *testing.T) {
	service := NewService(&serviceStore{})

	got, err := service.List(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("expected empty slice, got %#v", got)
	}
}

func TestServiceCreateValidatesAndDefaultsColor(t *testing.T) {
	store := &serviceStore{}
	service := NewService(store)
	service.idGen = func() string { return "announcement_1" }

	got, err := service.Create(context.Background(), Request{Title: "  Update  ", Description: " Details ", Color: "BAD"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.ID != "announcement_1" || got.Color != "INFO" || store.created.Title != "Update" || store.created.Description != "Details" {
		t.Fatalf("unexpected announcement: got=%#v store=%#v", got, store)
	}

	_, err = service.Create(context.Background(), Request{Title: "", Description: "Details"})
	if !errors.Is(err, ErrInvalidAnnouncement) {
		t.Fatalf("expected ErrInvalidAnnouncement, got %v", err)
	}
}

func TestServiceDeleteValidatesID(t *testing.T) {
	service := NewService(&serviceStore{})

	_, err := service.Delete(context.Background(), "")
	if !errors.Is(err, ErrInvalidAnnouncement) {
		t.Fatalf("expected ErrInvalidAnnouncement, got %v", err)
	}
}

type serviceStore struct {
	rows    []Announcement
	created CreateRecord
	deleted string
}

func (s *serviceStore) List(_ context.Context) ([]Announcement, error) {
	return s.rows, nil
}

func (s *serviceStore) Create(_ context.Context, req CreateRecord) (Announcement, error) {
	s.created = req
	return Announcement{ID: req.ID, Title: req.Title, Description: req.Description, Color: req.Color, CreatedAt: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)}, nil
}

func (s *serviceStore) Delete(_ context.Context, id string) (Announcement, error) {
	s.deleted = id
	return Announcement{ID: id, Title: "Update", Description: "Details", Color: "INFO", CreatedAt: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)}, nil
}
