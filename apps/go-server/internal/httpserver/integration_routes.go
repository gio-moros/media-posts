package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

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
	if authTokenFromRequest(r) == "" {
		writeTextError(w, http.StatusNotImplemented, errors.New("no-auth social callback flow is not implemented in the Go migration yet"))
		return
	}

	authContext, ok := resolveAuthContext(w, r, i.cfg, i.resolver)
	if !ok {
		return
	}

	var req integration.MockConnectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	created, err := i.service.ConnectMock(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writeIntegrationError(w, err)
		return
	}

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
	var req providerPageConnectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if req.State == "" {
		writeTextError(w, http.StatusBadRequest, errors.New("Invalid state"))
		return
	}
	writeTextError(w, http.StatusNotImplemented, errors.New("no-auth provider page connection is not implemented in the Go migration yet"))
}

func (i integrationRoutes) authenticatedProviderPageConnect(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, i.cfg, i.resolver); !ok {
		return
	}
	if err := decodeOptionalJSON(r); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	writeTextError(w, http.StatusNotImplemented, errors.New("provider page connection is not implemented in the Go migration yet"))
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
	if claims["integrationId"] == nil || claims["organizationId"] == nil || claims["internalId"] == nil || claims["provider"] == nil {
		writeTextError(w, http.StatusBadRequest, errors.New("Invalid token payload"))
		return
	}
	writeTextError(w, http.StatusNotImplemented, errors.New("extension refresh flow is not implemented in the Go migration yet"))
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
	i.authenticatedAdapterGap(w, r, "social integration auth URL generation is not implemented in the Go migration yet")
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
	i.authenticatedAdapterGap(w, r, "integration provider function execution is not implemented in the Go migration yet")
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

func (i integrationRoutes) telegramUpdates(w http.ResponseWriter, _ *http.Request) {
	writeTextError(w, http.StatusNotImplemented, errors.New("Telegram bot update lookup is not implemented in the Go migration yet"))
}

func (i integrationRoutes) moltbookRegister(w http.ResponseWriter, r *http.Request) {
	var req moltbookRegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"error": "Moltbook agent registration is not implemented in the Go migration yet"})
}

func (i integrationRoutes) moltbookStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"claimed": false})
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

func writeIntegrationError(w http.ResponseWriter, err error) {
	if errors.Is(err, integration.ErrProviderNotSupported) {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	writeTextError(w, http.StatusInternalServerError, err)
}
