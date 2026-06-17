package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/webhooks"
)

type webhookRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *webhooks.Service
}

type webhookRequest struct {
	ID           string                        `json:"id"`
	Name         string                        `json:"name"`
	URL          string                        `json:"url"`
	Integrations []webhooks.IntegrationRequest `json:"integrations"`
}

func RegisterWebhookRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *webhooks.Service) {
	routes := webhookRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /webhooks", routes.list)
	mux.HandleFunc("POST /webhooks", routes.create)
	mux.HandleFunc("PUT /webhooks", routes.update)
	mux.HandleFunc("DELETE /webhooks/{id}", routes.delete)
	mux.HandleFunc("POST /webhooks/send", routes.send)
}

func (w webhookRoutes) list(rw http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(rw, r, w.cfg, w.resolver)
	if !ok {
		return
	}
	result, err := w.service.List(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeWebhookError(rw, err)
		return
	}
	writeJSON(rw, http.StatusOK, result)
}

func (w webhookRoutes) create(rw http.ResponseWriter, r *http.Request) {
	authContext, req, ok := w.requestContext(rw, r, false)
	if !ok {
		return
	}
	result, err := w.service.Create(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writeWebhookError(rw, err)
		return
	}
	writeJSON(rw, http.StatusOK, result)
}

func (w webhookRoutes) update(rw http.ResponseWriter, r *http.Request) {
	authContext, req, ok := w.requestContext(rw, r, true)
	if !ok {
		return
	}
	result, err := w.service.Create(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writeWebhookError(rw, err)
		return
	}
	writeJSON(rw, http.StatusOK, result)
}

func (w webhookRoutes) delete(rw http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(rw, r, w.cfg, w.resolver)
	if !ok {
		return
	}
	result, err := w.service.Delete(r.Context(), authContext.Organization.ID, r.PathValue("id"))
	if err != nil {
		writeWebhookError(rw, err)
		return
	}
	writeJSON(rw, http.StatusOK, result)
}

func (w webhookRoutes) send(rw http.ResponseWriter, r *http.Request) {
	var payload any
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		payload = map[string]any{}
	}
	writeJSON(rw, http.StatusOK, w.service.Send(r.Context(), r.URL.Query().Get("url"), payload))
}

func (w webhookRoutes) requestContext(rw http.ResponseWriter, r *http.Request, requireID bool) (account.AuthContext, webhooks.WebhookRequest, bool) {
	authContext, ok := resolveAuthContext(rw, r, w.cfg, w.resolver)
	if !ok {
		return account.AuthContext{}, webhooks.WebhookRequest{}, false
	}
	var req webhookRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(rw, http.StatusBadRequest, err)
		return account.AuthContext{}, webhooks.WebhookRequest{}, false
	}
	if requireID && req.ID == "" {
		writeTextError(rw, http.StatusBadRequest, webhooks.ErrInvalidWebhook)
		return account.AuthContext{}, webhooks.WebhookRequest{}, false
	}
	return authContext, webhooks.WebhookRequest{
		ID:           req.ID,
		Name:         req.Name,
		URL:          req.URL,
		Integrations: req.Integrations,
	}, true
}

func writeWebhookError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, webhooks.ErrInvalidWebhook):
		writeTextError(w, http.StatusBadRequest, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
