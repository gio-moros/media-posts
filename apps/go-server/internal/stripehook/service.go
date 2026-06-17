package stripehook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

var ErrMutationNotImplemented = errors.New("stripe webhook mutation handling is not implemented in the Go migration yet")

type Service struct {
	subscriptions *subscriptions.Service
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

func NewServiceWithSubscriptions(service *subscriptions.Service) *Service {
	return &Service{subscriptions: service}
}

func (s *Service) Handle(ctx context.Context, body io.Reader) (Response, error) {
	var event Event
	if err := json.NewDecoder(body).Decode(&event); err != nil {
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
			return Response{}, ErrMutationNotImplemented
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
