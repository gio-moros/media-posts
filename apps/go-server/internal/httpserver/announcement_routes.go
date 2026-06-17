package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/announcements"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

type announcementRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *announcements.Service
}

func RegisterAnnouncementRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *announcements.Service) {
	routes := announcementRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /announcements", routes.list)
	mux.HandleFunc("POST /announcements", routes.create)
	mux.HandleFunc("DELETE /announcements/{id}", routes.delete)
}

func (a announcementRoutes) list(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, a.cfg, a.resolver); !ok {
		return
	}
	result, err := a.service.List(r.Context())
	if err != nil {
		writeAnnouncementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a announcementRoutes) create(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, a.cfg, a.resolver)
	if !ok {
		return
	}
	if !authContext.User.IsSuperAdmin {
		writeTextError(w, http.StatusBadRequest, errors.New("Unauthorized"))
		return
	}
	var req announcements.Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := a.service.Create(r.Context(), req)
	if err != nil {
		writeAnnouncementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a announcementRoutes) delete(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, a.cfg, a.resolver)
	if !ok {
		return
	}
	if !authContext.User.IsSuperAdmin {
		writeTextError(w, http.StatusBadRequest, errors.New("Unauthorized"))
		return
	}
	result, err := a.service.Delete(r.Context(), r.PathValue("id"))
	if err != nil {
		writeAnnouncementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func writeAnnouncementError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, announcements.ErrInvalidAnnouncement):
		writeTextError(w, http.StatusBadRequest, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
