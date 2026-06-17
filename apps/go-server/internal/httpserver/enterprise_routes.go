package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/enterprise"
)

type enterpriseRoutes struct {
	service *enterprise.Service
}

type enterpriseParamsRequest struct {
	Params string `json:"params"`
}

func RegisterEnterpriseRoutes(mux *http.ServeMux, cfg config.Config) {
	routes := enterpriseRoutes{service: enterprise.NewService(cfg.JWTSecret)}
	mux.HandleFunc("POST /enterprise/create-user", routes.createUser)
	mux.HandleFunc("POST /enterprise/url", routes.url)
	mux.HandleFunc("POST /enterprise/delete-channel", routes.deleteChannel)
}

func (e enterpriseRoutes) createUser(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeEnterpriseParams(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, e.service.CreateUser(req.Params))
}

func (e enterpriseRoutes) url(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeEnterpriseParams(w, r)
	if !ok {
		return
	}
	if err := e.service.URL(req.Params); err != nil {
		writeEnterpriseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (e enterpriseRoutes) deleteChannel(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeEnterpriseParams(w, r)
	if !ok {
		return
	}
	result, err := e.service.DeleteChannel(req.Params)
	if err != nil {
		writeEnterpriseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func decodeEnterpriseParams(w http.ResponseWriter, r *http.Request) (enterpriseParamsRequest, bool) {
	var req enterpriseParamsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return enterpriseParamsRequest{}, false
	}
	return req, true
}

func writeEnterpriseError(w http.ResponseWriter, err error) {
	if errors.Is(err, enterprise.ErrNotImplemented) {
		writeTextError(w, http.StatusNotImplemented, err)
		return
	}
	writeTextError(w, http.StatusBadRequest, err)
}
