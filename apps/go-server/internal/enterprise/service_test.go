package enterprise

import (
	"errors"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

func TestCreateUserReturnsSuccessFalseForInvalidJWTAndCreateFalseForValidJWT(t *testing.T) {
	service := NewService("postiz-secret")

	invalid := service.CreateUser("bad-token")
	if invalid.Success == nil || *invalid.Success {
		t.Fatalf("expected success=false for invalid token, got %#v", invalid)
	}

	params, err := authcompat.SignJWT(map[string]any{"id": "external_1", "name": "Ada", "saasName": "acme", "email": "ada@example.com"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign params: %v", err)
	}
	valid := service.CreateUser(params)
	if valid.Create == nil || *valid.Create {
		t.Fatalf("expected create=false fallback for valid token, got %#v", valid)
	}
}

func TestURLAndDeleteChannelReturnNotImplementedForValidPayloads(t *testing.T) {
	service := NewService("postiz-secret")

	urlParams, err := authcompat.SignJWT(map[string]any{"redirectUrl": "https://app.example.com", "apiKey": "api-key", "provider": "mock"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign url params: %v", err)
	}
	if err := service.URL(urlParams); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("expected ErrNotImplemented for valid url payload, got %v", err)
	}

	deleteParams, err := authcompat.SignJWT(map[string]any{"apiKey": "api-key", "id": "integration_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign delete params: %v", err)
	}
	if _, err := service.DeleteChannel(deleteParams); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("expected ErrNotImplemented for valid delete payload, got %v", err)
	}

	invalid, err := service.DeleteChannel("bad-token")
	if err != nil {
		t.Fatalf("invalid delete should not error: %v", err)
	}
	if invalid.Success {
		t.Fatalf("expected invalid delete success=false, got %#v", invalid)
	}
}
