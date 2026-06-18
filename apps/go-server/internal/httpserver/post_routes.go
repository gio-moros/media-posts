package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

type postRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *posts.Service
}

type validatePostsRequest struct {
	Posts []posts.PostInput `json:"posts"`
}

type updateReleaseIDRequest struct {
	ReleaseID string `json:"releaseId"`
}

func RegisterPostRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *posts.Service) {
	routes := postRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /posts", routes.calendar)
	mux.HandleFunc("GET /posts/list", routes.list)
	mux.HandleFunc("GET /posts/old", routes.oldPosts)
	mux.HandleFunc("GET /posts/find-slot", routes.findSlot)
	mux.HandleFunc("GET /posts/find-slot/{id}", routes.findSlot)
	mux.HandleFunc("GET /posts/tags", routes.tags)
	mux.HandleFunc("GET /posts/{id}/{action}", routes.getPostAction)
	mux.HandleFunc("GET /posts/group/{group}/debug-export", routes.debugExport)
	mux.HandleFunc("GET /posts/group/{group}", routes.getByGroup)
	mux.HandleFunc("GET /posts/{id}", routes.getByID)
	mux.HandleFunc("GET /public/posts/{id}", routes.publicPreview)
	mux.HandleFunc("POST /posts/tags", routes.createTag)
	mux.HandleFunc("POST /posts/generator/draft", routes.generatorDraft)
	mux.HandleFunc("POST /posts/generator", routes.generator)
	mux.HandleFunc("POST /posts/should-shortlink", routes.shouldShortlink)
	mux.HandleFunc("POST /posts/separate-posts", routes.separatePosts)
	mux.HandleFunc("POST /posts/valid", routes.valid)
	mux.HandleFunc("POST /posts", routes.create)
	mux.HandleFunc("DELETE /posts/tags/{id}", routes.deleteTag)
	mux.HandleFunc("DELETE /posts/{group}", routes.deleteGroup)
	mux.HandleFunc("PUT /posts/{id}/{action}", routes.putPostAction)
}

func (p postRoutes) valid(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	var req validatePostsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	result, err := p.service.ValidatePosts(r.Context(), authContext.Organization.ID, req.Posts)
	if err != nil {
		writePostError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) create(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	var req posts.CreatePostRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	req.SubmittedByUserID = authContext.User.ID

	result, err := p.service.CreatePost(r.Context(), authContext.Organization.ID, req, posts.CreationMethodWeb)
	if err != nil {
		writePostError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) generatorDraft(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	var req posts.GeneratedDraftRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if err := p.service.GeneratePostsDraft(r.Context(), authContext.Organization.ID, req); err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (p postRoutes) generator(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	var req posts.GeneratorRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	events, err := p.service.GenerateStream(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writePostError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	encoder := json.NewEncoder(w)
	flusher, _ := w.(http.Flusher)
	for _, event := range events {
		if err := encoder.Encode(event); err != nil {
			return
		}
		if flusher != nil {
			flusher.Flush()
		}
	}
}

func (p postRoutes) shouldShortlink(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, p.cfg, p.resolver); !ok {
		return
	}

	var req posts.ShouldShortlinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	writeJSON(w, http.StatusOK, p.service.ShouldShortlink(req.Messages))
}

func (p postRoutes) separatePosts(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, p.cfg, p.resolver); !ok {
		return
	}

	var req posts.SeparatePostsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	writeJSON(w, http.StatusOK, p.service.SeparatePosts(req.Content, req.Len))
}

func (p postRoutes) calendar(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	query := posts.CalendarQuery{
		StartDate: r.URL.Query().Get("startDate"),
		EndDate:   r.URL.Query().Get("endDate"),
		Customer:  r.URL.Query().Get("customer"),
	}
	result, err := p.service.Calendar(r.Context(), authContext.Organization.ID, query)
	if err != nil {
		writePostError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) list(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	page, err := parseIntQuery(r, "page", 0)
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	limit, err := parseIntQuery(r, "limit", 20)
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	result, err := p.service.List(r.Context(), authContext.Organization.ID, posts.ListQuery{
		Page:     page,
		Limit:    limit,
		State:    r.URL.Query().Get("state"),
		Customer: r.URL.Query().Get("customer"),
	})
	if err != nil {
		writePostError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) getByGroup(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	result, err := p.service.GetByGroup(r.Context(), authContext.Organization.ID, r.PathValue("group"))
	if err != nil {
		writePostError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) debugExport(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}
	if !authContext.User.IsSuperAdmin {
		writeTextError(w, http.StatusForbidden, errors.New("Forbidden"))
		return
	}

	result, err := p.service.DebugExport(r.Context(), authContext.Organization.ID, r.PathValue("group"))
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) getByID(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	result, err := p.service.GetByID(r.Context(), authContext.Organization.ID, r.PathValue("id"))
	if err != nil {
		writePostError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) publicPreview(w http.ResponseWriter, r *http.Request) {
	result, err := p.service.Preview(r.Context(), r.PathValue("id"))
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) deleteGroup(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	result, err := p.service.DeletePost(r.Context(), authContext.Organization.ID, r.PathValue("group"))
	if err != nil {
		writePostError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) changeDate(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	var req posts.ChangeDateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	result, err := p.service.ChangeDate(r.Context(), authContext.Organization.ID, r.PathValue("id"), req)
	if err != nil {
		writePostError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) putPostAction(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	action := r.PathValue("action")
	if id == "tags" {
		p.editTag(w, r)
		return
	}

	switch action {
	case "date":
		p.changeDate(w, r)
	case "release-id":
		p.updateReleaseID(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (p postRoutes) getPostAction(w http.ResponseWriter, r *http.Request) {
	switch r.PathValue("action") {
	case "statistics":
		p.statistics(w, r)
	case "missing":
		p.missingContent(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (p postRoutes) statistics(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	writeJSON(w, http.StatusOK, p.service.Statistics(r.Context(), authContext.Organization.ID, r.PathValue("id")))
}

func (p postRoutes) missingContent(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	writeJSON(w, http.StatusOK, p.service.MissingContent(r.Context(), authContext.Organization.ID, r.PathValue("id")))
}

func (p postRoutes) updateReleaseID(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	var req updateReleaseIDRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	result, err := p.service.UpdateReleaseID(r.Context(), authContext.Organization.ID, r.PathValue("id"), req.ReleaseID)
	if err != nil {
		writePostError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) oldPosts(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	result, err := p.service.OldPosts(r.Context(), authContext.Organization.ID, r.URL.Query().Get("date"))
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) findSlot(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"date": p.service.FindSlot(r.Context(), authContext.Organization.ID, r.PathValue("id")),
	})
}

func (p postRoutes) tags(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}
	result, err := p.service.Tags(r.Context(), authContext.Organization.ID)
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) createTag(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	var req posts.TagRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := p.service.CreateTag(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) editTag(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	var req posts.TagRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := p.service.EditTag(r.Context(), authContext.Organization.ID, r.PathValue("action"), req)
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p postRoutes) deleteTag(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, p.cfg, p.resolver)
	if !ok {
		return
	}

	result, err := p.service.DeleteTag(r.Context(), authContext.Organization.ID, r.PathValue("id"))
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func parseIntQuery(r *http.Request, name string, fallback int) (int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback, nil
	}
	return strconv.Atoi(raw)
}

func writePostError(w http.ResponseWriter, err error) {
	if errors.Is(err, posts.ErrInvalidPost) || errors.Is(err, posts.ErrIntegrationNotFound) {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	writeTextError(w, http.StatusInternalServerError, err)
}
