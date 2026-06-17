package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/autopost"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

type autopostRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *autopost.Service
}

type autopostActiveRequest struct {
	Active bool `json:"active"`
}

func RegisterAutopostRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *autopost.Service) {
	routes := autopostRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /autopost", routes.list)
	mux.HandleFunc("GET /autopost/", routes.list)
	mux.HandleFunc("POST /autopost", routes.create)
	mux.HandleFunc("POST /autopost/", routes.create)
	mux.HandleFunc("POST /autopost/send", routes.send)
	mux.HandleFunc("PUT /autopost/{id}", routes.update)
	mux.HandleFunc("DELETE /autopost/{id}", routes.delete)
	mux.HandleFunc("POST /autopost/{id}/active", routes.changeActive)
}

func (a autopostRoutes) list(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, a.cfg, a.resolver)
	if !ok {
		return
	}
	result, err := a.service.List(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeAutopostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a autopostRoutes) create(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, a.cfg, a.resolver)
	if !ok {
		return
	}
	var req autopost.Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := a.service.Create(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writeAutopostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a autopostRoutes) update(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, a.cfg, a.resolver)
	if !ok {
		return
	}
	var req autopost.Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	req.ID = r.PathValue("id")
	result, err := a.service.Create(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writeAutopostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a autopostRoutes) delete(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, a.cfg, a.resolver)
	if !ok {
		return
	}
	result, err := a.service.Delete(r.Context(), authContext.Organization.ID, r.PathValue("id"))
	if err != nil {
		writeAutopostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a autopostRoutes) changeActive(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, a.cfg, a.resolver)
	if !ok {
		return
	}
	var req autopostActiveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := a.service.ChangeActive(r.Context(), authContext.Organization.ID, r.PathValue("id"), req.Active)
	if err != nil {
		writeAutopostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a autopostRoutes) send(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, a.cfg, a.resolver); !ok {
		return
	}
	writeJSON(w, http.StatusOK, a.service.LoadXML(r.Context(), r.URL.Query().Get("url")))
}

func writeAutopostError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, autopost.ErrInvalidAutopost):
		writeTextError(w, http.StatusBadRequest, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
