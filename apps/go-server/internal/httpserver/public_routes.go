package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/publicagent"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
)

type publicRoutes struct {
	cfg             config.Config
	subscriptionSvc *subscriptions.Service
	agentSvc        *publicagent.Service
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

const publicStreamMaxRedirects = 5

var (
	errPublicStreamBlocked         = errors.New("blocked public stream url")
	errPublicStreamRedirectNoURL   = errors.New("public stream redirect without location")
	errPublicStreamInvalidRedirect = errors.New("invalid public stream redirect target")
	errPublicStreamTooManyRedirect = errors.New("too many public stream redirects")
	publicStreamClient             = newPublicStreamHTTPClient()
)

func RegisterPublicRoutes(mux *http.ServeMux, cfg config.Config, subscriptionService *subscriptions.Service, agentService *publicagent.Service) {
	routes := publicRoutes{cfg: cfg, subscriptionSvc: subscriptionService, agentSvc: agentService}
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
	if p.agentSvc == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	result, err := p.agentSvc.NewPost(r.Context(), req.Text)
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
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
		writeJSON(w, http.StatusOK, map[string]bool{"success": false})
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

	resp, err := fetchPublicStream(r.Context(), rawURL)
	if err != nil {
		switch {
		case errors.Is(err, errPublicStreamBlocked):
			http.Error(w, "Blocked URL", http.StatusBadRequest)
		case errors.Is(err, errPublicStreamRedirectNoURL):
			http.Error(w, "Redirect without Location", http.StatusBadGateway)
		case errors.Is(err, errPublicStreamInvalidRedirect):
			http.Error(w, "Invalid redirect target", http.StatusBadRequest)
		case errors.Is(err, errPublicStreamTooManyRedirect):
			http.Error(w, "Too many redirects", http.StatusLoopDetected)
		default:
			writeTextError(w, http.StatusBadGateway, err)
		}
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		http.Error(w, "Upstream error: "+resp.Status, resp.StatusCode)
		return
	}

	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	copyResponseHeader(w, resp, "Content-Range")
	copyResponseHeader(w, resp, "Content-Length")
	if acceptRanges := strings.TrimSpace(resp.Header.Get("Accept-Ranges")); acceptRanges != "" {
		w.Header().Set("Accept-Ranges", acceptRanges)
	} else {
		w.Header().Set("Accept-Ranges", "bytes")
	}
	if resp.StatusCode == http.StatusPartialContent {
		w.WriteHeader(http.StatusPartialContent)
	}
	_, _ = io.Copy(w, resp.Body)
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

func fetchPublicStream(ctx context.Context, rawURL string) (*http.Response, error) {
	currentURL := strings.TrimSpace(rawURL)
	for hop := 0; hop <= publicStreamMaxRedirects; hop++ {
		parsed, err := parsePublicStreamURL(currentURL)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("create public stream request: %w", err)
		}
		resp, err := publicStreamClient.Do(req)
		if err != nil {
			if errors.Is(err, errPublicStreamBlocked) {
				return nil, err
			}
			return nil, fmt.Errorf("fetch public stream: %w", err)
		}
		if resp.StatusCode < http.StatusMultipleChoices || resp.StatusCode >= http.StatusBadRequest {
			return resp, nil
		}

		location := strings.TrimSpace(resp.Header.Get("Location"))
		_ = resp.Body.Close()
		if location == "" {
			return nil, errPublicStreamRedirectNoURL
		}
		nextURL, err := parsed.Parse(location)
		if err != nil {
			return nil, errPublicStreamInvalidRedirect
		}
		currentURL = nextURL.String()
	}
	return nil, errPublicStreamTooManyRedirect
}

func parsePublicStreamURL(rawURL string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errPublicStreamBlocked, err)
	}
	if err := validatePublicStreamURL(parsed); err != nil {
		return nil, err
	}
	return parsed, nil
}

func validatePublicStreamURL(parsed *url.URL) error {
	if parsed == nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
		return errPublicStreamBlocked
	}
	if ip := net.ParseIP(parsed.Hostname()); ip != nil && !isPublicStreamIP(ip) {
		return errPublicStreamBlocked
	}
	return nil
}

func newPublicStreamHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = safePublicStreamDialContext
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: &publicStreamSafeTransport{base: transport},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

type publicStreamSafeTransport struct {
	base http.RoundTripper
}

func (t *publicStreamSafeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := validatePublicStreamURL(req.URL); err != nil {
		return nil, err
	}
	return t.base.RoundTrip(req)
}

func safePublicStreamDialContext(ctx context.Context, network string, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errPublicStreamBlocked, err)
	}
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicStreamIP(ip) {
			return nil, errPublicStreamBlocked
		}
		var dialer net.Dialer
		return dialer.DialContext(ctx, network, address)
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("%w: resolve %s", errPublicStreamBlocked, host)
	}
	for _, resolved := range ips {
		if !isPublicStreamIP(resolved.IP) {
			return nil, errPublicStreamBlocked
		}
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
}

func isPublicStreamIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || !ip.IsGlobalUnicast() {
		return false
	}
	for _, reserved := range publicStreamReservedIPRanges {
		if reserved.Contains(ip) {
			return false
		}
	}
	return true
}

func copyResponseHeader(w http.ResponseWriter, resp *http.Response, name string) {
	if value := strings.TrimSpace(resp.Header.Get(name)); value != "" {
		w.Header().Set(name, value)
	}
}

var publicStreamReservedIPRanges = mustPublicStreamCIDRs(
	"0.0.0.0/8",
	"100.64.0.0/10",
	"169.254.0.0/16",
	"192.0.0.0/24",
	"192.0.2.0/24",
	"198.18.0.0/15",
	"198.51.100.0/24",
	"203.0.113.0/24",
	"240.0.0.0/4",
	"::/128",
	"::1/128",
	"64:ff9b::/96",
	"100::/64",
	"2001::/23",
	"2001:2::/48",
	"2001:db8::/32",
	"fc00::/7",
	"fe80::/10",
	"ff00::/8",
)

func mustPublicStreamCIDRs(values ...string) []*net.IPNet {
	ranges := make([]*net.IPNet, 0, len(values))
	for _, value := range values {
		_, cidr, err := net.ParseCIDR(value)
		if err != nil {
			panic(err)
		}
		ranges = append(ranges, cidr)
	}
	return ranges
}
