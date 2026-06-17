package httpserver

import (
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/copilot"
)

type copilotRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *copilot.Service
}

func RegisterCopilotRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *copilot.Service) {
	routes := copilotRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("POST /copilot/chat", routes.runtimeNotImplemented)
	mux.HandleFunc("POST /copilot/agent", routes.runtimeNotImplemented)
	mux.HandleFunc("GET /copilot/credits", routes.credits)
	mux.HandleFunc("GET /copilot/list", routes.list)
	mux.HandleFunc("GET /copilot/{thread}/list", routes.messages)
}

func (c copilotRoutes) credits(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, c.cfg, c.resolver)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, c.service.Credits(authContext.Organization, r.URL.Query().Get("type")))
}

func (c copilotRoutes) list(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, c.cfg, c.resolver)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, c.service.Threads(r.Context(), authContext.Organization))
}

func (c copilotRoutes) messages(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, c.cfg, c.resolver)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, c.service.Messages(r.Context(), authContext.Organization, r.PathValue("thread")))
}

func (c copilotRoutes) runtimeNotImplemented(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, c.cfg, c.resolver); !ok {
		return
	}
	writeTextError(w, http.StatusNotImplemented, errors.New("copilot runtime is not implemented in the Go migration yet"))
}
