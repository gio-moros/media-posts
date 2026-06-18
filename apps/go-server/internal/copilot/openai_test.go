package copilot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpenAIChatCompleterCallsChatCompletions(t *testing.T) {
	var requestBody struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/chat/completions" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer openai-secret" {
			t.Fatalf("unexpected authorization header %q", r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]string{"content": "Generated post copy."},
			}},
		})
	}))
	defer server.Close()

	completer := NewOpenAIChatCompleterWithHTTPClient("openai-secret", "gpt-test", server.URL, server.Client())
	got, err := completer.Complete(context.Background(), RuntimeCompletionRequest{
		Instructions: "System prompt",
		Messages: []RuntimeTextMessage{{
			Role:    "user",
			Content: "Write a post.",
		}},
	})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if got != "Generated post copy." {
		t.Fatalf("unexpected completion %q", got)
	}
	if requestBody.Model != "gpt-test" {
		t.Fatalf("expected model gpt-test, got %q", requestBody.Model)
	}
	if len(requestBody.Messages) != 2 || requestBody.Messages[0].Role != "system" || requestBody.Messages[1].Content != "Write a post." {
		t.Fatalf("unexpected OpenAI messages: %#v", requestBody.Messages)
	}
}
