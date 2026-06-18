package worker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/email"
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
		webhooks: []WorkflowWebhook{{ID: "webhook_1", URL: "https://hooks.example.test/postiz"}},
		webhookPayload: []WorkflowWebhookPost{{
			ID:          "post_1",
			Content:     "Hello from Go",
			PublishDate: time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC),
			State:       posts.StatePublished,
			Integration: WorkflowWebhookIntegration{
				ID:                 "integration_1",
				Name:               "Mock Channel",
				ProviderIdentifier: "mock",
				Type:               "social",
			},
		}},
	}
	client := &recordingHTTPClient{}
	publisher := NewPublisherWithHTTPClient(store, client)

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
	if len(store.notifications) != 1 {
		t.Fatalf("expected one notification, got %#v", store.notifications)
	}
	if store.notifications[0] != (notificationRecord{
		orgID:   "org_1",
		content: "Your post has been published on Mock at https://mock.postiz.local/posts/post_1",
	}) {
		t.Fatalf("unexpected notification: %#v", store.notifications[0])
	}
	if store.webhookLookup != (webhookLookup{orgID: "org_1", integrationID: "integration_1"}) {
		t.Fatalf("unexpected webhook lookup: %#v", store.webhookLookup)
	}
	if store.webhookPayloadLookup != (postLookup{orgID: "org_1", postID: "post_1"}) {
		t.Fatalf("unexpected webhook payload lookup: %#v", store.webhookPayloadLookup)
	}
	if len(client.requests) != 1 {
		t.Fatalf("expected one webhook request, got %#v", client.requests)
	}
	if client.requests[0].url != "https://hooks.example.test/postiz" {
		t.Fatalf("unexpected webhook URL: %q", client.requests[0].url)
	}
	if client.requests[0].contentType != "application/json" {
		t.Fatalf("unexpected webhook content type: %q", client.requests[0].contentType)
	}
	var payload []WorkflowWebhookPost
	if err := json.Unmarshal([]byte(client.requests[0].body), &payload); err != nil {
		t.Fatalf("decode webhook payload: %v", err)
	}
	if len(payload) != 1 || payload[0].ID != "post_1" || payload[0].Integration.ID != "integration_1" {
		t.Fatalf("unexpected webhook payload: %#v", payload)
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

func TestPublisherBlocksUnapprovedQueuedPostBeforeProviderPublish(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "mock",
			Name:               "Mock Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			}),
		},
		approvalRequired: true,
		approved:         false,
	}
	provider := &staticProviderPublisher{result: PublishResult{ReleaseID: "release_1", ReleaseURL: "https://example.test/release_1"}}
	publisher := NewPublisher(store)
	publisher.RegisterProvider("mock", provider)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if !errors.Is(err, ErrPostNotApproved) {
		t.Fatalf("expected ErrPostNotApproved, got %v", err)
	}
	if provider.calls != 0 {
		t.Fatalf("expected provider not to be called for unapproved post, got %d calls", provider.calls)
	}
	if store.approvalLookup != (postLookup{orgID: "org_1", postID: "post_1"}) {
		t.Fatalf("unexpected approval lookup: %#v", store.approvalLookup)
	}
	if len(store.stateChanges) != 1 || store.stateChanges[0] != (stateChange{postID: "post_1", state: posts.StateDraft, message: "Compliance approval required"}) {
		t.Fatalf("unexpected state changes: %#v", store.stateChanges)
	}
	if len(store.notifications) != 1 || store.notifications[0] != (notificationRecord{
		orgID:   "org_1",
		content: "Post approval is required before publishing on mock for Mock Channel",
	}) {
		t.Fatalf("unexpected notifications: %#v", store.notifications)
	}
	if store.published.postID != "" {
		t.Fatalf("expected no publish, got %#v", store.published)
	}
}

func TestPublisherNotifiesWhenRefreshNeeded(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "mock",
			Name:               "Mock Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
				RefreshNeeded:      true,
			}),
		},
	}
	publisher := NewPublisher(store)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if !errors.Is(err, ErrRefreshNeeded) {
		t.Fatalf("expected ErrRefreshNeeded, got %v", err)
	}

	if len(store.notifications) != 1 {
		t.Fatalf("expected one notification, got %#v", store.notifications)
	}
	if store.notifications[0] != (notificationRecord{
		orgID:   "org_1",
		content: "We couldn't post to mock for Mock Channel because you need to reconnect it. Please enable it and try again.",
	}) {
		t.Fatalf("unexpected notification: %#v", store.notifications[0])
	}
	if len(store.stateChanges) != 1 || store.stateChanges[0] != (stateChange{postID: "post_1", state: posts.StateError, message: "Refresh channel needed"}) {
		t.Fatalf("unexpected state changes: %#v", store.stateChanges)
	}
	if store.published.postID != "" {
		t.Fatalf("expected no publish on refresh-needed path, got %#v", store.published)
	}
}

func TestPublisherEmailsRefreshNeededInfoRecipients(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "mock",
			Name:               "Mock Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
				RefreshNeeded:      true,
			}),
		},
		emailRecipients: []WorkflowEmailRecipient{
			{Email: "owner@example.com"},
			{Email: "admin@example.com"},
		},
	}
	sender := &recordingEmailSender{hasProvider: true}
	publisher := NewPublisherWithEmailSender(store, sender)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if !errors.Is(err, ErrRefreshNeeded) {
		t.Fatalf("expected ErrRefreshNeeded, got %v", err)
	}
	if store.emailRecipientLookup != (notificationRecipientLookup{orgID: "org_1", notificationType: WorkflowNotificationInfo}) {
		t.Fatalf("unexpected recipient lookup: %#v", store.emailRecipientLookup)
	}
	if len(sender.messages) != 2 {
		t.Fatalf("expected two emails, got %#v", sender.messages)
	}
	if sender.messages[0] != (email.Message{
		To:      "owner@example.com",
		Subject: "We couldn't post to mock for Mock Channel",
		HTML:    "We couldn't post to mock for Mock Channel because you need to reconnect it. Please enable it and try again.",
	}) {
		t.Fatalf("unexpected first email: %#v", sender.messages[0])
	}
	if sender.messages[1].To != "admin@example.com" {
		t.Fatalf("unexpected second email: %#v", sender.messages[1])
	}
}

func TestPublisherNotifiesWhenIntegrationDisabled(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "mock",
			Name:               "Mock Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
				Disabled:           true,
			}),
		},
	}
	publisher := NewPublisher(store)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if !errors.Is(err, ErrIntegrationDisabled) {
		t.Fatalf("expected ErrIntegrationDisabled, got %v", err)
	}

	if len(store.notifications) != 1 {
		t.Fatalf("expected one notification, got %#v", store.notifications)
	}
	if store.notifications[0] != (notificationRecord{
		orgID:   "org_1",
		content: "We couldn't post to mock for Mock Channel because it's disabled. Please enable it and try again.",
	}) {
		t.Fatalf("unexpected notification: %#v", store.notifications[0])
	}
	if len(store.stateChanges) != 1 || store.stateChanges[0] != (stateChange{postID: "post_1", state: posts.StateError, message: "Channel disabled"}) {
		t.Fatalf("unexpected state changes: %#v", store.stateChanges)
	}
	if store.published.postID != "" {
		t.Fatalf("expected no publish on disabled path, got %#v", store.published)
	}
}

func TestPublisherNotifiesWhenProviderUnsupported(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "x",
			Name:               "X Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "x",
				Name:               "X Channel",
			}),
		},
	}
	publisher := NewPublisher(store)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if !errors.Is(err, ErrUnsupportedProvider) {
		t.Fatalf("expected ErrUnsupportedProvider, got %v", err)
	}

	if len(store.notifications) != 1 {
		t.Fatalf("expected one notification, got %#v", store.notifications)
	}
	if store.notifications[0] != (notificationRecord{
		orgID:   "org_1",
		content: "An error occurred while posting on x: Unsupported provider",
	}) {
		t.Fatalf("unexpected notification: %#v", store.notifications[0])
	}
	if len(store.stateChanges) != 1 || store.stateChanges[0] != (stateChange{postID: "post_1", state: posts.StateError, message: "Unsupported provider"}) {
		t.Fatalf("unexpected state changes: %#v", store.stateChanges)
	}
	if store.published.postID != "" {
		t.Fatalf("expected no publish on unsupported-provider path, got %#v", store.published)
	}
}

func TestPublisherPublishesRegisteredProvider(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "x",
			Name:               "X Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "x",
				Name:               "X Channel",
			}),
		},
	}
	provider := &staticProviderPublisher{
		result: PublishResult{
			ReleaseID:  "tweet_1",
			ReleaseURL: "https://x.test/post/1",
		},
	}
	publisher := NewPublisher(store)
	publisher.RegisterProvider("x", provider)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if err != nil {
		t.Fatalf("publish registered provider: %v", err)
	}

	if provider.calls != 1 {
		t.Fatalf("expected provider to be called once, got %d", provider.calls)
	}
	if store.published != (publishedPost{postID: "post_1", releaseID: "tweet_1", releaseURL: "https://x.test/post/1"}) {
		t.Fatalf("unexpected publish record: %#v", store.published)
	}
	if len(store.notifications) != 1 || store.notifications[0] != (notificationRecord{
		orgID:   "org_1",
		content: "Your post has been published on X at https://x.test/post/1",
	}) {
		t.Fatalf("unexpected notifications: %#v", store.notifications)
	}
	if len(store.stateChanges) != 0 {
		t.Fatalf("expected no state changes, got %#v", store.stateChanges)
	}
}

func TestPublisherQueuesSuccessDigestEmail(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "mock",
			Name:               "Mock Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			}),
		},
	}
	digest := &recordingDigestEmailNotifier{}
	publisher := NewPublisher(store)
	publisher.SetDigestEmailNotifier(digest)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if err != nil {
		t.Fatalf("publish post: %v", err)
	}
	if len(digest.queued) != 1 {
		t.Fatalf("expected one digest email, got %#v", digest.queued)
	}
	if digest.queued[0] != (queuedDigestEmail{
		orgID: "org_1",
		digest: WorkflowDigestEmail{
			Title:   "Your post has been published on Mock",
			Message: "Your post has been published on Mock at https://mock.postiz.local/posts/post_1",
			Type:    WorkflowNotificationSuccess,
		},
	}) {
		t.Fatalf("unexpected digest email: %#v", digest.queued[0])
	}
}

func TestPublisherStartsStreakWorkflowOnSuccess(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "mock",
			Name:               "Mock Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			}),
		},
	}
	streak := &recordingStreakNotifier{}
	publisher := NewPublisher(store)
	publisher.SetStreakNotifier(streak)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if err != nil {
		t.Fatalf("publish post: %v", err)
	}
	if len(streak.started) != 1 || streak.started[0] != "org_1" {
		t.Fatalf("unexpected streak starts: %#v", streak.started)
	}
}

func TestPublisherClassifiesProviderBadBodyError(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "discord",
			Name:               "Discord Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "discord",
				Name:               "Discord Channel",
			}),
		},
	}
	provider := &staticProviderPublisher{
		err: NewProviderPublishError("discord", http.StatusForbidden, `{"code":50013}`, nil),
	}
	publisher := NewPublisher(store)
	publisher.RegisterProvider("discord", provider)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	var publishErr *ProviderPublishError
	if !errors.As(err, &publishErr) {
		t.Fatalf("expected ProviderPublishError, got %v", err)
	}
	if publishErr.Kind != ProviderErrorBadBody {
		t.Fatalf("expected bad-body kind, got %q", publishErr.Kind)
	}
	if len(store.notifications) != 1 || store.notifications[0] != (notificationRecord{
		orgID:   "org_1",
		content: "An error occurred while posting on discord: Bot lacks permission to send messages in this channel",
	}) {
		t.Fatalf("unexpected notifications: %#v", store.notifications)
	}
	if len(store.stateChanges) != 1 || store.stateChanges[0] != (stateChange{postID: "post_1", state: posts.StateError, message: "Bot lacks permission to send messages in this channel"}) {
		t.Fatalf("unexpected state changes: %#v", store.stateChanges)
	}
	if store.published.postID != "" {
		t.Fatalf("expected no publish on provider error, got %#v", store.published)
	}
}

func TestPublisherEmailsProviderBadBodyFailureRecipients(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "discord",
			Name:               "Discord Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "discord",
				Name:               "Discord Channel",
			}),
		},
		emailRecipients: []WorkflowEmailRecipient{{Email: "failures@example.com"}},
	}
	provider := &staticProviderPublisher{
		err: NewProviderPublishError("discord", http.StatusForbidden, `{"code":50013}`, nil),
	}
	sender := &recordingEmailSender{hasProvider: true}
	publisher := NewPublisherWithEmailSender(store, sender)
	publisher.RegisterProvider("discord", provider)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	var publishErr *ProviderPublishError
	if !errors.As(err, &publishErr) {
		t.Fatalf("expected ProviderPublishError, got %v", err)
	}
	if store.emailRecipientLookup != (notificationRecipientLookup{orgID: "org_1", notificationType: WorkflowNotificationFail}) {
		t.Fatalf("unexpected recipient lookup: %#v", store.emailRecipientLookup)
	}
	if len(sender.messages) != 1 {
		t.Fatalf("expected one email, got %#v", sender.messages)
	}
	if sender.messages[0] != (email.Message{
		To:      "failures@example.com",
		Subject: "Error posting on discord for Discord Channel",
		HTML:    "An error occurred while posting on discord: Bot lacks permission to send messages in this channel",
	}) {
		t.Fatalf("unexpected email: %#v", sender.messages[0])
	}
}

func TestPublisherSkipsEmailRecipientLookupWithoutProvider(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "mock",
			Name:               "Mock Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
				Disabled:           true,
			}),
		},
		emailRecipients: []WorkflowEmailRecipient{{Email: "owner@example.com"}},
	}
	sender := &recordingEmailSender{}
	publisher := NewPublisherWithEmailSender(store, sender)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if !errors.Is(err, ErrIntegrationDisabled) {
		t.Fatalf("expected ErrIntegrationDisabled, got %v", err)
	}
	if store.emailRecipientLookup != (notificationRecipientLookup{}) {
		t.Fatalf("expected no recipient lookup, got %#v", store.emailRecipientLookup)
	}
	if len(sender.messages) != 0 {
		t.Fatalf("expected no emails, got %#v", sender.messages)
	}
}

func TestPublisherClassifiesProviderRefreshTokenError(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "x",
			Name:               "X Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "x",
				Name:               "X Channel",
			}),
		},
	}
	provider := &staticProviderPublisher{
		err: NewProviderPublishError("x", http.StatusUnauthorized, `{"detail":"Unsupported Authentication"}`, nil),
	}
	publisher := NewPublisher(store)
	publisher.RegisterProvider("x", provider)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if !errors.Is(err, ErrRefreshNeeded) {
		t.Fatalf("expected ErrRefreshNeeded, got %v", err)
	}
	if len(store.notifications) != 1 || store.notifications[0] != (notificationRecord{
		orgID:   "org_1",
		content: "We couldn't post to x for X Channel because you need to reconnect it. Please enable it and try again.",
	}) {
		t.Fatalf("unexpected notifications: %#v", store.notifications)
	}
	if len(store.stateChanges) != 1 || store.stateChanges[0] != (stateChange{postID: "post_1", state: posts.StateError, message: "Refresh channel needed"}) {
		t.Fatalf("unexpected state changes: %#v", store.stateChanges)
	}
	if store.published.postID != "" {
		t.Fatalf("expected no publish on refresh-token error, got %#v", store.published)
	}
}

func TestPublisherRefreshesTokenAndRetriesProviderPublish(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "x",
			Name:               "X Channel",
			Token:              "old-access-token",
			RefreshToken:       "old-refresh-token",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "x",
				Name:               "X Channel",
				Token:              "old-access-token",
				RefreshToken:       "old-refresh-token",
			}),
		},
	}
	provider := &sequencedProviderPublisher{
		errs: []error{
			NewProviderPublishError("x", http.StatusUnauthorized, `{"detail":"Unsupported Authentication"}`, nil),
			nil,
		},
		results: []PublishResult{
			{},
			{ReleaseID: "tweet_1", ReleaseURL: "https://x.test/post/1"},
		},
	}
	expiresIn := 3600
	refresher := &recordingTokenRefresher{
		token: WorkflowIntegrationToken{
			AccessToken:      "new-access-token",
			RefreshToken:     "new-refresh-token",
			ExpiresInSeconds: &expiresIn,
		},
	}
	publisher := NewPublisher(store)
	publisher.RegisterProvider("x", provider)
	publisher.RegisterTokenRefresher("x", refresher)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if err != nil {
		t.Fatalf("publish post: %v", err)
	}

	if provider.calls != 2 {
		t.Fatalf("expected provider to be called twice, got %d", provider.calls)
	}
	if provider.posts[0].Integration.Token != "old-access-token" {
		t.Fatalf("expected first publish to use old token, got %#v", provider.posts[0].Integration)
	}
	if provider.posts[1].Integration.Token != "new-access-token" || provider.posts[1].Integration.RefreshToken != "new-refresh-token" {
		t.Fatalf("expected second publish to use refreshed tokens, got %#v", provider.posts[1].Integration)
	}
	if len(refresher.calls) != 1 {
		t.Fatalf("expected one refresh call, got %#v", refresher.calls)
	}
	if refresher.calls[0].integration.Token != "old-access-token" || refresher.calls[0].cause != "X authentication has expired, please reconnect your account" {
		t.Fatalf("unexpected refresh call: %#v", refresher.calls[0])
	}
	if len(store.tokenUpdates) != 1 || store.tokenUpdates[0] != (integrationTokenUpdate{
		orgID:         "org_1",
		integrationID: "integration_1",
		token: WorkflowIntegrationToken{
			AccessToken:      "new-access-token",
			RefreshToken:     "new-refresh-token",
			ExpiresInSeconds: &expiresIn,
		},
	}) {
		t.Fatalf("unexpected token updates: %#v", store.tokenUpdates)
	}
	if store.published != (publishedPost{postID: "post_1", releaseID: "tweet_1", releaseURL: "https://x.test/post/1"}) {
		t.Fatalf("unexpected publish record: %#v", store.published)
	}
	if len(store.stateChanges) != 0 {
		t.Fatalf("expected no state changes, got %#v", store.stateChanges)
	}
	if len(store.notifications) != 1 || store.notifications[0] != (notificationRecord{
		orgID:   "org_1",
		content: "Your post has been published on X at https://x.test/post/1",
	}) {
		t.Fatalf("unexpected notifications: %#v", store.notifications)
	}
}

func TestPublisherMarksRefreshNeededWhenRefresherReturnsEmptyToken(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "x",
			Name:               "X Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "x",
				Name:               "X Channel",
			}),
		},
	}
	provider := &staticProviderPublisher{
		err: NewProviderPublishError("x", http.StatusUnauthorized, `{"detail":"Unsupported Authentication"}`, nil),
	}
	publisher := NewPublisher(store)
	publisher.RegisterProvider("x", provider)
	publisher.RegisterTokenRefresher("x", &recordingTokenRefresher{})

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	if !errors.Is(err, ErrRefreshNeeded) {
		t.Fatalf("expected ErrRefreshNeeded, got %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("expected one publish attempt, got %d", provider.calls)
	}
	if len(store.tokenUpdates) != 0 {
		t.Fatalf("expected no token updates, got %#v", store.tokenUpdates)
	}
	if len(store.notifications) != 1 || store.notifications[0] != (notificationRecord{
		orgID:   "org_1",
		content: "We couldn't post to x for X Channel because you need to reconnect it. Please enable it and try again.",
	}) {
		t.Fatalf("unexpected notifications: %#v", store.notifications)
	}
	if len(store.stateChanges) != 1 || store.stateChanges[0] != (stateChange{postID: "post_1", state: posts.StateError, message: "Refresh channel needed"}) {
		t.Fatalf("unexpected state changes: %#v", store.stateChanges)
	}
}

func TestPublisherLeavesRetryProviderErrorsForWorkflowRetry(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "instagram",
			Name:               "Instagram Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "instagram",
				Name:               "Instagram Channel",
			}),
		},
	}
	provider := &staticProviderPublisher{
		err: NewProviderPublishError("instagram", http.StatusInternalServerError, `{"message":"An unknown error occurred"}`, nil),
	}
	publisher := NewPublisher(store)
	publisher.RegisterProvider("instagram", provider)

	err := publisher.PublishPost(context.Background(), PublishRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
	})
	var publishErr *ProviderPublishError
	if !errors.As(err, &publishErr) {
		t.Fatalf("expected ProviderPublishError, got %v", err)
	}
	if publishErr.Kind != ProviderErrorRetry {
		t.Fatalf("expected retry kind, got %q", publishErr.Kind)
	}
	if len(store.notifications) != 0 {
		t.Fatalf("expected no notifications on retry error, got %#v", store.notifications)
	}
	if len(store.stateChanges) != 0 {
		t.Fatalf("expected no state changes on retry error, got %#v", store.stateChanges)
	}
	if store.published.postID != "" {
		t.Fatalf("expected no publish on retry error, got %#v", store.published)
	}
}

func queuedWorkflowPost(id string, integration WorkflowIntegration) *WorkflowPost {
	return &WorkflowPost{
		ID:             id,
		OrganizationID: integration.OrganizationID,
		Content:        "Hello from Go",
		State:          posts.StateQueue,
		PublishDate:    time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC),
		Integration:    integration,
	}
}

type publisherStore struct {
	first                 *WorkflowPost
	firsts                []*WorkflowPost
	firstCalls            int
	thread                []WorkflowPost
	firstLookup           postLookup
	threadLookup          postLookup
	published             publishedPost
	stateChanges          []stateChange
	notifications         []notificationRecord
	emailRecipients       []WorkflowEmailRecipient
	emailRecipientsByType map[WorkflowNotificationType][]WorkflowEmailRecipient
	emailRecipientLookup  notificationRecipientLookup
	tokenUpdates          []integrationTokenUpdate
	streakActions         []streakActionRecord
	webhooks              []WorkflowWebhook
	webhookLookup         webhookLookup
	webhookPayload        []WorkflowWebhookPost
	webhookPayloadLookup  postLookup
	approvalRequired      bool
	approved              bool
	approvalLookup        postLookup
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

type notificationRecord struct {
	orgID   string
	content string
}

type notificationRecipientLookup struct {
	orgID            string
	notificationType WorkflowNotificationType
}

type integrationTokenUpdate struct {
	orgID         string
	integrationID string
	token         WorkflowIntegrationToken
}

type streakActionRecord struct {
	orgID  string
	action WorkflowStreakAction
}

type webhookLookup struct {
	orgID         string
	integrationID string
}

func (s *publisherStore) FirstPost(_ context.Context, orgID string, postID string) (*WorkflowPost, error) {
	s.firstLookup = postLookup{orgID: orgID, postID: postID}
	if len(s.firsts) > 0 {
		index := s.firstCalls
		if index >= len(s.firsts) {
			index = len(s.firsts) - 1
		}
		s.firstCalls++
		return s.firsts[index], nil
	}
	return s.first, nil
}

func (s *publisherStore) PostThread(_ context.Context, orgID string, postID string) ([]WorkflowPost, error) {
	s.threadLookup = postLookup{orgID: orgID, postID: postID}
	return s.thread, nil
}

func (s *publisherStore) UpdateIntegrationToken(_ context.Context, orgID string, integrationID string, token WorkflowIntegrationToken) error {
	s.tokenUpdates = append(s.tokenUpdates, integrationTokenUpdate{orgID: orgID, integrationID: integrationID, token: token})
	return nil
}

func (s *publisherStore) MarkPostPublished(_ context.Context, postID string, releaseID string, releaseURL string) error {
	s.published = publishedPost{postID: postID, releaseID: releaseID, releaseURL: releaseURL}
	return nil
}

func (s *publisherStore) ChangePostState(_ context.Context, postID string, state string, message string) error {
	s.stateChanges = append(s.stateChanges, stateChange{postID: postID, state: state, message: message})
	return nil
}

func (s *publisherStore) CreateNotification(_ context.Context, orgID string, content string) error {
	s.notifications = append(s.notifications, notificationRecord{orgID: orgID, content: content})
	return nil
}

func (s *publisherStore) NotificationEmailRecipients(_ context.Context, orgID string, notificationType WorkflowNotificationType) ([]WorkflowEmailRecipient, error) {
	s.emailRecipientLookup = notificationRecipientLookup{orgID: orgID, notificationType: notificationType}
	if s.emailRecipientsByType != nil {
		return s.emailRecipientsByType[notificationType], nil
	}
	return s.emailRecipients, nil
}

func (s *publisherStore) ApprovedForPublish(_ context.Context, orgID string, postID string) (bool, error) {
	s.approvalLookup = postLookup{orgID: orgID, postID: postID}
	if !s.approvalRequired {
		return true, nil
	}
	return s.approved, nil
}

func (s *publisherStore) SetOrganizationStreak(_ context.Context, orgID string, action WorkflowStreakAction) error {
	s.streakActions = append(s.streakActions, streakActionRecord{orgID: orgID, action: action})
	return nil
}

func (s *publisherStore) WebhooksForIntegration(_ context.Context, orgID string, integrationID string) ([]WorkflowWebhook, error) {
	s.webhookLookup = webhookLookup{orgID: orgID, integrationID: integrationID}
	return s.webhooks, nil
}

func (s *publisherStore) WebhookPayloadByPostID(_ context.Context, orgID string, postID string) ([]WorkflowWebhookPost, error) {
	s.webhookPayloadLookup = postLookup{orgID: orgID, postID: postID}
	return s.webhookPayload, nil
}

type webhookRequest struct {
	url         string
	contentType string
	body        string
}

type recordingHTTPClient struct {
	requests []webhookRequest
}

func (c *recordingHTTPClient) Do(req *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(req.Body)
	_ = req.Body.Close()
	c.requests = append(c.requests, webhookRequest{
		url:         req.URL.String(),
		contentType: req.Header.Get("Content-Type"),
		body:        string(body),
	})
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader("")),
	}, nil
}

type staticProviderPublisher struct {
	result PublishResult
	err    error
	calls  int
}

func (p *staticProviderPublisher) Publish(_ context.Context, _ WorkflowPost, _ []WorkflowPost) (PublishResult, error) {
	p.calls++
	return p.result, p.err
}

type sequencedProviderPublisher struct {
	results []PublishResult
	errs    []error
	posts   []WorkflowPost
	calls   int
}

func (p *sequencedProviderPublisher) Publish(_ context.Context, post WorkflowPost, _ []WorkflowPost) (PublishResult, error) {
	index := p.calls
	p.calls++
	p.posts = append(p.posts, post)
	if index < len(p.errs) && p.errs[index] != nil {
		return PublishResult{}, p.errs[index]
	}
	if index < len(p.results) {
		return p.results[index], nil
	}
	return PublishResult{}, nil
}

type tokenRefreshCall struct {
	integration WorkflowIntegration
	cause       string
}

type recordingTokenRefresher struct {
	token WorkflowIntegrationToken
	err   error
	calls []tokenRefreshCall
}

func (r *recordingTokenRefresher) Refresh(_ context.Context, integration WorkflowIntegration, cause string) (WorkflowIntegrationToken, error) {
	r.calls = append(r.calls, tokenRefreshCall{integration: integration, cause: cause})
	return r.token, r.err
}

type recordingEmailSender struct {
	hasProvider bool
	messages    []email.Message
}

func (s *recordingEmailSender) SendEmail(_ context.Context, message email.Message) error {
	s.messages = append(s.messages, message)
	return nil
}

func (s *recordingEmailSender) HasProvider() bool {
	return s.hasProvider
}

type queuedDigestEmail struct {
	orgID  string
	digest WorkflowDigestEmail
}

type recordingDigestEmailNotifier struct {
	queued []queuedDigestEmail
}

func (n *recordingDigestEmailNotifier) QueueDigestEmail(_ context.Context, orgID string, digest WorkflowDigestEmail) error {
	n.queued = append(n.queued, queuedDigestEmail{orgID: orgID, digest: digest})
	return nil
}

type recordingStreakNotifier struct {
	started []string
}

func (n *recordingStreakNotifier) StartStreakWorkflow(_ context.Context, orgID string) error {
	n.started = append(n.started, orgID)
	return nil
}
