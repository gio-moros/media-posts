package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/oauthapps"
)

type oauthRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *oauthapps.Service
}

func RegisterOAuthRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *oauthapps.Service) {
	routes := oauthRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /oauth/authorize", routes.authorize)
	mux.HandleFunc("POST /oauth/authorize", routes.approve)
	mux.HandleFunc("POST /oauth/token", routes.token)
}

func (o oauthRoutes) authorize(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	result, err := o.service.Authorize(r.Context(), query.Get("client_id"), query.Get("response_type"), query.Get("state"))
	if err != nil {
		writeOAuthAuthorizeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (o oauthRoutes) approve(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, o.cfg, o.resolver)
	if !ok {
		return
	}

	var req oauthapps.ApproveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := o.service.Approve(r.Context(), authContext.User.ID, authContext.Organization.ID, req)
	if err != nil {
		writeOAuthAuthorizeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (o oauthRoutes) token(w http.ResponseWriter, r *http.Request) {
	req, err := tokenRequest(r)
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if req.GrantType != "authorization_code" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		return
	}

	result, err := o.service.ExchangeCodeForToken(r.Context(), req)
	if err != nil {
		writeOAuthTokenError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func tokenRequest(r *http.Request) (oauthapps.TokenRequest, error) {
	if strings.Contains(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		if err := r.ParseForm(); err != nil {
			return oauthapps.TokenRequest{}, err
		}
		return oauthapps.TokenRequest{
			GrantType:    r.PostForm.Get("grant_type"),
			Code:         r.PostForm.Get("code"),
			ClientID:     r.PostForm.Get("client_id"),
			ClientSecret: r.PostForm.Get("client_secret"),
		}, nil
	}

	var req oauthapps.TokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return oauthapps.TokenRequest{}, err
	}
	return req, nil
}

func writeOAuthAuthorizeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, oauthapps.ErrInvalidClient):
		writeJSON(w, http.StatusBadRequest, map[string]any{"statusCode": http.StatusBadRequest, "message": "Invalid client_id"})
	case errors.Is(err, oauthapps.ErrInvalidApp), errors.Is(err, oauthapps.ErrInvalidApprove):
		writeJSON(w, http.StatusBadRequest, map[string]any{"statusCode": http.StatusBadRequest, "message": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"statusCode": http.StatusInternalServerError, "message": err.Error()})
	}
}

func writeOAuthTokenError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, oauthapps.ErrInvalidClient):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
	case errors.Is(err, oauthapps.ErrInvalidGrant):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
	case errors.Is(err, oauthapps.ErrExpiredGrant):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "Code has expired"})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
}
