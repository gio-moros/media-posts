package httpserver

import (
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/analytics"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/integration"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/media"
	postiznotifications "github.com/gitroomhq/postiz-app/apps/go-server/internal/notifications"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

type publicAPIRoutes struct {
	cfg             config.Config
	resolver        *account.ContextResolver
	integrations    *integration.Service
	posts           *posts.Service
	media           *media.Service
	analytics       *analytics.Service
	notificationSvc *postiznotifications.Service
}

type publicCreatePostRequest struct {
	Type           string            `json:"type"`
	Order          string            `json:"order,omitempty"`
	ShortLink      bool              `json:"shortLink"`
	Inter          int               `json:"inter,omitempty"`
	Date           string            `json:"date"`
	Tags           []posts.TagInput  `json:"tags"`
	Posts          []posts.PostInput `json:"posts"`
	CreationMethod string            `json:"creationMethod"`
}

type publicReleaseIDRequest struct {
	ReleaseID string `json:"releaseId"`
}

type publicIntegrationItem struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Identifier string `json:"identifier"`
	Picture    string `json:"picture"`
	Disabled   bool   `json:"disabled"`
	Profile    string `json:"profile"`
	Customer   any    `json:"customer,omitempty"`
}

func RegisterPublicAPIRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, integrationService *integration.Service, postService *posts.Service, mediaService *media.Service, analyticsService *analytics.Service, notificationService *postiznotifications.Service) {
	routes := publicAPIRoutes{
		cfg:             cfg,
		resolver:        resolver,
		integrations:    integrationService,
		posts:           postService,
		media:           mediaService,
		analytics:       analyticsService,
		notificationSvc: notificationService,
	}

	mux.HandleFunc("POST /public/v1/upload", routes.upload)
	mux.HandleFunc("POST /public/v1/upload-from-url", routes.uploadFromURL)
	mux.HandleFunc("GET /public/v1/find-slot/{id}", routes.findSlot)
	mux.HandleFunc("GET /public/v1/posts", routes.listPosts)
	mux.HandleFunc("POST /public/v1/posts", routes.createPost)
	mux.HandleFunc("DELETE /public/v1/posts/group/{group}", routes.deletePostGroup)
	mux.HandleFunc("DELETE /public/v1/posts/{id}", routes.deletePost)
	mux.HandleFunc("GET /public/v1/is-connected", routes.isConnected)
	mux.HandleFunc("GET /public/v1/groups", routes.groups)
	mux.HandleFunc("GET /public/v1/integrations", routes.integrationsList)
	mux.HandleFunc("GET /public/v1/social/{integration}", routes.socialURL)
	mux.HandleFunc("GET /public/v1/notifications", routes.notifications)
	mux.HandleFunc("POST /public/v1/generate-video", routes.emptyObject)
	mux.HandleFunc("POST /public/v1/video/function", routes.emptyObject)
	mux.HandleFunc("DELETE /public/v1/integrations/{id}", routes.deleteIntegration)
	mux.HandleFunc("GET /public/v1/integration-settings/{id}", routes.integrationSettings)
	mux.HandleFunc("GET /public/v1/posts/{id}/missing", routes.missingContent)
	mux.HandleFunc("PUT /public/v1/posts/{id}/status", routes.changePostStatus)
	mux.HandleFunc("PUT /public/v1/posts/{id}/release-id", routes.updateReleaseID)
	mux.HandleFunc("GET /public/v1/analytics/post/{postId}", routes.postAnalytics)
	mux.HandleFunc("GET /public/v1/analytics/{integration}", routes.integrationAnalytics)
	mux.HandleFunc("POST /public/v1/integration-trigger/{id}", routes.integrationTrigger)
}

func (p publicAPIRoutes) upload(w http.ResponseWriter, r *http.Request) {
	authContext, header, ok := p.uploadRequestContext(w, r)
	if !ok {
		return
	}
	row, _, err := p.media.Upload(r.Context(), authContext.Organization.ID, header, false)
	if err != nil {
		writeUploadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, row)
}

func (p publicAPIRoutes) uploadFromURL(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	row, err := p.media.UploadFromURL(r.Context(), authContext.Organization.ID, req.URL)
	if err != nil {
		writeUploadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, row)
}

func (p publicAPIRoutes) findSlot(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"date": p.posts.FindSlot(r.Context(), authContext.Organization.ID, r.PathValue("id")),
	})
}

func (p publicAPIRoutes) listPosts(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}

	if r.URL.Query().Get("startDate") != "" && r.URL.Query().Get("endDate") != "" {
		result, err := p.posts.Calendar(r.Context(), authContext.Organization.ID, posts.CalendarQuery{
			StartDate: r.URL.Query().Get("startDate"),
			EndDate:   r.URL.Query().Get("endDate"),
			Customer:  r.URL.Query().Get("customer"),
		})
		if err != nil {
			writePostError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"posts": result.Posts})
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
	result, err := p.posts.List(r.Context(), authContext.Organization.ID, posts.ListQuery{
		Page:     page,
		Limit:    limit,
		State:    r.URL.Query().Get("state"),
		Customer: r.URL.Query().Get("customer"),
	})
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"posts":   result.Posts,
		"total":   result.Total,
		"page":    result.Page,
		"limit":   result.Limit,
		"hasMore": result.HasMore,
	})
}

func (p publicAPIRoutes) createPost(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}

	var req publicCreatePostRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	creationMethod := req.CreationMethod
	if creationMethod != "CLI" && creationMethod != "API" {
		creationMethod = "API"
	}
	result, err := p.posts.CreatePost(r.Context(), authContext.Organization.ID, posts.CreatePostRequest{
		Type:              req.Type,
		Order:             req.Order,
		ShortLink:         req.ShortLink,
		Inter:             req.Inter,
		Date:              req.Date,
		Tags:              req.Tags,
		Posts:             req.Posts,
		SubmittedByUserID: authContext.User.ID,
	}, creationMethod)
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) deletePost(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	detail, err := p.posts.GetByID(r.Context(), authContext.Organization.ID, r.PathValue("id"))
	if err != nil {
		writePostError(w, err)
		return
	}
	group := detail.Group
	if group == "" {
		group = r.PathValue("id")
	}
	result, err := p.posts.DeletePost(r.Context(), authContext.Organization.ID, group)
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) deletePostGroup(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	result, err := p.posts.DeletePost(r.Context(), authContext.Organization.ID, r.PathValue("group"))
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) deleteIntegration(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	if err := p.integrations.DeleteChannel(r.Context(), authContext.Organization.ID, r.PathValue("id")); err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (p publicAPIRoutes) isConnected(w http.ResponseWriter, r *http.Request) {
	if _, ok := p.resolve(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"connected": true})
}

func (p publicAPIRoutes) groups(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	customers, err := p.integrations.Customers(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}
	result := make([]map[string]string, 0, len(customers))
	for _, customer := range customers {
		result = append(result, map[string]string{
			"id":   customer.ID,
			"name": customer.Name,
		})
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) integrationsList(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	connected, err := p.integrations.ListConnected(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}
	group := r.URL.Query().Get("group")
	result := make([]publicIntegrationItem, 0, len(connected.Integrations))
	for _, item := range connected.Integrations {
		if group != "" && !customerMatchesGroup(item.Customer, group) {
			continue
		}
		result = append(result, publicIntegrationItem{
			ID:         item.ID,
			Name:       item.Name,
			Identifier: item.Identifier,
			Picture:    item.Picture,
			Disabled:   item.Disabled,
			Profile:    item.Display,
			Customer:   item.Customer,
		})
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) socialURL(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	provider := r.PathValue("integration")
	if provider != integration.ProviderMock {
		writeJSON(w, http.StatusBadRequest, map[string]string{"msg": "Integration not allowed"})
		return
	}
	state, err := authcompat.SignJWT(map[string]any{
		"organizationId": authContext.Organization.ID,
		"provider":       provider,
		"publicApi":      true,
	}, p.cfg.JWTSecret)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"msg": "Failed to generate auth URL"})
		return
	}
	result, err := p.integrations.SocialAuthURL(provider, integration.SocialAuthURLRequest{
		Refresh: r.URL.Query().Get("refresh"),
		State:   state,
	}, p.cfg.FrontendURL)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"msg": "Failed to generate auth URL"})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) notifications(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	page, err := parseIntQuery(r, "page", 0)
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if p.notificationSvc == nil {
		writeTextError(w, http.StatusInternalServerError, errors.New("notification service unavailable"))
		return
	}
	result, err := p.notificationSvc.ListPaginated(r.Context(), authContext.Organization.ID, page)
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) integrationSettings(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	result, err := p.integrations.PublicSettings(r.Context(), authContext.Organization.ID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, integration.ErrIntegrationNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"msg": "Integration not found"})
			return
		}
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) integrationTrigger(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}

	var req integration.TriggerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := p.integrations.PublicIntegrationTrigger(r.Context(), authContext.Organization.ID, r.PathValue("id"), req)
	if err != nil {
		switch {
		case errors.Is(err, integration.ErrIntegrationNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"msg": "Integration not found"})
		case errors.Is(err, integration.ErrProviderNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"msg": "Integration provider not found"})
		case errors.Is(err, integration.ErrToolNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"msg": "Tool not found"})
		default:
			writeIntegrationError(w, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) missingContent(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, p.posts.MissingContent(r.Context(), authContext.Organization.ID, r.PathValue("id")))
}

func (p publicAPIRoutes) changePostStatus(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}

	var req posts.PostStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := p.posts.ChangePostStatus(r.Context(), authContext.Organization.ID, r.PathValue("id"), req)
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) updateReleaseID(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	var req publicReleaseIDRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := p.posts.UpdateReleaseID(r.Context(), authContext.Organization.ID, r.PathValue("id"), req.ReleaseID)
	if err != nil {
		writePostError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) integrationAnalytics(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	result, err := p.analytics.IntegrationAnalytics(r.Context(), authContext.Organization.ID, r.PathValue("integration"), r.URL.Query().Get("date"))
	if err != nil {
		writeAnalyticsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) postAnalytics(w http.ResponseWriter, r *http.Request) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return
	}
	date, _ := strconv.Atoi(r.URL.Query().Get("date"))
	result, err := p.analytics.PostAnalytics(r.Context(), authContext.Organization.ID, r.PathValue("postId"), date)
	if err != nil {
		writeAnalyticsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (p publicAPIRoutes) emptyObject(w http.ResponseWriter, r *http.Request) {
	if _, ok := p.resolve(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (p publicAPIRoutes) resolve(w http.ResponseWriter, r *http.Request) (account.AuthContext, bool) {
	authContext, err := p.resolver.ResolvePublic(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		writePublicAuthError(w, err)
		return account.AuthContext{}, false
	}
	return authContext, true
}

func (p publicAPIRoutes) uploadRequestContext(w http.ResponseWriter, r *http.Request) (account.AuthContext, *multipart.FileHeader, bool) {
	authContext, ok := p.resolve(w, r)
	if !ok {
		return account.AuthContext{}, nil, false
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return account.AuthContext{}, nil, false
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return account.AuthContext{}, nil, false
	}
	_ = file.Close()
	return authContext, header, true
}

func writePublicAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, account.ErrNoAPIKey):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"msg": "No API Key found"})
	case errors.Is(err, account.ErrInvalidAPIKey):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"msg": "Invalid API key"})
	case errors.Is(err, account.ErrInvalidOAuthToken):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"msg": "Invalid OAuth token"})
	default:
		forbidden(w)
	}
}

func customerMatchesGroup(customer any, group string) bool {
	switch value := customer.(type) {
	case nil:
		return false
	case integration.Customer:
		return value.ID == group
	case *integration.Customer:
		return value != nil && value.ID == group
	case map[string]any:
		id, _ := value["id"].(string)
		return id == group
	case map[string]string:
		return value["id"] == group
	default:
		return false
	}
}
