package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

type userRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
}

type selfResponse struct {
	ID            string  `json:"id"`
	Email         string  `json:"email"`
	ProviderName  string  `json:"providerName"`
	Name          string  `json:"name"`
	LastName      string  `json:"lastName"`
	IsSuperAdmin  bool    `json:"isSuperAdmin"`
	Timezone      int     `json:"timezone"`
	Activated     bool    `json:"activated"`
	OrgID         string  `json:"orgId"`
	TotalChannels int     `json:"totalChannels"`
	Tier          string  `json:"tier"`
	Role          string  `json:"role"`
	IsLifetime    bool    `json:"isLifetime"`
	Admin         bool    `json:"admin"`
	Impersonate   bool    `json:"impersonate"`
	IsTrailing    bool    `json:"isTrailing"`
	AllowTrial    bool    `json:"allowTrial"`
	StreakSince   *string `json:"streakSince"`
	PublicAPI     string  `json:"publicApi"`
}

type impersonateRequest struct {
	ID string `json:"id"`
}

func RegisterUserRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver) {
	routes := userRoutes{cfg: cfg, resolver: resolver}
	mux.HandleFunc("GET /user/chatbase-token", routes.chatbaseToken)
	mux.HandleFunc("GET /user/agent-media-sso", routes.agentMediaSSO)
	mux.HandleFunc("POST /user/impersonate", routes.setImpersonate)
	mux.HandleFunc("GET /user/self", routes.self)
	mux.HandleFunc("POST /user/t", routes.track)
}

func (u userRoutes) chatbaseToken(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, u.cfg, u.resolver)
	if !ok {
		return
	}
	if u.cfg.ChatbaseToken == "" {
		writeTextError(w, http.StatusBadRequest, errors.New("Chatbase SSO is not configured"))
		return
	}

	now := time.Now()
	token, err := authcompat.SignJWT(map[string]any{
		"user_id": authContext.Organization.ID,
		"email":   authContext.User.Email,
		"iat":     now.Unix(),
		"exp":     now.Add(time.Hour).Unix(),
	}, u.cfg.ChatbaseToken)
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (u userRoutes) agentMediaSSO(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, u.cfg, u.resolver)
	if !ok {
		return
	}
	if u.cfg.AgentMediaSSOKey == "" {
		writeTextError(w, http.StatusBadRequest, errors.New("Agent Media SSO is not configured"))
		return
	}

	token, err := authcompat.SignJWT(map[string]any{
		"id":          authContext.Organization.ID,
		"displayName": authContext.Organization.Name,
	}, u.cfg.AgentMediaSSOKey)
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": "https://agent-media.ai/sso/" + token})
}

func (u userRoutes) setImpersonate(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, u.cfg, u.resolver)
	if !ok {
		return
	}
	if !authContext.User.IsSuperAdmin {
		writeTextError(w, http.StatusBadRequest, errors.New("Unauthorized"))
		return
	}

	var req impersonateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	setPersistentPostizCookie(w, u.cfg, "impersonate", req.ID, time.Now().Add(365*24*time.Hour))
	if u.cfg.NotSecured {
		w.Header().Set("impersonate", req.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (u userRoutes) track(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, u.cfg, u.resolver); !ok {
		return
	}

	var req trackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	trackID := cookieValue(r, "track")
	if trackID == "" {
		trackID = randomTrackID()
		setPersistentPostizCookie(w, u.cfg, "track", trackID, time.Now().Add(365*24*time.Hour))
	}
	writeJSON(w, http.StatusOK, map[string]string{"track": trackID})
}

func (u userRoutes) self(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, u.cfg, u.resolver)
	if !ok {
		return
	}

	user := authContext.User
	org := authContext.Organization
	role := ""
	if len(org.Users) > 0 {
		role = org.Users[0].Role
	}

	totalChannels := 10000
	tier := "ULTIMATE"
	isTrailing := false
	isLifetime := false
	if u.cfg.StripePublishableKey != "" {
		totalChannels = 0
		tier = "FREE"
		isTrailing = org.IsTrailing
		if org.Subscription != nil {
			totalChannels = org.Subscription.TotalChannels
			tier = org.Subscription.SubscriptionTier
			isLifetime = org.Subscription.IsLifetime
		}
	}

	publicAPI := ""
	if role == "SUPERADMIN" || role == "ADMIN" {
		publicAPI = org.APIKey
	}

	writeJSON(w, http.StatusOK, selfResponse{
		ID:            user.ID,
		Email:         user.Email,
		ProviderName:  user.ProviderName,
		Name:          user.Name,
		LastName:      user.LastName,
		IsSuperAdmin:  user.IsSuperAdmin,
		Timezone:      user.Timezone,
		Activated:     user.Activated,
		OrgID:         org.ID,
		TotalChannels: totalChannels,
		Tier:          tier,
		Role:          role,
		IsLifetime:    isLifetime,
		Admin:         user.IsSuperAdmin,
		Impersonate:   authContext.Impersonating,
		IsTrailing:    isTrailing,
		AllowTrial:    org.AllowTrial,
		StreakSince:   org.StreakSince,
		PublicAPI:     publicAPI,
	})
}

type joinOrgInvite struct {
	ID             string
	OrganizationID string
	Role           string
}

func parseJoinOrgToken(token string, secret string) (joinOrgInvite, bool) {
	claims, err := authcompat.VerifyJWT(strings.TrimSpace(token), secret)
	if err != nil {
		return joinOrgInvite{}, false
	}
	inviteID := joinOrgStringClaim(claims, "id")
	organizationID := joinOrgStringClaim(claims, "orgId")
	if inviteID == "" || organizationID == "" {
		return joinOrgInvite{}, false
	}
	role := joinOrgStringClaim(claims, "role")
	if role != "USER" && role != "ADMIN" {
		return joinOrgInvite{}, false
	}
	timeLimit := joinOrgStringClaim(claims, "timeLimit")
	if timeLimit == "" {
		return joinOrgInvite{}, false
	}
	parsed, err := time.ParseInLocation("2006-01-02 15:04:05", timeLimit, time.Local)
	if err != nil {
		return joinOrgInvite{}, false
	}
	if !parsed.After(time.Now()) {
		return joinOrgInvite{}, false
	}
	return joinOrgInvite{ID: inviteID, OrganizationID: organizationID, Role: role}, true
}

func joinOrgStringClaim(claims map[string]any, key string) string {
	value, _ := claims[key].(string)
	return value
}

func resolveAuthContext(w http.ResponseWriter, r *http.Request, cfg config.Config, resolver *account.ContextResolver) (account.AuthContext, bool) {
	if resolver == nil {
		unauthorized(w, cfg)
		return account.AuthContext{}, false
	}

	authContext, err := resolver.Resolve(r.Context(), account.AuthContextRequest{
		Token:              authTokenFromRequest(r),
		ShowOrganizationID: cookieOrHeader(r, "showorg"),
		ImpersonateID:      cookieOrHeader(r, "impersonate"),
	})
	if err != nil {
		if errors.Is(err, account.ErrForbidden) {
			unauthorized(w, cfg)
			return account.AuthContext{}, false
		}
		writeTextError(w, http.StatusInternalServerError, err)
		return account.AuthContext{}, false
	}

	return authContext, true
}

func cookieOrHeader(r *http.Request, name string) string {
	if cookie, err := r.Cookie(name); err == nil {
		return cookie.Value
	}
	return r.Header.Get(name)
}

func unauthorized(w http.ResponseWriter, cfg config.Config) {
	w.Header().Set("logout", "true")
	clearPostizCookie(w, cfg, "auth")
	w.WriteHeader(http.StatusUnauthorized)
}

func clearPostizCookie(w http.ResponseWriter, cfg config.Config, name string) {
	parts := []string{
		name + "=",
		"Domain=" + cookieDomainFromFrontendURL(cfg.FrontendURL),
		"Expires=Thu, 01 Jan 1970 00:00:00 GMT",
		"Max-Age=-1",
	}
	if !cfg.NotSecured {
		parts = append(parts, "Secure", "HttpOnly", "SameSite=None")
	}
	w.Header().Add("Set-Cookie", joinCookieParts(parts))
}

func joinCookieParts(parts []string) string {
	result := ""
	for index, part := range parts {
		if index > 0 {
			result += "; "
		}
		result += part
	}
	return result
}
