package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/sets"
)

type setRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *sets.Service
}

type setRequest struct {
	ID      string  `json:"id"`
	Name    *string `json:"name"`
	Content *string `json:"content"`
}

func RegisterSetRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *sets.Service) {
	routes := setRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /sets", routes.list)
	mux.HandleFunc("POST /sets", routes.create)
	mux.HandleFunc("PUT /sets", routes.update)
	mux.HandleFunc("DELETE /sets/{id}", routes.delete)
}

func (s setRoutes) list(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, s.cfg, s.resolver)
	if !ok {
		return
	}

	result, err := s.service.List(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeSetError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s setRoutes) create(w http.ResponseWriter, r *http.Request) {
	authContext, req, ok := s.setContext(w, r, false)
	if !ok {
		return
	}

	result, err := s.service.Create(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writeSetError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s setRoutes) update(w http.ResponseWriter, r *http.Request) {
	authContext, req, ok := s.setContext(w, r, true)
	if !ok {
		return
	}

	result, err := s.service.Create(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writeSetError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s setRoutes) delete(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, s.cfg, s.resolver)
	if !ok {
		return
	}

	result, err := s.service.Delete(r.Context(), authContext.Organization.ID, r.PathValue("id"))
	if err != nil {
		writeSetError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s setRoutes) setContext(w http.ResponseWriter, r *http.Request, requireID bool) (account.AuthContext, sets.SetRequest, bool) {
	authContext, ok := resolveAuthContext(w, r, s.cfg, s.resolver)
	if !ok {
		return account.AuthContext{}, sets.SetRequest{}, false
	}

	var req setRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return account.AuthContext{}, sets.SetRequest{}, false
	}
	if req.Name == nil || req.Content == nil || (requireID && req.ID == "") {
		writeTextError(w, http.StatusBadRequest, sets.ErrInvalidSet)
		return account.AuthContext{}, sets.SetRequest{}, false
	}

	return authContext, sets.SetRequest{
		ID:      req.ID,
		Name:    *req.Name,
		Content: *req.Content,
	}, true
}

func writeSetError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sets.ErrInvalidSet):
		writeTextError(w, http.StatusBadRequest, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
