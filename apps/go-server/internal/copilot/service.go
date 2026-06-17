package copilot

import (
	"strings"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
)

type Service struct{}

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
	Messages []any `json:"messages"`
}

func NewService() *Service {
	return &Service{}
}

func (s *Service) Credits(org account.Organization, creditType string) CreditsResponse {
	tier := "FREE"
	if org.Subscription != nil && org.Subscription.SubscriptionTier != "" {
		tier = strings.ToUpper(org.Subscription.SubscriptionTier)
	}

	return CreditsResponse{Credits: allowanceForTier(tier, creditType)}
}

func (s *Service) Threads(_ account.Organization) ThreadsResponse {
	return ThreadsResponse{Threads: []ThreadSummary{}}
}

func (s *Service) Messages(_ account.Organization, _ string) MessagesResponse {
	return MessagesResponse{Messages: []any{}}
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
