package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/analytics"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/integration"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/media"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/notifications"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

func TestPublicAPIRoutesRequireAuthorizationHeader(t *testing.T) {
	handler := publicAPITestHandler(
		publicAPIRouteResolver(),
		integration.NewService(&integrationRouteStore{}),
		posts.NewService(&postRouteStore{}),
		media.NewService(&mediaRouteStore{}, t.TempDir(), "", ""),
		analytics.NewService(&analyticsRouteStore{}),
	)

	request := httptest.NewRequest(http.MethodGet, "/public/v1/is-connected", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, response.Code)
	}
	if strings.TrimSpace(response.Body.String()) != `{"msg":"No API Key found"}` {
		t.Fatalf("unexpected missing api key body: %q", response.Body.String())
	}
}

func TestPublicAPIIntegrationAndGroupListsUsePublicOrganization(t *testing.T) {
	customer := integration.Customer{ID: "customer_1", Name: "Acme"}
	store := &integrationRouteStore{
		customersResult: []integration.Customer{customer},
		listResult: []integration.Integration{
			{
				ID:                 "integration_1",
				InternalID:         "mock-account",
				OrganizationID:     "org_public",
				Name:               "Mock Channel",
				ProviderIdentifier: integration.ProviderMock,
				Type:               "social",
				Profile:            "mock.profile",
				PostingTimes:       `[]`,
				Customer:           &customer,
			},
		},
	}
	handler := publicAPITestHandler(
		publicAPIRouteResolver(),
		integration.NewService(store),
		posts.NewService(&postRouteStore{}),
		media.NewService(&mediaRouteStore{}, t.TempDir(), "", ""),
		analytics.NewService(&analyticsRouteStore{}),
	)

	groups := httptest.NewRequest(http.MethodGet, "/public/v1/groups", nil)
	groups.Header.Set("Authorization", "api_key")
	groupsResponse := httptest.NewRecorder()
	handler.ServeHTTP(groupsResponse, groups)
	if groupsResponse.Code != http.StatusOK {
		t.Fatalf("groups: expected status %d, got %d with body %q", http.StatusOK, groupsResponse.Code, groupsResponse.Body.String())
	}
	if store.customersOrgID != "org_public" {
		t.Fatalf("expected groups for org_public, got %q", store.customersOrgID)
	}
	var groupsBody []map[string]string
	if err := json.NewDecoder(groupsResponse.Body).Decode(&groupsBody); err != nil {
		t.Fatalf("decode groups: %v", err)
	}
	if len(groupsBody) != 1 || groupsBody[0]["id"] != "customer_1" {
		t.Fatalf("unexpected groups body: %#v", groupsBody)
	}

	list := httptest.NewRequest(http.MethodGet, "/public/v1/integrations?group=customer_1", nil)
	list.Header.Set("Authorization", "api_key")
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("integrations: expected status %d, got %d with body %q", http.StatusOK, listResponse.Code, listResponse.Body.String())
	}
	if store.listOrgID != "org_public" {
		t.Fatalf("expected integrations for org_public, got %q", store.listOrgID)
	}
	var integrationsBody []publicIntegrationItem
	if err := json.NewDecoder(listResponse.Body).Decode(&integrationsBody); err != nil {
		t.Fatalf("decode integrations: %v", err)
	}
	if len(integrationsBody) != 1 || integrationsBody[0].Identifier != integration.ProviderMock || integrationsBody[0].Profile != "mock.profile" {
		t.Fatalf("unexpected integrations body: %#v", integrationsBody)
	}

	deleteIntegration := httptest.NewRequest(http.MethodDelete, "/public/v1/integrations/integration_1", nil)
	deleteIntegration.Header.Set("Authorization", "api_key")
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteIntegration)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete integration: expected status %d, got %d with body %q", http.StatusOK, deleteResponse.Code, deleteResponse.Body.String())
	}
	if store.deleteOrgID != "org_public" || store.deleteIntegrationID != "integration_1" {
		t.Fatalf("unexpected public integration delete flow: %#v", store)
	}
}

func TestPublicAPISocialAuthURLReturnsMockCallback(t *testing.T) {
	handler := publicAPITestHandler(
		publicAPIRouteResolver(),
		integration.NewService(&integrationRouteStore{}),
		posts.NewService(&postRouteStore{}),
		media.NewService(&mediaRouteStore{}, t.TempDir(), "", ""),
		analytics.NewService(&analyticsRouteStore{}),
	)

	request := httptest.NewRequest(http.MethodGet, "/public/v1/social/mock?refresh=integration_1", nil)
	request.Header.Set("Authorization", "api_key")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body integration.SocialAuthURLResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	parsed, err := url.Parse(body.URL)
	if err != nil {
		t.Fatalf("parse returned url: %v", err)
	}
	if parsed.Path != "/integrations/social/mock" || parsed.Query().Get("state") == "" || parsed.Query().Get("refresh") != "integration_1" {
		t.Fatalf("unexpected returned url: %q", body.URL)
	}
	claims, err := authcompat.VerifyJWT(parsed.Query().Get("state"), "")
	if err != nil {
		t.Fatalf("verify returned state: %v", err)
	}
	if routeStringClaim(claims, "organizationId") != "org_public" || routeStringClaim(claims, "provider") != integration.ProviderMock {
		t.Fatalf("unexpected public state claims: %#v", claims)
	}

	unsupported := httptest.NewRequest(http.MethodGet, "/public/v1/social/unknown", nil)
	unsupported.Header.Set("Authorization", "api_key")
	unsupportedResponse := httptest.NewRecorder()
	handler.ServeHTTP(unsupportedResponse, unsupported)
	if unsupportedResponse.Code != http.StatusBadRequest {
		t.Fatalf("unsupported: expected status %d, got %d with body %q", http.StatusBadRequest, unsupportedResponse.Code, unsupportedResponse.Body.String())
	}
	if strings.TrimSpace(unsupportedResponse.Body.String()) != `{"msg":"Integration not allowed"}` {
		t.Fatalf("unexpected unsupported body: %q", unsupportedResponse.Body.String())
	}
}

func TestPublicAPIIntegrationSettingsUsePublicOrganization(t *testing.T) {
	store := &integrationRouteStore{
		integrationByIDResult: &integration.Integration{
			ID:                 "integration_1",
			OrganizationID:     "org_public",
			ProviderIdentifier: integration.ProviderMock,
		},
	}
	handler := publicAPITestHandler(
		publicAPIRouteResolver(),
		integration.NewService(store),
		posts.NewService(&postRouteStore{}),
		media.NewService(&mediaRouteStore{}, t.TempDir(), "", ""),
		analytics.NewService(&analyticsRouteStore{}),
	)

	request := httptest.NewRequest(http.MethodGet, "/public/v1/integration-settings/integration_1", nil)
	request.Header.Set("Authorization", "api_key")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.integrationByIDOrgID != "org_public" || store.integrationByIDID != "integration_1" {
		t.Fatalf("unexpected integration settings lookup: %#v", store)
	}
	var body integration.PublicSettingsResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode integration settings: %v", err)
	}
	if body.Output.MaxLength != integration.MockMaxLength || body.Output.Settings != "No additional settings required" || len(body.Output.Tools) != 0 {
		t.Fatalf("unexpected integration settings body: %#v", body)
	}
}

func TestPublicAPIIntegrationSettingsReturnsNotFound(t *testing.T) {
	handler := publicAPITestHandler(
		publicAPIRouteResolver(),
		integration.NewService(&integrationRouteStore{}),
		posts.NewService(&postRouteStore{}),
		media.NewService(&mediaRouteStore{}, t.TempDir(), "", ""),
		analytics.NewService(&analyticsRouteStore{}),
	)

	request := httptest.NewRequest(http.MethodGet, "/public/v1/integration-settings/missing", nil)
	request.Header.Set("Authorization", "api_key")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusNotFound, response.Code, response.Body.String())
	}
	if strings.TrimSpace(response.Body.String()) != `{"msg":"Integration not found"}` {
		t.Fatalf("unexpected missing integration body: %q", response.Body.String())
	}
}

func TestPublicAPIIntegrationTriggerReturnsToolNotFoundForMock(t *testing.T) {
	store := &integrationRouteStore{
		integrationByIDResult: &integration.Integration{
			ID:                 "integration_1",
			OrganizationID:     "org_public",
			ProviderIdentifier: integration.ProviderMock,
		},
	}
	handler := publicAPITestHandler(
		publicAPIRouteResolver(),
		integration.NewService(store),
		posts.NewService(&postRouteStore{}),
		media.NewService(&mediaRouteStore{}, t.TempDir(), "", ""),
		analytics.NewService(&analyticsRouteStore{}),
	)

	request := httptest.NewRequest(http.MethodPost, "/public/v1/integration-trigger/integration_1", bytes.NewBufferString(`{"methodName":"missingTool","data":{}}`))
	request.Header.Set("Authorization", "api_key")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusNotFound, response.Code, response.Body.String())
	}
	if store.integrationByIDOrgID != "org_public" || store.integrationByIDID != "integration_1" {
		t.Fatalf("unexpected integration trigger lookup: %#v", store)
	}
	if strings.TrimSpace(response.Body.String()) != `{"msg":"Tool not found"}` {
		t.Fatalf("unexpected trigger body: %q", response.Body.String())
	}
}

func TestPublicAPIIntegrationTriggerReturnsMissingIntegration(t *testing.T) {
	handler := publicAPITestHandler(
		publicAPIRouteResolver(),
		integration.NewService(&integrationRouteStore{}),
		posts.NewService(&postRouteStore{}),
		media.NewService(&mediaRouteStore{}, t.TempDir(), "", ""),
		analytics.NewService(&analyticsRouteStore{}),
	)

	request := httptest.NewRequest(http.MethodPost, "/public/v1/integration-trigger/missing", bytes.NewBufferString(`{"methodName":"missingTool","data":{}}`))
	request.Header.Set("Authorization", "api_key")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusNotFound, response.Code, response.Body.String())
	}
	if strings.TrimSpace(response.Body.String()) != `{"msg":"Integration not found"}` {
		t.Fatalf("unexpected trigger body: %q", response.Body.String())
	}
}

func TestPublicAPIPostCreateAndDeleteUsePublicOrganization(t *testing.T) {
	store := &postRouteStore{
		integrations: map[string]posts.Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: integration.ProviderMock,
				Name:               "Mock Channel",
			},
		},
		upsertResults: []posts.PostRow{{ID: "post_1"}},
		detailByID: map[string][]posts.PostRow{
			"post_1": {
				{
					ID:          "post_1",
					Content:     "Hello",
					PublishDate: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
					State:       posts.StateDraft,
					Group:       "group_1",
					Integration: posts.Integration{ID: "integration_1", ProviderIdentifier: integration.ProviderMock, Name: "Mock Channel"},
					Tags:        []any{},
				},
			},
		},
		deletedPostByGroup: map[string]*posts.DeletedPost{
			"group_1": {ID: "post_1"},
		},
		changeStatusResult: posts.PostRow{
			ID:    "post_1",
			State: posts.StateQueue,
			Integration: posts.Integration{
				ProviderIdentifier: integration.ProviderMock,
			},
		},
	}
	handler := publicAPITestHandler(
		publicAPIRouteResolver(),
		integration.NewService(&integrationRouteStore{}),
		posts.NewService(store),
		media.NewService(&mediaRouteStore{}, t.TempDir(), "", ""),
		analytics.NewService(&analyticsRouteStore{}),
	)

	createBody := bytes.NewBufferString(`{"type":"draft","date":"2026-06-17T10:00:00","posts":[{"integration":{"id":"integration_1"},"settings":{},"value":[{"content":"Hello","image":[]}]}]}`)
	create := httptest.NewRequest(http.MethodPost, "/public/v1/posts", createBody)
	create.Header.Set("Authorization", "api_key")
	createResponse := httptest.NewRecorder()
	handler.ServeHTTP(createResponse, create)
	if createResponse.Code != http.StatusOK {
		t.Fatalf("create: expected status %d, got %d with body %q", http.StatusOK, createResponse.Code, createResponse.Body.String())
	}
	if len(store.upserts) != 1 || store.upserts[0].OrganizationID != "org_public" || store.upserts[0].CreationMethod != "API" {
		t.Fatalf("unexpected public post upsert: %#v", store.upserts)
	}
	var created []posts.CreatePostResult
	if err := json.NewDecoder(createResponse.Body).Decode(&created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if len(created) != 1 || created[0].PostID != "post_1" {
		t.Fatalf("unexpected create body: %#v", created)
	}

	statusRequest := httptest.NewRequest(http.MethodPut, "/public/v1/posts/post_1/status", bytes.NewBufferString(`{"status":"schedule"}`))
	statusRequest.Header.Set("Authorization", "api_key")
	statusResponse := httptest.NewRecorder()
	handler.ServeHTTP(statusResponse, statusRequest)
	if statusResponse.Code != http.StatusOK {
		t.Fatalf("status: expected status %d, got %d with body %q", http.StatusOK, statusResponse.Code, statusResponse.Body.String())
	}
	if store.changeStatusOrgID != "org_public" || store.changeStatusPostID != "post_1" || store.changeStatusState != posts.StateQueue {
		t.Fatalf("unexpected public status flow: %#v", store)
	}
	var statusBody posts.PostStatusResponse
	if err := json.NewDecoder(statusResponse.Body).Decode(&statusBody); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if statusBody.ID != "post_1" || statusBody.State != posts.StateQueue {
		t.Fatalf("unexpected status body: %#v", statusBody)
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/public/v1/posts/post_1", nil)
	deleteRequest.Header.Set("Authorization", "api_key")
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteRequest)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete: expected status %d, got %d with body %q", http.StatusOK, deleteResponse.Code, deleteResponse.Body.String())
	}
	if store.detailIDOrgID != "org_public" || store.deleteOrgID != "org_public" || store.deleteGroup != "group_1" {
		t.Fatalf("unexpected public delete flow: %#v", store)
	}
}

func TestPublicAPIUploadSavesMultipartFileForPublicOrganization(t *testing.T) {
	store := &mediaRouteStore{}
	handler := publicAPITestHandler(
		publicAPIRouteResolver(),
		integration.NewService(&integrationRouteStore{}),
		posts.NewService(&postRouteStore{}),
		media.NewService(store, t.TempDir(), "http://frontend.local", ""),
		analytics.NewService(&analyticsRouteStore{}),
	)
	body, contentType := mediaMultipartBody(t, "file", "photo.png", tinyRoutePNG(), nil)

	request := httptest.NewRequest(http.MethodPost, "/public/v1/upload", body)
	request.Header.Set("Authorization", "api_key")
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.savedOrgID != "org_public" || store.savedOriginalName != "photo.png" || !strings.HasPrefix(store.savedPath, "http://frontend.local/uploads/") {
		t.Fatalf("unexpected public upload save: %#v", store)
	}
}

func TestPublicAPIUploadFromURLRejectsPrivateURL(t *testing.T) {
	handler := publicAPITestHandler(
		publicAPIRouteResolver(),
		integration.NewService(&integrationRouteStore{}),
		posts.NewService(&postRouteStore{}),
		media.NewService(&mediaRouteStore{}, t.TempDir(), "http://frontend.local", ""),
		analytics.NewService(&analyticsRouteStore{}),
	)

	request := httptest.NewRequest(http.MethodPost, "/public/v1/upload-from-url", bytes.NewBufferString(`{"url":"https://127.0.0.1/photo.png"}`))
	request.Header.Set("Authorization", "api_key")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
}

func TestPublicAPINotificationsUsePublicOrganization(t *testing.T) {
	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &publicAPINotificationStore{
		result: notifications.PaginatedResponse{
			Notifications: []notifications.PublicNotification{{
				ID:        "notification_1",
				Content:   "Published",
				CreatedAt: createdAt,
			}},
			Total:   1,
			Page:    1,
			Limit:   100,
			HasMore: false,
		},
	}
	handler := publicAPITestHandler(
		publicAPIRouteResolver(),
		integration.NewService(&integrationRouteStore{}),
		posts.NewService(&postRouteStore{}),
		media.NewService(&mediaRouteStore{}, t.TempDir(), "", ""),
		analytics.NewService(&analyticsRouteStore{}),
		notifications.NewService(store),
	)

	request := httptest.NewRequest(http.MethodGet, "/public/v1/notifications?page=1", nil)
	request.Header.Set("Authorization", "api_key")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.orgID != "org_public" || store.page != 1 || store.limit != 100 || store.updateUserID != "" {
		t.Fatalf("unexpected notification store state: %#v", store)
	}
	var body notifications.PaginatedResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Total != 1 || len(body.Notifications) != 1 || body.Notifications[0].ID != "notification_1" {
		t.Fatalf("unexpected notifications body: %#v", body)
	}
}

func publicAPITestHandler(resolver *account.ContextResolver, integrationService *integration.Service, postService *posts.Service, mediaService *media.Service, analyticsService *analytics.Service, notificationService ...*notifications.Service) http.Handler {
	mux := http.NewServeMux()
	notificationsSvc := notifications.NewService(&publicAPINotificationStore{})
	if len(notificationService) > 0 {
		notificationsSvc = notificationService[0]
	}
	RegisterPublicAPIRoutes(mux, config.Config{}, resolver, integrationService, postService, mediaService, analyticsService, notificationsSvc)
	return withCommonHeaders(WithPostizCORS(config.Config{}, mux))
}

func publicAPIRouteResolver() *account.ContextResolver {
	return account.NewContextResolver(account.ContextConfig{JWTSecret: "postiz-secret"}, &publicAPIContextStore{
		orgsByAPIKey: map[string]account.Organization{
			"api_key": {ID: "org_public", Name: "Public Org", APIKey: "api_key", Users: []account.OrganizationUser{{Role: "SUPERADMIN"}}},
		},
		orgsByOAuthToken: map[string]account.Organization{
			"pos_token": {ID: "org_oauth", Name: "OAuth Org", APIKey: "api_key", Users: []account.OrganizationUser{{Role: "SUPERADMIN"}}},
		},
	})
}

type publicAPIContextStore struct {
	orgsByAPIKey     map[string]account.Organization
	orgsByOAuthToken map[string]account.Organization
}

func (s *publicAPIContextStore) UserByID(_ context.Context, _ string) (*account.User, error) {
	return nil, nil
}

func (s *publicAPIContextStore) OrganizationsByUserID(_ context.Context, _ string) ([]account.Organization, error) {
	return nil, nil
}

func (s *publicAPIContextStore) UpdateOrganizationAPIKey(_ context.Context, _ string) (string, error) {
	return "", nil
}

func (s *publicAPIContextStore) OrganizationByAPIKey(_ context.Context, apiKey string) (*account.Organization, error) {
	org, ok := s.orgsByAPIKey[apiKey]
	if !ok {
		return nil, nil
	}
	return &org, nil
}

func (s *publicAPIContextStore) OrganizationByOAuthToken(_ context.Context, token string) (*account.Organization, error) {
	org, ok := s.orgsByOAuthToken[token]
	if !ok {
		return nil, nil
	}
	return &org, nil
}

type publicAPINotificationStore struct {
	result       notifications.PaginatedResponse
	orgID        string
	page         int
	limit        int
	updateUserID string
}

func (s *publicAPINotificationStore) LastRead(_ context.Context, _ string) (time.Time, error) {
	return time.Time{}, nil
}

func (s *publicAPINotificationStore) CountSince(_ context.Context, _ string, _ time.Time) (int, error) {
	return 0, nil
}

func (s *publicAPINotificationStore) ListRecent(_ context.Context, _ string, _ int) ([]notifications.Notification, error) {
	return nil, nil
}

func (s *publicAPINotificationStore) ListPaginated(_ context.Context, orgID string, page int, limit int) (notifications.PaginatedResponse, error) {
	s.orgID = orgID
	s.page = page
	s.limit = limit
	if s.result.Notifications == nil {
		return notifications.PaginatedResponse{Notifications: []notifications.PublicNotification{}, Page: page, Limit: limit}, nil
	}
	return s.result, nil
}

func (s *publicAPINotificationStore) UpdateLastRead(_ context.Context, userID string, _ time.Time) error {
	s.updateUserID = userID
	return nil
}
