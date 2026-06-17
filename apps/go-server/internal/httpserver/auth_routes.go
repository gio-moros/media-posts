package httpserver

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

type authRoutes struct {
	cfg     config.Config
	service *account.Service
}

type authRequest struct {
	Provider          string `json:"provider"`
	Email             string `json:"email"`
	Password          string `json:"password"`
	RepeatPassword    string `json:"repeatPassword"`
	Company           string `json:"company"`
	ProviderToken     string `json:"providerToken"`
	DatafastVisitorID string `json:"datafast_visitor_id"`
	Code              string `json:"code"`
	Token             string `json:"token"`
	RedirectURI       string `json:"redirect_uri"`
}

func RegisterAuthRoutes(mux *http.ServeMux, cfg config.Config, service *account.Service) {
	routes := authRoutes{
		cfg:     cfg,
		service: service,
	}

	mux.HandleFunc("GET /auth/can-register", routes.canRegister)
	mux.HandleFunc("POST /auth/forgot", routes.forgot)
	mux.HandleFunc("POST /auth/forgot-return", routes.forgotReturn)
	mux.HandleFunc("GET /auth/oauth-mobile-callback", routes.oauthMobileCallback)
	mux.HandleFunc("GET /auth/oauth/{provider}", routes.oauthLink)
	mux.HandleFunc("POST /auth/activate", routes.activate)
	mux.HandleFunc("POST /auth/resend-activation", routes.resendActivation)
	mux.HandleFunc("POST /auth/oauth/{provider}/exists", routes.oauthExists)
	mux.HandleFunc("POST /auth/login", routes.login)
	mux.HandleFunc("POST /auth/register", routes.register)
}

func (a authRoutes) canRegister(w http.ResponseWriter, r *http.Request) {
	canRegister, err := a.service.CanRegister(r.Context(), account.ProviderLocal)
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"register": canRegister})
}

func (a authRoutes) login(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if req.Provider != account.ProviderLocal {
		result, err := a.service.LoginProvider(r.Context(), account.LoginProviderRequest{
			Provider:      req.Provider,
			ProviderToken: req.ProviderToken,
		})
		if err != nil {
			writeAuthProviderError(w, err)
			return
		}
		a.setAuthCookieAndHeader(w, result.JWT)
		w.Header().Set("reload", "true")
		writeJSON(w, http.StatusOK, map[string]bool{"login": true})
		return
	}

	result, err := a.service.LoginLocal(r.Context(), account.LoginLocalRequest{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	a.setAuthCookieAndHeader(w, result.JWT)
	w.Header().Set("reload", "true")
	writeJSON(w, http.StatusOK, map[string]bool{"login": true})
}

func (a authRoutes) forgot(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	forgot, err := a.service.ForgotPassword(r.Context(), req.Email)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]bool{"forgot": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"forgot": forgot})
}

func (a authRoutes) forgotReturn(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	reset, err := a.service.ResetPassword(r.Context(), req.Token, req.Password, req.RepeatPassword)
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"reset": reset})
}

func (a authRoutes) oauthMobileCallback(w http.ResponseWriter, r *http.Request) {
	scheme := strings.TrimSpace(a.cfg.MobileAppScheme)
	if scheme == "" {
		scheme = "postiz://auth/callback"
	}

	params := url.Values{}
	if code := strings.TrimSpace(r.URL.Query().Get("code")); code != "" {
		params.Set("code", code)
	}
	if state := strings.TrimSpace(r.URL.Query().Get("state")); state != "" {
		params.Set("state", state)
	}

	http.Redirect(w, r, scheme+"?"+params.Encode(), http.StatusFound)
}

func (a authRoutes) oauthLink(w http.ResponseWriter, r *http.Request) {
	provider := strings.TrimSpace(r.PathValue("provider"))
	if provider == "" {
		writeTextError(w, http.StatusBadRequest, errors.New("provider is required"))
		return
	}

	if strings.EqualFold(provider, account.ProviderWallet) {
		link, err := a.service.CreateWalletChallenge(r.Context(), r.URL.Query().Get("publicKey"))
		if err != nil {
			writeTextError(w, http.StatusBadRequest, err)
			return
		}

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(link))
		return
	}

	link, err := authOAuthLink(a.cfg, provider, r.URL.Query())
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(link))
}

func (a authRoutes) activate(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	result, ok, err := a.service.Activate(r.Context(), req.Code)
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]bool{"can": false})
		return
	}

	a.setAuthCookieAndHeader(w, result.JWT)
	w.Header().Set("onboarding", "true")
	writeJSON(w, http.StatusOK, map[string]bool{"can": true})
}

func (a authRoutes) resendActivation(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	success, message, err := a.service.ResendActivationEmail(r.Context(), req.Email)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"success": false, "message": err.Error()})
		return
	}
	if !success {
		writeJSON(w, http.StatusOK, map[string]any{"success": false, "message": message})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (a authRoutes) oauthExists(w http.ResponseWriter, r *http.Request) {
	provider := strings.TrimSpace(r.PathValue("provider"))
	if provider == "" {
		writeTextError(w, http.StatusBadRequest, errors.New("provider is required"))
		return
	}

	var req authRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	result, err := a.service.CheckOAuthExists(r.Context(), provider, req.Code, req.RedirectURI)
	if err != nil {
		writeAuthProviderError(w, err)
		return
	}
	if result.Token != "" {
		writeJSON(w, http.StatusOK, map[string]string{"token": result.Token})
		return
	}

	a.setAuthCookieAndHeader(w, result.JWT)
	w.Header().Set("reload", "true")
	writeJSON(w, http.StatusOK, map[string]bool{"login": true})
}

func (a authRoutes) register(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if req.Provider != account.ProviderLocal {
		result, err := a.service.RegisterProvider(r.Context(), account.RegisterProviderRequest{
			Provider:      req.Provider,
			ProviderToken: req.ProviderToken,
			Company:       req.Company,
			IPAddress:     realIP(r),
			UserAgent:     r.UserAgent(),
		})
		if err != nil {
			writeAuthProviderError(w, err)
			return
		}

		a.setAuthCookieAndHeader(w, result.JWT)
		if result.OrganizationID != "" {
			a.setShowOrgCookieAndHeader(w, result.OrganizationID)
		}
		w.Header().Set("onboarding", "true")
		writeJSON(w, http.StatusOK, map[string]bool{"register": true})
		return
	}

	result, err := a.service.RegisterLocal(r.Context(), account.RegisterLocalRequest{
		Email:     req.Email,
		Password:  req.Password,
		Company:   req.Company,
		IPAddress: realIP(r),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	if result.ActivationRequired {
		w.Header().Set("activate", "true")
		writeJSON(w, http.StatusOK, map[string]bool{"activate": true})
		return
	}

	a.setAuthCookieAndHeader(w, result.JWT)
	if result.OrganizationID != "" {
		a.setShowOrgCookieAndHeader(w, result.OrganizationID)
	}
	w.Header().Set("onboarding", "true")
	writeJSON(w, http.StatusOK, map[string]bool{"register": true})
}

func (a authRoutes) setAuthCookieAndHeader(w http.ResponseWriter, jwt string) {
	a.setPostizCookie(w, "auth", jwt)
	if a.cfg.NotSecured {
		w.Header().Set("auth", jwt)
	}
}

func (a authRoutes) setShowOrgCookieAndHeader(w http.ResponseWriter, organizationID string) {
	a.setPostizCookie(w, "showorg", organizationID)
	if a.cfg.NotSecured {
		w.Header().Set("showorg", organizationID)
	}
}

func (a authRoutes) setPostizCookie(w http.ResponseWriter, name string, value string) {
	parts := []string{
		name + "=" + value,
		"Domain=" + cookieDomainFromFrontendURL(a.cfg.FrontendURL),
		"Expires=" + time.Now().Add(365*24*time.Hour).UTC().Format(http.TimeFormat),
	}

	if !a.cfg.NotSecured {
		parts = append(parts, "Secure", "HttpOnly", "SameSite=None")
	}

	w.Header().Add("Set-Cookie", strings.Join(parts, "; "))
}

func cookieDomainFromFrontendURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Hostname() == "" {
		return rawURL
	}

	hostname := parsed.Hostname()
	if net.ParseIP(hostname) != nil || hostname == "localhost" {
		return hostname
	}

	parts := strings.Split(hostname, ".")
	if len(parts) < 3 {
		return "." + hostname
	}

	return "." + strings.Join(parts[len(parts)-2:], ".")
}

func realIP(r *http.Request) string {
	if forwardedFor := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwardedFor != "" {
		parts := strings.Split(forwardedFor, ",")
		return strings.TrimSpace(parts[0])
	}
	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
		return realIP
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host
}

func authOAuthLink(cfg config.Config, provider string, query url.Values) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(provider)) {
	case "GITHUB":
		redirectURI := strings.TrimRight(cfg.FrontendURL, "/") + "/settings"
		values := url.Values{}
		values.Set("client_id", cfg.GitHubClientID)
		values.Set("scope", "user:email")
		values.Set("redirect_uri", redirectURI)
		return "https://github.com/login/oauth/authorize?" + values.Encode(), nil
	case "GOOGLE":
		redirectURI := strings.TrimSpace(query.Get("redirect_uri"))
		if redirectURI == "" {
			redirectURI = strings.TrimRight(cfg.FrontendURL, "/") + "/integrations/social/youtube"
		}
		values := url.Values{}
		values.Set("access_type", "online")
		values.Set("prompt", "consent")
		values.Set("state", "login")
		values.Set("redirect_uri", redirectURI)
		values.Set("scope", "https://www.googleapis.com/auth/userinfo.profile https://www.googleapis.com/auth/userinfo.email")
		values.Set("response_type", "code")
		values.Set("client_id", cfg.YouTubeClientID)
		return "https://accounts.google.com/o/oauth2/v2/auth?" + values.Encode(), nil
	case account.ProviderGeneric:
		if cfg.PostizOAuthAuthURL == "" ||
			cfg.PostizOAuthClientID == "" ||
			cfg.PostizOAuthSecret == "" ||
			cfg.PostizOAuthTokenURL == "" ||
			cfg.PostizOAuthUserURL == "" ||
			cfg.FrontendURL == "" {
			return "", errors.New("POSTIZ_OAUTH environment variables are not set")
		}
		values := url.Values{}
		values.Set("client_id", cfg.PostizOAuthClientID)
		values.Set("scope", "openid profile email")
		values.Set("response_type", "code")
		values.Set("redirect_uri", strings.TrimRight(cfg.FrontendURL, "/")+"/settings")
		return cfg.PostizOAuthAuthURL + "?" + values.Encode(), nil
	case "FARCASTER":
		return "", nil
	default:
		return "", errors.New("Auth provider " + strings.ToUpper(strings.TrimSpace(provider)) + " not found")
	}
}

func writeTextError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	http.Error(w, err.Error(), status)
}

func writeAuthProviderError(w http.ResponseWriter, err error) {
	if errors.Is(err, account.ErrAuthProviderTokenExchangeUnsupported) {
		writeTextError(w, http.StatusNotImplemented, err)
		return
	}
	writeTextError(w, http.StatusBadRequest, err)
}
