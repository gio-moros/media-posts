package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/integration"
)

type integrationRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *integration.Service
}

type connectIntegrationResponse struct {
	ID                 string `json:"id"`
	InternalID         string `json:"internalId"`
	OrganizationID     string `json:"organizationId"`
	Name               string `json:"name"`
	Picture            string `json:"picture"`
	ProviderIdentifier string `json:"providerIdentifier"`
	Type               string `json:"type"`
	Disabled           bool   `json:"disabled"`
	Profile            string `json:"profile"`
	InBetweenSteps     bool   `json:"inBetweenSteps"`
	RefreshNeeded      bool   `json:"refreshNeeded"`
	PostingTimes       string `json:"postingTimes"`
	AdditionalSettings string `json:"additionalSettings"`
	Onboarding         bool   `json:"onboarding"`
	Pages              []any  `json:"pages"`
}

type updateProviderSettingsRequest struct {
	AdditionalSettings string `json:"additionalSettings"`
}

type integrationIDRequest struct {
	ID string `json:"id"`
}

type providerPageConnectRequest struct {
	State string `json:"state"`
}

type extensionRefreshRequest struct {
	JWT     string `json:"jwt"`
	Cookies string `json:"cookies"`
}

type moltbookRegisterRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func RegisterIntegrationRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *integration.Service) {
	routes := integrationRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /integrations", routes.providers)
	mux.HandleFunc("GET /integrations/customers", routes.customers)
	mux.HandleFunc("GET /integrations/list", routes.list)
	mux.HandleFunc("POST /integrations/provider/{id}/connect", routes.authenticatedProviderPageConnect)
	mux.HandleFunc("GET /integrations/social/{integration}", routes.socialAuthURL)
	mux.HandleFunc("POST /integrations/social-connect/{provider}", routes.socialConnect)
	mux.HandleFunc("POST /integrations/public/provider/{id}/connect", routes.providerPageConnect)
	mux.HandleFunc("POST /integrations/extension-refresh", routes.extensionRefresh)
	mux.HandleFunc("POST /integrations/mentions", routes.mentions)
	mux.HandleFunc("POST /integrations/function", routes.functionIntegration)
	mux.HandleFunc("DELETE /integrations", routes.deleteIntegration)
	mux.HandleFunc("GET /integrations/plug/list", routes.plugList)
	mux.HandleFunc("PUT /integrations/plugs/{id}/activate", routes.activatePlug)
	mux.HandleFunc("GET /integrations/telegram/updates", routes.telegramUpdates)
	mux.HandleFunc("POST /integrations/moltbook/register", routes.moltbookRegister)
	mux.HandleFunc("GET /integrations/moltbook/status", routes.moltbookStatus)
	mux.HandleFunc("GET /integrations/{id}/{action}", routes.integrationGetAction)
	mux.HandleFunc("GET /integrations/{id}", routes.singleIntegration)
	mux.HandleFunc("POST /integrations/{id}/{action}", routes.integrationAction)
	mux.HandleFunc("POST /integrations/disable", routes.disable)
	mux.HandleFunc("POST /integrations/enable", routes.enable)
	mux.HandleFunc("PUT /integrations/{id}/{action}", routes.integrationPutAction)
}

func (i integrationRoutes) providers(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, i.service.AvailableProviders())
}

func (i integrationRoutes) list(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	response, err := i.service.ListConnected(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, response)
}

func (i integrationRoutes) socialConnect(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("provider") != integration.ProviderMock {
		writeTextError(w, http.StatusBadRequest, integration.ErrProviderNotSupported)
		return
	}
	var req integration.MockConnectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	orgID := ""
	if authTokenFromRequest(r) == "" {
		claims, err := authcompat.VerifyJWT(req.State, i.cfg.JWTSecret)
		if err != nil {
			writeTextError(w, http.StatusBadRequest, errors.New("Invalid state"))
			return
		}
		if routeStringClaim(claims, "provider") != integration.ProviderMock {
			writeTextError(w, http.StatusBadRequest, errors.New("Invalid state"))
			return
		}
		orgID = routeStringClaim(claims, "organizationId")
		if orgID == "" || req.Code == "" {
			writeTextError(w, http.StatusBadRequest, errors.New("Invalid state"))
			return
		}
	} else {
		authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
		if !ok {
			return
		}
		orgID = authContext.Organization.ID
	}

	created, err := i.service.ConnectMock(r.Context(), orgID, req)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}

	i.writeConnectResponse(w, created)
}

func (i integrationRoutes) writeConnectResponse(w http.ResponseWriter, created integration.Integration) {
	writeJSON(w, http.StatusOK, connectIntegrationResponse{
		ID:                 created.ID,
		InternalID:         created.InternalID,
		OrganizationID:     created.OrganizationID,
		Name:               created.Name,
		Picture:            created.Picture,
		ProviderIdentifier: created.ProviderIdentifier,
		Type:               created.Type,
		Disabled:           created.Disabled,
		Profile:            created.Profile,
		InBetweenSteps:     created.InBetweenSteps,
		RefreshNeeded:      created.RefreshNeeded,
		PostingTimes:       created.PostingTimes,
		AdditionalSettings: created.AdditionalSettings,
		Onboarding:         false,
		Pages:              []any{},
	})
}

func (i integrationRoutes) providerPageConnect(w http.ResponseWriter, r *http.Request) {
	var data map[string]any
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	state, _ := data["state"].(string)
	if strings.TrimSpace(state) == "" {
		writeTextError(w, http.StatusBadRequest, errors.New("Invalid state"))
		return
	}
	orgID, err := i.service.OrganizationIDForProviderPageState(r.Context(), state)
	if err != nil {
		switch {
		case errors.Is(err, integration.ErrProviderPageStateStoreGap):
			writeTextError(w, http.StatusNotImplemented, err)
		case errors.Is(err, integration.ErrProviderPageStateMissing):
			writeTextError(w, http.StatusBadRequest, err)
		default:
			writeIntegrationError(w, err)
		}
		return
	}
	result, err := i.service.SaveProviderPage(r.Context(), orgID, r.PathValue("id"), data)
	if err != nil {
		writeProviderPageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) authenticatedProviderPageConnect(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}
	var data map[string]any
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := i.service.SaveProviderPage(r.Context(), authContext.Organization.ID, r.PathValue("id"), data)
	if err != nil {
		writeProviderPageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) extensionRefresh(w http.ResponseWriter, r *http.Request) {
	var req extensionRefreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	claims, err := authcompat.VerifyJWT(req.JWT, i.cfg.JWTSecret)
	if err != nil {
		writeTextError(w, http.StatusUnauthorized, errors.New("Invalid token"))
		return
	}
	payload := integration.ExtensionRefreshRequest{
		IntegrationID:  routeStringClaim(claims, "integrationId"),
		OrganizationID: routeStringClaim(claims, "organizationId"),
		InternalID:     routeStringClaim(claims, "internalId"),
		Provider:       routeStringClaim(claims, "provider"),
		Cookies:        req.Cookies,
	}
	if payload.IntegrationID == "" || payload.OrganizationID == "" || payload.InternalID == "" || payload.Provider == "" {
		writeTextError(w, http.StatusBadRequest, errors.New("Invalid token payload"))
		return
	}

	result, err := i.service.ExtensionRefresh(r.Context(), payload)
	if err != nil {
		switch {
		case errors.Is(err, integration.ErrIntegrationNotFound):
			writeTextError(w, http.StatusNotFound, errors.New("Integration not found"))
		case errors.Is(err, integration.ErrNotChromeExtension):
			writeTextError(w, http.StatusBadRequest, err)
		case errors.Is(err, integration.ErrExtensionRefreshGap):
			writeTextError(w, http.StatusNotImplemented, err)
		default:
			writeIntegrationError(w, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) customers(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}
	result, err := i.service.Customers(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) integrationAction(w http.ResponseWriter, r *http.Request) {
	switch r.PathValue("action") {
	case "nickname":
		i.nickname(w, r)
	case "plugs":
		i.plugsByIntegration(w, r)
	case "settings":
		i.updateProviderSettings(w, r)
	case "time":
		i.setTime(w, r)
	default:
		writeTextError(w, http.StatusNotFound, errors.New("integration action not found"))
	}
}

func (i integrationRoutes) integrationGetAction(w http.ResponseWriter, r *http.Request) {
	switch r.PathValue("action") {
	case "internal-plugs":
		i.internalPlugs(w, r)
	case "plugs":
		i.plugsByIntegration(w, r)
	default:
		writeTextError(w, http.StatusNotFound, errors.New("integration action not found"))
	}
}

func (i integrationRoutes) internalPlugs(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, []any{})
}

func (i integrationRoutes) socialAuthURL(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}
	state, err := i.signedSocialState(authContext.Organization.ID, r.PathValue("integration"), r.URL.Query().Get("onboarding") == "true")
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	result, err := i.service.SocialAuthURL(r.PathValue("integration"), integration.SocialAuthURLRequest{
		Refresh:     r.URL.Query().Get("refresh"),
		ExternalURL: r.URL.Query().Get("externalUrl"),
		RedirectURL: r.URL.Query().Get("redirectUrl"),
		Onboarding:  r.URL.Query().Get("onboarding") == "true",
		State:       state,
	}, i.cfg.FrontendURL)
	if err != nil {
		if errors.Is(err, integration.ErrProviderNotSupported) {
			writeTextError(w, http.StatusBadRequest, errors.New("Integration not allowed"))
			return
		}
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) signedSocialState(orgID string, provider string, onboarding bool) (string, error) {
	return authcompat.SignJWT(map[string]any{
		"organizationId": orgID,
		"provider":       provider,
		"onboarding":     onboarding,
	}, i.cfg.JWTSecret)
}

func (i integrationRoutes) singleIntegration(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}
	result, err := i.service.IntegrationForOrder(
		r.Context(),
		r.PathValue("id"),
		r.URL.Query().Get("order"),
		authContext.User.ID,
		authContext.Organization.ID,
	)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) nickname(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	var req integration.NameAndURLRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := i.service.UpdateNameAndURL(r.Context(), authContext.Organization.ID, r.PathValue("id"), req)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) mentions(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	var req integration.IntegrationFunctionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := i.service.Mentions(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) functionIntegration(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	var req integration.IntegrationFunctionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := i.service.FunctionIntegration(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		switch {
		case errors.Is(err, integration.ErrIntegrationNotFound):
			writeTextError(w, http.StatusBadRequest, errors.New("Invalid integration"))
		case errors.Is(err, integration.ErrProviderNotFound):
			writeTextError(w, http.StatusBadRequest, errors.New("Invalid provider"))
		case errors.Is(err, integration.ErrToolNotFound):
			writeTextError(w, http.StatusNotFound, errors.New("Function not found"))
		default:
			writeIntegrationError(w, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) deleteIntegration(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	var req integrationIDRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if err := i.service.DeleteChannel(r.Context(), authContext.Organization.ID, req.ID); err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (i integrationRoutes) plugList(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"plugs": []any{}})
}

func (i integrationRoutes) plugsByIntegration(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	if r.Method == http.MethodPost {
		var req integration.PlugRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeTextError(w, http.StatusBadRequest, err)
			return
		}
		result, err := i.service.CreateOrUpdatePlug(r.Context(), authContext.Organization.ID, r.PathValue("id"), req)
		if err != nil {
			writeIntegrationError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
		return
	}

	result, err := i.service.PlugsByIntegration(r.Context(), authContext.Organization.ID, r.PathValue("id"))
	if err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) activatePlug(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	var req integration.PlugActivationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := i.service.SetPlugActivated(r.Context(), authContext.Organization.ID, r.PathValue("id"), req.Status)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) telegramUpdates(w http.ResponseWriter, r *http.Request) {
	word := strings.TrimSpace(r.URL.Query().Get("word"))
	if word == "" {
		writeTextError(w, http.StatusBadRequest, errors.New("word is required"))
		return
	}
	offset := 0
	if rawOffset := strings.TrimSpace(r.URL.Query().Get("id")); rawOffset != "" {
		parsed, err := strconv.Atoi(rawOffset)
		if err != nil {
			writeTextError(w, http.StatusBadRequest, errors.New("id must be a number"))
			return
		}
		offset = parsed
	}
	result, err := i.service.TelegramUpdates(r.Context(), integration.TelegramUpdatesRequest{
		Word:   word,
		Offset: offset,
	})
	if err != nil {
		if errors.Is(err, integration.ErrTelegramProviderUnavailable) {
			writeTextError(w, http.StatusNotImplemented, err)
			return
		}
		writeTextError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) moltbookRegister(w http.ResponseWriter, r *http.Request) {
	var req moltbookRegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, i.service.RegisterMoltbookAgent(r.Context(), req.Name, req.Description))
}

func (i integrationRoutes) moltbookStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, i.service.MoltbookStatus(r.Context(), r.URL.Query().Get("apiKey")))
}

func (i integrationRoutes) authenticatedAdapterGap(w http.ResponseWriter, r *http.Request, message string) {
	if _, ok := resolveAuthContext(w, r, i.cfg, i.resolver); !ok {
		return
	}
	writeTextError(w, http.StatusNotImplemented, errors.New(message))
}

func (i integrationRoutes) integrationPutAction(w http.ResponseWriter, r *http.Request) {
	switch r.PathValue("action") {
	case "group":
		i.updateIntegrationGroup(w, r)
	case "customer-name":
		i.updateCustomerName(w, r)
	default:
		writeTextError(w, http.StatusNotFound, errors.New("integration action not found"))
	}
}

func (i integrationRoutes) updateProviderSettings(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	var req updateProviderSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if err := i.service.UpdateProviderSettings(r.Context(), authContext.Organization.ID, r.PathValue("id"), req.AdditionalSettings); err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (i integrationRoutes) setTime(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	var req integration.PostingTimesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := i.service.SetPostingTimes(r.Context(), authContext.Organization.ID, r.PathValue("id"), req)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) disable(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	var req integrationIDRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if err := i.service.Disable(r.Context(), authContext.Organization.ID, req.ID); err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (i integrationRoutes) enable(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	var req integrationIDRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if err := i.service.Enable(r.Context(), authContext.Organization.ID, req.ID); err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (i integrationRoutes) updateIntegrationGroup(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	var req integration.IntegrationGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := i.service.UpdateIntegrationGroup(r.Context(), authContext.Organization.ID, r.PathValue("id"), req)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (i integrationRoutes) updateCustomerName(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	var req integration.CustomerNameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := i.service.UpdateCustomerName(r.Context(), authContext.Organization.ID, r.PathValue("id"), req)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func decodeOptionalJSON(r *http.Request) error {
	if r.Body == nil || r.ContentLength == 0 {
		return nil
	}
	var body any
	return json.NewDecoder(r.Body).Decode(&body)
}

func routeStringClaim(claims map[string]any, key string) string {
	value, _ := claims[key].(string)
	return value
}

func writeIntegrationError(w http.ResponseWriter, err error) {
	if errors.Is(err, integration.ErrProviderNotSupported) {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	writeTextError(w, http.StatusInternalServerError, err)
}

func writeProviderPageError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, integration.ErrIntegrationNotFound):
		writeTextError(w, http.StatusNotFound, err)
	case errors.Is(err, integration.ErrProviderPageInvalidRequest), errors.Is(err, integration.ErrProviderPageNotSupported):
		writeTextError(w, http.StatusBadRequest, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
