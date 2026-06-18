package autopost

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpenAIContentGeneratorCallsChatCompletions(t *testing.T) {
	var requestBody struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
		Temperature float64 `json:"temperature"`
		MaxTokens   int     `json:"max_tokens"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer openai-secret" {
			t.Fatalf("unexpected authorization header %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Short social copy"}}]}`))
	}))
	defer server.Close()

	generator := NewOpenAIContentGeneratorWithHTTPClient("openai-secret", "gpt-test", server.URL, server.Client())
	got, err := generator.GenerateAutopostContent(context.Background(), "Long article description")
	if err != nil {
		t.Fatalf("generate content: %v", err)
	}
	if got != "Short social copy" {
		t.Fatalf("unexpected generated content %q", got)
	}
	if requestBody.Model != "gpt-test" || requestBody.MaxTokens != 120 || requestBody.Temperature != 0.7 {
		t.Fatalf("unexpected OpenAI request settings: %#v", requestBody)
	}
	if len(requestBody.Messages) != 2 || requestBody.Messages[1].Role != "user" || requestBody.Messages[1].Content != "Long article description" {
		t.Fatalf("unexpected OpenAI messages: %#v", requestBody.Messages)
	}
}
