package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/users"
)

type userSettingsRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *users.Service
}

type personalRequest struct {
	Fullname string        `json:"fullname"`
	Bio      string        `json:"bio"`
	Picture  *pictureInput `json:"picture"`
}

type pictureInput struct {
	ID string `json:"id"`
}

type changeOrgRequest struct {
	ID string `json:"id"`
}

type joinOrgRequest struct {
	Org string `json:"org"`
}

func RegisterUserSettingsRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *users.Service) {
	routes := userSettingsRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /user/personal", routes.personal)
	mux.HandleFunc("POST /user/personal", routes.updatePersonal)
	mux.HandleFunc("GET /user/email-notifications", routes.emailNotifications)
	mux.HandleFunc("POST /user/email-notifications", routes.updateEmailNotifications)
	mux.HandleFunc("GET /user/organizations", routes.organizations)
	mux.HandleFunc("GET /user/impersonate", routes.getImpersonate)
	mux.HandleFunc("POST /user/join-org", routes.joinOrg)
	mux.HandleFunc("POST /user/change-org", routes.changeOrg)
	mux.HandleFunc("POST /user/api-key/rotate", routes.rotateAPIKey)
	mux.HandleFunc("POST /user/logout", routes.logout)
}

func (u userSettingsRoutes) personal(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, u.cfg, u.resolver)
	if !ok {
		return
	}

	result, err := u.service.Personal(r.Context(), authContext.User.ID)
	if err != nil {
		writeUserSettingsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (u userSettingsRoutes) updatePersonal(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, u.cfg, u.resolver)
	if !ok {
		return
	}

	var req personalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	pictureID := ""
	if req.Picture != nil {
		pictureID = req.Picture.ID
	}
	if err := u.service.UpdatePersonal(r.Context(), authContext.User.ID, users.PersonalRequest{
		Fullname:  req.Fullname,
		Bio:       req.Bio,
		PictureID: pictureID,
	}); err != nil {
		writeUserSettingsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (u userSettingsRoutes) emailNotifications(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, u.cfg, u.resolver)
	if !ok {
		return
	}

	result, err := u.service.EmailNotifications(r.Context(), authContext.User.ID)
	if err != nil {
		writeUserSettingsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (u userSettingsRoutes) updateEmailNotifications(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, u.cfg, u.resolver)
	if !ok {
		return
	}

	var req users.EmailNotifications
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if err := u.service.UpdateEmailNotifications(r.Context(), authContext.User.ID, req); err != nil {
		writeUserSettingsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (u userSettingsRoutes) organizations(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, u.cfg, u.resolver)
	if !ok {
		return
	}

	result, err := u.service.Organizations(r.Context(), authContext.User.ID)
	if err != nil {
		writeUserSettingsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (u userSettingsRoutes) getImpersonate(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, u.cfg, u.resolver)
	if !ok {
		return
	}
	if !authContext.User.IsSuperAdmin {
		writeTextError(w, http.StatusBadRequest, errors.New("Unauthorized"))
		return
	}

	result, err := u.service.ImpersonateUsers(r.Context(), r.URL.Query().Get("name"))
	if err != nil {
		writeUserSettingsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (u userSettingsRoutes) joinOrg(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, u.cfg, u.resolver)
	if !ok {
		return
	}

	var req joinOrgRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	invite, ok := parseJoinOrgToken(req.Org, u.cfg.JWTSecret)
	if !ok {
		writeJSON(w, http.StatusOK, users.JoinOrganizationResponse{})
		return
	}

	result, err := u.service.JoinOrganization(r.Context(), authContext.User.ID, users.JoinOrganizationRequest{
		InviteID:             invite.ID,
		OrganizationID:       invite.OrganizationID,
		Role:                 invite.Role,
		EnforceStandardLimit: u.cfg.StripePublishableKey != "",
	})
	if err != nil {
		writeUserSettingsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (u userSettingsRoutes) changeOrg(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, u.cfg, u.resolver); !ok {
		return
	}

	var req changeOrgRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	setPersistentPostizCookie(w, u.cfg, "showorg", req.ID, time.Now().Add(365*24*time.Hour))
	if u.cfg.NotSecured {
		w.Header().Set("showorg", req.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (u userSettingsRoutes) rotateAPIKey(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, u.cfg, u.resolver)
	if !ok {
		return
	}
	role := ""
	if len(authContext.Organization.Users) > 0 {
		role = authContext.Organization.Users[0].Role
	}
	if role != "SUPERADMIN" && role != "ADMIN" {
		writeTextError(w, http.StatusForbidden, errors.New("Forbidden"))
		return
	}

	result, err := u.service.RotateAPIKey(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeUserSettingsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (u userSettingsRoutes) logout(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("logout", "true")
	clearPostizCookie(w, u.cfg, "auth")
	clearPostizCookie(w, u.cfg, "showorg")
	clearPostizCookie(w, u.cfg, "impersonate")
	writeJSON(w, http.StatusOK, map[string]any{})
}

func writeUserSettingsError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, users.ErrInvalidUserDetails):
		writeTextError(w, http.StatusBadRequest, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}

func setPersistentPostizCookie(w http.ResponseWriter, cfg config.Config, name string, value string, expires time.Time) {
	parts := []string{
		name + "=" + value,
		"Domain=" + cookieDomainFromFrontendURL(cfg.FrontendURL),
		"Expires=" + expires.UTC().Format(http.TimeFormat),
	}
	if !cfg.NotSecured {
		parts = append(parts, "Secure", "HttpOnly", "SameSite=None")
	}
	w.Header().Add("Set-Cookie", joinCookieParts(parts))
}
