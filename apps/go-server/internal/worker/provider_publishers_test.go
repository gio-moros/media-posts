package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

func TestTelegramPublisherSendsMessageAndBuildsReleaseURL(t *testing.T) {
	var payload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bottoken/sendMessage" {
			t.Fatalf("unexpected Telegram path %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode Telegram payload: %v", err)
		}
		writeWorkerProviderTestJSON(w, map[string]any{
			"ok":     true,
			"result": map[string]any{"message_id": 77},
		})
	}))
	defer server.Close()

	publisher := NewTelegramPublisher(TelegramPublisherConfig{
		BotToken: "token",
		BaseURL:  server.URL,
		Client:   server.Client(),
	})

	result, err := publisher.Publish(context.Background(), WorkflowPost{
		ID:          "post_1",
		Content:     "<p>Hello <strong>world</strong></p>",
		State:       posts.StateQueue,
		PublishDate: time.Now(),
		Integration: WorkflowIntegration{
			InternalID: "postiz_channel",
			Token:      "-100123",
		},
	}, nil)
	if err != nil {
		t.Fatalf("publish Telegram: %v", err)
	}
	if result.ReleaseID != "77" || result.ReleaseURL != "https://t.me/postiz_channel/77" {
		t.Fatalf("unexpected Telegram result %#v", result)
	}
	if payload["chat_id"] != "-100123" || payload["text"] != "Hello <b>world</b>" || payload["parse_mode"] != "HTML" {
		t.Fatalf("unexpected Telegram payload %#v", payload)
	}
}

func TestTelegramPublisherBuildsPrivateChatReleaseURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeWorkerProviderTestJSON(w, map[string]any{
			"ok":     true,
			"result": map[string]any{"message_id": 8},
		})
	}))
	defer server.Close()

	publisher := NewTelegramPublisher(TelegramPublisherConfig{BotToken: "token", BaseURL: server.URL, Client: server.Client()})

	result, err := publisher.Publish(context.Background(), WorkflowPost{
		Content: "Hello",
		Integration: WorkflowIntegration{
			InternalID: "undefined",
			Token:      "-100987",
		},
	}, nil)
	if err != nil {
		t.Fatalf("publish Telegram: %v", err)
	}
	if result.ReleaseURL != "https://t.me/c/987/8" {
		t.Fatalf("unexpected private Telegram URL %q", result.ReleaseURL)
	}
}

func TestMoltbookPublisherCreatesRootPostAndThreadComments(t *testing.T) {
	var requests []string
	var authHeaders []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		switch r.URL.Path {
		case "/posts":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatalf("decode post payload: %v", err)
			}
			if payload["submolt"] != "general" || payload["content"] != "Root moltbook post" || payload["title"] != "Root moltbook post" {
				t.Fatalf("unexpected post payload %#v", payload)
			}
			writeWorkerProviderTestJSON(w, map[string]any{
				"success": true,
				"post":    map[string]any{"id": 123},
			})
		case "/posts/123/comments":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatalf("decode comment payload: %v", err)
			}
			if payload["content"] != "Thread comment" {
				t.Fatalf("unexpected comment payload %#v", payload)
			}
			writeWorkerProviderTestJSON(w, map[string]any{
				"success": true,
				"comment": map[string]any{"id": "comment_1"},
			})
		default:
			t.Fatalf("unexpected Moltbook path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	publisher := NewMoltbookPublisher(MoltbookPublisherConfig{
		APIBaseURL: server.URL,
		WebBaseURL: "https://moltbook.local",
		Client:     server.Client(),
	})
	root := WorkflowPost{
		ID:      "post_1",
		Content: "Root moltbook post",
		Integration: WorkflowIntegration{
			Token: "moltbook-key",
		},
	}
	thread := []WorkflowPost{root, WorkflowPost{ID: "post_2", Content: "Thread comment"}}

	result, err := publisher.Publish(context.Background(), root, thread)
	if err != nil {
		t.Fatalf("publish Moltbook: %v", err)
	}
	if result.ReleaseID != "123" || result.ReleaseURL != "https://moltbook.local/post/123" {
		t.Fatalf("unexpected Moltbook result %#v", result)
	}
	if len(requests) != 2 || requests[0] != "POST /posts" || requests[1] != "POST /posts/123/comments" {
		t.Fatalf("unexpected Moltbook requests %#v", requests)
	}
	for _, header := range authHeaders {
		if header != "Bearer moltbook-key" {
			t.Fatalf("unexpected authorization headers %#v", authHeaders)
		}
	}
}

func writeWorkerProviderTestJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		panic(err)
	}
}
