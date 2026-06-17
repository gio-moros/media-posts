package account

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/email"
)

const (
	ProviderLocal     = "LOCAL"
	ProviderGeneric   = "GENERIC"
	ProviderGitHub    = "GITHUB"
	ProviderGoogle    = "GOOGLE"
	ProviderWallet    = "WALLET"
	ProviderFarcaster = "FARCASTER"
)

const (
	defaultNeynarAPIBaseURL = "https://api.neynar.com"
	defaultNeynarSecretKey  = "00000000-000-0000-000-000000000000"
)

var (
	ErrEmailAlreadyExists                   = errors.New("Email already exists")
	ErrInvalidCredentials                   = errors.New("Invalid user name or password")
	ErrInvalidProviderToken                 = errors.New("Invalid provider token")
	ErrInvalidProviderUser                  = errors.New("Invalid user")
	ErrPlusEmailNotAllowed                  = errors.New("Email with plus sign is not allowed")
	ErrRegistrationDisabled                 = errors.New("Registration is disabled")
	ErrUserNotActivated                     = errors.New("User is not activated")
	ErrAuthProviderTokenExchangeUnsupported = errors.New("auth OAuth provider token exchange is not implemented in the Go migration yet")
)

type Config struct {
	JWTSecret            string
	DisableRegistration  bool
	DisallowPlus         bool
	HasEmailProvider     bool
	FrontendURL          string
	GitHubClientID       string
	GitHubClientSecret   string
	YouTubeClientID      string
	YouTubeClientSecret  string
	PostizOAuthClientID  string
	PostizOAuthSecret    string
	PostizOAuthTokenURL  string
	PostizOAuthUserURL   string
	NeynarSecretKey      string
	NeynarAPIBaseURL     string
	HTTPClient           HTTPDoer
	WalletChallengeStore WalletChallengeStore
	EmailSender          email.Sender
}

type Store interface {
	OrganizationCount(ctx context.Context) (int, error)
	FindLocalUserByEmail(ctx context.Context, email string) (*User, error)
	FindProviderUserByProviderID(ctx context.Context, providerID string, provider string) (*User, error)
	ActivateUser(ctx context.Context, id string) error
	UpdateLocalUserPassword(ctx context.Context, id string, password string) (bool, error)
	CreateLocalOrganizationAndUser(ctx context.Context, create CreateLocalOrgUser) (CreatedOrgUser, error)
	CreateProviderOrganizationAndUser(ctx context.Context, create CreateProviderOrgUser) (CreatedOrgUser, error)
}

type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

type Service struct {
	cfg   Config
	store Store
	now   func() time.Time
}

type User struct {
	ID           string
	Email        string
	PasswordHash string
	ProviderName string
	ProviderID   string
	Activated    bool
	Name         string
	LastName     string
	IsSuperAdmin bool
	Timezone     int
}

type CreateLocalOrgUser struct {
	Email     string
	Password  string
	Company   string
	Activated bool
	IPAddress string
	UserAgent string
}

type CreateProviderOrgUser struct {
	Email      string
	Provider   string
	ProviderID string
	Company    string
	IPAddress  string
	UserAgent  string
}

type CreatedOrgUser struct {
	OrganizationID string
	User           User
}

type RegisterLocalRequest struct {
	Email     string
	Password  string
	Company   string
	IPAddress string
	UserAgent string
}

type RegisterProviderRequest struct {
	Provider      string
	ProviderToken string
	Company       string
	IPAddress     string
	UserAgent     string
}

type AuthResult struct {
	JWT                string
	OrganizationID     string
	ActivationRequired bool
}

type LoginLocalRequest struct {
	Email    string
	Password string
}

type LoginProviderRequest struct {
	Provider      string
	ProviderToken string
}

type OAuthExistsResult struct {
	JWT   string
	Token string
}

type ProviderUser struct {
	ID    string
	Email string
}

func NewService(cfg Config, store Store) *Service {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = http.DefaultClient
	}
	if strings.TrimSpace(cfg.NeynarAPIBaseURL) == "" {
		cfg.NeynarAPIBaseURL = defaultNeynarAPIBaseURL
	}
	if cfg.WalletChallengeStore == nil {
		cfg.WalletChallengeStore = NewInMemoryWalletChallengeStore()
	}
	return &Service{
		cfg:   cfg,
		store: store,
		now:   time.Now,
	}
}

func (s *Service) CanRegister(ctx context.Context, provider string) (bool, error) {
	if !s.cfg.DisableRegistration || provider == ProviderGeneric {
		return true, nil
	}

	count, err := s.store.OrganizationCount(ctx)
	if err != nil {
		return false, err
	}

	return count == 0, nil
}

func (s *Service) RegisterLocal(ctx context.Context, req RegisterLocalRequest) (AuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if s.cfg.DisallowPlus && strings.Contains(email, "+") {
		return AuthResult{}, ErrPlusEmailNotAllowed
	}

	existing, err := s.store.FindLocalUserByEmail(ctx, email)
	if err != nil {
		return AuthResult{}, err
	}
	if existing != nil {
		return AuthResult{}, ErrEmailAlreadyExists
	}

	canRegister, err := s.CanRegister(ctx, ProviderLocal)
	if err != nil {
		return AuthResult{}, err
	}
	if !canRegister {
		return AuthResult{}, ErrRegistrationDisabled
	}

	created, err := s.store.CreateLocalOrganizationAndUser(ctx, CreateLocalOrgUser{
		Email:     email,
		Password:  req.Password,
		Company:   req.Company,
		Activated: !s.cfg.HasEmailProvider,
		IPAddress: req.IPAddress,
		UserAgent: req.UserAgent,
	})
	if err != nil {
		return AuthResult{}, err
	}

	jwt, err := s.jwtForUser(created.User)
	if err != nil {
		return AuthResult{}, err
	}
	if s.cfg.HasEmailProvider {
		if err := s.sendActivationEmail(ctx, created.User, jwt); err != nil {
			return AuthResult{}, err
		}
	}

	return AuthResult{
		JWT:                jwt,
		OrganizationID:     created.OrganizationID,
		ActivationRequired: s.cfg.HasEmailProvider,
	}, nil
}

func (s *Service) LoginLocal(ctx context.Context, req LoginLocalRequest) (AuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	user, err := s.store.FindLocalUserByEmail(ctx, email)
	if err != nil {
		return AuthResult{}, err
	}
	if user == nil || !authcompat.ComparePassword(req.Password, user.PasswordHash) {
		return AuthResult{}, ErrInvalidCredentials
	}
	if !user.Activated {
		return AuthResult{}, ErrUserNotActivated
	}

	jwt, err := s.jwtForUser(*user)
	if err != nil {
		return AuthResult{}, err
	}

	return AuthResult{JWT: jwt}, nil
}

func (s *Service) LoginProvider(ctx context.Context, req LoginProviderRequest) (AuthResult, error) {
	provider := normalizeProvider(req.Provider)
	providerUser, err := s.providerUser(ctx, provider, req.ProviderToken)
	if err != nil {
		return AuthResult{}, err
	}

	user, err := s.store.FindProviderUserByProviderID(ctx, providerUser.ID, provider)
	if err != nil {
		return AuthResult{}, err
	}
	if user == nil {
		return AuthResult{}, ErrInvalidCredentials
	}

	jwt, err := s.jwtForUser(*user)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{JWT: jwt}, nil
}

func (s *Service) RegisterProvider(ctx context.Context, req RegisterProviderRequest) (AuthResult, error) {
	provider := normalizeProvider(req.Provider)
	providerUser, err := s.providerUser(ctx, provider, req.ProviderToken)
	if err != nil {
		return AuthResult{}, err
	}

	existing, err := s.store.FindProviderUserByProviderID(ctx, providerUser.ID, provider)
	if err != nil {
		return AuthResult{}, err
	}
	if existing != nil {
		jwt, err := s.jwtForUser(*existing)
		if err != nil {
			return AuthResult{}, err
		}
		return AuthResult{JWT: jwt}, nil
	}

	canRegister, err := s.CanRegister(ctx, provider)
	if err != nil {
		return AuthResult{}, err
	}
	if !canRegister {
		return AuthResult{}, ErrRegistrationDisabled
	}

	created, err := s.store.CreateProviderOrganizationAndUser(ctx, CreateProviderOrgUser{
		Email:      strings.ToLower(strings.TrimSpace(providerUser.Email)),
		Provider:   provider,
		ProviderID: providerUser.ID,
		Company:    req.Company,
		IPAddress:  req.IPAddress,
		UserAgent:  req.UserAgent,
	})
	if err != nil {
		return AuthResult{}, err
	}

	jwt, err := s.jwtForUser(created.User)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{JWT: jwt, OrganizationID: created.OrganizationID}, nil
}

func (s *Service) ForgotPassword(ctx context.Context, rawEmail string) (bool, error) {
	user, err := s.store.FindLocalUserByEmail(ctx, strings.ToLower(strings.TrimSpace(rawEmail)))
	if err != nil {
		return false, err
	}
	if user == nil || user.ProviderName != ProviderLocal {
		return true, nil
	}

	token, err := authcompat.SignJWT(map[string]any{
		"id":      user.ID,
		"expires": s.now().Add(20 * time.Minute).Format("2006-01-02 15:04:05"),
	}, s.cfg.JWTSecret)
	if err != nil {
		return false, err
	}

	return true, s.sendEmail(ctx, email.Message{
		To:      user.Email,
		Subject: "Reset your password",
		HTML: `You have requested to reset your passsord. <br />Click <a href="` +
			strings.TrimRight(s.cfg.FrontendURL, "/") + "/auth/forgot/" + token +
			`">here</a> to reset your password<br />The link will expire in 20 minutes`,
	})
}

func (s *Service) ResendActivationEmail(ctx context.Context, rawEmail string) (bool, string, error) {
	user, err := s.store.FindLocalUserByEmail(ctx, strings.ToLower(strings.TrimSpace(rawEmail)))
	if err != nil {
		return false, "", err
	}
	if user == nil {
		return false, "User not found", nil
	}
	if user.Activated {
		return false, "Account is already activated", nil
	}

	token, err := s.jwtForUser(*user)
	if err != nil {
		return false, "", err
	}
	if err := s.sendActivationEmail(ctx, *user, token); err != nil {
		return false, "", err
	}
	return true, "", nil
}

func (s *Service) CheckOAuthExists(ctx context.Context, provider string, code string, redirectURI string) (OAuthExistsResult, error) {
	provider = normalizeProvider(provider)
	token, err := s.providerToken(ctx, provider, code, redirectURI)
	if err != nil {
		return OAuthExistsResult{}, err
	}
	if strings.TrimSpace(token) == "" {
		return OAuthExistsResult{}, ErrInvalidProviderToken
	}

	providerUser, err := s.providerUser(ctx, provider, token)
	if err != nil {
		return OAuthExistsResult{}, err
	}

	existing, err := s.store.FindProviderUserByProviderID(ctx, providerUser.ID, provider)
	if err != nil {
		return OAuthExistsResult{}, err
	}
	if existing == nil {
		return OAuthExistsResult{Token: token}, nil
	}

	jwt, err := s.jwtForUser(*existing)
	if err != nil {
		return OAuthExistsResult{}, err
	}
	return OAuthExistsResult{JWT: jwt}, nil
}

func (s *Service) Activate(ctx context.Context, code string) (AuthResult, bool, error) {
	claims, err := authcompat.VerifyJWT(strings.TrimSpace(code), s.cfg.JWTSecret)
	if err != nil {
		return AuthResult{}, false, nil
	}

	userID := strings.TrimSpace(stringClaim(claims, "id"))
	email := strings.ToLower(strings.TrimSpace(stringClaim(claims, "email")))
	activated, _ := claims["activated"].(bool)
	if userID == "" || email == "" || activated {
		return AuthResult{}, false, nil
	}

	user, err := s.store.FindLocalUserByEmail(ctx, email)
	if err != nil {
		return AuthResult{}, false, err
	}
	if user == nil || user.Activated {
		return AuthResult{}, false, nil
	}

	if err := s.store.ActivateUser(ctx, userID); err != nil {
		return AuthResult{}, false, err
	}

	user.Activated = true
	jwt, err := s.jwtForUser(*user)
	if err != nil {
		return AuthResult{}, false, err
	}

	return AuthResult{JWT: jwt}, true, nil
}

func (s *Service) ResetPassword(ctx context.Context, token string, password string, repeatPassword string) (bool, error) {
	if len(password) < 3 || password != repeatPassword {
		return false, nil
	}

	claims, err := authcompat.VerifyJWT(strings.TrimSpace(token), s.cfg.JWTSecret)
	if err != nil {
		return false, nil
	}

	userID := strings.TrimSpace(stringClaim(claims, "id"))
	expires := strings.TrimSpace(stringClaim(claims, "expires"))
	if userID == "" || expires == "" {
		return false, nil
	}

	expiresAt, ok := parseResetExpiration(expires)
	if !ok || expiresAt.Before(s.now()) {
		return false, nil
	}

	return s.store.UpdateLocalUserPassword(ctx, userID, password)
}

func (s *Service) sendActivationEmail(ctx context.Context, user User, token string) error {
	return s.sendEmail(ctx, email.Message{
		To:      user.Email,
		Subject: "Activate your account",
		HTML:    `Click <a href="` + strings.TrimRight(s.cfg.FrontendURL, "/") + "/auth/activate/" + token + `">here</a> to activate your account`,
	})
}

func (s *Service) sendEmail(ctx context.Context, message email.Message) error {
	if s.cfg.EmailSender == nil || !s.cfg.EmailSender.HasProvider() {
		return nil
	}
	return s.cfg.EmailSender.SendEmail(ctx, message)
}

func (s *Service) providerToken(ctx context.Context, provider string, code string, redirectURI string) (string, error) {
	switch normalizeProvider(provider) {
	case ProviderGeneric:
		return s.genericOAuthToken(ctx, code, redirectURI)
	case ProviderGitHub:
		return s.githubOAuthToken(ctx, code)
	case ProviderGoogle:
		return s.googleOAuthToken(ctx, code, redirectURI)
	case ProviderWallet:
		return s.walletOAuthToken(ctx, code)
	case ProviderFarcaster:
		return s.farcasterOAuthToken(ctx, code)
	default:
		return "", ErrAuthProviderTokenExchangeUnsupported
	}
}

func (s *Service) providerUser(ctx context.Context, provider string, token string) (ProviderUser, error) {
	switch normalizeProvider(provider) {
	case ProviderGeneric:
		return s.genericOAuthUser(ctx, token)
	case ProviderGitHub:
		return s.githubOAuthUser(ctx, token)
	case ProviderGoogle:
		return s.googleOAuthUser(ctx, token)
	case ProviderWallet:
		return s.walletOAuthUser(ctx, token)
	case ProviderFarcaster:
		return s.farcasterOAuthUser(ctx, token)
	default:
		return ProviderUser{}, ErrAuthProviderTokenExchangeUnsupported
	}
}

func (s *Service) githubOAuthToken(ctx context.Context, code string) (string, error) {
	if s.cfg.GitHubClientID == "" || s.cfg.GitHubClientSecret == "" || s.cfg.FrontendURL == "" {
		return "", errors.New("GITHUB OAuth environment variables are not set")
	}

	payload := map[string]string{
		"client_id":     s.cfg.GitHubClientID,
		"client_secret": s.cfg.GitHubClientSecret,
		"code":          strings.TrimSpace(code),
		"redirect_uri":  strings.TrimRight(s.cfg.FrontendURL, "/") + "/settings",
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://github.com/login/oauth/access_token", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	var response struct {
		AccessToken string `json:"access_token"`
	}
	if err := s.doJSON(req, &response); err != nil {
		return "", err
	}
	if strings.TrimSpace(response.AccessToken) == "" {
		return "", ErrInvalidProviderToken
	}
	return response.AccessToken, nil
}

func (s *Service) githubOAuthUser(ctx context.Context, token string) (ProviderUser, error) {
	userReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return ProviderUser{}, err
	}
	userReq.Header.Set("Authorization", "token "+strings.TrimSpace(token))
	userReq.Header.Set("Accept", "application/json")
	var userBody struct {
		ID any `json:"id"`
	}
	if err := s.doJSON(userReq, &userBody); err != nil {
		return ProviderUser{}, err
	}

	emailReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user/emails", nil)
	if err != nil {
		return ProviderUser{}, err
	}
	emailReq.Header.Set("Authorization", "token "+strings.TrimSpace(token))
	emailReq.Header.Set("Accept", "application/json")
	var emailBody []struct {
		Email string `json:"email"`
	}
	if err := s.doJSON(emailReq, &emailBody); err != nil {
		return ProviderUser{}, err
	}

	id := strings.TrimSpace(providerIDString(userBody.ID))
	email := ""
	for _, item := range emailBody {
		if strings.TrimSpace(item.Email) != "" {
			email = strings.ToLower(strings.TrimSpace(item.Email))
			break
		}
	}
	if id == "" || email == "" {
		return ProviderUser{}, ErrInvalidProviderUser
	}
	return ProviderUser{ID: id, Email: email}, nil
}

func (s *Service) googleOAuthToken(ctx context.Context, code string, redirectURI string) (string, error) {
	if s.cfg.YouTubeClientID == "" || s.cfg.YouTubeClientSecret == "" || s.cfg.FrontendURL == "" {
		return "", errors.New("GOOGLE OAuth environment variables are not set")
	}

	redirectURI = strings.TrimSpace(redirectURI)
	if redirectURI == "" {
		redirectURI = strings.TrimRight(s.cfg.FrontendURL, "/") + "/integrations/social/youtube"
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", s.cfg.YouTubeClientID)
	form.Set("client_secret", s.cfg.YouTubeClientSecret)
	form.Set("code", strings.TrimSpace(code))
	form.Set("redirect_uri", redirectURI)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	var response struct {
		AccessToken string `json:"access_token"`
	}
	if err := s.doJSON(req, &response); err != nil {
		return "", err
	}
	if strings.TrimSpace(response.AccessToken) == "" {
		return "", ErrInvalidProviderToken
	}
	return response.AccessToken, nil
}

func (s *Service) googleOAuthUser(ctx context.Context, token string) (ProviderUser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.googleapis.com/oauth2/v2/userinfo", nil)
	if err != nil {
		return ProviderUser{}, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	req.Header.Set("Accept", "application/json")

	var body struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := s.doJSON(req, &body); err != nil {
		return ProviderUser{}, err
	}
	id := strings.TrimSpace(body.ID)
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if id == "" || email == "" {
		return ProviderUser{}, ErrInvalidProviderUser
	}
	return ProviderUser{ID: id, Email: email}, nil
}

func (s *Service) farcasterOAuthToken(ctx context.Context, code string) (string, error) {
	signerUUID, err := farcasterSignerUUIDFromCode(code)
	if err != nil {
		return "", err
	}

	status, err := s.lookupFarcasterSigner(ctx, signerUUID)
	if err != nil {
		return "", err
	}
	if status.Status != "approved" {
		return "", nil
	}
	return signerUUID, nil
}

func (s *Service) farcasterOAuthUser(ctx context.Context, token string) (ProviderUser, error) {
	status, err := s.lookupFarcasterSigner(ctx, token)
	if err != nil {
		return ProviderUser{}, err
	}
	if status.Status != "approved" {
		return ProviderUser{}, ErrInvalidProviderUser
	}

	fid := strings.TrimSpace(providerIDString(status.FID))
	if fid == "" {
		return ProviderUser{}, ErrInvalidProviderUser
	}
	id := "farcaster_" + fid
	return ProviderUser{ID: id, Email: id}, nil
}

type farcasterSignerStatus struct {
	Status string `json:"status"`
	FID    any    `json:"fid"`
}

func farcasterSignerUUIDFromCode(code string) (string, error) {
	raw, err := base64Decode(strings.TrimSpace(code))
	if err != nil {
		return "", ErrInvalidProviderToken
	}

	var body struct {
		SignerUUID string `json:"signer_uuid"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return "", ErrInvalidProviderToken
	}
	signerUUID := strings.TrimSpace(body.SignerUUID)
	if signerUUID == "" {
		return "", ErrInvalidProviderToken
	}
	return signerUUID, nil
}

func (s *Service) lookupFarcasterSigner(ctx context.Context, signerUUID string) (farcasterSignerStatus, error) {
	signerUUID = strings.TrimSpace(signerUUID)
	if signerUUID == "" {
		return farcasterSignerStatus{}, ErrInvalidProviderToken
	}

	query := url.Values{}
	query.Set("signer_uuid", signerUUID)
	endpoint := strings.TrimRight(s.cfg.NeynarAPIBaseURL, "/") + "/v2/farcaster/signer/?" + query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return farcasterSignerStatus{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", neynarSecretKey(s.cfg.NeynarSecretKey))

	var status farcasterSignerStatus
	if err := s.doJSON(req, &status); err != nil {
		return farcasterSignerStatus{}, err
	}
	status.Status = strings.TrimSpace(status.Status)
	return status, nil
}

func neynarSecretKey(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return defaultNeynarSecretKey
	}
	return value
}

func (s *Service) genericOAuthToken(ctx context.Context, code string, _ string) (string, error) {
	if s.cfg.PostizOAuthTokenURL == "" ||
		s.cfg.PostizOAuthClientID == "" ||
		s.cfg.PostizOAuthSecret == "" ||
		s.cfg.PostizOAuthUserURL == "" ||
		s.cfg.FrontendURL == "" {
		return "", errors.New("POSTIZ_OAUTH environment variables are not set")
	}

	redirectURI := strings.TrimRight(s.cfg.FrontendURL, "/") + "/settings"

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", s.cfg.PostizOAuthClientID)
	form.Set("client_secret", s.cfg.PostizOAuthSecret)
	form.Set("code", strings.TrimSpace(code))
	form.Set("redirect_uri", redirectURI)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.PostizOAuthTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", ErrInvalidProviderToken
	}

	var body struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	if strings.TrimSpace(body.AccessToken) == "" {
		return "", ErrInvalidProviderToken
	}
	return body.AccessToken, nil
}

func (s *Service) genericOAuthUser(ctx context.Context, token string) (ProviderUser, error) {
	if s.cfg.PostizOAuthUserURL == "" {
		return ProviderUser{}, errors.New("POSTIZ_OAUTH environment variables are not set")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.PostizOAuthUserURL, nil)
	if err != nil {
		return ProviderUser{}, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	req.Header.Set("Accept", "application/json")

	resp, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		return ProviderUser{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ProviderUser{}, ErrInvalidProviderUser
	}

	var body struct {
		Email string `json:"email"`
		Sub   string `json:"sub"`
		ID    string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return ProviderUser{}, err
	}
	id := strings.TrimSpace(body.Sub)
	if id == "" {
		id = strings.TrimSpace(body.ID)
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if id == "" || email == "" {
		return ProviderUser{}, ErrInvalidProviderUser
	}

	return ProviderUser{ID: id, Email: email}, nil
}

func (s *Service) doJSON(req *http.Request, target any) error {
	resp, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, resp.Body)
		return ErrInvalidProviderToken
	}
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return err
	}
	return nil
}

func (s *Service) jwtForUser(user User) (string, error) {
	claims := map[string]any{
		"id":                user.ID,
		"email":             user.Email,
		"providerName":      user.ProviderName,
		"activated":         user.Activated,
		"isSuperAdmin":      user.IsSuperAdmin,
		"name":              user.Name,
		"lastName":          user.LastName,
		"timezone":          user.Timezone,
		"sendSuccessEmails": true,
		"sendFailureEmails": true,
		"sendStreakEmails":  true,
	}

	return authcompat.SignJWT(claims, s.cfg.JWTSecret)
}

func normalizeProvider(provider string) string {
	return strings.ToUpper(strings.TrimSpace(provider))
}

func providerIDString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		return ""
	}
}

func base64Decode(value string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(value)
	if err == nil {
		return raw, nil
	}
	return base64.RawStdEncoding.DecodeString(value)
}

func stringClaim(claims map[string]any, key string) string {
	value, ok := claims[key].(string)
	if !ok {
		return ""
	}
	return value
}

func parseResetExpiration(value string) (time.Time, bool) {
	for _, layout := range []string{
		"2006-01-02 15:04:05",
		time.RFC3339,
		time.RFC3339Nano,
	} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}
