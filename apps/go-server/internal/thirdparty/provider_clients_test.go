package thirdparty

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReelFarmClientListsAndNormalizesMedia(t *testing.T) {
	requests := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer reel-secret" {
			t.Fatalf("unexpected authorization header %q", r.Header.Get("Authorization"))
		}
		requests = append(requests, r.URL.RawQuery)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"videos": []map[string]any{{
				"id":            "video_1",
				"video_url":     "https://cdn.example/video.mp4",
				"thumbnail_url": "https://cdn.example/thumb.jpg",
			}},
		})
	}))
	defer server.Close()

	client := NewReelFarmClientWithHTTPClient(server.URL, server.Client())
	result, ok, err := client.CallFunction(context.Background(), "reel-secret", "listMedia", map[string]any{"page": float64(1)})
	if err != nil {
		t.Fatalf("list media: %v", err)
	}
	if !ok {
		t.Fatal("expected listMedia to be supported")
	}
	response, ok := result.(FunctionResponse)
	if !ok || response.Pages != 1 || len(response.Results) != 2 {
		t.Fatalf("unexpected result: %#v", result)
	}
	first := response.Results[0].(ProviderMedia)
	if first.ID != "video_1" || first.URL != "https://cdn.example/video.mp4" || first.Type != "video" {
		t.Fatalf("unexpected normalized media: %#v", first)
	}
	if len(requests) != 2 || !strings.Contains(requests[0], "video_type=ugc") || !strings.Contains(requests[1], "video_type=greenscreen") {
		t.Fatalf("unexpected Reel.Farm requests: %#v", requests)
	}

	imported, ok, err := client.ImportMedia(context.Background(), "reel-secret", []ImportMediaItem{{URL: "https://cdn.example/video.mp4?token=secret#frag"}})
	if err != nil || !ok {
		t.Fatalf("import media: ok=%v err=%v", ok, err)
	}
	if len(imported) != 1 || imported[0].URL != "https://cdn.example/video.mp4" || imported[0].Name != "reelfarm-video" {
		t.Fatalf("unexpected imported media: %#v", imported)
	}
}

func TestHeyGenClientChecksConnectionAndLoadsFunctions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "heygen-secret" {
			t.Fatalf("unexpected api key header %q", r.Header.Get("x-api-key"))
		}
		switch {
		case r.URL.Path == "/v1/user/me":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"first_name": "Ada", "last_name": "Lovelace", "username": "ada"}})
		case r.URL.Path == "/v2/voices":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"voices": []map[string]string{{"voice_id": "voice_1"}}}})
		case r.URL.Path == "/v2/avatar_group.list":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"avatar_group_list": []map[string]string{{"id": "group_1"}}}})
		case r.URL.Path == "/v2/avatar_group/group_1/avatars":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"avatar_list": []map[string]string{{"avatar_id": "avatar_1"}}}})
		case r.URL.Path == "/v2/video/generate":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"video_id": "video_1"}})
		case r.URL.Path == "/v1/video_status.get":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"status": "completed", "video_url": "https://cdn.example/generated.mp4"}})
		default:
			t.Fatalf("unexpected path %s", r.URL.String())
		}
	}))
	defer server.Close()

	client := NewHeyGenClientWithHTTPClient(server.URL, server.Client())
	client.pollInterval = 0
	client.maxPolls = 1

	connection, ok, err := client.CheckConnection(context.Background(), "heygen-secret")
	if err != nil || !ok {
		t.Fatalf("check connection: ok=%v err=%v", ok, err)
	}
	if connection.Name != "Ada Lovelace" || connection.ID != "ada" {
		t.Fatalf("unexpected connection: %#v", connection)
	}
	voices, ok, err := client.CallFunction(context.Background(), "heygen-secret", "voices", nil)
	if err != nil || !ok {
		t.Fatalf("voices: ok=%v err=%v", ok, err)
	}
	if len(voices.([]any)) != 1 {
		t.Fatalf("unexpected voices: %#v", voices)
	}
	avatars, ok, err := client.CallFunction(context.Background(), "heygen-secret", "avatars", nil)
	if err != nil || !ok {
		t.Fatalf("avatars: ok=%v err=%v", ok, err)
	}
	if len(avatars.([]any)) != 1 {
		t.Fatalf("unexpected avatars: %#v", avatars)
	}
	videoURL, err := client.Submit(context.Background(), "heygen-secret", map[string]any{
		"type":          "avatar",
		"avatar":        "avatar_1",
		"voice":         "hello",
		"selectedVoice": "voice_1",
		"captions":      "yes",
		"aspect_ratio":  "story",
	})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if videoURL != "https://cdn.example/generated.mp4" {
		t.Fatalf("unexpected generated video URL %q", videoURL)
	}
}
