package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

func TestPostValidReturnsValidationShape(t *testing.T) {
	const secret = "postiz-secret"
	store := &postRouteStore{
		integrations: map[string]posts.Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))
	body := bytes.NewBufferString(`{"posts":[{"integration":{"id":"integration_1"},"settings":{"__type":"mock"},"value":[{"content":"Hello","image":[]}]}]}`)

	request := httptest.NewRequest(http.MethodPost, "/posts/valid", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var validation []posts.ValidationItem
	if err := json.NewDecoder(response.Body).Decode(&validation); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(validation) != 1 || validation[0].Identifier != "mock" || !validation[0].Valid {
		t.Fatalf("unexpected validation body: %#v", validation)
	}
}

func TestPostCreateReturnsPostMappings(t *testing.T) {
	const secret = "postiz-secret"
	store := &postRouteStore{
		integrations: map[string]posts.Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		upsertResults: []posts.PostRow{{ID: "post_1"}},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))
	body := bytes.NewBufferString(`{"type":"schedule","date":"2026-06-17T10:00:00","shortLink":false,"tags":[],"posts":[{"integration":{"id":"integration_1"},"settings":{"__type":"mock"},"value":[{"content":"Hello","image":[]}]}]}`)

	request := httptest.NewRequest(http.MethodPost, "/posts", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if len(store.upserts) != 1 || store.upserts[0].OrganizationID != "org_1" {
		t.Fatalf("unexpected upserts: %#v", store.upserts)
	}
	var created []posts.CreatePostResult
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(created) != 1 || created[0].PostID != "post_1" || created[0].Integration != "integration_1" {
		t.Fatalf("unexpected create body: %#v", created)
	}
}

func TestPostGeneratorDraftCreatesDraftPosts(t *testing.T) {
	const secret = "postiz-secret"
	store := &postRouteStore{
		integrations: map[string]posts.Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		activeIntegrations: []posts.Integration{
			{
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		upsertResults: []posts.PostRow{{ID: "post_1"}, {ID: "post_2"}},
	}
	service := posts.NewService(store)
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), service)

	request := httptest.NewRequest(http.MethodPost, "/posts/generator/draft", bytes.NewBufferString(`{"week":25,"year":2026,"postId":"source_1","posts":[{"list":[{"post":"Generated post"}]}]}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.activeIntegrationsOrgID != "org_1" {
		t.Fatalf("expected org_1 active integration lookup, got %q", store.activeIntegrationsOrgID)
	}
	if len(store.upserts) != 2 || store.upserts[0].State != posts.StateDraft || store.upserts[0].Content != "Generated post" {
		t.Fatalf("unexpected generated draft upserts: %#v", store.upserts)
	}
	if strings.TrimSpace(response.Body.String()) != `{}` {
		t.Fatalf("unexpected response body: %q", response.Body.String())
	}
}

func TestPostGeneratorStreamReturnsFrontendEventContract(t *testing.T) {
	const secret = "postiz-secret"
	service := posts.NewService(&postRouteStore{})
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), service)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/posts/generator", bytes.NewBufferString(`{"research":"Launch notes need a useful social summary. Include one clear lesson.","format":"thread_short","tone":"personal","isPicture":false}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	lines := strings.Split(strings.TrimSpace(response.Body.String()), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected newline-delimited generator events, got %q", response.Body.String())
	}
	var first posts.GeneratorEvent
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("decode first event: %v", err)
	}
	if first.Name != "agent" {
		t.Fatalf("expected first event agent, got %#v", first)
	}
	var last struct {
		Name string `json:"name"`
		Data struct {
			Output posts.GeneratorOutput `json:"output"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
		t.Fatalf("decode last event: %v", err)
	}
	if last.Name != "post-time" || len(last.Data.Output.Content) < 2 || last.Data.Output.Hook == "" {
		t.Fatalf("unexpected final event: %#v", last)
	}
	if _, err := time.Parse("2006-01-02T15:04:05", last.Data.Output.Date); err != nil {
		t.Fatalf("unexpected generator date %q: %v", last.Data.Output.Date, err)
	}
}

func TestPostCalendarReturnsMinifiedPosts(t *testing.T) {
	const secret = "postiz-secret"
	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &postRouteStore{
		calendarResult: []posts.PostRow{
			{
				ID:          "post_1",
				Content:     "Hello",
				PublishDate: publishDate,
				State:       posts.StateQueue,
				Group:       "group_1",
				Integration: posts.Integration{
					ID:                 "integration_1",
					ProviderIdentifier: "mock",
					Name:               "Mock Channel",
				},
				Tags: []any{},
			},
		},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/posts?startDate=2026-06-17T00:00:00Z&endDate=2026-06-18T00:00:00Z", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.calendarOrgID != "org_1" || store.calendarQuery.StartDate != "2026-06-17T00:00:00Z" {
		t.Fatalf("unexpected calendar query: org=%q query=%#v", store.calendarOrgID, store.calendarQuery)
	}
	var body posts.MinifiedCalendarResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body.Posts) != 1 || body.Posts[0].ID != "post_1" || body.Posts[0].Integration.ProviderIdentifier != "mock" {
		t.Fatalf("unexpected calendar body: %#v", body)
	}
}

func TestPostListReturnsMinifiedPagination(t *testing.T) {
	const secret = "postiz-secret"
	store := &postRouteStore{
		listResult: posts.ListResult{
			Posts: []posts.PostRow{
				{
					ID:          "post_1",
					Content:     "Hello",
					PublishDate: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
					State:       posts.StateQueue,
					Group:       "group_1",
					Integration: posts.Integration{
						ID:                 "integration_1",
						ProviderIdentifier: "mock",
						Name:               "Mock Channel",
					},
					Tags: []any{},
				},
			},
			Total: 1,
			Page:  0,
			Limit: 100,
		},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/posts/list?page=0&limit=100&state=all", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.listOrgID != "org_1" || store.listQuery.Limit != 100 || store.listQuery.State != "all" {
		t.Fatalf("unexpected list query: org=%q query=%#v", store.listOrgID, store.listQuery)
	}
	var body posts.MinifiedListResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Total != 1 || len(body.Posts) != 1 || body.Posts[0].ID != "post_1" {
		t.Fatalf("unexpected list body: %#v", body)
	}
}

func TestPostOldReturnsSelectorRows(t *testing.T) {
	const secret = "postiz-secret"
	store := &postRouteStore{
		oldPostsResult: []posts.PostRow{
			{
				ID:          "post_1",
				Content:     "Previous",
				PublishDate: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
				State:       posts.StatePublished,
				Integration: posts.Integration{
					ID:                 "integration_1",
					ProviderIdentifier: "mock",
					Name:               "Mock Channel",
					Picture:            "/picture.png",
					Type:               "social",
				},
			},
		},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/posts/old?date=2026-06-18T00:00:00", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.oldPostsOrgID != "org_1" || store.oldPostsDate != "2026-06-18T00:00:00" {
		t.Fatalf("unexpected old posts lookup org=%q date=%q", store.oldPostsOrgID, store.oldPostsDate)
	}
	var body []posts.PostRow
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0].Integration.Type != "social" {
		t.Fatalf("unexpected old posts body: %#v", body)
	}
}

func TestPostTagsReturnsWrappedTags(t *testing.T) {
	const secret = "postiz-secret"
	store := &postRouteStore{
		tags: []posts.Tag{{ID: "tag_1", Name: "Launch", Color: "#ff0000", OrgID: "org_1"}},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/posts/tags", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.tagsOrgID != "org_1" {
		t.Fatalf("unexpected tags org %q", store.tagsOrgID)
	}
	var body posts.TagsResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body.Tags) != 1 || body.Tags[0].ID != "tag_1" {
		t.Fatalf("unexpected tags body: %#v", body)
	}
}

func TestPostCreateTagReturnsTag(t *testing.T) {
	const secret = "postiz-secret"
	store := &postRouteStore{
		createTagResult: posts.Tag{ID: "tag_1", Name: "Launch", Color: "#ff0000", OrgID: "org_1"},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))
	body := bytes.NewBufferString(`{"name":"Launch","color":"#ff0000"}`)

	request := httptest.NewRequest(http.MethodPost, "/posts/tags", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.createTagOrgID != "org_1" || store.createTagRequest.Name != "Launch" {
		t.Fatalf("unexpected create tag request: org=%q req=%#v", store.createTagOrgID, store.createTagRequest)
	}
	var tag posts.Tag
	if err := json.NewDecoder(response.Body).Decode(&tag); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if tag.ID != "tag_1" || tag.Color != "#ff0000" {
		t.Fatalf("unexpected tag body: %#v", tag)
	}
}

func TestPostEditTagReturnsTag(t *testing.T) {
	const secret = "postiz-secret"
	store := &postRouteStore{
		editTagResult: posts.Tag{ID: "tag_1", Name: "Updated", Color: "#0000ff", OrgID: "org_1"},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))
	body := bytes.NewBufferString(`{"name":"Updated","color":"#0000ff"}`)

	request := httptest.NewRequest(http.MethodPut, "/posts/tags/tag_1", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.editTagOrgID != "org_1" || store.editTagID != "tag_1" || store.editTagRequest.Name != "Updated" {
		t.Fatalf("unexpected edit tag request: org=%q id=%q req=%#v", store.editTagOrgID, store.editTagID, store.editTagRequest)
	}
	var tag posts.Tag
	if err := json.NewDecoder(response.Body).Decode(&tag); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if tag.ID != "tag_1" || tag.Name != "Updated" {
		t.Fatalf("unexpected tag body: %#v", tag)
	}
}

func TestPostDeleteTagReturnsSoftDeletedTag(t *testing.T) {
	const secret = "postiz-secret"
	deletedAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &postRouteStore{
		deleteTagResult: posts.Tag{ID: "tag_1", Name: "Launch", Color: "#ff0000", OrgID: "org_1", DeletedAt: &deletedAt},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))

	request := httptest.NewRequest(http.MethodDelete, "/posts/tags/tag_1", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.deleteTagOrgID != "org_1" || store.deleteTagID != "tag_1" {
		t.Fatalf("unexpected delete tag request: org=%q id=%q", store.deleteTagOrgID, store.deleteTagID)
	}
	var tag posts.Tag
	if err := json.NewDecoder(response.Body).Decode(&tag); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if tag.ID != "tag_1" || tag.DeletedAt == nil {
		t.Fatalf("unexpected tag body: %#v", tag)
	}
}

func TestPostGetGroupReturnsEditorDetail(t *testing.T) {
	const secret = "postiz-secret"
	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &postRouteStore{
		detailByGroup: map[string][]posts.PostRow{
			"group_1": {
				{
					ID:            "post_1",
					Content:       "Hello",
					PublishDate:   publishDate,
					State:         posts.StateQueue,
					Group:         "group_1",
					Delay:         4,
					IntegrationID: "integration_1",
					Image:         `[{"path":"/uploads/media.png"}]`,
					Settings:      `{"__type":"mock"}`,
					Integration: posts.Integration{
						ID:                 "integration_1",
						ProviderIdentifier: "mock",
						Name:               "Mock Channel",
						Picture:            "/picture.png",
					},
					Tags: []any{},
				},
			},
		},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/posts/group/group_1", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.detailGroupOrgID != "org_1" || store.detailGroup != "group_1" {
		t.Fatalf("unexpected detail group lookup: org=%q group=%q", store.detailGroupOrgID, store.detailGroup)
	}
	var body posts.DetailResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Group != "group_1" || body.Integration != "integration_1" || body.IntegrationPicture != "/picture.png" {
		t.Fatalf("unexpected detail wrapper: %#v", body)
	}
	if len(body.Posts) != 1 || body.Posts[0].Delay != 4 || body.Posts[0].Image[0]["path"] != "/uploads/media.png" {
		t.Fatalf("unexpected detail posts: %#v", body.Posts)
	}
}

func TestPostDebugExportRequiresSuperAdmin(t *testing.T) {
	const secret = "postiz-secret"
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(&postRouteStore{}))

	request := httptest.NewRequest(http.MethodGet, "/posts/group/group_1/debug-export", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusForbidden, response.Code, response.Body.String())
	}
}

func TestPostDebugExportReturnsDraftPayloadForSuperAdmin(t *testing.T) {
	const secret = "postiz-secret"
	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &postRouteStore{
		detailByGroup: map[string][]posts.PostRow{
			"group_1": {
				{
					ID:            "post_1",
					Content:       "Hello",
					PublishDate:   publishDate,
					State:         posts.StateError,
					Group:         "group_1",
					IntegrationID: "integration_1",
					Image:         `[{"path":"/uploads/media.png"}]`,
					Settings:      `{"__type":"mock"}`,
					Error:         "provider failed",
					Integration: posts.Integration{
						ID:                 "integration_1",
						ProviderIdentifier: "mock",
						Name:               "Mock Channel",
					},
				},
			},
		},
		errorsResult: []posts.PostError{{Message: "failed", Platform: "mock", Body: "{}", CreatedAt: publishDate}},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, postRouteResolver(secret, true), posts.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/posts/group/group_1/debug-export", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.detailGroupOrgID != "org_1" || store.detailGroup != "group_1" || len(store.errorPostIDs) != 1 {
		t.Fatalf("unexpected debug export calls: %#v", store)
	}
	var body posts.DebugExport
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Type != "draft" || len(body.Posts) != 1 || len(body.Posts[0].Value) != 1 {
		t.Fatalf("unexpected debug body: %#v", body)
	}
	if body.Debug.ProviderIdentifier != "mock" || body.Debug.Error != "provider failed" || len(body.Debug.Errors) != 1 {
		t.Fatalf("unexpected debug metadata: %#v", body.Debug)
	}
}

func TestPostGetIDReturnsEditorDetail(t *testing.T) {
	const secret = "postiz-secret"
	store := &postRouteStore{
		detailByID: map[string][]posts.PostRow{
			"post_1": {
				{
					ID:            "post_1",
					Content:       "Hello",
					State:         posts.StateQueue,
					Group:         "group_1",
					IntegrationID: "integration_1",
					Image:         `[]`,
					Settings:      `{"__type":"mock"}`,
					Integration: posts.Integration{
						ID:                 "integration_1",
						ProviderIdentifier: "mock",
						Name:               "Mock Channel",
					},
					Tags: []any{},
				},
			},
		},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/posts/post_1", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.detailIDOrgID != "org_1" || store.detailID != "post_1" {
		t.Fatalf("unexpected detail id lookup: org=%q id=%q", store.detailIDOrgID, store.detailID)
	}
	var body posts.DetailResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Group != "group_1" || body.Integration != "integration_1" || len(body.Posts) != 1 {
		t.Fatalf("unexpected detail body: %#v", body)
	}
}

func TestPublicPostPreviewReturnsThreadRows(t *testing.T) {
	const secret = "postiz-secret"
	store := &postRouteStore{
		publicByID: map[string][]posts.PostRow{
			"post_1": {
				{
					ID:      "post_1",
					Content: "Preview",
					State:   posts.StatePublished,
					Group:   "group_1",
					Image:   `[{"path":"/uploads/media.png"}]`,
					Integration: posts.Integration{
						ID:                 "integration_1",
						ProviderIdentifier: "mock",
						Name:               "Mock Channel",
						Picture:            "/picture.png",
						Profile:            "mock.profile",
					},
				},
			},
		},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/public/posts/post_1", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.publicPostID != "post_1" {
		t.Fatalf("unexpected public preview lookup id=%q", store.publicPostID)
	}
	var body []posts.PostRow
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0].Integration.Profile != "mock.profile" || body[0].Image == "" {
		t.Fatalf("unexpected preview body: %#v", body)
	}
}

func TestPostDeleteGroupReturnsLegacyBody(t *testing.T) {
	const secret = "postiz-secret"
	store := &postRouteStore{
		deletedPostByGroup: map[string]*posts.DeletedPost{
			"group_1": {ID: "post_1"},
		},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))

	request := httptest.NewRequest(http.MethodDelete, "/posts/group_1", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.deleteOrgID != "org_1" || store.deleteGroup != "group_1" {
		t.Fatalf("unexpected delete lookup org=%q group=%q", store.deleteOrgID, store.deleteGroup)
	}
	var body posts.DeletePostResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body.Error {
		t.Fatalf("expected legacy error=true body, got %#v", body)
	}
}

func TestPostChangeDateReturnsChangedPost(t *testing.T) {
	const secret = "postiz-secret"
	publishDate := time.Date(2026, 6, 18, 9, 30, 0, 0, time.UTC)
	store := &postRouteStore{
		changeDateResult: posts.PostRow{
			ID:          "post_1",
			State:       posts.StateQueue,
			PublishDate: publishDate,
			Integration: posts.Integration{
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))
	body := bytes.NewBufferString(`{"date":"2026-06-18T09:30:00","action":"schedule"}`)

	request := httptest.NewRequest(http.MethodPut, "/posts/post_1/date", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.changeDateOrgID != "org_1" || store.changeDatePostID != "post_1" || !store.changeDateValue.Equal(publishDate) || store.changeDateAction != "schedule" {
		t.Fatalf("unexpected change date args: org=%q post=%q date=%s action=%q", store.changeDateOrgID, store.changeDatePostID, store.changeDateValue, store.changeDateAction)
	}
	var changed posts.PostRow
	if err := json.NewDecoder(response.Body).Decode(&changed); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if changed.ID != "post_1" || changed.State != posts.StateQueue {
		t.Fatalf("unexpected changed body: %#v", changed)
	}
}

func TestPostStatisticsReturnsEmptyClicks(t *testing.T) {
	const secret = "postiz-secret"
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(&postRouteStore{}))

	request := httptest.NewRequest(http.MethodGet, "/posts/post_1/statistics", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body posts.StatisticsResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body.Clicks) != 0 {
		t.Fatalf("expected empty clicks, got %#v", body)
	}
}

func TestPostMissingContentReturnsEmptyList(t *testing.T) {
	const secret = "postiz-secret"
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(&postRouteStore{}))

	request := httptest.NewRequest(http.MethodGet, "/posts/post_1/missing", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body []posts.MissingContent
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 0 {
		t.Fatalf("expected empty missing content, got %#v", body)
	}
}

func TestPostUpdateReleaseIDReturnsUpdatedPost(t *testing.T) {
	const secret = "postiz-secret"
	releaseID := "provider-post-1"
	store := &postRouteStore{
		updateReleaseResult: posts.PostRow{
			ID:        "post_1",
			ReleaseID: &releaseID,
		},
	}
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(store))
	body := bytes.NewBufferString(`{"releaseId":"provider-post-1"}`)

	request := httptest.NewRequest(http.MethodPut, "/posts/post_1/release-id", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.updateReleaseOrgID != "org_1" || store.updateReleasePostID != "post_1" || store.updateReleaseID != releaseID {
		t.Fatalf("unexpected update release args: org=%q post=%q release=%q", store.updateReleaseOrgID, store.updateReleasePostID, store.updateReleaseID)
	}
	var changed posts.PostRow
	if err := json.NewDecoder(response.Body).Decode(&changed); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if changed.ReleaseID == nil || *changed.ReleaseID != releaseID {
		t.Fatalf("unexpected changed body: %#v", changed)
	}
}

func TestPostShouldShortlinkReturnsAskFlag(t *testing.T) {
	const secret = "postiz-secret"
	t.Setenv("DUB_TOKEN", "token")
	t.Setenv("DUB_SHORT_LINK_DOMAIN", "dub.sh")
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(&postRouteStore{}))
	body := bytes.NewBufferString(`{"messages":["Visit https://example.com"]}`)

	request := httptest.NewRequest(http.MethodPost, "/posts/should-shortlink", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var result posts.ShouldShortlinkResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !result.Ask {
		t.Fatalf("expected ask=true, got %#v", result)
	}
}

func TestPostSeparatePostsReturnsChunks(t *testing.T) {
	const secret = "postiz-secret"
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(&postRouteStore{}))
	body := bytes.NewBufferString(`{"content":"Alpha beta gamma delta","len":12}`)

	request := httptest.NewRequest(http.MethodPost, "/posts/separate-posts", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var result posts.SeparatePostsResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(result.Posts) < 2 {
		t.Fatalf("expected multiple chunks, got %#v", result)
	}
}

func TestPostFindSlotReturnsDate(t *testing.T) {
	const secret = "postiz-secret"
	handler := postRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), posts.NewService(&postRouteStore{}))

	request := httptest.NewRequest(http.MethodGet, "/posts/find-slot", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]string
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if _, err := time.Parse("2006-01-02T15:04:05", body["date"]); err != nil {
		t.Fatalf("unexpected find-slot body: %#v", body)
	}
}

func postRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *posts.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterPostRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func postRouteResolver(secret string, superAdmin bool) *account.ContextResolver {
	return account.NewContextResolver(account.ContextConfig{JWTSecret: secret}, &integrationRouteContextStore{
		usersByID: map[string]account.User{
			"user_1": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderLocal,
				Activated:    true,
				IsSuperAdmin: superAdmin,
			},
		},
		orgsByUserID: map[string][]account.Organization{
			"user_1": {
				{
					ID:     "org_1",
					Name:   "Acme",
					APIKey: "api-key",
					Users:  []account.OrganizationUser{{Role: "ADMIN", UserID: "user_1"}},
				},
			},
		},
	})
}

type postRouteStore struct {
	integrations            map[string]posts.Integration
	activeIntegrations      []posts.Integration
	activeIntegrationsOrgID string
	upserts                 []posts.UpsertPost
	upsertResults           []posts.PostRow
	calendarOrgID           string
	calendarQuery           posts.CalendarQuery
	calendarResult          []posts.PostRow
	listOrgID               string
	listQuery               posts.ListQuery
	listResult              posts.ListResult
	oldPostsOrgID           string
	oldPostsDate            string
	oldPostsResult          []posts.PostRow
	detailGroupOrgID        string
	detailGroup             string
	detailByGroup           map[string][]posts.PostRow
	detailIDOrgID           string
	detailID                string
	detailByID              map[string][]posts.PostRow
	publicPostID            string
	publicByID              map[string][]posts.PostRow
	errorPostIDs            []string
	errorsResult            []posts.PostError
	deleteOrgID             string
	deleteGroup             string
	deletedPostByGroup      map[string]*posts.DeletedPost
	changeDateOrgID         string
	changeDatePostID        string
	changeDateValue         time.Time
	changeDateAction        string
	changeDateResult        posts.PostRow
	updateReleaseOrgID      string
	updateReleasePostID     string
	updateReleaseID         string
	updateReleaseResult     posts.PostRow
	changeStatusOrgID       string
	changeStatusPostID      string
	changeStatusState       string
	changeStatusResult      posts.PostRow
	tags                    []posts.Tag
	tagsOrgID               string
	createTagOrgID          string
	createTagRequest        posts.TagRequest
	createTagResult         posts.Tag
	editTagOrgID            string
	editTagID               string
	editTagRequest          posts.TagRequest
	editTagResult           posts.Tag
	deleteTagOrgID          string
	deleteTagID             string
	deleteTagResult         posts.Tag
}

func (s *postRouteStore) IntegrationByID(_ context.Context, orgID string, integrationID string) (*posts.Integration, error) {
	integration, ok := s.integrations[integrationID]
	if !ok {
		return nil, nil
	}
	integration.OrganizationID = orgID
	return &integration, nil
}

func (s *postRouteStore) ActiveIntegrations(_ context.Context, orgID string) ([]posts.Integration, error) {
	s.activeIntegrationsOrgID = orgID
	if s.activeIntegrations != nil {
		return s.activeIntegrations, nil
	}
	rows := make([]posts.Integration, 0, len(s.integrations))
	for _, integration := range s.integrations {
		integration.OrganizationID = orgID
		rows = append(rows, integration)
	}
	return rows, nil
}

func (s *postRouteStore) UpsertPost(_ context.Context, req posts.UpsertPost) (posts.PostRow, error) {
	s.upserts = append(s.upserts, req)
	if len(s.upsertResults) == 0 {
		return posts.PostRow{ID: req.ID}, nil
	}
	result := s.upsertResults[0]
	s.upsertResults = s.upsertResults[1:]
	return result, nil
}

func (s *postRouteStore) CalendarPosts(_ context.Context, orgID string, query posts.CalendarQuery) ([]posts.PostRow, error) {
	s.calendarOrgID = orgID
	s.calendarQuery = query
	return s.calendarResult, nil
}

func (s *postRouteStore) ListPosts(_ context.Context, orgID string, query posts.ListQuery) (posts.ListResult, error) {
	s.listOrgID = orgID
	s.listQuery = query
	return s.listResult, nil
}

func (s *postRouteStore) OldPosts(_ context.Context, orgID string, date string) ([]posts.PostRow, error) {
	s.oldPostsOrgID = orgID
	s.oldPostsDate = date
	return s.oldPostsResult, nil
}

func (s *postRouteStore) PostsByGroup(_ context.Context, orgID string, group string) ([]posts.PostRow, error) {
	s.detailGroupOrgID = orgID
	s.detailGroup = group
	return s.detailByGroup[group], nil
}

func (s *postRouteStore) PostThreadByID(_ context.Context, orgID string, postID string) ([]posts.PostRow, error) {
	s.detailIDOrgID = orgID
	s.detailID = postID
	return s.detailByID[postID], nil
}

func (s *postRouteStore) PublicPostThreadByID(_ context.Context, postID string) ([]posts.PostRow, error) {
	s.publicPostID = postID
	return s.publicByID[postID], nil
}

func (s *postRouteStore) ErrorsByPostIDs(_ context.Context, postIDs []string) ([]posts.PostError, error) {
	s.errorPostIDs = append([]string{}, postIDs...)
	return s.errorsResult, nil
}

func (s *postRouteStore) DeletePostGroup(_ context.Context, orgID string, group string) (*posts.DeletedPost, error) {
	s.deleteOrgID = orgID
	s.deleteGroup = group
	return s.deletedPostByGroup[group], nil
}

func (s *postRouteStore) ChangePostDate(_ context.Context, orgID string, postID string, date time.Time, action string) (posts.PostRow, error) {
	s.changeDateOrgID = orgID
	s.changeDatePostID = postID
	s.changeDateValue = date
	s.changeDateAction = action
	return s.changeDateResult, nil
}

func (s *postRouteStore) UpdateReleaseID(_ context.Context, orgID string, postID string, releaseID string) (posts.PostRow, error) {
	s.updateReleaseOrgID = orgID
	s.updateReleasePostID = postID
	s.updateReleaseID = releaseID
	return s.updateReleaseResult, nil
}

func (s *postRouteStore) ChangePostStatus(_ context.Context, orgID string, postID string, state string) (posts.PostRow, error) {
	s.changeStatusOrgID = orgID
	s.changeStatusPostID = postID
	s.changeStatusState = state
	return s.changeStatusResult, nil
}

func (s *postRouteStore) Tags(_ context.Context, orgID string) ([]posts.Tag, error) {
	s.tagsOrgID = orgID
	return s.tags, nil
}

func (s *postRouteStore) CreateTag(_ context.Context, orgID string, req posts.TagRequest) (posts.Tag, error) {
	s.createTagOrgID = orgID
	s.createTagRequest = req
	return s.createTagResult, nil
}

func (s *postRouteStore) EditTag(_ context.Context, orgID string, id string, req posts.TagRequest) (posts.Tag, error) {
	s.editTagOrgID = orgID
	s.editTagID = id
	s.editTagRequest = req
	return s.editTagResult, nil
}

func (s *postRouteStore) DeleteTag(_ context.Context, orgID string, id string) (posts.Tag, error) {
	s.deleteTagOrgID = orgID
	s.deleteTagID = id
	return s.deleteTagResult, nil
}
