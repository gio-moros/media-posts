package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/integration"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

var (
	ErrPostNotFound        = errors.New("post not found")
	ErrPostNotQueued       = errors.New("post is not queued")
	ErrUnsupportedProvider = errors.New("unsupported provider")
	ErrRefreshNeeded       = errors.New("refresh channel needed")
	ErrIntegrationDisabled = errors.New("channel disabled")
)

type PublishRequest struct {
	OrganizationID string
	PostID         string
	PostNow        bool
}

type WorkflowStore interface {
	FirstPost(ctx context.Context, orgID string, postID string) (*WorkflowPost, error)
	PostThread(ctx context.Context, orgID string, postID string) ([]WorkflowPost, error)
	MarkPostPublished(ctx context.Context, postID string, releaseID string, releaseURL string) error
	ChangePostState(ctx context.Context, postID string, state string, message string) error
}

type Publisher struct {
	store WorkflowStore
}

type WorkflowIntegration struct {
	ID                 string
	OrganizationID     string
	ProviderIdentifier string
	Name               string
	Disabled           bool
	RefreshNeeded      bool
}

type WorkflowPost struct {
	ID             string
	OrganizationID string
	Content        string
	State          string
	PublishDate    time.Time
	Integration    WorkflowIntegration
}

func NewPublisher(store WorkflowStore) *Publisher {
	return &Publisher{store: store}
}

func (p *Publisher) PublishPost(ctx context.Context, req PublishRequest) error {
	first, err := p.store.FirstPost(ctx, req.OrganizationID, req.PostID)
	if err != nil {
		return err
	}
	if first == nil {
		if err := p.store.ChangePostState(ctx, req.PostID, posts.StateError, "No Post"); err != nil {
			return err
		}
		return ErrPostNotFound
	}

	if !req.PostNow && first.State != posts.StateQueue {
		if err := p.store.ChangePostState(ctx, first.ID, posts.StateError, "Already posted"); err != nil {
			return err
		}
		return ErrPostNotQueued
	}

	thread, err := p.store.PostThread(ctx, req.OrganizationID, req.PostID)
	if err != nil {
		return err
	}
	if len(thread) == 0 {
		if err := p.store.ChangePostState(ctx, req.PostID, posts.StateError, "No Post"); err != nil {
			return err
		}
		return ErrPostNotFound
	}

	post := thread[0]
	if post.Integration.RefreshNeeded {
		if err := p.store.ChangePostState(ctx, post.ID, posts.StateError, "Refresh channel needed"); err != nil {
			return err
		}
		return ErrRefreshNeeded
	}
	if post.Integration.Disabled {
		if err := p.store.ChangePostState(ctx, post.ID, posts.StateError, "Channel disabled"); err != nil {
			return err
		}
		return ErrIntegrationDisabled
	}
	if post.Integration.ProviderIdentifier != integration.ProviderMock {
		if err := p.store.ChangePostState(ctx, post.ID, posts.StateError, "Unsupported provider"); err != nil {
			return err
		}
		return ErrUnsupportedProvider
	}

	releaseID := fmt.Sprintf("mock-%s", post.ID)
	releaseURL := fmt.Sprintf("https://mock.postiz.local/posts/%s", post.ID)
	return p.store.MarkPostPublished(ctx, post.ID, releaseID, releaseURL)
}
