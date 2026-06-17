package enterprise

import (
	"errors"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

var ErrNotImplemented = errors.New("enterprise handoff flow is not implemented in the Go migration yet")

type Service struct {
	jwtSecret string
}

type CreateUserResponse struct {
	Create  *bool `json:"create,omitempty"`
	Success *bool `json:"success,omitempty"`
}

type DeleteChannelResponse struct {
	Success bool `json:"success"`
}

func NewService(jwtSecret string) *Service {
	return &Service{jwtSecret: jwtSecret}
}

func (s *Service) CreateUser(params string) CreateUserResponse {
	claims, err := authcompat.VerifyJWT(params, s.jwtSecret)
	if err != nil || stringClaim(claims, "id") == "" {
		success := false
		return CreateUserResponse{Success: &success}
	}

	create := false
	return CreateUserResponse{Create: &create}
}

func (s *Service) URL(params string) error {
	claims, err := authcompat.VerifyJWT(params, s.jwtSecret)
	if err != nil {
		return err
	}
	if stringClaim(claims, "redirectUrl") == "" || stringClaim(claims, "apiKey") == "" || stringClaim(claims, "provider") == "" {
		return nil
	}
	return ErrNotImplemented
}

func (s *Service) DeleteChannel(params string) (DeleteChannelResponse, error) {
	claims, err := authcompat.VerifyJWT(params, s.jwtSecret)
	if err != nil || stringClaim(claims, "apiKey") == "" || stringClaim(claims, "id") == "" {
		return DeleteChannelResponse{Success: false}, nil
	}
	return DeleteChannelResponse{}, ErrNotImplemented
}

func stringClaim(claims map[string]any, key string) string {
	value, _ := claims[key].(string)
	return value
}
