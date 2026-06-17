package httpserver

import (
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/stripehook"
)

type stripeRoutes struct {
	service *stripehook.Service
}

func RegisterStripeRoutes(mux *http.ServeMux, service *stripehook.Service) {
	routes := stripeRoutes{service: service}
	mux.HandleFunc("POST /stripe", routes.webhook)
	mux.HandleFunc("POST /stripe/", routes.webhook)
}

func (s stripeRoutes) webhook(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.Handle(r.Context(), r.Body, r.Header.Get("Stripe-Signature"))
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
