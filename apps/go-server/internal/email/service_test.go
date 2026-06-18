package email

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestServiceNoopsWithoutProvider(t *testing.T) {
	service := NewService(Config{})
	if service.HasProvider() {
		t.Fatal("expected empty provider")
	}
	if err := service.SendEmail(context.Background(), Message{To: "user@example.com", Subject: "Hi", HTML: "Hello"}); err != nil {
		t.Fatalf("send empty provider: %v", err)
	}
}

func TestServiceRejectsInvalidMessage(t *testing.T) {
	service := NewService(Config{})
	if err := service.SendEmail(context.Background(), Message{To: "bad", Subject: "Hi", HTML: "Hello"}); err != ErrInvalidMessage {
		t.Fatalf("expected ErrInvalidMessage, got %v", err)
	}
}

func TestServiceSendsViaResend(t *testing.T) {
	client := &recordingHTTPClient{}
	service := NewService(Config{
		Provider:      ProviderResend,
		FromName:      "Gomposter",
		FromAddress:   "hello@example.com",
		ResendAPIKey:  "re_test",
		ResendBaseURL: "https://resend.test",
		HTTPClient:    client,
	})

	if !service.HasProvider() {
		t.Fatal("expected resend provider")
	}
	err := service.SendEmail(context.Background(), Message{
		To:      "user@example.com",
		Subject: "Welcome",
		HTML:    "Hello",
		ReplyTo: "support@example.com",
	})
	if err != nil {
		t.Fatalf("send resend: %v", err)
	}
	if client.request == nil {
		t.Fatal("expected HTTP request")
	}
	if client.request.Method != http.MethodPost || client.request.URL.String() != "https://resend.test/emails" {
		t.Fatalf("unexpected request target: %s %s", client.request.Method, client.request.URL.String())
	}
	if got := client.request.Header.Get("Authorization"); got != "Bearer re_test" {
		t.Fatalf("unexpected auth header %q", got)
	}
	if !strings.Contains(client.body, `"from":"Gomposter \u003chello@example.com\u003e"`) ||
		!strings.Contains(client.body, `"to":"user@example.com"`) ||
		!strings.Contains(client.body, `"reply_to":"support@example.com"`) {
		t.Fatalf("unexpected body %s", client.body)
	}
}

type recordingHTTPClient struct {
	request *http.Request
	body    string
}

func (c *recordingHTTPClient) Do(req *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(req.Body)
	_ = req.Body.Close()
	c.request = req
	c.body = string(body)
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"id":"email_1"}`)),
	}, nil
}
