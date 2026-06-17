package publicagent

import (
	"context"
	"strings"
)

type Store interface {
	CreatePopularPost(ctx context.Context, post PopularPost) (PopularPost, error)
}

type Service struct {
	store Store
}

type PopularPost struct {
	ID       string `json:"id,omitempty"`
	Category string `json:"category"`
	Topic    string `json:"topic"`
	Content  string `json:"content"`
	Hook     string `json:"hook"`
}

type Response struct {
	Messages []Message `json:"messages"`
	Category string    `json:"category"`
	Topic    string    `json:"topic"`
	Hook     string    `json:"hook"`
}

type Message struct {
	Content string `json:"content"`
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) NewPost(ctx context.Context, text string) (Response, error) {
	text = strings.TrimSpace(text)
	post := PopularPost{
		Category: "category",
		Topic:    "topic",
		Content:  text,
		Hook:     firstSentence(text),
	}
	if post.Hook == "" {
		post.Hook = text
	}

	if s.store != nil {
		if _, err := s.store.CreatePopularPost(ctx, post); err != nil {
			return Response{}, err
		}
	}

	return Response{
		Messages: []Message{{Content: text}},
		Category: post.Category,
		Topic:    post.Topic,
		Hook:     post.Hook,
	}, nil
}

func firstSentence(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	for index, char := range text {
		switch char {
		case '.', '!', '?':
			return strings.TrimSpace(text[:index+1])
		}
	}
	return text
}
