package publicagent

import (
	"context"
	"testing"
)

func TestServiceNewPostCreatesPopularPostAndReturnsAgentState(t *testing.T) {
	store := &recordingStore{}
	service := NewService(store)

	got, err := service.NewPost(context.Background(), " First sentence. Second sentence.")
	if err != nil {
		t.Fatalf("new post: %v", err)
	}

	if store.created.Category != "category" || store.created.Topic != "topic" || store.created.Content != "First sentence. Second sentence." || store.created.Hook != "First sentence." {
		t.Fatalf("unexpected created popular post: %#v", store.created)
	}
	if got.Category != "category" || got.Topic != "topic" || got.Hook != "First sentence." || len(got.Messages) != 1 || got.Messages[0].Content != "First sentence. Second sentence." {
		t.Fatalf("unexpected response: %#v", got)
	}
}

type recordingStore struct {
	created PopularPost
}

func (s *recordingStore) CreatePopularPost(_ context.Context, post PopularPost) (PopularPost, error) {
	s.created = post
	post.ID = "popular_1"
	return post, nil
}
