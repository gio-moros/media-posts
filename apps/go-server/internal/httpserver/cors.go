package httpserver

import (
	"net/http"
	"strings"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

var postizAllowedHeaders = []string{
	"Content-Type",
	"Authorization",
	"auth",
	"showorg",
	"impersonate",
	"x-copilotkit-runtime-client-gql-version",
}

var postizBaseExposedHeaders = []string{
	"reload",
	"onboarding",
	"activate",
	"x-copilotkit-runtime-version",
	"x-copilotkit-runtime-client-gql-version",
}

func WithPostizCORS(cfg config.Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if isAllowedOrigin(cfg, origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			if !cfg.NotSecured {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
		}

		w.Header().Set("Access-Control-Allow-Headers", strings.Join(postizAllowedHeaders, ", "))
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Expose-Headers", strings.Join(exposedHeaders(cfg), ", "))

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func isAllowedOrigin(cfg config.Config, origin string) bool {
	if origin == "" {
		return false
	}

	for _, allowed := range []string{
		cfg.FrontendURL,
		"http://localhost:6274",
		cfg.MainURL,
	} {
		if allowed != "" && origin == allowed {
			return true
		}
	}

	return false
}

func exposedHeaders(cfg config.Config) []string {
	headers := append([]string{}, postizBaseExposedHeaders...)
	if cfg.NotSecured {
		headers = append(headers, "auth", "showorg", "impersonate")
	}

	return headers
}
