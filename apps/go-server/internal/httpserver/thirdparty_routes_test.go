package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/thirdparty"
)

func TestThirdPartyRoutesListSaveDeleteAndFallbackFunctions(t *testing.T) {
	const secret = "postiz-secret"
	store := &thirdPartyRouteStore{
		saved: []thirdparty.SavedIntegration{{ID: "third_1", Name: "HeyGen", Identifier: "heygen"}},
		integration: &thirdparty.Integration{
			ID:             "third_1",
			OrganizationID: "org_1",
			Identifier:     "reelfarm",
			Name:           "Reel.Farm",
			InternalID:     "internal_1",
			APIKey:         "encrypted",
		},
	}
	handler := thirdPartyRoutesTestHandler(config.Config{JWTSecret: secret}, thirdPartyRouteResolver(secret), thirdparty.NewService(store, secret))
	token := mustRouteJWT(t, secret, "user_1")

	providers := httptest.NewRequest(http.MethodGet, "/third-party/list", nil)
	providers.Header.Set("auth", token)
	providersResponse := httptest.NewRecorder()
	handler.ServeHTTP(providersResponse, providers)
	if providersResponse.Code != http.StatusOK {
		t.Fatalf("providers: expected status %d, got %d with body %q", http.StatusOK, providersResponse.Code, providersResponse.Body.String())
	}
	var providersBody []thirdparty.Provider
	if err := json.NewDecoder(providersResponse.Body).Decode(&providersBody); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(providersBody) != 2 || providersBody[0].Identifier != "heygen" {
		t.Fatalf("unexpected providers: %#v", providersBody)
	}

	list := httptest.NewRequest(http.MethodGet, "/third-party", nil)
	list.Header.Set("auth", token)
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list: expected status %d, got %d with body %q", http.StatusOK, listResponse.Code, listResponse.Body.String())
	}
	var listBody []thirdparty.SavedIntegration
	if err := json.NewDecoder(listResponse.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listBody) != 1 || listBody[0].Title != "HeyGen" || listBody[0].Position != "media" {
		t.Fatalf("unexpected saved list: %#v", listBody)
	}

	add := httptest.NewRequest(http.MethodPost, "/third-party/reelfarm", bytes.NewBufferString(`{"api":"secret-api-key"}`))
	add.Header.Set("auth", token)
	addResponse := httptest.NewRecorder()
	handler.ServeHTTP(addResponse, add)
	if addResponse.Code != http.StatusOK {
		t.Fatalf("add: expected status %d, got %d with body %q", http.StatusOK, addResponse.Code, addResponse.Body.String())
	}
	if store.savedRecord.Identifier != "reelfarm" || store.savedRecord.Name != "Reel.Farm" {
		t.Fatalf("unexpected save record: %#v", store.savedRecord)
	}

	listMedia := httptest.NewRequest(http.MethodPost, "/third-party/function/third_1/listMedia", bytes.NewBufferString(`{"page":1}`))
	listMedia.Header.Set("auth", token)
	listMediaResponse := httptest.NewRecorder()
	handler.ServeHTTP(listMediaResponse, listMedia)
	if listMediaResponse.Code != http.StatusOK {
		t.Fatalf("list media: expected status %d, got %d with body %q", http.StatusOK, listMediaResponse.Code, listMediaResponse.Body.String())
	}
	var listMediaBody thirdparty.FunctionResponse
	if err := json.NewDecoder(listMediaResponse.Body).Decode(&listMediaBody); err != nil {
		t.Fatalf("decode list media: %v", err)
	}
	if listMediaBody.Pages != 1 || len(listMediaBody.Results) != 0 {
		t.Fatalf("unexpected list media body: %#v", listMediaBody)
	}

	importMedia := httptest.NewRequest(http.MethodPost, "/third-party/third_1/import", bytes.NewBufferString(`{"items":[{"url":"https://example.com/video.mp4","name":"Video"}]}`))
	importMedia.Header.Set("auth", token)
	importMediaResponse := httptest.NewRecorder()
	handler.ServeHTTP(importMediaResponse, importMedia)
	if importMediaResponse.Code != http.StatusOK {
		t.Fatalf("import: expected status %d, got %d with body %q", http.StatusOK, importMediaResponse.Code, importMediaResponse.Body.String())
	}
	if importMediaResponse.Body.String() != "[]\n" {
		t.Fatalf("unexpected import body %q", importMediaResponse.Body.String())
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/third-party/third_1", nil)
	deleteRequest.Header.Set("auth", token)
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteRequest)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete: expected status %d, got %d with body %q", http.StatusOK, deleteResponse.Code, deleteResponse.Body.String())
	}
	if store.deletedID != "third_1" {
		t.Fatalf("unexpected deleted id %q", store.deletedID)
	}
}

func TestThirdPartyRoutesRejectInvalidProvider(t *testing.T) {
	const secret = "postiz-secret"
	handler := thirdPartyRoutesTestHandler(config.Config{JWTSecret: secret}, thirdPartyRouteResolver(secret), thirdparty.NewService(&thirdPartyRouteStore{}, secret))

	request := httptest.NewRequest(http.MethodPost, "/third-party/unknown", bytes.NewBufferString(`{"api":"secret"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusBadRequest, response.Code, response.Body.String())
	}
}

func thirdPartyRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *thirdparty.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterThirdPartyRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func thirdPartyRouteResolver(secret string) *account.ContextResolver {
	return account.NewContextResolver(account.ContextConfig{JWTSecret: secret}, &integrationRouteContextStore{
		usersByID: map[string]account.User{
			"user_1": {
				ID:           "user_1",
				Email:        "user@example.com",
				ProviderName: account.ProviderLocal,
				Activated:    true,
			},
		},
		orgsByUserID: map[string][]account.Organization{
			"user_1": {
				{ID: "org_1", Name: "Acme", APIKey: "api-key", Users: []account.OrganizationUser{{Role: "ADMIN", UserID: "user_1"}}},
			},
		},
	})
}

type thirdPartyRouteStore struct {
	saved       []thirdparty.SavedIntegration
	integration *thirdparty.Integration
	savedRecord thirdparty.SaveRecord
	deletedID   string
}

func (s *thirdPartyRouteStore) ListSaved(_ context.Context, _ string) ([]thirdparty.SavedIntegration, error) {
	return s.saved, nil
}

func (s *thirdPartyRouteStore) GetByID(_ context.Context, _ string, _ string) (*thirdparty.Integration, error) {
	return s.integration, nil
}

func (s *thirdPartyRouteStore) Save(_ context.Context, _ string, req thirdparty.SaveRecord) (thirdparty.Integration, error) {
	s.savedRecord = req
	return thirdparty.Integration{ID: "third_new", Identifier: req.Identifier, Name: req.Name}, nil
}

func (s *thirdPartyRouteStore) Delete(_ context.Context, _ string, id string) (thirdparty.Integration, error) {
	s.deletedID = id
	deletedAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	return thirdparty.Integration{ID: id, DeletedAt: &deletedAt}, nil
}
