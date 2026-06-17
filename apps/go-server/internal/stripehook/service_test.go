package stripehook

import (
	"errors"
	"strings"
	"testing"
)

func TestServiceAcknowledgesIrrelevantStripeEvents(t *testing.T) {
	service := NewService()

	result, err := service.Handle(strings.NewReader(`{"type":"customer.created","data":{"object":{"metadata":{"service":"other"}}}}`))
	if err != nil {
		t.Fatalf("handle event: %v", err)
	}
	if !result.OK {
		t.Fatalf("expected ok acknowledgement, got %#v", result)
	}
}

func TestServiceReturnsNotImplementedForGitroomMutationEvents(t *testing.T) {
	service := NewService()

	_, err := service.Handle(strings.NewReader(`{"type":"customer.subscription.updated","data":{"object":{"metadata":{"service":"gitroom"}}}}`))
	if !errors.Is(err, ErrMutationNotImplemented) {
		t.Fatalf("expected ErrMutationNotImplemented, got %v", err)
	}
}

func TestServiceRejectsMalformedWebhookJSON(t *testing.T) {
	service := NewService()

	if _, err := service.Handle(strings.NewReader(`not-json`)); err == nil {
		t.Fatal("expected malformed JSON error")
	}
}
