package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/oauthapps"
)

type oauthAppRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *oauthapps.Service
}

func RegisterOAuthAppRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *oauthapps.Service) {
	routes := oauthAppRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /user/oauth-app", routes.get)
	mux.HandleFunc("POST /user/oauth-app", routes.create)
	mux.HandleFunc("PUT /user/oauth-app", routes.update)
	mux.HandleFunc("DELETE /user/oauth-app", routes.delete)
	mux.HandleFunc("POST /user/oauth-app/rotate-secret", routes.rotateSecret)
}

func (o oauthAppRoutes) get(w http.ResponseWriter, r *http.Request) {
	authContext, ok := o.adminContext(w, r)
	if !ok {
		return
	}

	result, err := o.service.Get(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeOAuthAppError(w, err)
		return
	}
	if result == nil {
		writeJSON(w, http.StatusOK, false)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (o oauthAppRoutes) create(w http.ResponseWriter, r *http.Request) {
	authContext, ok := o.adminContext(w, r)
	if !ok {
		return
	}

	var req oauthapps.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := o.service.Create(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writeOAuthAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (o oauthAppRoutes) update(w http.ResponseWriter, r *http.Request) {
	authContext, ok := o.adminContext(w, r)
	if !ok {
		return
	}

	var req oauthapps.UpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := o.service.Update(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writeOAuthAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (o oauthAppRoutes) delete(w http.ResponseWriter, r *http.Request) {
	authContext, ok := o.adminContext(w, r)
	if !ok {
		return
	}

	result, err := o.service.Delete(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeOAuthAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (o oauthAppRoutes) rotateSecret(w http.ResponseWriter, r *http.Request) {
	authContext, ok := o.adminContext(w, r)
	if !ok {
		return
	}

	result, err := o.service.RotateSecret(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeOAuthAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (o oauthAppRoutes) adminContext(w http.ResponseWriter, r *http.Request) (account.AuthContext, bool) {
	authContext, ok := resolveAuthContext(w, r, o.cfg, o.resolver)
	if !ok {
		return account.AuthContext{}, false
	}
	role := ""
	if len(authContext.Organization.Users) > 0 {
		role = authContext.Organization.Users[0].Role
	}
	if role != "SUPERADMIN" && role != "ADMIN" {
		writeTextError(w, http.StatusForbidden, errors.New("Forbidden"))
		return account.AuthContext{}, false
	}
	return authContext, true
}

func writeOAuthAppError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, oauthapps.ErrInvalidApp), errors.Is(err, oauthapps.ErrOnlyOneApp):
		writeTextError(w, http.StatusBadRequest, err)
	case errors.Is(err, oauthapps.ErrNoApp):
		writeTextError(w, http.StatusNotFound, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
