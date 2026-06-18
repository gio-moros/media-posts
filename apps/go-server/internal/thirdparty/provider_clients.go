package thirdparty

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

var ErrProviderRequest = errors.New("third-party provider request failed")

type ReelFarmClient struct {
	baseURL string
	client  *http.Client
}

func NewReelFarmClient(baseURL string) *ReelFarmClient {
	return NewReelFarmClientWithHTTPClient(baseURL, nil)
}

func NewReelFarmClientWithHTTPClient(baseURL string, client *http.Client) *ReelFarmClient {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://reel.farm/api/v1"
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &ReelFarmClient{baseURL: baseURL, client: client}
}

func (c *ReelFarmClient) CheckConnection(ctx context.Context, apiKey string) (ProviderConnection, bool, error) {
	req, err := c.request(ctx, http.MethodGet, "/videos?limit=1", apiKey, nil)
	if err != nil {
		return ProviderConnection{}, false, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return ProviderConnection{}, false, fmt.Errorf("%w: %v", ErrProviderRequest, err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return ProviderConnection{}, false, nil
	}
	return ProviderConnection{Name: "Reel.Farm", Username: "reelfarm", ID: lastAPIKeySegment(apiKey)}, true, nil
}

func (c *ReelFarmClient) Submit(_ context.Context, _ string, _ map[string]any) (string, error) {
	return "", nil
}

func (c *ReelFarmClient) CallFunction(ctx context.Context, apiKey string, functionName string, data map[string]any) (any, bool, error) {
	if functionName != "listMedia" {
		return nil, false, nil
	}
	page := intFromMap(data, "page", 1)
	if page < 1 {
		page = 1
	}
	limit := 20
	offset := (page - 1) * limit
	results := make([]any, 0, limit)
	for _, videoType := range []string{"ugc", "greenscreen"} {
		values := url.Values{}
		values.Set("video_type", videoType)
		values.Set("status", "completed")
		values.Set("limit", strconv.Itoa(limit))
		values.Set("offset", strconv.Itoa(offset))
		req, err := c.request(ctx, http.MethodGet, "/videos?"+values.Encode(), apiKey, nil)
		if err != nil {
			return nil, true, err
		}
		resp, err := c.client.Do(req)
		if err != nil {
			return nil, true, fmt.Errorf("%w: %v", ErrProviderRequest, err)
		}
		body, readErr := readProviderBody(resp)
		resp.Body.Close()
		if readErr != nil {
			return nil, true, readErr
		}
		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			continue
		}
		results = append(results, reelFarmMediaFromBody(body, videoType)...)
	}
	pages := 1
	if len(results) > limit {
		pages = (len(results) + limit - 1) / limit
		results = results[:limit]
	}
	return FunctionResponse{Results: results, Pages: pages}, true, nil
}

func (c *ReelFarmClient) ImportMedia(_ context.Context, _ string, items []ImportMediaItem) ([]ImportMediaItem, bool, error) {
	result := make([]ImportMediaItem, 0, len(items))
	for _, item := range items {
		cleanURL := cleanRemoteMediaURL(item.URL)
		if cleanURL == "" {
			continue
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = "reelfarm-video"
		}
		result = append(result, ImportMediaItem{URL: cleanURL, Name: name})
	}
	return result, true, nil
}

func (c *ReelFarmClient) request(ctx context.Context, method string, path string, apiKey string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	return req, nil
}

type HeyGenClient struct {
	baseURL      string
	client       *http.Client
	pollInterval time.Duration
	maxPolls     int
}

func NewHeyGenClient(baseURL string) *HeyGenClient {
	return NewHeyGenClientWithHTTPClient(baseURL, nil)
}

func NewHeyGenClientWithHTTPClient(baseURL string, client *http.Client) *HeyGenClient {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.heygen.com"
	}
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	return &HeyGenClient{baseURL: baseURL, client: client, pollInterval: 3 * time.Second, maxPolls: 120}
}

func (c *HeyGenClient) CheckConnection(ctx context.Context, apiKey string) (ProviderConnection, bool, error) {
	req, err := c.request(ctx, http.MethodGet, "/v1/user/me", apiKey, nil)
	if err != nil {
		return ProviderConnection{}, false, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return ProviderConnection{}, false, fmt.Errorf("%w: %v", ErrProviderRequest, err)
	}
	defer resp.Body.Close()
	body, err := readProviderBody(resp)
	if err != nil {
		return ProviderConnection{}, false, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return ProviderConnection{}, false, nil
	}
	var decoded struct {
		Data struct {
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
			Username  string `json:"username"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return ProviderConnection{}, false, err
	}
	name := strings.TrimSpace(strings.TrimSpace(decoded.Data.FirstName) + " " + strings.TrimSpace(decoded.Data.LastName))
	return ProviderConnection{Name: valueOrDefault(name, "HeyGen"), Username: decoded.Data.Username, ID: decoded.Data.Username}, true, nil
}

func (c *HeyGenClient) Submit(ctx context.Context, apiKey string, data map[string]any) (string, error) {
	body, err := json.Marshal(map[string]any{
		"caption": strings.EqualFold(stringFromMap(data, "captions"), "yes"),
		"video_inputs": []map[string]any{{
			"character": heyGenCharacter(data),
			"voice": map[string]any{
				"type":       "text",
				"input_text": stringFromMap(data, "voice"),
				"voice_id":   stringFromMap(data, "selectedVoice"),
			},
		}},
		"dimension": heyGenDimension(stringFromMap(data, "aspect_ratio")),
	})
	if err != nil {
		return "", err
	}
	req, err := c.request(ctx, http.MethodPost, "/v2/video/generate", apiKey, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrProviderRequest, err)
	}
	responseBody, err := readProviderBody(resp)
	resp.Body.Close()
	if err != nil {
		return "", err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("%w: status %d: %s", ErrProviderRequest, resp.StatusCode, string(responseBody))
	}
	var generated struct {
		Data struct {
			VideoID string `json:"video_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(responseBody, &generated); err != nil {
		return "", err
	}
	if strings.TrimSpace(generated.Data.VideoID) == "" {
		return "", ErrProviderRequest
	}
	return c.waitForVideo(ctx, apiKey, generated.Data.VideoID)
}

func (c *HeyGenClient) CallFunction(ctx context.Context, apiKey string, functionName string, data map[string]any) (any, bool, error) {
	switch functionName {
	case "voices":
		req, err := c.request(ctx, http.MethodGet, "/v2/voices", apiKey, nil)
		if err != nil {
			return nil, true, err
		}
		body, err := c.doJSON(req)
		if err != nil {
			return nil, true, err
		}
		var decoded struct {
			Data struct {
				Voices []any `json:"voices"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &decoded); err != nil {
			return nil, true, err
		}
		if len(decoded.Data.Voices) > 20 {
			decoded.Data.Voices = decoded.Data.Voices[:20]
		}
		return decoded.Data.Voices, true, nil
	case "avatars":
		return c.avatars(ctx, apiKey)
	case "generateVoice":
		return map[string]string{"voice": stringFromMap(data, "text")}, true, nil
	default:
		return nil, false, nil
	}
}

func (c *HeyGenClient) ImportMedia(_ context.Context, _ string, _ []ImportMediaItem) ([]ImportMediaItem, bool, error) {
	return nil, false, nil
}

func (c *HeyGenClient) avatars(ctx context.Context, apiKey string) (any, bool, error) {
	req, err := c.request(ctx, http.MethodGet, "/v2/avatar_group.list?include_public=false", apiKey, nil)
	if err != nil {
		return nil, true, err
	}
	body, err := c.doJSON(req)
	if err != nil {
		return nil, true, err
	}
	var groups struct {
		Data struct {
			Groups []struct {
				ID string `json:"id"`
			} `json:"avatar_group_list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &groups); err != nil {
		return nil, true, err
	}
	avatars := []any{}
	for _, group := range groups.Data.Groups {
		if strings.TrimSpace(group.ID) == "" {
			continue
		}
		req, err := c.request(ctx, http.MethodGet, "/v2/avatar_group/"+url.PathEscape(group.ID)+"/avatars", apiKey, nil)
		if err != nil {
			return nil, true, err
		}
		body, err := c.doJSON(req)
		if err != nil {
			return nil, true, err
		}
		var decoded struct {
			Data struct {
				Avatars []any `json:"avatar_list"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &decoded); err != nil {
			return nil, true, err
		}
		avatars = append(avatars, decoded.Data.Avatars...)
	}
	return avatars, true, nil
}

func (c *HeyGenClient) waitForVideo(ctx context.Context, apiKey string, videoID string) (string, error) {
	interval := c.pollInterval
	if interval <= 0 {
		interval = 3 * time.Second
	}
	maxPolls := c.maxPolls
	if maxPolls <= 0 {
		maxPolls = 120
	}
	for attempt := 0; attempt < maxPolls; attempt++ {
		req, err := c.request(ctx, http.MethodGet, "/v1/video_status.get?video_id="+url.QueryEscape(videoID), apiKey, nil)
		if err != nil {
			return "", err
		}
		body, err := c.doJSON(req)
		if err != nil {
			return "", err
		}
		var decoded struct {
			Data struct {
				Status   string `json:"status"`
				VideoURL string `json:"video_url"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &decoded); err != nil {
			return "", err
		}
		switch decoded.Data.Status {
		case "completed":
			return decoded.Data.VideoURL, nil
		case "failed":
			return "", errors.New("video generation failed")
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}
	}
	return "", errors.New("video generation timed out")
}

func (c *HeyGenClient) request(ctx context.Context, method string, path string, apiKey string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", apiKey)
	return req, nil
}

func (c *HeyGenClient) doJSON(req *http.Request) ([]byte, error) {
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrProviderRequest, err)
	}
	defer resp.Body.Close()
	body, err := readProviderBody(resp)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("%w: status %d: %s", ErrProviderRequest, resp.StatusCode, string(body))
	}
	return body, nil
}

func readProviderBody(resp *http.Response) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrProviderRequest, err)
	}
	return body, nil
}

func reelFarmMediaFromBody(body []byte, videoType string) []any {
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil
	}
	rawVideos, _ := decoded["videos"].([]any)
	if len(rawVideos) == 0 {
		rawVideos, _ = decoded["data"].([]any)
	}
	results := make([]any, 0, len(rawVideos))
	for _, raw := range rawVideos {
		video, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		results = append(results, ProviderMedia{
			ID:        stringify(video["id"], video["video_id"]),
			URL:       stringify(video["video_url"], video["url"], video["download_url"]),
			Thumbnail: stringify(video["thumbnail_url"], video["thumbnail"], video["preview_url"]),
			Name:      videoType,
			Type:      "video",
		})
	}
	return results
}

func heyGenCharacter(data map[string]any) map[string]any {
	avatarID := stringFromMap(data, "avatar")
	if stringFromMap(data, "type") == "talking_photo" {
		return map[string]any{"type": "talking_photo", "talking_photo_id": avatarID}
	}
	return map[string]any{"type": "avatar", "avatar_id": avatarID}
}

func heyGenDimension(aspectRatio string) map[string]int {
	if aspectRatio == "story" {
		return map[string]int{"width": 720, "height": 1280}
	}
	return map[string]int{"width": 1280, "height": 720}
}

func intFromMap(data map[string]any, key string, fallback int) int {
	switch value := data[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	case json.Number:
		if parsed, err := value.Int64(); err == nil {
			return int(parsed)
		}
	case string:
		if parsed, err := strconv.Atoi(value); err == nil {
			return parsed
		}
	}
	return fallback
}

func stringFromMap(data map[string]any, key string) string {
	if data == nil {
		return ""
	}
	switch value := data[key].(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(value)
	case fmt.Stringer:
		return strings.TrimSpace(value.String())
	default:
		return strings.TrimSpace(fmt.Sprint(value))
	}
}

func stringify(values ...any) string {
	for _, value := range values {
		switch typed := value.(type) {
		case string:
			if strings.TrimSpace(typed) != "" {
				return typed
			}
		case float64:
			return strconv.FormatInt(int64(typed), 10)
		case int:
			return strconv.Itoa(typed)
		case json.Number:
			return typed.String()
		}
	}
	return ""
}

func cleanRemoteMediaURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	if index := strings.IndexAny(rawURL, "?#"); index >= 0 {
		return rawURL[:index]
	}
	return rawURL
}
