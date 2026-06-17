package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/admin"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

func TestAdminRoutesErrorsPlatformsAndStats(t *testing.T) {
	const secret = "postiz-secret"
	store := &adminRouteStore{
		errors: admin.ErrorsResponse{
			Items: []admin.ErrorRow{{ID: "err_1", Platform: "mock", Message: "Unknown Error"}},
			Total: 1,
			Page:  2,
			Limit: 10,
		},
		platforms: []string{"mock"},
		stats: admin.StatsResponse{
			From:      "2026-06-01T00:00:00.000Z",
			To:        "2026-06-17T23:59:59.999Z",
			Errors:    admin.StatsBlock{Total: 1, PerSocial: []admin.PerSocial{{Provider: "mock", Count: 1}}},
			Posts:     admin.StatsBlock{Total: 2},
			Connected: admin.StatsBlock{Total: 3},
		},
	}
	handler := adminRoutesTestHandler(config.Config{JWTSecret: secret}, adminRouteResolver(secret, true), admin.NewService(store))
	token := mustRouteJWT(t, secret, "user_1")

	errorsRequest := httptest.NewRequest(http.MethodGet, "/admin/errors?page=2&limit=10&platform=mock&email=user@example.com&unknownFirst=true", nil)
	errorsRequest.Header.Set("auth", token)
	errorsResponse := httptest.NewRecorder()
	handler.ServeHTTP(errorsResponse, errorsRequest)
	if errorsResponse.Code != http.StatusOK {
		t.Fatalf("errors: expected status %d, got %d with body %q", http.StatusOK, errorsResponse.Code, errorsResponse.Body.String())
	}
	if store.errorsParams.Page != 2 || store.errorsParams.Limit != 10 || store.errorsParams.Platform != "mock" || !store.errorsParams.UnknownFirst {
		t.Fatalf("unexpected errors params: %#v", store.errorsParams)
	}

	platformsRequest := httptest.NewRequest(http.MethodGet, "/admin/errors/platforms", nil)
	platformsRequest.Header.Set("auth", token)
	platformsResponse := httptest.NewRecorder()
	handler.ServeHTTP(platformsResponse, platformsRequest)
	if platformsResponse.Code != http.StatusOK {
		t.Fatalf("platforms: expected status %d, got %d with body %q", http.StatusOK, platformsResponse.Code, platformsResponse.Body.String())
	}
	var platforms []string
	if err := json.NewDecoder(platformsResponse.Body).Decode(&platforms); err != nil {
		t.Fatalf("decode platforms: %v", err)
	}
	if len(platforms) != 1 || platforms[0] != "mock" {
		t.Fatalf("unexpected platforms: %#v", platforms)
	}

	statsRequest := httptest.NewRequest(http.MethodGet, "/admin/stats?from=2026-06-01&to=2026-06-17&unknownOnly=1", nil)
	statsRequest.Header.Set("auth", token)
	statsResponse := httptest.NewRecorder()
	handler.ServeHTTP(statsResponse, statsRequest)
	if statsResponse.Code != http.StatusOK {
		t.Fatalf("stats: expected status %d, got %d with body %q", http.StatusOK, statsResponse.Code, statsResponse.Body.String())
	}
	if !store.statsParams.UnknownOnly || store.statsParams.From != time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) || store.statsParams.To != time.Date(2026, 6, 17, 23, 59, 59, int(time.Second-time.Nanosecond), time.UTC) {
		t.Fatalf("unexpected stats params: %#v", store.statsParams)
	}
}

func TestAdminRoutesRejectRegularUsers(t *testing.T) {
	const secret = "postiz-secret"
	handler := adminRoutesTestHandler(config.Config{JWTSecret: secret}, adminRouteResolver(secret, false), admin.NewService(&adminRouteStore{}))

	request := httptest.NewRequest(http.MethodGet, "/admin/errors", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
}

func adminRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *admin.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterAdminRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func adminRouteResolver(secret string, superAdmin bool) *account.ContextResolver {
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
				{ID: "org_1", Name: "Acme", APIKey: "api-key", Users: []account.OrganizationUser{{Role: "ADMIN", UserID: "user_1"}}},
			},
		},
	})
}

type adminRouteStore struct {
	errors       admin.ErrorsResponse
	errorsParams admin.ListErrorsParams
	platforms    []string
	stats        admin.StatsResponse
	statsParams  admin.StatsParams
}

func (s *adminRouteStore) ListErrors(_ context.Context, params admin.ListErrorsParams) (admin.ErrorsResponse, error) {
	s.errorsParams = params
	return s.errors, nil
}

func (s *adminRouteStore) ListPlatforms(_ context.Context) ([]string, error) {
	return s.platforms, nil
}

func (s *adminRouteStore) Stats(_ context.Context, params admin.StatsParams) (admin.StatsResponse, error) {
	s.statsParams = params
	return s.stats, nil
}
