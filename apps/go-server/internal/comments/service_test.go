package comments

import (
	"context"
	"testing"
	"time"
)

func TestServiceListReturnsWrappedComments(t *testing.T) {
	store := &recordingStore{
		comments: []Comment{
			{
				ID:             "comment_1",
				Content:        "Looks good",
				OrganizationID: "org_1",
				PostID:         "post_1",
				UserID:         "user_1",
				CreatedAt:      time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
				UpdatedAt:      time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
			},
		},
	}
	service := NewService(store)

	got, err := service.ListByPost(context.Background(), "post_1")
	if err != nil {
		t.Fatalf("list comments: %v", err)
	}

	if store.listPostID != "post_1" {
		t.Fatalf("unexpected post id %q", store.listPostID)
	}
	if len(got.Comments) != 1 || got.Comments[0].ID != "comment_1" {
		t.Fatalf("unexpected comments: %#v", got)
	}
}

func TestServiceCreateDelegatesToStore(t *testing.T) {
	store := &recordingStore{
		created: Comment{
			ID:             "comment_1",
			Content:        "Looks good",
			OrganizationID: "org_1",
			PostID:         "post_1",
			UserID:         "user_1",
			CreatedAt:      time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
			UpdatedAt:      time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
		},
	}
	service := NewService(store)

	got, err := service.Create(context.Background(), CreateComment{
		OrganizationID: "org_1",
		PostID:         "post_1",
		UserID:         "user_1",
		Content:        "Looks good",
	})
	if err != nil {
		t.Fatalf("create comment: %v", err)
	}

	if store.createdReq.OrganizationID != "org_1" || store.createdReq.PostID != "post_1" || store.createdReq.UserID != "user_1" {
		t.Fatalf("unexpected create request: %#v", store.createdReq)
	}
	if got.ID != "comment_1" || got.Content != "Looks good" {
		t.Fatalf("unexpected comment: %#v", got)
	}
}

type recordingStore struct {
	listPostID string
	comments   []Comment
	createdReq CreateComment
	created    Comment
}

func (s *recordingStore) CommentsByPost(_ context.Context, postID string) ([]Comment, error) {
	s.listPostID = postID
	return s.comments, nil
}

func (s *recordingStore) CreateComment(_ context.Context, req CreateComment) (Comment, error) {
	s.createdReq = req
	return s.created, nil
}
