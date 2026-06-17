package copilot

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
)

type Store interface {
	Threads(ctx context.Context, orgID string) ([]ThreadSummary, error)
	Messages(ctx context.Context, orgID string, threadID string) ([]Message, error)
}

type Service struct {
	store Store
}

type CreditsResponse struct {
	Credits int `json:"credits"`
}

type ThreadSummary struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type ThreadsResponse struct {
	Threads []ThreadSummary `json:"threads"`
}

type MessagesResponse struct {
	Messages []Message `json:"messages"`
}

type Message struct {
	ID        string         `json:"id,omitempty"`
	Role      string         `json:"role"`
	Type      string         `json:"type,omitempty"`
	Content   MessageContent `json:"content"`
	CreatedAt *time.Time     `json:"createdAt,omitempty"`
}

type MessageContent struct {
	Content string `json:"content"`
}

func NewService() *Service {
	return &Service{}
}

func NewServiceWithStore(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Credits(org account.Organization, creditType string) CreditsResponse {
	tier := "FREE"
	if org.Subscription != nil && org.Subscription.SubscriptionTier != "" {
		tier = strings.ToUpper(org.Subscription.SubscriptionTier)
	}

	return CreditsResponse{Credits: allowanceForTier(tier, creditType)}
}

func (s *Service) Threads(ctx context.Context, org account.Organization) ThreadsResponse {
	if s.store != nil {
		threads, err := s.store.Threads(ctx, org.ID)
		if err == nil {
			return ThreadsResponse{Threads: threads}
		}
	}
	return ThreadsResponse{Threads: []ThreadSummary{}}
}

func (s *Service) Messages(ctx context.Context, org account.Organization, threadID string) MessagesResponse {
	if s.store != nil {
		messages, err := s.store.Messages(ctx, org.ID, threadID)
		if err == nil {
			return MessagesResponse{Messages: messages}
		}
	}
	return MessagesResponse{Messages: []Message{}}
}

func NormalizeMessageContent(content string) MessageContent {
	content = strings.TrimSpace(content)
	if content == "" {
		return MessageContent{}
	}

	var nested struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(content), &nested); err == nil && strings.TrimSpace(nested.Content) != "" {
		return MessageContent{Content: nested.Content}
	}

	var text string
	if err := json.Unmarshal([]byte(content), &text); err == nil {
		return MessageContent{Content: text}
	}

	return MessageContent{Content: content}
}

func allowanceForTier(tier string, creditType string) int {
	video := creditType == "ai_videos"
	switch tier {
	case "STANDARD":
		if video {
			return 3
		}
		return 20
	case "TEAM":
		if video {
			return 10
		}
		return 100
	case "PRO":
		if video {
			return 30
		}
		return 300
	case "ULTIMATE":
		if video {
			return 60
		}
		return 500
	default:
		return 0
	}
}
