package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	defaultTelegramAPIBaseURL = "https://api.telegram.org"
	defaultMoltbookAPIBaseURL = "https://www.moltbook.com/api/v1"
	defaultMoltbookWebBaseURL = "https://www.moltbook.com"
)

type TelegramPublisherConfig struct {
	BotToken string
	BaseURL  string
	Client   HTTPClient
}

type TelegramPublisher struct {
	botToken string
	baseURL  string
	client   HTTPClient
}

func NewTelegramPublisher(cfg TelegramPublisherConfig) *TelegramPublisher {
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultTelegramAPIBaseURL
	}
	return &TelegramPublisher{
		botToken: strings.TrimSpace(cfg.BotToken),
		baseURL:  baseURL,
		client:   client,
	}
}

func (p *TelegramPublisher) Publish(ctx context.Context, post WorkflowPost, _ []WorkflowPost) (PublishResult, error) {
	if p.botToken == "" {
		return PublishResult{}, errors.New("Telegram bot token is not configured")
	}
	chatID := strings.TrimSpace(post.Integration.Token)
	if chatID == "" {
		return PublishResult{}, errors.New("Telegram chat id is missing")
	}
	messageID, err := p.sendMessage(ctx, chatID, post.Content, 0)
	if err != nil {
		return PublishResult{}, err
	}
	releaseURL := telegramReleaseURL(post.Integration.InternalID, chatID, messageID)
	return PublishResult{
		ReleaseID:  strconv.Itoa(messageID),
		ReleaseURL: releaseURL,
	}, nil
}

func (p *TelegramPublisher) sendMessage(ctx context.Context, chatID string, content string, replyTo int) (int, error) {
	payload := map[string]any{
		"chat_id":    chatID,
		"text":       telegramHTML(content),
		"parse_mode": "HTML",
	}
	if replyTo > 0 {
		payload["reply_to_message_id"] = replyTo
	}
	var result telegramSendMessageResponse
	if err := p.postJSON(ctx, "sendMessage", payload, &result); err != nil {
		return 0, err
	}
	return result.MessageID, nil
}

func (p *TelegramPublisher) postJSON(ctx context.Context, method string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	endpoint := p.baseURL + "/bot" + p.botToken + "/" + strings.TrimLeft(method, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Telegram request failed: %s: %s", resp.Status, strings.TrimSpace(string(responseBody)))
	}
	var envelope telegramAPIEnvelope
	if err := json.Unmarshal(responseBody, &envelope); err != nil {
		return err
	}
	if !envelope.OK {
		if envelope.Description != "" {
			return errors.New(envelope.Description)
		}
		return errors.New("Telegram request failed")
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(envelope.Result, out)
}

type telegramAPIEnvelope struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
}

type telegramSendMessageResponse struct {
	MessageID int `json:"message_id"`
}

func telegramReleaseURL(internalID string, chatID string, messageID int) string {
	target := strings.TrimSpace(internalID)
	if target != "" && target != "undefined" {
		return "https://t.me/" + target + "/" + strconv.Itoa(messageID)
	}
	privateID := strings.TrimPrefix(strings.TrimSpace(chatID), "-100")
	return "https://t.me/c/" + privateID + "/" + strconv.Itoa(messageID)
}

func telegramHTML(content string) string {
	replacer := strings.NewReplacer(
		"<strong>", "<b>",
		"</strong>", "</b>",
		"<p>", "",
		"</p>", "\n",
	)
	return strings.TrimSpace(replacer.Replace(content))
}

type MoltbookPublisherConfig struct {
	APIBaseURL string
	WebBaseURL string
	Client     HTTPClient
}

type MoltbookPublisher struct {
	apiBaseURL string
	webBaseURL string
	client     HTTPClient
}

func NewMoltbookPublisher(cfg MoltbookPublisherConfig) *MoltbookPublisher {
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	apiBaseURL := strings.TrimRight(strings.TrimSpace(cfg.APIBaseURL), "/")
	if apiBaseURL == "" {
		apiBaseURL = defaultMoltbookAPIBaseURL
	}
	webBaseURL := strings.TrimRight(strings.TrimSpace(cfg.WebBaseURL), "/")
	if webBaseURL == "" {
		webBaseURL = defaultMoltbookWebBaseURL
	}
	return &MoltbookPublisher{apiBaseURL: apiBaseURL, webBaseURL: webBaseURL, client: client}
}

func (p *MoltbookPublisher) Publish(ctx context.Context, post WorkflowPost, thread []WorkflowPost) (PublishResult, error) {
	apiKey := strings.TrimSpace(post.Integration.Token)
	if apiKey == "" {
		return PublishResult{}, errors.New("Moltbook API key is missing")
	}
	rootID, err := p.createPost(ctx, apiKey, post.Content)
	if err != nil {
		return PublishResult{}, err
	}
	for _, child := range thread[1:] {
		if strings.TrimSpace(child.Content) == "" {
			continue
		}
		if _, err := p.createComment(ctx, apiKey, rootID, child.Content); err != nil {
			return PublishResult{}, err
		}
	}
	return PublishResult{
		ReleaseID:  rootID,
		ReleaseURL: p.webBaseURL + "/post/" + rootID,
	}, nil
}

func (p *MoltbookPublisher) createPost(ctx context.Context, apiKey string, content string) (string, error) {
	payload := map[string]any{
		"submolt": "general",
		"title":   trimRunes(content, 100),
		"content": content,
	}
	var result moltbookPostResponse
	if err := p.postJSON(ctx, apiKey, "/posts", payload, &result); err != nil {
		return "", err
	}
	if !result.Success {
		if result.Error != "" {
			return "", errors.New(result.Error)
		}
		return "", errors.New("Failed to create post")
	}
	return stringifyProviderID(result.Post.ID), nil
}

func (p *MoltbookPublisher) createComment(ctx context.Context, apiKey string, postID string, content string) (string, error) {
	payload := map[string]any{"content": content}
	var result moltbookCommentResponse
	if err := p.postJSON(ctx, apiKey, "/posts/"+postID+"/comments", payload, &result); err != nil {
		return "", err
	}
	if !result.Success {
		if result.Error != "" {
			return "", errors.New(result.Error)
		}
		return "", errors.New("Failed to create comment")
	}
	return stringifyProviderID(result.Comment.ID), nil
}

func (p *MoltbookPublisher) postJSON(ctx context.Context, apiKey string, path string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.apiBaseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Moltbook request failed: %s: %s", resp.Status, strings.TrimSpace(string(responseBody)))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(responseBody, out)
}

type moltbookPostResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
	Post    struct {
		ID any `json:"id"`
	} `json:"post"`
}

type moltbookCommentResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
	Comment struct {
		ID any `json:"id"`
	} `json:"comment"`
}

func trimRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func stringifyProviderID(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", typed)
	}
}
