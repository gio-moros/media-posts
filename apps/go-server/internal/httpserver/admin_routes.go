package httpserver

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/admin"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

type adminRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *admin.Service
	now      func() time.Time
}

func RegisterAdminRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *admin.Service) {
	routes := adminRoutes{cfg: cfg, resolver: resolver, service: service, now: time.Now}
	mux.HandleFunc("GET /admin/errors", routes.errors)
	mux.HandleFunc("GET /admin/errors/platforms", routes.platforms)
	mux.HandleFunc("GET /admin/stats", routes.stats)
}

func (a adminRoutes) errors(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.superAdminContext(w, r); !ok {
		return
	}
	query := r.URL.Query()
	result, err := a.service.ListErrors(r.Context(), admin.ListErrorsParams{
		Page:         parseIntDefault(query.Get("page"), 0),
		Limit:        parseIntDefault(query.Get("limit"), 20),
		Platform:     query.Get("platform"),
		Email:        query.Get("email"),
		UnknownFirst: parseBoolQuery(query.Get("unknownFirst")),
	})
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a adminRoutes) platforms(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.superAdminContext(w, r); !ok {
		return
	}
	result, err := a.service.ListPlatforms(r.Context())
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a adminRoutes) stats(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.superAdminContext(w, r); !ok {
		return
	}
	query := r.URL.Query()
	now := a.now().UTC()
	from := startOfDay(now.AddDate(0, 0, -30))
	to := endOfDay(now)
	if query.Get("from") != "" {
		from = startOfDay(parseDateQuery(query.Get("from"), from))
	}
	if query.Get("to") != "" {
		to = endOfDay(parseDateQuery(query.Get("to"), to))
	}
	result, err := a.service.Stats(r.Context(), admin.StatsParams{
		From:        from,
		To:          to,
		UnknownOnly: parseBoolQuery(query.Get("unknownOnly")),
	})
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a adminRoutes) superAdminContext(w http.ResponseWriter, r *http.Request) (account.AuthContext, bool) {
	authContext, ok := resolveAuthContext(w, r, a.cfg, a.resolver)
	if !ok {
		return account.AuthContext{}, false
	}
	if !authContext.User.IsSuperAdmin {
		writeTextError(w, http.StatusBadRequest, errors.New("Unauthorized"))
		return account.AuthContext{}, false
	}
	return authContext, true
}

func parseIntDefault(value string, fallback int) int {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func parseBoolQuery(value string) bool {
	return value == "true" || value == "1"
}

func parseDateQuery(value string, fallback time.Time) time.Time {
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		return parsed
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed
	}
	return fallback
}

func startOfDay(value time.Time) time.Time {
	year, month, day := value.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func endOfDay(value time.Time) time.Time {
	year, month, day := value.Date()
	return time.Date(year, month, day, 23, 59, 59, int(time.Second-time.Nanosecond), time.UTC)
}
