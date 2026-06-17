package httpserver

import (
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/approvedapps"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

type approvedAppsRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *approvedapps.Service
}

func RegisterApprovedAppsRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *approvedapps.Service) {
	routes := approvedAppsRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /user/approved-apps", routes.list)
	mux.HandleFunc("DELETE /user/approved-apps/{id}", routes.revoke)
}

func (a approvedAppsRoutes) list(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, a.cfg, a.resolver)
	if !ok {
		return
	}

	result, err := a.service.List(r.Context(), authContext.User.ID)
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a approvedAppsRoutes) revoke(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, a.cfg, a.resolver)
	if !ok {
		return
	}

	result, err := a.service.Revoke(r.Context(), authContext.User.ID, r.PathValue("id"))
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
