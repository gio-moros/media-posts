package copilot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var ErrRuntimeCompletion = errors.New("copilot runtime completion failed")

type OpenAIChatCompleter struct {
	apiKey  string
	model   string
	baseURL string
	client  *http.Client
}

func NewOpenAIChatCompleter(apiKey string, model string) *OpenAIChatCompleter {
	return NewOpenAIChatCompleterWithHTTPClient(apiKey, model, "https://api.openai.com/v1", nil)
}

func NewOpenAIChatCompleterWithHTTPClient(apiKey string, model string, baseURL string, client *http.Client) *OpenAIChatCompleter {
	model = strings.TrimSpace(model)
	if model == "" {
		model = "gpt-4.1"
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	return &OpenAIChatCompleter{
		apiKey:  strings.TrimSpace(apiKey),
		model:   model,
		baseURL: baseURL,
		client:  client,
	}
}

func (c *OpenAIChatCompleter) Complete(ctx context.Context, req RuntimeCompletionRequest) (string, error) {
	if c == nil || c.client == nil || strings.TrimSpace(c.apiKey) == "" {
		return "", ErrRuntimeUnavailable
	}
	messages := make([]map[string]string, 0, len(req.Messages)+1)
	if strings.TrimSpace(req.Instructions) != "" {
		messages = append(messages, map[string]string{
			"role":    "system",
			"content": req.Instructions,
		})
	}
	for _, message := range req.Messages {
		role := openAIChatRole(message.Role)
		content := strings.TrimSpace(message.Content)
		if content == "" {
			continue
		}
		messages = append(messages, map[string]string{
			"role":    role,
			"content": content,
		})
	}
	if len(messages) == 0 || (len(messages) == 1 && messages[0]["role"] == "system") {
		messages = append(messages, map[string]string{
			"role":    "user",
			"content": "Help me create a social media post.",
		})
	}

	body, err := json.Marshal(map[string]any{
		"model":       c.model,
		"messages":    messages,
		"temperature": 0.3,
		"max_tokens":  800,
	})
	if err != nil {
		return "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrRuntimeCompletion, err)
	}
	defer resp.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrRuntimeCompletion, err)
	}
	var decoded struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(responseBody, &decoded); err != nil {
		return "", fmt.Errorf("%w: %v", ErrRuntimeCompletion, err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		message := strings.TrimSpace(string(responseBody))
		if decoded.Error != nil && strings.TrimSpace(decoded.Error.Message) != "" {
			message = decoded.Error.Message
		}
		return "", fmt.Errorf("%w: status %d: %s", ErrRuntimeCompletion, resp.StatusCode, message)
	}
	if len(decoded.Choices) == 0 || strings.TrimSpace(decoded.Choices[0].Message.Content) == "" {
		return "", ErrRuntimeCompletion
	}
	return decoded.Choices[0].Message.Content, nil
}

func openAIChatRole(role string) string {
	switch normalizeRole(role) {
	case "assistant", "system":
		return normalizeRole(role)
	case "developer":
		return "system"
	default:
		return "user"
	}
}
