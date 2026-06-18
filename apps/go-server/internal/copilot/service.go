package copilot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
)

var ErrRuntimeUnavailable = errors.New("copilot runtime is not configured")

type Store interface {
	Threads(ctx context.Context, orgID string) ([]ThreadSummary, error)
	Messages(ctx context.Context, orgID string, threadID string) ([]Message, error)
}

type RuntimeMemoryStore interface {
	SaveRuntimeMessages(ctx context.Context, orgID string, threadID string, title string, messages []Message) error
}

type RuntimeCompleter interface {
	Complete(ctx context.Context, req RuntimeCompletionRequest) (string, error)
}

type Service struct {
	store            Store
	runtimeCompleter RuntimeCompleter
	now              func() time.Time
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

type RuntimeTextMessage struct {
	ID              string
	Role            string
	Content         string
	ParentMessageID string
	CreatedAt       time.Time
}

type RuntimeGenerateRequest struct {
	ThreadID   string
	RunID      string
	Messages   []RuntimeTextMessage
	Properties map[string]any
	Agent      bool
}

type RuntimeGenerateResponse struct {
	ThreadID        string
	RunID           string
	ParentMessageID string
	Message         Message
}

type RuntimeCompletionRequest struct {
	Instructions string
	Messages     []RuntimeTextMessage
	Organization account.Organization
	Properties   map[string]any
	Agent        bool
}

func NewService() *Service {
	return &Service{now: time.Now}
}

func NewServiceWithStore(store Store) *Service {
	return &Service{store: store, now: time.Now}
}

func NewServiceWithStoreAndRuntime(store Store, runtimeCompleter RuntimeCompleter) *Service {
	return &Service{store: store, runtimeCompleter: runtimeCompleter, now: time.Now}
}

func (s *Service) SetRuntimeCompleter(runtimeCompleter RuntimeCompleter) {
	s.runtimeCompleter = runtimeCompleter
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

func (s *Service) Generate(ctx context.Context, org account.Organization, req RuntimeGenerateRequest) (RuntimeGenerateResponse, error) {
	if s.runtimeCompleter == nil {
		return RuntimeGenerateResponse{}, ErrRuntimeUnavailable
	}
	now := s.clock().UTC()
	threadID := strings.TrimSpace(req.ThreadID)
	if threadID == "" {
		threadID = "thread_" + randomID(16)
	}
	runID := strings.TrimSpace(req.RunID)
	if runID == "" {
		runID = "run_" + randomID(16)
	}
	messages := normalizeRuntimeMessages(req.Messages, now)
	completion, err := s.runtimeCompleter.Complete(ctx, RuntimeCompletionRequest{
		Instructions: RuntimeInstructions(req.Agent),
		Messages:     messages,
		Organization: org,
		Properties:   req.Properties,
		Agent:        req.Agent,
	})
	if err != nil {
		return RuntimeGenerateResponse{}, err
	}
	completion = strings.TrimSpace(completion)
	if completion == "" {
		completion = "I could not generate a response for that request."
	}

	assistantCreatedAt := s.clock().UTC()
	assistant := Message{
		ID:        "msg_" + randomID(16),
		Role:      "assistant",
		Type:      "text",
		Content:   MessageContent{Content: completion},
		CreatedAt: &assistantCreatedAt,
	}
	parentMessageID := lastUserMessageID(messages)

	if writer, ok := s.store.(RuntimeMemoryStore); ok {
		title := runtimeThreadTitle(messages)
		toSave := make([]Message, 0, len(messages)+1)
		for _, msg := range messages {
			createdAt := msg.CreatedAt
			if createdAt.IsZero() {
				createdAt = now
			}
			toSave = append(toSave, Message{
				ID:        valueOrID(msg.ID, "msg_"),
				Role:      msg.Role,
				Type:      "text",
				Content:   MessageContent{Content: msg.Content},
				CreatedAt: &createdAt,
			})
		}
		toSave = append(toSave, assistant)
		_ = writer.SaveRuntimeMessages(ctx, org.ID, threadID, title, toSave)
	}

	return RuntimeGenerateResponse{
		ThreadID:        threadID,
		RunID:           runID,
		ParentMessageID: parentMessageID,
		Message:         assistant,
	}, nil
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

func RuntimeInstructions(agent bool) string {
	if agent {
		return strings.TrimSpace(`You are the Gomposter agent. Help users manage and schedule social media posts, generate post text, and reason about channels. Use clear confirmation language before scheduling or changing content. Keep social networks user-facing as channels, not integrations.`)
	}
	return strings.TrimSpace(`You are the Gomposter copilot. Help users write, improve, and adapt social media content. Keep responses concise and practical.`)
}

func normalizeRuntimeMessages(messages []RuntimeTextMessage, fallback time.Time) []RuntimeTextMessage {
	normalized := make([]RuntimeTextMessage, 0, len(messages))
	for _, message := range messages {
		content := strings.TrimSpace(message.Content)
		if content == "" {
			continue
		}
		role := normalizeRole(message.Role)
		createdAt := message.CreatedAt
		if createdAt.IsZero() {
			createdAt = fallback
		}
		normalized = append(normalized, RuntimeTextMessage{
			ID:              strings.TrimSpace(message.ID),
			Role:            role,
			Content:         content,
			ParentMessageID: strings.TrimSpace(message.ParentMessageID),
			CreatedAt:       createdAt,
		})
	}
	return normalized
}

func normalizeRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "assistant", "system", "developer", "tool":
		return strings.ToLower(strings.TrimSpace(role))
	default:
		return "user"
	}
}

func runtimeThreadTitle(messages []RuntimeTextMessage) string {
	for _, message := range messages {
		if message.Role != "user" {
			continue
		}
		title := strings.TrimSpace(message.Content)
		if len(title) > 80 {
			title = strings.TrimSpace(title[:80])
		}
		if title != "" {
			return title
		}
	}
	return "New conversation"
}

func lastUserMessageID(messages []RuntimeTextMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" && strings.TrimSpace(messages[i].ID) != "" {
			return strings.TrimSpace(messages[i].ID)
		}
	}
	return ""
}

func valueOrID(value string, prefix string) string {
	value = strings.TrimSpace(value)
	if value != "" {
		return value
	}
	return prefix + randomID(16)
}

func (s *Service) clock() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}

func randomID(size int) string {
	if size <= 0 {
		size = 16
	}
	bytes := make([]byte, size)
	if _, err := rand.Read(bytes); err != nil {
		return hex.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(bytes)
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
