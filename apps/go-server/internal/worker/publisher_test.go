package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

func TestPublisherPublishesQueuedMockPost(t *testing.T) {
	store := &publisherStore{
		first: &WorkflowPost{
			ID:             "post_1",
			OrganizationID: "org_1",
			State:          posts.StateQueue,
			PublishDate:    time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC),
			Integration: WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		thread: []WorkflowPost{
			{
				ID:             "post_1",
				OrganizationID: "org_1",
				Content:        "Hello from Go",
				State:          posts.StateQueue,
				Integration: WorkflowIntegration{
					ID:                 "integration_1",
					OrganizationID:     "org_1",
					ProviderIdentifier: "mock",
					Name:               "Mock Channel",
				},
			},
		},
	}
	publisher := NewPublisher(store)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if err != nil {
		t.Fatalf("publish post: %v", err)
	}

	if store.firstLookup != (postLookup{orgID: "org_1", postID: "post_1"}) {
		t.Fatalf("unexpected first lookup: %#v", store.firstLookup)
	}
	if store.threadLookup != (postLookup{orgID: "org_1", postID: "post_1"}) {
		t.Fatalf("unexpected thread lookup: %#v", store.threadLookup)
	}
	if store.published.postID != "post_1" {
		t.Fatalf("expected post_1 published, got %#v", store.published)
	}
	if store.published.releaseID != "mock-post_1" {
		t.Fatalf("expected mock release id, got %q", store.published.releaseID)
	}
	if store.published.releaseURL != "https://mock.postiz.local/posts/post_1" {
		t.Fatalf("expected mock release URL, got %q", store.published.releaseURL)
	}
	if len(store.stateChanges) != 0 {
		t.Fatalf("expected no error state changes, got %#v", store.stateChanges)
	}
}

func TestPublisherMarksMissingPostAsError(t *testing.T) {
	store := &publisherStore{}
	publisher := NewPublisher(store)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "missing",
	})
	if !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("expected ErrPostNotFound, got %v", err)
	}

	if len(store.stateChanges) != 1 {
		t.Fatalf("expected one state change, got %#v", store.stateChanges)
	}
	if store.stateChanges[0] != (stateChange{postID: "missing", state: posts.StateError, message: "No Post"}) {
		t.Fatalf("unexpected state change: %#v", store.stateChanges[0])
	}
}

func TestPublisherMarksNonQueuedPostAsError(t *testing.T) {
	store := &publisherStore{
		first: &WorkflowPost{
			ID:             "post_1",
			OrganizationID: "org_1",
			State:          posts.StateDraft,
			Integration: WorkflowIntegration{
				ProviderIdentifier: "mock",
			},
		},
	}
	publisher := NewPublisher(store)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if !errors.Is(err, ErrPostNotQueued) {
		t.Fatalf("expected ErrPostNotQueued, got %v", err)
	}

	if len(store.stateChanges) != 1 {
		t.Fatalf("expected one state change, got %#v", store.stateChanges)
	}
	if store.stateChanges[0] != (stateChange{postID: "post_1", state: posts.StateError, message: "Already posted"}) {
		t.Fatalf("unexpected state change: %#v", store.stateChanges[0])
	}
}

type publisherStore struct {
	first        *WorkflowPost
	thread       []WorkflowPost
	firstLookup  postLookup
	threadLookup postLookup
	published    publishedPost
	stateChanges []stateChange
}

type postLookup struct {
	orgID  string
	postID string
}

type publishedPost struct {
	postID     string
	releaseID  string
	releaseURL string
}

type stateChange struct {
	postID  string
	state   string
	message string
}

func (s *publisherStore) FirstPost(_ context.Context, orgID string, postID string) (*WorkflowPost, error) {
	s.firstLookup = postLookup{orgID: orgID, postID: postID}
	return s.first, nil
}

func (s *publisherStore) PostThread(_ context.Context, orgID string, postID string) ([]WorkflowPost, error) {
	s.threadLookup = postLookup{orgID: orgID, postID: postID}
	return s.thread, nil
}

func (s *publisherStore) MarkPostPublished(_ context.Context, postID string, releaseID string, releaseURL string) error {
	s.published = publishedPost{postID: postID, releaseID: releaseID, releaseURL: releaseURL}
	return nil
}

func (s *publisherStore) ChangePostState(_ context.Context, postID string, state string, message string) error {
	s.stateChanges = append(s.stateChanges, stateChange{postID: postID, state: state, message: message})
	return nil
}
