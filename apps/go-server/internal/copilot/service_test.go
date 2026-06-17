package copilot

import (
	"testing"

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
	if threads := service.Threads(account.Organization{}); len(threads.Threads) != 0 {
		t.Fatalf("expected empty thread list, got %#v", threads)
	}
	if messages := service.Messages(account.Organization{}, "thread_1"); len(messages.Messages) != 0 {
		t.Fatalf("expected empty messages list, got %#v", messages)
	}
}
