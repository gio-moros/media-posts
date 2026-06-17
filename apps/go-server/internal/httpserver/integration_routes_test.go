package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/integration"
)

func TestIntegrationProvidersReturnsMockProviderCatalogue(t *testing.T) {
	handler := integrationRoutesTestHandler(config.Config{}, nil, integration.NewService(nil))

	request := httptest.NewRequest(http.MethodGet, "/integrations", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}

	var body integration.ProvidersResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body.Social) == 0 {
		t.Fatalf("expected at least one social provider, got %#v", body)
	}
	if body.Social[0].Identifier != integration.ProviderMock || body.Social[0].Editor != "normal" {
		t.Fatalf("unexpected provider body: %#v", body)
	}
}

func TestIntegrationListReturnsAuthenticatedOrganizationChannels(t *testing.T) {
	const secret = "postiz-secret"
	token := mustRouteJWT(t, secret, "user_1")
	store := &integrationRouteStore{
		listResult: []integration.Integration{
			{
				ID:                 "integration_1",
				InternalID:         "mock-account",
				OrganizationID:     "org_1",
				Name:               "Mock Channel",
				ProviderIdentifier: integration.ProviderMock,
				Type:               "social",
				Profile:            "mock.profile",
				PostingTimes:       `[{"time":120}]`,
			},
		},
	}
	handler := integrationRoutesTestHandler(
		config.Config{JWTSecret: secret},
		integrationRouteResolver(secret),
		integration.NewService(store),
	)

	request := httptest.NewRequest(http.MethodGet, "/integrations/list", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.listOrgID != "org_1" {
		t.Fatalf("expected list for org_1, got %q", store.listOrgID)
	}

	var body integration.ConnectedResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body.Integrations) != 1 {
		t.Fatalf("expected one integration, got %#v", body)
	}
	if body.Integrations[0].Identifier != integration.ProviderMock || body.Integrations[0].Picture != "/no-picture.jpg" {
		t.Fatalf("unexpected integration body: %#v", body.Integrations[0])
	}
}

func TestIntegrationListReturnsUnauthorizedWithoutAuth(t *testing.T) {
	handler := integrationRoutesTestHandler(
		config.Config{JWTSecret: "postiz-secret"},
		integrationRouteResolver("postiz-secret"),
		integration.NewService(&integrationRouteStore{}),
	)

	request := httptest.NewRequest(http.MethodGet, "/integrations/list", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, response.Code)
	}
	if response.Header().Get("logout") != "true" {
		t.Fatal("expected logout=true header when auth context is forbidden")
	}
}

func TestIntegrationSocialConnectMockCreatesSafeIntegrationResponse(t *testing.T) {
	const secret = "postiz-secret"
	token := mustRouteJWT(t, secret, "user_1")
	store := &integrationRouteStore{
		upsertResult: integration.Integration{
			ID:                 "integration_1",
			InternalID:         "mock-account",
			OrganizationID:     "org_1",
			Name:               "Mock Channel",
			ProviderIdentifier: integration.ProviderMock,
			Type:               "social",
			Token:              "mock-token",
			Profile:            "mock.profile",
			PostingTimes:       `[{"time":500},{"time":790},{"time":1080}]`,
			AdditionalSettings: "[]",
		},
	}
	handler := integrationRoutesTestHandler(
		config.Config{JWTSecret: secret},
		integrationRouteResolver(secret),
		integration.NewService(store),
	)
	body := bytes.NewBufferString(`{"name":"  Mock Channel  ","internalId":"mock-account","username":"mock.profile","timezone":60}`)

	request := httptest.NewRequest(http.MethodPost, "/integrations/social-connect/mock", body)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.upsert.OrganizationID != "org_1" || store.upsert.InternalID != "mock-account" {
		t.Fatalf("unexpected upsert request: %#v", store.upsert)
	}

	var responseBody map[string]any
	if err := json.NewDecoder(response.Body).Decode(&responseBody); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if responseBody["id"] != "integration_1" || responseBody["providerIdentifier"] != integration.ProviderMock {
		t.Fatalf("unexpected connect response: %#v", responseBody)
	}
	if _, ok := responseBody["token"]; ok {
		t.Fatalf("connect response leaked token: %#v", responseBody)
	}
	if _, ok := responseBody["refreshToken"]; ok {
		t.Fatalf("connect response leaked refreshToken: %#v", responseBody)
	}
	if onboarding, ok := responseBody["onboarding"].(bool); !ok || onboarding {
		t.Fatalf("expected onboarding=false, got %#v", responseBody["onboarding"])
	}
	if pages, ok := responseBody["pages"].([]any); !ok || len(pages) != 0 {
		t.Fatalf("expected empty pages array, got %#v", responseBody["pages"])
	}
}

func TestIntegrationNoAuthCompatibilityRoutesExposeAdapterGaps(t *testing.T) {
	const secret = "postiz-secret"
	handler := integrationRoutesTestHandler(
		config.Config{JWTSecret: secret},
		integrationRouteResolver(secret),
		integration.NewService(&integrationRouteStore{}),
	)

	callback := httptest.NewRequest(http.MethodPost, "/integrations/social-connect/mock", bytes.NewBufferString(`{"state":"state_1","code":"code"}`))
	callbackResponse := httptest.NewRecorder()
	handler.ServeHTTP(callbackResponse, callback)
	if callbackResponse.Code != http.StatusNotImplemented {
		t.Fatalf("callback: expected status %d, got %d with body %q", http.StatusNotImplemented, callbackResponse.Code, callbackResponse.Body.String())
	}

	missingState := httptest.NewRequest(http.MethodPost, "/integrations/public/provider/integration_1/connect", bytes.NewBufferString(`{}`))
	missingStateResponse := httptest.NewRecorder()
	handler.ServeHTTP(missingStateResponse, missingState)
	if missingStateResponse.Code != http.StatusBadRequest {
		t.Fatalf("missing state: expected status %d, got %d with body %q", http.StatusBadRequest, missingStateResponse.Code, missingStateResponse.Body.String())
	}

	providerConnect := httptest.NewRequest(http.MethodPost, "/integrations/public/provider/integration_1/connect", bytes.NewBufferString(`{"state":"state_1"}`))
	providerConnectResponse := httptest.NewRecorder()
	handler.ServeHTTP(providerConnectResponse, providerConnect)
	if providerConnectResponse.Code != http.StatusNotImplemented {
		t.Fatalf("provider connect: expected status %d, got %d with body %q", http.StatusNotImplemented, providerConnectResponse.Code, providerConnectResponse.Body.String())
	}
}

func TestIntegrationExtensionRefreshValidatesJWTCompatibilityToken(t *testing.T) {
	const secret = "postiz-secret"
	handler := integrationRoutesTestHandler(
		config.Config{JWTSecret: secret},
		integrationRouteResolver(secret),
		integration.NewService(&integrationRouteStore{}),
	)

	invalid := httptest.NewRequest(http.MethodPost, "/integrations/extension-refresh", bytes.NewBufferString(`{"jwt":"bad-token","cookies":"e30="}`))
	invalidResponse := httptest.NewRecorder()
	handler.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnauthorized {
		t.Fatalf("invalid: expected status %d, got %d with body %q", http.StatusUnauthorized, invalidResponse.Code, invalidResponse.Body.String())
	}

	token, err := authcompat.SignJWT(map[string]any{
		"integrationId":  "integration_1",
		"organizationId": "org_1",
		"internalId":     "mock-account",
		"provider":       integration.ProviderMock,
	}, secret)
	if err != nil {
		t.Fatalf("sign extension token: %v", err)
	}
	valid := httptest.NewRequest(http.MethodPost, "/integrations/extension-refresh", bytes.NewBufferString(`{"jwt":"`+token+`","cookies":"e30="}`))
	validResponse := httptest.NewRecorder()
	handler.ServeHTTP(validResponse, valid)
	if validResponse.Code != http.StatusNotImplemented {
		t.Fatalf("valid: expected status %d, got %d with body %q", http.StatusNotImplemented, validResponse.Code, validResponse.Body.String())
	}
}

func TestIntegrationPublicUtilityFallbackRoutes(t *testing.T) {
	handler := integrationRoutesTestHandler(
		config.Config{JWTSecret: "postiz-secret"},
		integrationRouteResolver("postiz-secret"),
		integration.NewService(&integrationRouteStore{}),
	)

	internalPlugs := httptest.NewRecorder()
	handler.ServeHTTP(internalPlugs, httptest.NewRequest(http.MethodGet, "/integrations/mock/internal-plugs", nil))
	if internalPlugs.Code != http.StatusOK {
		t.Fatalf("internal plugs: expected status %d, got %d with body %q", http.StatusOK, internalPlugs.Code, internalPlugs.Body.String())
	}
	if internalPlugs.Body.String() != "[]\n" {
		t.Fatalf("internal plugs: expected empty list, got %q", internalPlugs.Body.String())
	}

	plugList := httptest.NewRecorder()
	handler.ServeHTTP(plugList, httptest.NewRequest(http.MethodGet, "/integrations/plug/list", nil))
	if plugList.Code != http.StatusOK {
		t.Fatalf("plug list: expected status %d, got %d with body %q", http.StatusOK, plugList.Code, plugList.Body.String())
	}
	var plugs map[string][]any
	if err := json.NewDecoder(plugList.Body).Decode(&plugs); err != nil {
		t.Fatalf("plug list decode: %v", err)
	}
	if len(plugs["plugs"]) != 0 {
		t.Fatalf("expected no plugs, got %#v", plugs)
	}

	telegram := httptest.NewRecorder()
	handler.ServeHTTP(telegram, httptest.NewRequest(http.MethodGet, "/integrations/telegram/updates?word=test", nil))
	if telegram.Code != http.StatusNotImplemented {
		t.Fatalf("telegram: expected status %d, got %d with body %q", http.StatusNotImplemented, telegram.Code, telegram.Body.String())
	}

	moltbookRegister := httptest.NewRecorder()
	handler.ServeHTTP(moltbookRegister, httptest.NewRequest(http.MethodPost, "/integrations/moltbook/register", bytes.NewBufferString(`{"name":"Agent","description":"Test"}`)))
	if moltbookRegister.Code != http.StatusOK {
		t.Fatalf("moltbook register: expected status %d, got %d with body %q", http.StatusOK, moltbookRegister.Code, moltbookRegister.Body.String())
	}
	var registerBody map[string]string
	if err := json.NewDecoder(moltbookRegister.Body).Decode(&registerBody); err != nil {
		t.Fatalf("moltbook register decode: %v", err)
	}
	if registerBody["error"] == "" {
		t.Fatalf("expected moltbook register error body, got %#v", registerBody)
	}

	moltbookStatus := httptest.NewRecorder()
	handler.ServeHTTP(moltbookStatus, httptest.NewRequest(http.MethodGet, "/integrations/moltbook/status?apiKey=key", nil))
	if moltbookStatus.Code != http.StatusOK {
		t.Fatalf("moltbook status: expected status %d, got %d with body %q", http.StatusOK, moltbookStatus.Code, moltbookStatus.Body.String())
	}
	var statusBody map[string]bool
	if err := json.NewDecoder(moltbookStatus.Body).Decode(&statusBody); err != nil {
		t.Fatalf("moltbook status decode: %v", err)
	}
	if statusBody["claimed"] {
		t.Fatalf("expected claimed=false, got %#v", statusBody)
	}
}

func TestIntegrationAuthenticatedAdapterGapRoutes(t *testing.T) {
	const secret = "postiz-secret"
	token := mustRouteJWT(t, secret, "user_1")
	handler := integrationRoutesTestHandler(
		config.Config{JWTSecret: secret},
		integrationRouteResolver(secret),
		integration.NewService(&integrationRouteStore{}),
	)

	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "provider page connect", method: http.MethodPost, path: "/integrations/provider/mock/connect", body: `{"state":"state_1"}`},
		{name: "social auth url", method: http.MethodGet, path: "/integrations/social/mock"},
		{name: "function", method: http.MethodPost, path: "/integrations/function", body: `{"id":"integration_1","name":"tool","data":{}}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			request.Header.Set("auth", token)

			handler.ServeHTTP(response, request)

			if response.Code != http.StatusNotImplemented {
				t.Fatalf("expected status %d, got %d with body %q", http.StatusNotImplemented, response.Code, response.Body.String())
			}
		})
	}
}

func TestIntegrationMaintenanceRoutesUseAuthenticatedOrganization(t *testing.T) {
	const secret = "postiz-secret"
	token := mustRouteJWT(t, secret, "user_1")
	store := &integrationRouteStore{
		timeResult:         integration.UpdateResult{ID: "integration_1"},
		nameResult:         integration.UpdateResult{ID: "integration_1"},
		providerIdentifier: integration.ProviderMock,
		mentionsResult:     []integration.Mention{{Name: "Ada Lovelace", Username: "ada", Image: "/ada.png"}},
		plugsResult:        []integration.Plug{{ID: "plug_1", OrganizationID: "org_1", IntegrationID: "integration_1", PlugFunction: "autoThread", Data: "[]", Activated: true}},
		plugMutation:       integration.PlugMutationResult{Activated: true},
		plugActivation:     integration.PlugActivationResult{ID: "plug_1"},
	}
	handler := integrationRoutesTestHandler(
		config.Config{JWTSecret: secret},
		integrationRouteResolver(secret),
		integration.NewService(store),
	)

	settings := httptest.NewRequest(http.MethodPost, "/integrations/integration_1/settings", bytes.NewBufferString(`{"additionalSettings":"[{\"name\":\"setting\"}]"}`))
	settings.Header.Set("auth", token)
	settingsResponse := httptest.NewRecorder()
	handler.ServeHTTP(settingsResponse, settings)
	if settingsResponse.Code != http.StatusOK {
		t.Fatalf("expected settings status %d, got %d with body %q", http.StatusOK, settingsResponse.Code, settingsResponse.Body.String())
	}
	if store.settingsOrgID != "org_1" || store.settingsIntegrationID != "integration_1" || store.settings == "" {
		t.Fatalf("unexpected settings request: %#v", store)
	}

	singleIntegration := httptest.NewRequest(http.MethodGet, "/integrations/integration_1?order=order_1", nil)
	singleIntegration.Header.Set("auth", token)
	singleIntegrationResponse := httptest.NewRecorder()
	store.orderIntegration = &integration.OrderIntegration{ID: "integration_1", Name: "Mock Channel", ProviderIdentifier: integration.ProviderMock}
	handler.ServeHTTP(singleIntegrationResponse, singleIntegration)
	if singleIntegrationResponse.Code != http.StatusOK {
		t.Fatalf("expected single integration status %d, got %d with body %q", http.StatusOK, singleIntegrationResponse.Code, singleIntegrationResponse.Body.String())
	}
	if store.orderLookupID != "integration_1" || store.orderLookupOrder != "order_1" || store.orderLookupUserID != "user_1" || store.orderLookupOrgID != "org_1" {
		t.Fatalf("unexpected single integration lookup: %#v", store)
	}
	var singleBody integration.OrderIntegration
	if err := json.NewDecoder(singleIntegrationResponse.Body).Decode(&singleBody); err != nil {
		t.Fatalf("decode single integration: %v", err)
	}
	if singleBody.ID != "integration_1" || singleBody.ProviderIdentifier != integration.ProviderMock {
		t.Fatalf("unexpected single integration body: %#v", singleBody)
	}

	mentions := httptest.NewRequest(http.MethodPost, "/integrations/mentions", bytes.NewBufferString(`{"id":"integration_1","name":"mentions","data":{"query":"ada"}}`))
	mentions.Header.Set("auth", token)
	mentionsResponse := httptest.NewRecorder()
	handler.ServeHTTP(mentionsResponse, mentions)
	if mentionsResponse.Code != http.StatusOK {
		t.Fatalf("expected mentions status %d, got %d with body %q", http.StatusOK, mentionsResponse.Code, mentionsResponse.Body.String())
	}
	if store.providerOrgID != "org_1" || store.providerIntegrationID != "integration_1" || store.mentionsPlatform != integration.ProviderMock || store.mentionsQuery != "ada" {
		t.Fatalf("unexpected mentions lookup: %#v", store)
	}
	var mentionsBody []integration.MentionResult
	if err := json.NewDecoder(mentionsResponse.Body).Decode(&mentionsBody); err != nil {
		t.Fatalf("decode mentions: %v", err)
	}
	if len(mentionsBody) != 1 || mentionsBody[0].ID != "ada" || mentionsBody[0].Label != "Ada Lovelace" {
		t.Fatalf("unexpected mentions body: %#v", mentionsBody)
	}

	timeRequest := httptest.NewRequest(http.MethodPost, "/integrations/integration_1/time", bytes.NewBufferString(`{"time":[{"time":120},{"time":400}]}`))
	timeRequest.Header.Set("auth", token)
	timeResponse := httptest.NewRecorder()
	handler.ServeHTTP(timeResponse, timeRequest)
	if timeResponse.Code != http.StatusOK {
		t.Fatalf("expected time status %d, got %d with body %q", http.StatusOK, timeResponse.Code, timeResponse.Body.String())
	}
	if store.timeOrgID != "org_1" || store.timeIntegrationID != "integration_1" || len(store.times) != 2 || store.times[1].Time != 400 {
		t.Fatalf("unexpected time request: %#v", store)
	}

	nickname := httptest.NewRequest(http.MethodPost, "/integrations/integration_1/nickname", bytes.NewBufferString(`{"name":"New name","picture":"https://cdn.local/pic.png"}`))
	nickname.Header.Set("auth", token)
	nicknameResponse := httptest.NewRecorder()
	handler.ServeHTTP(nicknameResponse, nickname)
	if nicknameResponse.Code != http.StatusOK {
		t.Fatalf("expected nickname status %d, got %d with body %q", http.StatusOK, nicknameResponse.Code, nicknameResponse.Body.String())
	}
	if store.nameOrgID != "org_1" || store.nameIntegrationID != "integration_1" || store.nameRequest.Name != "New name" || store.nameRequest.Picture == "" {
		t.Fatalf("unexpected nickname update: %#v", store)
	}

	plugs := httptest.NewRequest(http.MethodGet, "/integrations/integration_1/plugs", nil)
	plugs.Header.Set("auth", token)
	plugsResponse := httptest.NewRecorder()
	handler.ServeHTTP(plugsResponse, plugs)
	if plugsResponse.Code != http.StatusOK {
		t.Fatalf("expected plugs status %d, got %d with body %q", http.StatusOK, plugsResponse.Code, plugsResponse.Body.String())
	}
	if store.plugsOrgID != "org_1" || store.plugsIntegrationID != "integration_1" {
		t.Fatalf("unexpected plugs lookup: %#v", store)
	}
	var plugsBody []integration.Plug
	if err := json.NewDecoder(plugsResponse.Body).Decode(&plugsBody); err != nil {
		t.Fatalf("decode plugs: %v", err)
	}
	if len(plugsBody) != 1 || plugsBody[0].ID != "plug_1" {
		t.Fatalf("unexpected plugs body: %#v", plugsBody)
	}

	upsertPlug := httptest.NewRequest(http.MethodPost, "/integrations/integration_1/plugs", bytes.NewBufferString(`{"func":"autoThread","fields":[{"name":"count","value":"2"}]}`))
	upsertPlug.Header.Set("auth", token)
	upsertPlugResponse := httptest.NewRecorder()
	handler.ServeHTTP(upsertPlugResponse, upsertPlug)
	if upsertPlugResponse.Code != http.StatusOK {
		t.Fatalf("expected upsert plug status %d, got %d with body %q", http.StatusOK, upsertPlugResponse.Code, upsertPlugResponse.Body.String())
	}
	if store.plugOrgID != "org_1" || store.plugIntegrationID != "integration_1" || store.plugRequest.Function != "autoThread" {
		t.Fatalf("unexpected plug upsert: %#v", store)
	}

	activatePlug := httptest.NewRequest(http.MethodPut, "/integrations/plugs/plug_1/activate", bytes.NewBufferString(`{"status":false}`))
	activatePlug.Header.Set("auth", token)
	activatePlugResponse := httptest.NewRecorder()
	handler.ServeHTTP(activatePlugResponse, activatePlug)
	if activatePlugResponse.Code != http.StatusOK {
		t.Fatalf("expected activate plug status %d, got %d with body %q", http.StatusOK, activatePlugResponse.Code, activatePlugResponse.Body.String())
	}
	if store.plugActivationOrgID != "org_1" || store.plugActivationID != "plug_1" || store.plugActivationStatus {
		t.Fatalf("unexpected plug activation: %#v", store)
	}

	disable := httptest.NewRequest(http.MethodPost, "/integrations/disable", bytes.NewBufferString(`{"id":"integration_1"}`))
	disable.Header.Set("auth", token)
	disableResponse := httptest.NewRecorder()
	handler.ServeHTTP(disableResponse, disable)
	if disableResponse.Code != http.StatusOK {
		t.Fatalf("expected disable status %d, got %d with body %q", http.StatusOK, disableResponse.Code, disableResponse.Body.String())
	}
	if !store.disabled {
		t.Fatalf("expected disabled=true after disable: %#v", store)
	}

	enable := httptest.NewRequest(http.MethodPost, "/integrations/enable", bytes.NewBufferString(`{"id":"integration_1"}`))
	enable.Header.Set("auth", token)
	enableResponse := httptest.NewRecorder()
	handler.ServeHTTP(enableResponse, enable)
	if enableResponse.Code != http.StatusOK {
		t.Fatalf("expected enable status %d, got %d with body %q", http.StatusOK, enableResponse.Code, enableResponse.Body.String())
	}
	if store.disabled {
		t.Fatalf("expected disabled=false after enable: %#v", store)
	}

	deleteChannel := httptest.NewRequest(http.MethodDelete, "/integrations", bytes.NewBufferString(`{"id":"integration_1"}`))
	deleteChannel.Header.Set("auth", token)
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteChannel)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("expected delete status %d, got %d with body %q", http.StatusOK, deleteResponse.Code, deleteResponse.Body.String())
	}
	if store.deleteOrgID != "org_1" || store.deleteIntegrationID != "integration_1" {
		t.Fatalf("unexpected delete request: %#v", store)
	}
}

func TestIntegrationCustomerRoutesUseAuthenticatedOrganization(t *testing.T) {
	const secret = "postiz-secret"
	token := mustRouteJWT(t, secret, "user_1")
	store := &integrationRouteStore{
		customersResult: []integration.Customer{{ID: "customer_1", Name: "Acme", OrgID: "org_1"}},
		groupResult:     integration.UpdateResult{ID: "integration_1"},
		customerResult:  integration.UpdateResult{ID: "integration_1"},
	}
	handler := integrationRoutesTestHandler(
		config.Config{JWTSecret: secret},
		integrationRouteResolver(secret),
		integration.NewService(store),
	)

	list := httptest.NewRequest(http.MethodGet, "/integrations/customers", nil)
	list.Header.Set("auth", token)
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("expected customers status %d, got %d with body %q", http.StatusOK, listResponse.Code, listResponse.Body.String())
	}
	if store.customersOrgID != "org_1" {
		t.Fatalf("unexpected customers org: %#v", store)
	}
	var customers []integration.Customer
	if err := json.NewDecoder(listResponse.Body).Decode(&customers); err != nil {
		t.Fatalf("decode customers: %v", err)
	}
	if len(customers) != 1 || customers[0].Name != "Acme" {
		t.Fatalf("unexpected customers body: %#v", customers)
	}

	group := httptest.NewRequest(http.MethodPut, "/integrations/integration_1/group", bytes.NewBufferString(`{"group":"customer_1"}`))
	group.Header.Set("auth", token)
	groupResponse := httptest.NewRecorder()
	handler.ServeHTTP(groupResponse, group)
	if groupResponse.Code != http.StatusOK {
		t.Fatalf("expected group status %d, got %d with body %q", http.StatusOK, groupResponse.Code, groupResponse.Body.String())
	}
	if store.groupOrgID != "org_1" || store.groupIntegrationID != "integration_1" || store.group != "customer_1" {
		t.Fatalf("unexpected group request: %#v", store)
	}

	customerName := httptest.NewRequest(http.MethodPut, "/integrations/integration_1/customer-name", bytes.NewBufferString(`{"name":"Acme"}`))
	customerName.Header.Set("auth", token)
	customerNameResponse := httptest.NewRecorder()
	handler.ServeHTTP(customerNameResponse, customerName)
	if customerNameResponse.Code != http.StatusOK {
		t.Fatalf("expected customer-name status %d, got %d with body %q", http.StatusOK, customerNameResponse.Code, customerNameResponse.Body.String())
	}
	if store.customerOrgID != "org_1" || store.customerIntegrationID != "integration_1" || store.customerName != "Acme" {
		t.Fatalf("unexpected customer-name request: %#v", store)
	}
}

func integrationRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *integration.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterIntegrationRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func integrationRouteResolver(secret string) *account.ContextResolver {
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

func mustRouteJWT(t *testing.T, secret string, userID string) string {
	t.Helper()
	token, err := authcompat.SignJWT(map[string]any{"id": userID}, secret)
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return token
}

type integrationRouteStore struct {
	upsert                integration.UpsertIntegration
	upsertResult          integration.Integration
	listOrgID             string
	listResult            []integration.Integration
	orderLookupID         string
	orderLookupOrder      string
	orderLookupUserID     string
	orderLookupOrgID      string
	orderIntegration      *integration.OrderIntegration
	providerOrgID         string
	providerIntegrationID string
	providerIdentifier    string
	mentionsPlatform      string
	mentionsQuery         string
	mentionsResult        []integration.Mention
	settingsOrgID         string
	settingsIntegrationID string
	settings              string
	nameOrgID             string
	nameIntegrationID     string
	nameRequest           integration.NameAndURLRequest
	nameResult            integration.UpdateResult
	timeOrgID             string
	timeIntegrationID     string
	times                 []integration.PostingTime
	timeResult            integration.UpdateResult
	disabledOrgID         string
	disabledIntegrationID string
	disabled              bool
	deleteOrgID           string
	deleteIntegrationID   string
	plugsOrgID            string
	plugsIntegrationID    string
	plugsResult           []integration.Plug
	plugOrgID             string
	plugIntegrationID     string
	plugRequest           integration.PlugRequest
	plugMutation          integration.PlugMutationResult
	plugActivationOrgID   string
	plugActivationID      string
	plugActivationStatus  bool
	plugActivation        integration.PlugActivationResult
	customersOrgID        string
	customersResult       []integration.Customer
	groupOrgID            string
	groupIntegrationID    string
	group                 string
	groupResult           integration.UpdateResult
	customerOrgID         string
	customerIntegrationID string
	customerName          string
	customerResult        integration.UpdateResult
}

func (s *integrationRouteStore) UpsertIntegration(_ context.Context, req integration.UpsertIntegration) (integration.Integration, error) {
	s.upsert = req
	if s.upsertResult.ID == "" {
		s.upsertResult = integration.Integration(req)
	}
	return s.upsertResult, nil
}

func (s *integrationRouteStore) ListByOrganization(_ context.Context, orgID string) ([]integration.Integration, error) {
	s.listOrgID = orgID
	return s.listResult, nil
}

func (s *integrationRouteStore) IntegrationForOrder(_ context.Context, id string, order string, userID string, orgID string) (*integration.OrderIntegration, error) {
	s.orderLookupID = id
	s.orderLookupOrder = order
	s.orderLookupUserID = userID
	s.orderLookupOrgID = orgID
	return s.orderIntegration, nil
}

func (s *integrationRouteStore) ProviderIdentifier(_ context.Context, orgID string, id string) (string, error) {
	s.providerOrgID = orgID
	s.providerIntegrationID = id
	return s.providerIdentifier, nil
}

func (s *integrationRouteStore) Mentions(_ context.Context, platform string, query string) ([]integration.Mention, error) {
	s.mentionsPlatform = platform
	s.mentionsQuery = query
	return s.mentionsResult, nil
}

func (s *integrationRouteStore) UpdateProviderSettings(_ context.Context, orgID string, id string, settings string) error {
	s.settingsOrgID = orgID
	s.settingsIntegrationID = id
	s.settings = settings
	return nil
}

func (s *integrationRouteStore) UpdateNameAndURL(_ context.Context, orgID string, id string, req integration.NameAndURLRequest) (integration.UpdateResult, error) {
	s.nameOrgID = orgID
	s.nameIntegrationID = id
	s.nameRequest = req
	return s.nameResult, nil
}

func (s *integrationRouteStore) SetPostingTimes(_ context.Context, orgID string, id string, times []integration.PostingTime) (integration.UpdateResult, error) {
	s.timeOrgID = orgID
	s.timeIntegrationID = id
	s.times = times
	return s.timeResult, nil
}

func (s *integrationRouteStore) SetDisabled(_ context.Context, orgID string, id string, disabled bool) error {
	s.disabledOrgID = orgID
	s.disabledIntegrationID = id
	s.disabled = disabled
	return nil
}

func (s *integrationRouteStore) DeleteChannel(_ context.Context, orgID string, id string) error {
	s.deleteOrgID = orgID
	s.deleteIntegrationID = id
	return nil
}

func (s *integrationRouteStore) PlugsByIntegration(_ context.Context, orgID string, integrationID string) ([]integration.Plug, error) {
	s.plugsOrgID = orgID
	s.plugsIntegrationID = integrationID
	return s.plugsResult, nil
}

func (s *integrationRouteStore) CreateOrUpdatePlug(_ context.Context, orgID string, integrationID string, req integration.PlugRequest) (integration.PlugMutationResult, error) {
	s.plugOrgID = orgID
	s.plugIntegrationID = integrationID
	s.plugRequest = req
	return s.plugMutation, nil
}

func (s *integrationRouteStore) SetPlugActivated(_ context.Context, orgID string, plugID string, active bool) (integration.PlugActivationResult, error) {
	s.plugActivationOrgID = orgID
	s.plugActivationID = plugID
	s.plugActivationStatus = active
	return s.plugActivation, nil
}

func (s *integrationRouteStore) Customers(_ context.Context, orgID string) ([]integration.Customer, error) {
	s.customersOrgID = orgID
	return s.customersResult, nil
}

func (s *integrationRouteStore) UpdateIntegrationGroup(_ context.Context, orgID string, id string, group string) (integration.UpdateResult, error) {
	s.groupOrgID = orgID
	s.groupIntegrationID = id
	s.group = group
	return s.groupResult, nil
}

func (s *integrationRouteStore) UpdateCustomerName(_ context.Context, orgID string, id string, name string) (integration.UpdateResult, error) {
	s.customerOrgID = orgID
	s.customerIntegrationID = id
	s.customerName = name
	return s.customerResult, nil
}

type integrationRouteContextStore struct {
	usersByID    map[string]account.User
	orgsByUserID map[string][]account.Organization
}

func (s *integrationRouteContextStore) UserByID(_ context.Context, id string) (*account.User, error) {
	user, ok := s.usersByID[id]
	if !ok {
		return nil, nil
	}
	return &user, nil
}

func (s *integrationRouteContextStore) OrganizationsByUserID(_ context.Context, userID string) ([]account.Organization, error) {
	return s.orgsByUserID[userID], nil
}

func (s *integrationRouteContextStore) UpdateOrganizationAPIKey(_ context.Context, _ string) (string, error) {
	return "new-api-key", nil
}
