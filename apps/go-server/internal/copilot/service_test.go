package copilot

import (
	"context"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
)

func TestCreditsMatchPostizPricingAllowances(t *testing.T) {
	service := NewService()
	org := account.Organization{Subscription: &account.Subscription{SubscriptionTier: "PRO"}}

	images := service.Credits(org, "ai_images")
	if images.Credits != 300 {
		t.Fatalf("expected PRO image credits 300, got %#v", images)
	}
	videos := service.Credits(org, "ai_videos")
	if videos.Credits != 30 {
		t.Fatalf("expected PRO video credits 30, got %#v", videos)
	}
	free := service.Credits(account.Organization{}, "ai_images")
	if free.Credits != 0 {
		t.Fatalf("expected free credits 0, got %#v", free)
	}
}

func TestThreadsAndMessagesUseEmptyLocalFallbacks(t *testing.T) {
	service := NewService()
	if threads := service.Threads(context.Background(), account.Organization{}); len(threads.Threads) != 0 {
		t.Fatalf("expected empty thread list, got %#v", threads)
	}
	if messages := service.Messages(context.Background(), account.Organization{}, "thread_1"); len(messages.Messages) != 0 {
		t.Fatalf("expected empty messages list, got %#v", messages)
	}
}

func TestThreadsAndMessagesUseStoreWhenConfigured(t *testing.T) {
	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &recordingStore{
		threads: []ThreadSummary{{ID: "thread_1", Title: "Launch plan"}},
		messages: []Message{{
			ID:        "message_1",
			Role:      "assistant",
			Type:      "text",
			Content:   MessageContent{Content: "Draft a launch post."},
			CreatedAt: &createdAt,
		}},
	}
	service := NewServiceWithStore(store)
	org := account.Organization{ID: "org_1"}

	threads := service.Threads(context.Background(), org)
	if len(threads.Threads) != 1 || threads.Threads[0].ID != "thread_1" {
		t.Fatalf("unexpected threads: %#v", threads)
	}
	messages := service.Messages(context.Background(), org, "thread_1")
	if len(messages.Messages) != 1 || messages.Messages[0].Content.Content != "Draft a launch post." {
		t.Fatalf("unexpected messages: %#v", messages)
	}
	if store.threadOrgID != "org_1" || store.messageOrgID != "org_1" || store.messageThreadID != "thread_1" {
		t.Fatalf("unexpected store calls: %#v", store)
	}
}

func TestNormalizeMessageContent(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "nested object", in: `{"content":"Hello from Mastra"}`, want: "Hello from Mastra"},
		{name: "json string", in: `"Hello string"`, want: "Hello string"},
		{name: "plain text", in: `Hello plain`, want: "Hello plain"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeMessageContent(tc.in)
			if got.Content != tc.want {
				t.Fatalf("expected %q, got %#v", tc.want, got)
			}
		})
	}
}

type recordingStore struct {
	threads         []ThreadSummary
	messages        []Message
	threadOrgID     string
	messageOrgID    string
	messageThreadID string
}

func (s *recordingStore) Threads(_ context.Context, orgID string) ([]ThreadSummary, error) {
	s.threadOrgID = orgID
	return s.threads, nil
}

func (s *recordingStore) Messages(_ context.Context, orgID string, threadID string) ([]Message, error) {
	s.messageOrgID = orgID
	s.messageThreadID = threadID
	return s.messages, nil
}
