package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/thirdparty"
)

type thirdPartyRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *thirdparty.Service
}

type thirdPartyAPIKeyRequest struct {
	API string `json:"api"`
}

func RegisterThirdPartyRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *thirdparty.Service) {
	routes := thirdPartyRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /third-party/list", routes.listProviders)
	mux.HandleFunc("GET /third-party", routes.listSaved)
	mux.HandleFunc("GET /third-party/", routes.listSaved)
	mux.HandleFunc("DELETE /third-party/{id}", routes.delete)
	mux.HandleFunc("POST /third-party/{id}/submit", routes.submit)
	mux.HandleFunc("POST /third-party/function/{id}/{functionName}", routes.callFunction)
	mux.HandleFunc("POST /third-party/{id}/import", routes.importMedia)
	mux.HandleFunc("POST /third-party/{identifier}", routes.addAPIKey)
}

func (t thirdPartyRoutes) listProviders(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, t.cfg, t.resolver); !ok {
		return
	}
	writeJSON(w, http.StatusOK, t.service.ListProviders(r.Context()))
}

func (t thirdPartyRoutes) listSaved(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, t.cfg, t.resolver)
	if !ok {
		return
	}
	result, err := t.service.ListSaved(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeThirdPartyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (t thirdPartyRoutes) addAPIKey(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, t.cfg, t.resolver)
	if !ok {
		return
	}
	var req thirdPartyAPIKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := t.service.AddAPIKey(r.Context(), authContext.Organization.ID, r.PathValue("identifier"), req.API)
	if err != nil {
		writeThirdPartyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (t thirdPartyRoutes) delete(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, t.cfg, t.resolver)
	if !ok {
		return
	}
	result, err := t.service.Delete(r.Context(), authContext.Organization.ID, r.PathValue("id"))
	if err != nil {
		writeThirdPartyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (t thirdPartyRoutes) submit(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, t.cfg, t.resolver)
	if !ok {
		return
	}
	var req map[string]any
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := t.service.Submit(r.Context(), authContext.Organization.ID, r.PathValue("id"), req)
	if err != nil {
		writeThirdPartyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (t thirdPartyRoutes) callFunction(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, t.cfg, t.resolver)
	if !ok {
		return
	}
	var req map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	result, err := t.service.CallFunction(r.Context(), authContext.Organization.ID, r.PathValue("id"), r.PathValue("functionName"), req)
	if err != nil {
		writeThirdPartyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (t thirdPartyRoutes) importMedia(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, t.cfg, t.resolver)
	if !ok {
		return
	}
	var req thirdparty.ImportMediaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := t.service.ImportMedia(r.Context(), authContext.Organization.ID, r.PathValue("id"), req)
	if err != nil {
		writeThirdPartyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func writeThirdPartyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, thirdparty.ErrInvalidThirdParty):
		writeTextError(w, http.StatusBadRequest, err)
	case errors.Is(err, thirdparty.ErrNotFound):
		writeTextError(w, http.StatusNotFound, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
