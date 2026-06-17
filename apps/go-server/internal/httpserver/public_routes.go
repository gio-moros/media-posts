package httpserver

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

type publicRoutes struct {
	cfg             config.Config
	subscriptionSvc *subscriptions.Service
}

type publicAgentRequest struct {
	Text   string `json:"text"`
	APIKey string `json:"apiKey"`
}

type trackRequest struct {
	FBCLID     string         `json:"fbclid"`
	Type       string         `json:"tt"`
	Additional map[string]any `json:"additional"`
}

type modifySubscriptionRequest struct {
	Params string `json:"params"`
}

func RegisterPublicRoutes(mux *http.ServeMux, cfg config.Config, subscriptionService ...*subscriptions.Service) {
	var service *subscriptions.Service
	if len(subscriptionService) > 0 {
		service = subscriptionService[0]
	}
	routes := publicRoutes{cfg: cfg, subscriptionSvc: service}
	mux.HandleFunc("POST /public/agent", routes.agent)
	mux.HandleFunc("POST /public/t", routes.track)
	mux.HandleFunc("POST /public/modify-subscription", routes.modifySubscription)
	mux.HandleFunc("GET /public/stream", routes.stream)
}

func (p publicRoutes) agent(w http.ResponseWriter, r *http.Request) {
	var req publicAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if p.cfg.AgentAPIKey == "" || req.APIKey != p.cfg.AgentAPIKey {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeTextError(w, http.StatusNotImplemented, errors.New("public agent insertion is not implemented in the Go migration yet"))
}

func (p publicRoutes) track(w http.ResponseWriter, r *http.Request) {
	var req trackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	trackID := cookieValue(r, "track")
	if trackID == "" {
		trackID = randomTrackID()
		http.SetCookie(w, &http.Cookie{
			Name:     "track",
			Value:    trackID,
			Path:     "/",
			Expires:  time.Now().Add(365 * 24 * time.Hour),
			SameSite: http.SameSiteNoneMode,
			Secure:   !p.cfg.NotSecured,
			HttpOnly: !p.cfg.NotSecured,
		})
	}
	if req.FBCLID != "" && cookieValue(r, "fbclid") == "" {
		http.SetCookie(w, &http.Cookie{
			Name:     "fbclid",
			Value:    req.FBCLID,
			Path:     "/",
			Expires:  time.Now().Add(365 * 24 * time.Hour),
			SameSite: http.SameSiteNoneMode,
			Secure:   !p.cfg.NotSecured,
			HttpOnly: !p.cfg.NotSecured,
		})
	}
	writeJSON(w, http.StatusOK, map[string]string{"track": trackID})
}

func (p publicRoutes) modifySubscription(w http.ResponseWriter, r *http.Request) {
	var req modifySubscriptionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	claims, err := authcompat.VerifyJWT(req.Params, p.cfg.JWTSecret)
	if err != nil || publicStringClaim(claims, "orgId") == "" || publicStringClaim(claims, "billing") == "" {
		writeJSON(w, http.StatusOK, map[string]bool{"success": false})
		return
	}
	if p.subscriptionSvc == nil {
		writeTextError(w, http.StatusNotImplemented, errors.New("public subscription modification is not implemented in the Go migration yet"))
		return
	}
	success, err := p.subscriptionSvc.ModifySubscriptionByOrg(r.Context(), publicStringClaim(claims, "orgId"), publicStringClaim(claims, "billing"))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]bool{"success": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": success})
}

func (p publicRoutes) stream(w http.ResponseWriter, r *http.Request) {
	rawURL := r.URL.Query().Get("url")
	if !strings.HasSuffix(strings.ToLower(rawURL), "mp4") {
		http.Error(w, "Invalid video URL", http.StatusBadRequest)
		return
	}
	writeTextError(w, http.StatusNotImplemented, errors.New("public video streaming proxy is not implemented in the Go migration yet"))
}

func cookieValue(r *http.Request, name string) string {
	cookie, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func publicStringClaim(claims map[string]any, key string) string {
	value, _ := claims[key].(string)
	return value
}

func randomTrackID() string {
	var buf [5]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format("150405.000")))
	}
	return hex.EncodeToString(buf[:])
}
