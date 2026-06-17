package email

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

const (
	ProviderEmpty      = ""
	ProviderResend     = "resend"
	ProviderNodemailer = "nodemailer"
)

var ErrInvalidMessage = errors.New("invalid email message")

type Config struct {
	Provider      string
	FromName      string
	FromAddress   string
	ResendAPIKey  string
	SMTPHost      string
	SMTPPort      string
	SMTPSecure    bool
	SMTPUser      string
	SMTPPassword  string
	HTTPClient    HTTPDoer
	ResendBaseURL string
}

type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

type Message struct {
	To      string
	Subject string
	HTML    string
	ReplyTo string
}

type Sender interface {
	SendEmail(ctx context.Context, message Message) error
	HasProvider() bool
}

type Service struct {
	cfg        Config
	httpClient HTTPDoer
}

func NewService(cfg Config) *Service {
	cfg.Provider = strings.ToLower(strings.TrimSpace(cfg.Provider))
	cfg.FromName = strings.TrimSpace(cfg.FromName)
	cfg.FromAddress = strings.TrimSpace(cfg.FromAddress)
	cfg.ResendBaseURL = strings.TrimRight(strings.TrimSpace(cfg.ResendBaseURL), "/")
	if cfg.ResendBaseURL == "" {
		cfg.ResendBaseURL = "https://api.resend.com"
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Service{
		cfg:        cfg,
		httpClient: cfg.HTTPClient,
	}
}

func (s *Service) HasProvider() bool {
	switch s.cfg.Provider {
	case ProviderResend:
		return strings.TrimSpace(s.cfg.ResendAPIKey) != "" && s.hasFrom()
	case ProviderNodemailer:
		return strings.TrimSpace(s.cfg.SMTPHost) != "" &&
			strings.TrimSpace(s.cfg.SMTPPort) != "" &&
			strings.TrimSpace(s.cfg.SMTPUser) != "" &&
			strings.TrimSpace(s.cfg.SMTPPassword) != "" &&
			s.hasFrom()
	default:
		return false
	}
}

func (s *Service) SendEmail(ctx context.Context, message Message) error {
	if _, err := mail.ParseAddress(strings.TrimSpace(message.To)); err != nil {
		return ErrInvalidMessage
	}
	if strings.TrimSpace(message.Subject) == "" {
		return ErrInvalidMessage
	}
	if !s.HasProvider() {
		return nil
	}

	message.HTML = wrapHTML(message.Subject, message.HTML, s.cfg.FromName)
	switch s.cfg.Provider {
	case ProviderResend:
		return s.sendResend(ctx, message)
	case ProviderNodemailer:
		return s.sendSMTP(ctx, message)
	default:
		return nil
	}
}

func (s *Service) sendResend(ctx context.Context, message Message) error {
	body := map[string]any{
		"from":    s.fromHeader(),
		"to":      message.To,
		"subject": message.Subject,
		"html":    message.HTML,
	}
	if strings.TrimSpace(message.ReplyTo) != "" {
		body["reply_to"] = message.ReplyTo
	}

	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.ResendBaseURL+"/emails", bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(s.cfg.ResendAPIKey))
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("resend email failed with status %d", resp.StatusCode)
	}
	return nil
}

func (s *Service) sendSMTP(ctx context.Context, message Message) error {
	port, err := strconv.Atoi(strings.TrimSpace(s.cfg.SMTPPort))
	if err != nil || port <= 0 {
		return ErrInvalidMessage
	}
	address := net.JoinHostPort(strings.TrimSpace(s.cfg.SMTPHost), strconv.Itoa(port))
	auth := smtp.PlainAuth("", strings.TrimSpace(s.cfg.SMTPUser), strings.TrimSpace(s.cfg.SMTPPassword), strings.TrimSpace(s.cfg.SMTPHost))

	raw := s.rawSMTPMessage(message)
	errCh := make(chan error, 1)
	go func() {
		if s.cfg.SMTPSecure {
			errCh <- s.sendSMTPSecure(address, auth, message.To, raw)
			return
		}
		errCh <- smtp.SendMail(address, auth, s.cfg.FromAddress, []string{message.To}, raw)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-errCh:
		return err
	}
}

func (s *Service) sendSMTPSecure(address string, auth smtp.Auth, to string, raw []byte) error {
	conn, err := tls.Dial("tcp", address, &tls.Config{
		ServerName: strings.TrimSpace(s.cfg.SMTPHost),
		MinVersion: tls.VersionTLS12,
	})
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, strings.TrimSpace(s.cfg.SMTPHost))
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer client.Close()

	if err := client.Auth(auth); err != nil {
		return err
	}
	if err := client.Mail(s.cfg.FromAddress); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(raw); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func (s *Service) rawSMTPMessage(message Message) []byte {
	headers := []string{
		"From: " + s.fromHeader(),
		"To: " + message.To,
		"Subject: " + message.Subject,
		"MIME-Version: 1.0",
		`Content-Type: text/html; charset="UTF-8"`,
	}
	if strings.TrimSpace(message.ReplyTo) != "" {
		headers = append(headers, "Reply-To: "+message.ReplyTo)
	}
	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + message.HTML)
}

func (s *Service) hasFrom() bool {
	return strings.TrimSpace(s.cfg.FromName) != "" && strings.TrimSpace(s.cfg.FromAddress) != ""
}

func (s *Service) fromHeader() string {
	return s.cfg.FromName + " <" + s.cfg.FromAddress + ">"
}

func wrapHTML(subject string, html string, fromName string) string {
	return `<div style="background: linear-gradient(to bottom right, #e6f2ff, #f0e6ff); display: flex; align-items: center; justify-content: center; padding: 2rem;"><div style="background-color: rgba(255, 255, 255, 0.9); border-radius: 0.5rem; max-width: 48rem; width: 100%; padding: 2rem;"><h1 style="font-size: 1.875rem; font-weight: bold; margin-bottom: 1.5rem; text-align: left; color: #1f2937;">` +
		subject +
		`</h1><div style="margin-bottom: 2rem; color: #374151;">` +
		html +
		`</div><div style="display: flex; align-items: center; border-top: 1px solid #e5e7eb; padding-top: 1.5rem;"><div><h2 style="font-size: 1.25rem; font-weight: 600; color: #1f2937; margin: 0;">` +
		fromName +
		`</h2><div style="font-size: 12px">You can change your notification preferences in your <a href="/settings">account settings.</a></div></div></div></div></div>`
}
