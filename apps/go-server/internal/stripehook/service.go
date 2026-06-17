package stripehook

import (
	"encoding/json"
	"errors"
	"io"
)

var ErrMutationNotImplemented = errors.New("stripe webhook mutation handling is not implemented in the Go migration yet")

type Service struct{}

type Event struct {
	Type string `json:"type"`
	Data struct {
		Object struct {
			Metadata map[string]string `json:"metadata"`
		} `json:"object"`
	} `json:"data"`
}

type Response struct {
	OK bool `json:"ok"`
}

func NewService() *Service {
	return &Service{}
}

func (s *Service) Handle(body io.Reader) (Response, error) {
	var event Event
	if err := json.NewDecoder(body).Decode(&event); err != nil {
		return Response{}, err
	}

	if event.Data.Object.Metadata["service"] != "gitroom" && event.Type != "invoice.payment_succeeded" {
		return Response{OK: true}, nil
	}

	switch event.Type {
	case "invoice.payment_succeeded",
		"customer.subscription.created",
		"customer.subscription.updated",
		"customer.subscription.deleted":
		return Response{}, ErrMutationNotImplemented
	default:
		return Response{OK: true}, nil
	}
}
