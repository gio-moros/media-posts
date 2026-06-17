package httpserver

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/analytics"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

type analyticsRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *analytics.Service
}

func RegisterAnalyticsRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *analytics.Service) {
	routes := analyticsRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /analytics/post/{postId}", routes.post)
	mux.HandleFunc("GET /analytics/{integration}", routes.integration)
}

func (a analyticsRoutes) integration(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, a.cfg, a.resolver)
	if !ok {
		return
	}

	result, err := a.service.IntegrationAnalytics(r.Context(), authContext.Organization.ID, r.PathValue("integration"), r.URL.Query().Get("date"))
	if err != nil {
		writeAnalyticsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a analyticsRoutes) post(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, a.cfg, a.resolver)
	if !ok {
		return
	}

	date, _ := strconv.Atoi(r.URL.Query().Get("date"))
	result, err := a.service.PostAnalytics(r.Context(), authContext.Organization.ID, r.PathValue("postId"), date)
	if err != nil {
		writeAnalyticsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func writeAnalyticsError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, analytics.ErrInvalidIntegration):
		writeTextError(w, http.StatusBadRequest, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
