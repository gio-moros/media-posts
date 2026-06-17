package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTelegramHTTPClientGetBotIDFindsMatchingConnectUpdate(t *testing.T) {
	var deleted bool
	var sent bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bottoken/getUpdates":
			if r.URL.Query().Get("offset") != "25" {
				t.Fatalf("expected Telegram offset query, got %q", r.URL.RawQuery)
			}
			if !strings.Contains(r.URL.Query().Get("allowed_updates"), "channel_post") {
				t.Fatalf("expected allowed_updates query, got %q", r.URL.RawQuery)
			}
			writeProviderTestJSON(w, map[string]any{
				"ok": true,
				"result": []map[string]any{
					{
						"update_id": 100,
						"message": map[string]any{
							"message_id": 7,
							"text":       "/connect secret",
							"chat":       map[string]any{"id": -100123},
						},
					},
				},
			})
		case "/bottoken/getMe":
			writeProviderTestJSON(w, map[string]any{
				"ok":     true,
				"result": map[string]any{"id": 456},
			})
		case "/bottoken/getChatMember":
			if r.URL.Query().Get("chat_id") != "-100123" || r.URL.Query().Get("user_id") != "456" {
				t.Fatalf("unexpected getChatMember query %q", r.URL.RawQuery)
			}
			writeProviderTestJSON(w, map[string]any{
				"ok": true,
				"result": map[string]any{
					"status":              "administrator",
					"can_delete_messages": true,
				},
			})
		case "/bottoken/deleteMessage":
			deleted = true
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("deleteMessage body decode: %v", err)
			}
			if body["message_id"].(float64) != 7 {
				t.Fatalf("expected deleteMessage message_id 7, got %#v", body)
			}
			writeProviderTestJSON(w, map[string]any{"ok": true, "result": true})
		case "/bottoken/sendMessage":
			sent = true
			writeProviderTestJSON(w, map[string]any{
				"ok":     true,
				"result": map[string]any{"message_id": 8},
			})
		default:
			t.Fatalf("unexpected Telegram path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewTelegramHTTPClient(TelegramHTTPConfig{
		Token:   "token",
		BaseURL: server.URL,
		Client:  server.Client(),
	})

	result, err := client.GetBotID(context.Background(), TelegramUpdatesRequest{Word: "secret", Offset: 25})
	if err != nil {
		t.Fatalf("GetBotID: %v", err)
	}
	if result.ChatID == nil || *result.ChatID != -100123 {
		t.Fatalf("expected chat id -100123, got %#v", result)
	}
	if !deleted || !sent {
		t.Fatalf("expected cleanup delete/send side effects, deleted=%v sent=%v", deleted, sent)
	}
}

func TestTelegramHTTPClientGetBotIDReturnsLastChatIDWhenNoMatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bottoken/getUpdates" {
			t.Fatalf("unexpected Telegram path %s", r.URL.Path)
		}
		writeProviderTestJSON(w, map[string]any{
			"ok": true,
			"result": []map[string]any{
				{
					"update_id": 41,
					"channel_post": map[string]any{
						"message_id": 9,
						"text":       "/connect other",
						"chat":       map[string]any{"id": 1},
					},
				},
			},
		})
	}))
	defer server.Close()

	client := NewTelegramHTTPClient(TelegramHTTPConfig{Token: "token", BaseURL: server.URL, Client: server.Client()})

	result, err := client.GetBotID(context.Background(), TelegramUpdatesRequest{Word: "secret"})
	if err != nil {
		t.Fatalf("GetBotID: %v", err)
	}
	if result.LastChatID == nil || *result.LastChatID != 42 {
		t.Fatalf("expected lastChatId 42, got %#v", result)
	}
}

func TestMoltbookHTTPClientRegistersAgentAndChecksStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/agents/register":
			if r.Method != http.MethodPost {
				t.Fatalf("expected POST register, got %s", r.Method)
			}
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("register body decode: %v", err)
			}
			if body["name"] != "Agent" || body["description"] != "Demo" {
				t.Fatalf("unexpected register body %#v", body)
			}
			writeProviderTestJSON(w, map[string]any{
				"success": true,
				"agent": map[string]any{
					"api_key":           "molt-key",
					"claim_url":         "https://moltbook.local/claim",
					"verification_code": "123456",
				},
			})
		case "/agents/status":
			if r.Header.Get("Authorization") != "Bearer molt-key" {
				t.Fatalf("expected bearer auth, got %q", r.Header.Get("Authorization"))
			}
			writeProviderTestJSON(w, map[string]any{"status": "claimed"})
		default:
			t.Fatalf("unexpected Moltbook path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewMoltbookHTTPClient(MoltbookHTTPConfig{BaseURL: server.URL, Client: server.Client()})

	agent, err := client.RegisterAgent(context.Background(), "Agent", "Demo")
	if err != nil {
		t.Fatalf("RegisterAgent: %v", err)
	}
	if agent.APIKey != "molt-key" || agent.ClaimURL == "" || agent.VerificationCode != "123456" {
		t.Fatalf("unexpected registered agent %#v", agent)
	}
	status, err := client.CheckAgentStatus(context.Background(), "molt-key")
	if err != nil {
		t.Fatalf("CheckAgentStatus: %v", err)
	}
	if status.Status != "claimed" {
		t.Fatalf("expected claimed status, got %#v", status)
	}
}

func TestMoltbookHTTPClientReturnsRegistrationError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeProviderTestJSON(w, map[string]any{
			"success": false,
			"error":   "name is already taken",
		})
	}))
	defer server.Close()

	client := NewMoltbookHTTPClient(MoltbookHTTPConfig{BaseURL: server.URL, Client: server.Client()})

	_, err := client.RegisterAgent(context.Background(), "Agent", "Demo")
	if err == nil || err.Error() != "name is already taken" {
		t.Fatalf("expected provider registration error, got %v", err)
	}
}

func writeProviderTestJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		panic(err)
	}
}
