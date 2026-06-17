package httpserver

import (
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/notifications"
)

type notificationRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *notifications.Service
}

func RegisterNotificationRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *notifications.Service) {
	routes := notificationRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /notifications", routes.count)
	mux.HandleFunc("GET /notifications/list", routes.list)
}

func (n notificationRoutes) count(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, n.cfg, n.resolver)
	if !ok {
		return
	}

	result, err := n.service.Count(r.Context(), authContext.Organization.ID, authContext.User.ID)
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (n notificationRoutes) list(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, n.cfg, n.resolver)
	if !ok {
		return
	}

	result, err := n.service.List(r.Context(), authContext.Organization.ID, authContext.User.ID)
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
