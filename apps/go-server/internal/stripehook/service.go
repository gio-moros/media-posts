package stripehook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

const stripeSignatureTolerance = 5 * time.Minute

var (
	ErrMissingSignature = errors.New("missing stripe signature")
	ErrInvalidSignature = errors.New("invalid stripe signature")
)

type Service struct {
	subscriptions *subscriptions.Service
	signingKey    string
}

type Event struct {
	Type string `json:"type"`
	Data struct {
		Object EventObject `json:"object"`
	} `json:"data"`
}

type EventObject struct {
	ID       string            `json:"id"`
	Customer any               `json:"customer"`
	Status   string            `json:"status"`
	CancelAt *int64            `json:"cancel_at"`
	Metadata map[string]string `json:"metadata"`
	Parent   *struct {
		SubscriptionDetails *struct {
			Subscription any `json:"subscription"`
		} `json:"subscription_details"`
	} `json:"parent"`
}

type Response struct {
	OK bool `json:"ok"`
}

func NewService() *Service {
	return &Service{}
}

func NewServiceWithSigningKey(signingKey string) *Service {
	return &Service{signingKey: strings.TrimSpace(signingKey)}
}

func NewServiceWithSubscriptions(service *subscriptions.Service) *Service {
	return &Service{subscriptions: service}
}

func NewServiceWithSubscriptionsAndSigningKey(service *subscriptions.Service, signingKey string) *Service {
	return &Service{subscriptions: service, signingKey: strings.TrimSpace(signingKey)}
}

func (s *Service) Handle(ctx context.Context, body io.Reader, signatureHeader ...string) (Response, error) {
	payload, err := io.ReadAll(body)
	if err != nil {
		return Response{}, err
	}
	if err := s.verifySignature(payload, firstSignatureHeader(signatureHeader)); err != nil {
		return Response{}, err
	}

	var event Event
	if err := json.Unmarshal(payload, &event); err != nil {
		return Response{}, err
	}

	if event.Data.Object.Metadata["service"] != "gitroom" && event.Type != "invoice.payment_succeeded" {
		return Response{OK: true}, nil
	}

	switch event.Type {
	case "invoice.payment_succeeded":
		return Response{OK: true}, nil
	case "customer.subscription.created",
		"customer.subscription.updated",
		"customer.subscription.deleted":
		if s.subscriptions == nil {
			return Response{OK: false}, nil
		}
		return s.handleSubscriptionEvent(ctx, event)
	default:
		return Response{OK: true}, nil
	}
}

func (s *Service) handleSubscriptionEvent(ctx context.Context, event Event) (Response, error) {
	object := event.Data.Object
	if object.Metadata == nil {
		return Response{OK: false}, nil
	}
	if strings.EqualFold(object.Status, "incomplete") {
		return Response{OK: false}, nil
	}

	switch event.Type {
	case "customer.subscription.deleted":
		changed, err := s.subscriptions.DeleteStripeSubscription(ctx, stringValue(object.Customer))
		return Response{OK: changed}, err
	case "customer.subscription.created", "customer.subscription.updated":
		cancelAt := unixTimePtr(object.CancelAt)
		changed, err := s.subscriptions.CreateOrUpdateStripeSubscription(ctx, subscriptions.StripeSubscriptionMutation{
			Identifier:       strings.TrimSpace(object.Metadata["uniqueId"]),
			CustomerID:       stringValue(object.Customer),
			SubscriptionTier: strings.TrimSpace(object.Metadata["billing"]),
			Period:           strings.TrimSpace(object.Metadata["period"]),
			IsTrailing:       !strings.EqualFold(object.Status, "active"),
			CancelAt:         cancelAt,
		})
		return Response{OK: changed}, err
	default:
		return Response{OK: true}, nil
	}
}

func (s *Service) verifySignature(payload []byte, header string) error {
	secret := strings.TrimSpace(s.signingKey)
	if secret == "" {
		return nil
	}
	timestamp, signatures := parseStripeSignature(header)
	if timestamp == "" || len(signatures) == 0 {
		return ErrMissingSignature
	}

	timestampUnix, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ErrInvalidSignature
	}
	age := time.Since(time.Unix(timestampUnix, 0))
	if age < 0 {
		age = -age
	}
	if age > stripeSignatureTolerance {
		return ErrInvalidSignature
	}

	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp + "." + string(payload)))
	expected := hex.EncodeToString(mac.Sum(nil))
	for _, signature := range signatures {
		if hmac.Equal([]byte(signature), []byte(expected)) {
			return nil
		}
	}
	return ErrInvalidSignature
}

func firstSignatureHeader(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func parseStripeSignature(header string) (string, []string) {
	var timestamp string
	var signatures []string
	for _, part := range strings.Split(header, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "t":
			timestamp = value
		case "v1":
			signatures = append(signatures, value)
		}
	}
	return timestamp, signatures
}

func stringValue(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case map[string]any:
		if id, ok := typed["id"].(string); ok {
			return strings.TrimSpace(id)
		}
	}
	return ""
}

func unixTimePtr(value *int64) *time.Time {
	if value == nil {
		return nil
	}
	converted := time.Unix(*value, 0).UTC()
	return &converted
}
