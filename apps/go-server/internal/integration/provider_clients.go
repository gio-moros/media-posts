package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultTelegramAPIBaseURL = "https://api.telegram.org"
	defaultMoltbookAPIBaseURL = "https://www.moltbook.com/api/v1"
)

var (
	ErrTelegramProviderUnavailable = errors.New("Telegram bot update lookup is not configured")
	ErrMoltbookProviderUnavailable = errors.New("Moltbook provider API is not configured")
)

type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

type ProviderConfig struct {
	TelegramToken      string
	TelegramAPIBaseURL string
	MoltbookAPIBaseURL string
	HTTPClient         HTTPDoer
}

type TelegramProvider interface {
	GetBotID(ctx context.Context, req TelegramUpdatesRequest) (TelegramUpdatesResponse, error)
}

type MoltbookProvider interface {
	RegisterAgent(ctx context.Context, name string, description string) (MoltbookAgent, error)
	CheckAgentStatus(ctx context.Context, apiKey string) (MoltbookAgentStatus, error)
}

type TelegramUpdatesRequest struct {
	Word   string
	Offset int
}

type TelegramUpdatesResponse struct {
	ChatID     *int64 `json:"chatId,omitempty"`
	LastChatID *int   `json:"lastChatId,omitempty"`
}

type MoltbookRegisterResponse struct {
	APIKey           string `json:"apiKey,omitempty"`
	ClaimURL         string `json:"claimUrl,omitempty"`
	VerificationCode string `json:"verificationCode,omitempty"`
	Error            string `json:"error,omitempty"`
}

type MoltbookStatusResponse struct {
	Claimed bool `json:"claimed"`
}

type MoltbookAgent struct {
	APIKey           string `json:"api_key"`
	ClaimURL         string `json:"claim_url"`
	VerificationCode string `json:"verification_code"`
}

type MoltbookAgentStatus struct {
	Status string `json:"status"`
}

func NewServiceWithProviderConfig(store Store, cfg ProviderConfig) *Service {
	service := NewService(store)
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	if strings.TrimSpace(cfg.TelegramToken) != "" {
		service.SetTelegramProvider(NewTelegramHTTPClient(TelegramHTTPConfig{
			Token:   cfg.TelegramToken,
			BaseURL: cfg.TelegramAPIBaseURL,
			Client:  client,
		}))
	}
	service.SetMoltbookProvider(NewMoltbookHTTPClient(MoltbookHTTPConfig{
		BaseURL: cfg.MoltbookAPIBaseURL,
		Client:  client,
	}))
	return service
}

func (s *Service) SetTelegramProvider(provider TelegramProvider) {
	s.telegramProvider = provider
}

func (s *Service) SetMoltbookProvider(provider MoltbookProvider) {
	s.moltbookProvider = provider
}

func (s *Service) TelegramUpdates(ctx context.Context, req TelegramUpdatesRequest) (TelegramUpdatesResponse, error) {
	if s.telegramProvider == nil {
		return TelegramUpdatesResponse{}, ErrTelegramProviderUnavailable
	}
	return s.telegramProvider.GetBotID(ctx, req)
}

func (s *Service) RegisterMoltbookAgent(ctx context.Context, name string, description string) MoltbookRegisterResponse {
	if s.moltbookProvider == nil {
		return MoltbookRegisterResponse{Error: ErrMoltbookProviderUnavailable.Error()}
	}
	agent, err := s.moltbookProvider.RegisterAgent(ctx, name, description)
	if err != nil {
		return MoltbookRegisterResponse{Error: err.Error()}
	}
	return MoltbookRegisterResponse{
		APIKey:           agent.APIKey,
		ClaimURL:         agent.ClaimURL,
		VerificationCode: agent.VerificationCode,
	}
}

func (s *Service) MoltbookStatus(ctx context.Context, apiKey string) MoltbookStatusResponse {
	if s.moltbookProvider == nil || strings.TrimSpace(apiKey) == "" {
		return MoltbookStatusResponse{Claimed: false}
	}
	status, err := s.moltbookProvider.CheckAgentStatus(ctx, apiKey)
	if err != nil {
		return MoltbookStatusResponse{Claimed: false}
	}
	return MoltbookStatusResponse{Claimed: status.Status == "claimed"}
}

type TelegramHTTPConfig struct {
	Token   string
	BaseURL string
	Client  HTTPDoer
}

type TelegramHTTPClient struct {
	token   string
	baseURL string
	client  HTTPDoer
}

func NewTelegramHTTPClient(cfg TelegramHTTPConfig) *TelegramHTTPClient {
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultTelegramAPIBaseURL
	}
	return &TelegramHTTPClient{
		token:   strings.TrimSpace(cfg.Token),
		baseURL: baseURL,
		client:  client,
	}
}

func (c *TelegramHTTPClient) GetBotID(ctx context.Context, req TelegramUpdatesRequest) (TelegramUpdatesResponse, error) {
	updates, err := c.getUpdates(ctx, req.Offset)
	if err != nil {
		return TelegramUpdatesResponse{}, err
	}
	word := strings.TrimSpace(req.Word)
	for _, update := range updates {
		message := update.Message
		if message == nil {
			message = update.ChannelPost
		}
		if message == nil || message.Text != "/connect "+word {
			continue
		}
		chatID := message.Chat.ID
		if chatID == 0 {
			continue
		}
		c.cleanupConnectionMessage(ctx, chatID, message.MessageID)
		return TelegramUpdatesResponse{ChatID: &chatID}, nil
	}
	if len(updates) > 0 {
		lastID := updates[len(updates)-1].UpdateID + 1
		return TelegramUpdatesResponse{LastChatID: &lastID}, nil
	}
	return TelegramUpdatesResponse{}, nil
}

func (c *TelegramHTTPClient) getUpdates(ctx context.Context, offset int) ([]telegramUpdate, error) {
	values := url.Values{}
	values.Set("allowed_updates", `["message","channel_post"]`)
	if offset > 0 {
		values.Set("offset", strconv.Itoa(offset))
	}
	var updates []telegramUpdate
	if err := c.get(ctx, "getUpdates", values, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

func (c *TelegramHTTPClient) cleanupConnectionMessage(ctx context.Context, chatID int64, messageID int) {
	botID, err := c.getMe(ctx)
	if err != nil {
		return
	}
	admin := c.botCanDeleteMessages(ctx, chatID, botID)
	if !admin {
		_, _ = c.sendMessage(ctx, chatID, "Connection Successful. I don't have admin privileges to delete these messages, please go ahead and remove them yourself.")
		return
	}
	_ = c.deleteMessage(ctx, chatID, messageID)
	_, _ = c.sendMessage(ctx, chatID, "Connection Successful. Message will be deleted in 10 seconds.")
}

func (c *TelegramHTTPClient) getMe(ctx context.Context) (int64, error) {
	var me telegramUser
	if err := c.get(ctx, "getMe", nil, &me); err != nil {
		return 0, err
	}
	return me.ID, nil
}

func (c *TelegramHTTPClient) botCanDeleteMessages(ctx context.Context, chatID int64, botID int64) bool {
	values := url.Values{}
	values.Set("chat_id", strconv.FormatInt(chatID, 10))
	values.Set("user_id", strconv.FormatInt(botID, 10))
	var member telegramChatMember
	if err := c.get(ctx, "getChatMember", values, &member); err != nil {
		return false
	}
	return (member.Status == "administrator" || member.Status == "creator") && member.CanDeleteMessages
}

func (c *TelegramHTTPClient) sendMessage(ctx context.Context, chatID int64, text string) (*telegramSentMessage, error) {
	payload := map[string]any{
		"chat_id": chatID,
		"text":    text,
	}
	var message telegramSentMessage
	if err := c.postJSON(ctx, "sendMessage", payload, &message); err != nil {
		return nil, err
	}
	return &message, nil
}

func (c *TelegramHTTPClient) deleteMessage(ctx context.Context, chatID int64, messageID int) error {
	payload := map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
	}
	return c.postJSON(ctx, "deleteMessage", payload, nil)
}

func (c *TelegramHTTPClient) get(ctx context.Context, method string, values url.Values, out any) error {
	endpoint := c.endpoint(method)
	if len(values) > 0 {
		endpoint += "?" + values.Encode()
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	return c.do(httpReq, out)
}

func (c *TelegramHTTPClient) postJSON(ctx context.Context, method string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(method), bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	return c.do(httpReq, out)
}

func (c *TelegramHTTPClient) endpoint(method string) string {
	return c.baseURL + "/bot" + c.token + "/" + strings.TrimLeft(method, "/")
}

func (c *TelegramHTTPClient) do(req *http.Request, out any) error {
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Telegram request failed: %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var envelope telegramAPIResponse
	if err := json.Unmarshal(body, &envelope); err != nil {
		return err
	}
	if !envelope.OK {
		if envelope.Description != "" {
			return errors.New(envelope.Description)
		}
		return errors.New("Telegram request failed")
	}
	if out == nil || len(envelope.Result) == 0 || string(envelope.Result) == "true" {
		return nil
	}
	return json.Unmarshal(envelope.Result, out)
}

type telegramAPIResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
}

type telegramUpdate struct {
	UpdateID    int              `json:"update_id"`
	Message     *telegramMessage `json:"message"`
	ChannelPost *telegramMessage `json:"channel_post"`
}

type telegramMessage struct {
	MessageID int `json:"message_id"`
	Chat      struct {
		ID int64 `json:"id"`
	} `json:"chat"`
	Text string `json:"text"`
}

type telegramUser struct {
	ID int64 `json:"id"`
}

type telegramChatMember struct {
	Status            string `json:"status"`
	CanDeleteMessages bool   `json:"can_delete_messages"`
}

type telegramSentMessage struct {
	MessageID int `json:"message_id"`
}

type MoltbookHTTPConfig struct {
	BaseURL string
	Client  HTTPDoer
}

type MoltbookHTTPClient struct {
	baseURL string
	client  HTTPDoer
}

func NewMoltbookHTTPClient(cfg MoltbookHTTPConfig) *MoltbookHTTPClient {
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultMoltbookAPIBaseURL
	}
	return &MoltbookHTTPClient{baseURL: baseURL, client: client}
}

func (c *MoltbookHTTPClient) RegisterAgent(ctx context.Context, name string, description string) (MoltbookAgent, error) {
	payload := map[string]string{
		"name":        name,
		"description": description,
	}
	var response moltbookRegisterAPIResponse
	if err := c.doJSON(ctx, http.MethodPost, "/agents/register", payload, "", &response); err != nil {
		return MoltbookAgent{}, err
	}
	if !response.Success {
		if response.Error != "" {
			return MoltbookAgent{}, errors.New(response.Error)
		}
		return MoltbookAgent{}, errors.New("Registration failed")
	}
	return response.Agent, nil
}

func (c *MoltbookHTTPClient) CheckAgentStatus(ctx context.Context, apiKey string) (MoltbookAgentStatus, error) {
	var response MoltbookAgentStatus
	if err := c.doJSON(ctx, http.MethodGet, "/agents/status", nil, strings.TrimSpace(apiKey), &response); err != nil {
		return MoltbookAgentStatus{}, err
	}
	return response, nil
}

func (c *MoltbookHTTPClient) doJSON(ctx context.Context, method string, path string, payload any, bearerToken string, out any) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}
	resp, err := c.client.Do(req)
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

type moltbookRegisterAPIResponse struct {
	Success bool          `json:"success"`
	Error   string        `json:"error"`
	Agent   MoltbookAgent `json:"agent"`
}
