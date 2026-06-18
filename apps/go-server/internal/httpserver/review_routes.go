package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/reviews"
)

type reviewRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *reviews.Service
}

type reviewDecisionRequest struct {
	Reason string `json:"reason"`
}

func RegisterReviewRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *reviews.Service) {
	routes := reviewRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /reviews", routes.list)
	mux.HandleFunc("GET /reviews/{id}", routes.get)
	mux.HandleFunc("GET /reviews/{id}/events", routes.events)
	mux.HandleFunc("POST /reviews/{id}/approve", routes.approve)
	mux.HandleFunc("POST /reviews/{id}/reject", routes.reject)
	mux.HandleFunc("POST /reviews/{id}/changes-requested", routes.changesRequested)
}

func (r reviewRoutes) list(w http.ResponseWriter, req *http.Request) {
	authContext, ok := resolveAuthContext(w, req, r.cfg, r.resolver)
	if !ok {
		return
	}
	limit, err := parseIntQuery(req, "limit", 20)
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	page, err := parseIntQuery(req, "page", 0)
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := r.service.List(req.Context(), authContext.Organization.ID, reviews.ListQuery{
		Status: req.URL.Query().Get("status"),
		Limit:  limit,
		Page:   page,
	})
	if err != nil {
		writeReviewError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (r reviewRoutes) get(w http.ResponseWriter, req *http.Request) {
	authContext, ok := resolveAuthContext(w, req, r.cfg, r.resolver)
	if !ok {
		return
	}
	result, err := r.service.Get(req.Context(), authContext.Organization.ID, req.PathValue("id"))
	if err != nil {
		writeReviewError(w, err)
		return
	}
	if result == nil {
		writeReviewError(w, reviews.ErrReviewNotFound)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (r reviewRoutes) events(w http.ResponseWriter, req *http.Request) {
	authContext, ok := resolveAuthContext(w, req, r.cfg, r.resolver)
	if !ok {
		return
	}
	result, err := r.service.Events(req.Context(), authContext.Organization.ID, req.PathValue("id"))
	if err != nil {
		writeReviewError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"object":   "list",
		"url":      "/reviews/" + req.PathValue("id") + "/events",
		"has_more": false,
		"data":     result,
	})
}

func (r reviewRoutes) approve(w http.ResponseWriter, req *http.Request) {
	r.decision(w, req, reviews.StatusApproved)
}

func (r reviewRoutes) reject(w http.ResponseWriter, req *http.Request) {
	r.decision(w, req, reviews.StatusRejected)
}

func (r reviewRoutes) changesRequested(w http.ResponseWriter, req *http.Request) {
	r.decision(w, req, reviews.StatusChangesRequested)
}

func (r reviewRoutes) decision(w http.ResponseWriter, req *http.Request, status string) {
	authContext, ok := resolveAuthContext(w, req, r.cfg, r.resolver)
	if !ok {
		return
	}
	var body reviewDecisionRequest
	if req.Body != nil {
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			writeTextError(w, http.StatusBadRequest, err)
			return
		}
	}
	actor := reviews.Actor{
		UserID: authContext.User.ID,
		Role:   currentRole(authContext),
	}
	var (
		result reviews.Review
		err    error
	)
	switch status {
	case reviews.StatusApproved:
		result, err = r.service.Approve(req.Context(), authContext.Organization.ID, actor, req.PathValue("id"), body.Reason)
	case reviews.StatusRejected:
		result, err = r.service.Reject(req.Context(), authContext.Organization.ID, actor, req.PathValue("id"), body.Reason)
	default:
		result, err = r.service.ChangesRequested(req.Context(), authContext.Organization.ID, actor, req.PathValue("id"), body.Reason)
	}
	if err != nil {
		writeReviewError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func currentRole(authContext account.AuthContext) string {
	if len(authContext.Organization.Users) == 0 {
		return ""
	}
	return authContext.Organization.Users[0].Role
}

func writeReviewError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, reviews.ErrForbidden):
		writeTextError(w, http.StatusForbidden, err)
	case errors.Is(err, reviews.ErrReviewNotFound):
		writeTextError(w, http.StatusNotFound, err)
	case errors.Is(err, reviews.ErrReviewNotPending), errors.Is(err, reviews.ErrInvalidReview):
		writeTextError(w, http.StatusBadRequest, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
