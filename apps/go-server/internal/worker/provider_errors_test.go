package worker

import "testing"

func TestClassifyProviderPublishError(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		status   int
		body     string
		kind     ProviderErrorKind
		message  string
		ok       bool
	}{
		{
			name:     "x refresh token",
			provider: "x",
			body:     `{"detail":"Unsupported Authentication"}`,
			kind:     ProviderErrorRefreshToken,
			message:  "X authentication has expired, please reconnect your account",
			ok:       true,
		},
		{
			name:     "discord missing permission",
			provider: "discord",
			body:     `{"code":50013,"message":"Missing Permissions"}`,
			kind:     ProviderErrorBadBody,
			message:  "Bot lacks permission to send messages in this channel",
			ok:       true,
		},
		{
			name:     "instagram retry",
			provider: "instagram",
			body:     `{"error":{"code":2207082,"message":"Media unavailable"}}`,
			kind:     ProviderErrorRetry,
			message:  "Could not upload your media",
			ok:       true,
		},
		{
			name:     "youtube invalid title",
			provider: "youtube",
			body:     `{"error":{"errors":[{"reason":"invalidTitle"}]}}`,
			kind:     ProviderErrorBadBody,
			message:  "We have uploaded your video but we could not set the title. Title is too long.",
			ok:       true,
		},
		{
			name:     "unknown body",
			provider: "x",
			body:     `{"error":"something else"}`,
			ok:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			classification, ok := ClassifyProviderPublishError(tt.provider, tt.status, tt.body)
			if ok != tt.ok {
				t.Fatalf("expected ok=%v, got %v", tt.ok, ok)
			}
			if !tt.ok {
				return
			}
			if classification.Kind != tt.kind {
				t.Fatalf("expected kind %q, got %q", tt.kind, classification.Kind)
			}
			if classification.Message != tt.message {
				t.Fatalf("expected message %q, got %q", tt.message, classification.Message)
			}
		})
	}
}
