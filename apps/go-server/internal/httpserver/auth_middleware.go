package httpserver

import (
	"context"
	"net/http"
	"strings"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

type Claims struct {
	UserID string
	Raw    map[string]any
}

type claimsContextKey struct{}

func WithVerifiedAuth(secret string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := authTokenFromRequest(r)
		if token == "" {
			forbidden(w)
			return
		}

		rawClaims, err := authcompat.VerifyJWT(token, secret)
		if err != nil {
			forbidden(w)
			return
		}

		userID, _ := rawClaims["id"].(string)
		if strings.TrimSpace(userID) == "" {
			forbidden(w)
			return
		}

		claims := Claims{
			UserID: userID,
			Raw:    rawClaims,
		}
		ctx := context.WithValue(r.Context(), claimsContextKey{}, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func ClaimsFromContext(ctx context.Context) (Claims, bool) {
	claims, ok := ctx.Value(claimsContextKey{}).(Claims)
	return claims, ok
}

func authTokenFromRequest(r *http.Request) string {
	if token := strings.TrimSpace(r.Header.Get("auth")); token != "" {
		return token
	}

	cookie, err := r.Cookie("auth")
	if err != nil {
		return ""
	}

	return strings.TrimSpace(cookie.Value)
}

func forbidden(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, http.StatusForbidden, map[string]string{
		"message": "Forbidden",
	})
}
