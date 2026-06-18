package autopost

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

var ErrContentGeneration = errors.New("autopost content generation failed")

type OpenAIContentGenerator struct {
	apiKey  string
	model   string
	baseURL string
	client  *http.Client
}

func NewOpenAIContentGenerator(apiKey string, model string) *OpenAIContentGenerator {
	return NewOpenAIContentGeneratorWithHTTPClient(apiKey, model, "https://api.openai.com/v1", nil)
}

func NewOpenAIContentGeneratorWithHTTPClient(apiKey string, model string, baseURL string, client *http.Client) *OpenAIContentGenerator {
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
	return &OpenAIContentGenerator{
		apiKey:  strings.TrimSpace(apiKey),
		model:   model,
		baseURL: baseURL,
		client:  client,
	}
}

func (g *OpenAIContentGenerator) GenerateAutopostContent(ctx context.Context, description string) (string, error) {
	if g == nil || g.client == nil || strings.TrimSpace(g.apiKey) == "" {
		return "", ErrContentGeneration
	}
	description = strings.TrimSpace(description)
	if description == "" {
		return "", ErrContentGeneration
	}

	body, err := json.Marshal(map[string]any{
		"model": g.model,
		"messages": []map[string]string{
			{
				"role": "system",
				"content": strings.Join([]string{
					"You rewrite raw content descriptions into social media post copy.",
					"Rules:",
					"- Maximum 100 characters.",
					"- Be as short as possible.",
					"- Add line breaks between sentences when useful.",
					"- Do not add hashtags.",
					"- Add emojis only when useful.",
					"Return only the post copy.",
				}, "\n"),
			},
			{
				"role":    "user",
				"content": description,
			},
		},
		"temperature": 0.7,
		"max_tokens":  120,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/chat/completions", strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+g.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrContentGeneration, err)
	}
	defer resp.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrContentGeneration, err)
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
		return "", fmt.Errorf("%w: %v", ErrContentGeneration, err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		message := strings.TrimSpace(string(responseBody))
		if decoded.Error != nil && strings.TrimSpace(decoded.Error.Message) != "" {
			message = decoded.Error.Message
		}
		return "", fmt.Errorf("%w: status %d: %s", ErrContentGeneration, resp.StatusCode, message)
	}
	if len(decoded.Choices) == 0 || strings.TrimSpace(decoded.Choices[0].Message.Content) == "" {
		return "", ErrContentGeneration
	}
	return strings.TrimSpace(decoded.Choices[0].Message.Content), nil
}
