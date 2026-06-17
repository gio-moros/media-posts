package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/signatures"
)

type signatureRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *signatures.Service
}

type signatureRequest struct {
	Content *string `json:"content"`
	AutoAdd *bool   `json:"autoAdd"`
}

func RegisterSignatureRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *signatures.Service) {
	routes := signatureRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /signatures", routes.list)
	mux.HandleFunc("GET /signatures/default", routes.defaultSignature)
	mux.HandleFunc("POST /signatures", routes.create)
	mux.HandleFunc("PUT /signatures/{id}", routes.update)
	mux.HandleFunc("DELETE /signatures/{id}", routes.delete)
}

func (s signatureRoutes) list(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, s.cfg, s.resolver)
	if !ok {
		return
	}

	result, err := s.service.List(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeSignatureError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s signatureRoutes) defaultSignature(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, s.cfg, s.resolver)
	if !ok {
		return
	}

	result, err := s.service.Default(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeSignatureError(w, err)
		return
	}
	if result == nil {
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s signatureRoutes) create(w http.ResponseWriter, r *http.Request) {
	authContext, req, ok := s.signatureContext(w, r)
	if !ok {
		return
	}

	result, err := s.service.CreateOrUpdate(r.Context(), authContext.Organization.ID, req, "")
	if err != nil {
		writeSignatureError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s signatureRoutes) update(w http.ResponseWriter, r *http.Request) {
	authContext, req, ok := s.signatureContext(w, r)
	if !ok {
		return
	}

	result, err := s.service.CreateOrUpdate(r.Context(), authContext.Organization.ID, req, r.PathValue("id"))
	if err != nil {
		writeSignatureError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s signatureRoutes) delete(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, s.cfg, s.resolver)
	if !ok {
		return
	}

	result, err := s.service.Delete(r.Context(), authContext.Organization.ID, r.PathValue("id"))
	if err != nil {
		writeSignatureError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s signatureRoutes) signatureContext(w http.ResponseWriter, r *http.Request) (account.AuthContext, signatures.SignatureRequest, bool) {
	authContext, ok := resolveAuthContext(w, r, s.cfg, s.resolver)
	if !ok {
		return account.AuthContext{}, signatures.SignatureRequest{}, false
	}

	var req signatureRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return account.AuthContext{}, signatures.SignatureRequest{}, false
	}
	if req.Content == nil || req.AutoAdd == nil {
		writeTextError(w, http.StatusBadRequest, signatures.ErrInvalidSignature)
		return account.AuthContext{}, signatures.SignatureRequest{}, false
	}

	return authContext, signatures.SignatureRequest{
		Content: *req.Content,
		AutoAdd: *req.AutoAdd,
	}, true
}

func writeSignatureError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, signatures.ErrInvalidSignature):
		writeTextError(w, http.StatusBadRequest, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
