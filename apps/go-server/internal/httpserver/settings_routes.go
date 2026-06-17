package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/settings"
)

type settingsRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *settings.Service
}

type shortlinkRequest struct {
	Shortlink string `json:"shortlink"`
}

func RegisterSettingsRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *settings.Service) {
	routes := settingsRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /settings/shortlink", routes.shortlink)
	mux.HandleFunc("POST /settings/shortlink", routes.updateShortlink)
}

func (s settingsRoutes) shortlink(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, s.cfg, s.resolver)
	if !ok {
		return
	}

	result, err := s.service.Shortlink(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeSettingsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s settingsRoutes) updateShortlink(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, s.cfg, s.resolver)
	if !ok {
		return
	}

	var req shortlinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	result, err := s.service.UpdateShortlink(r.Context(), authContext.Organization.ID, req.Shortlink)
	if err != nil {
		writeSettingsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func writeSettingsError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, settings.ErrInvalidShortlinkPreference):
		writeTextError(w, http.StatusBadRequest, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
