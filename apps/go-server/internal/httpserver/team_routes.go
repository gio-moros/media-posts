package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/teams"
)

type teamRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *teams.Service
}

func RegisterTeamRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *teams.Service) {
	routes := teamRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /settings/team", routes.list)
	mux.HandleFunc("POST /settings/team", routes.invite)
	mux.HandleFunc("DELETE /settings/team/{id}", routes.delete)
}

func (t teamRoutes) list(w http.ResponseWriter, r *http.Request) {
	authContext, ok := t.adminContext(w, r)
	if !ok {
		return
	}

	result, err := t.service.List(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeTeamError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (t teamRoutes) invite(w http.ResponseWriter, r *http.Request) {
	authContext, ok := t.adminContext(w, r)
	if !ok {
		return
	}

	var req teams.InviteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := t.service.Invite(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writeTeamError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (t teamRoutes) delete(w http.ResponseWriter, r *http.Request) {
	authContext, ok := t.adminContext(w, r)
	if !ok {
		return
	}
	role := ""
	if len(authContext.Organization.Users) > 0 {
		role = authContext.Organization.Users[0].Role
	}

	result, err := t.service.Delete(r.Context(), authContext.Organization.ID, role, r.PathValue("id"))
	if err != nil {
		writeTeamError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (t teamRoutes) adminContext(w http.ResponseWriter, r *http.Request) (account.AuthContext, bool) {
	authContext, ok := resolveAuthContext(w, r, t.cfg, t.resolver)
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

func writeTeamError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, teams.ErrInvalidInvite), errors.Is(err, teams.ErrNotMember):
		writeTextError(w, http.StatusBadRequest, err)
	case errors.Is(err, teams.ErrForbidden):
		writeTextError(w, http.StatusForbidden, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
