package httpserver

import (
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

type subscriptionRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *subscriptions.Service
}

func RegisterSubscriptionRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *subscriptions.Service) {
	routes := subscriptionRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /user/subscription", routes.subscription)
	mux.HandleFunc("GET /user/subscription/tiers", routes.tiers)
}

func (s subscriptionRoutes) subscription(w http.ResponseWriter, r *http.Request) {
	authContext, ok := s.adminContext(w, r)
	if !ok {
		return
	}

	result, err := s.service.Subscription(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s subscriptionRoutes) tiers(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.adminContext(w, r); !ok {
		return
	}

	result, err := s.service.Tiers(r.Context())
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s subscriptionRoutes) adminContext(w http.ResponseWriter, r *http.Request) (account.AuthContext, bool) {
	authContext, ok := resolveAuthContext(w, r, s.cfg, s.resolver)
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
