package httpserver

import (
	"encoding/json"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/comments"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

type commentRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *comments.Service
}

type createCommentRequest struct {
	Comment string `json:"comment"`
}

func RegisterCommentRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *comments.Service) {
	routes := commentRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /public/posts/{id}/comments", routes.publicList)
	mux.HandleFunc("POST /posts/{id}/comments", routes.create)
}

func (c commentRoutes) publicList(w http.ResponseWriter, r *http.Request) {
	result, err := c.service.ListByPost(r.Context(), r.PathValue("id"))
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (c commentRoutes) create(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, c.cfg, c.resolver)
	if !ok {
		return
	}

	var req createCommentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	result, err := c.service.Create(r.Context(), comments.CreateComment{
		OrganizationID: authContext.Organization.ID,
		PostID:         r.PathValue("id"),
		UserID:         authContext.User.ID,
		Content:        req.Comment,
	})
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
