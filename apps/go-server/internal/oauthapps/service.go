package oauthapps

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

var (
	ErrInvalidApp     = errors.New("invalid OAuth app")
	ErrOnlyOneApp     = errors.New("You can only have one OAuth application per organization")
	ErrNoApp          = errors.New("No OAuth app found")
	ErrInvalidClient  = errors.New("invalid_client")
	ErrInvalidGrant   = errors.New("invalid_grant")
	ErrExpiredGrant   = errors.New("Code has expired")
	ErrInvalidApprove = errors.New("invalid OAuth approval")
)

type Store interface {
	GetByOrgID(ctx context.Context, orgID string) (*App, error)
	GetByClientID(ctx context.Context, clientID string) (*App, error)
	Create(ctx context.Context, orgID string, req CreateRecord) (App, error)
	Update(ctx context.Context, orgID string, req UpdateRecord) (*App, error)
	Delete(ctx context.Context, orgID string) error
	RotateSecret(ctx context.Context, orgID string, encryptedSecret string) error
	RevokeAllForApp(ctx context.Context, appID string) error
	CreateAuthorization(ctx context.Context, req AuthorizationRecord) error
	FindByCode(ctx context.Context, encryptedCode string) (*Authorization, error)
	ExchangeCodeForToken(ctx context.Context, authorizationID string, encryptedToken string) (TokenExchangeRecord, error)
}

type Service struct {
	store     Store
	jwtSecret string
	idGen     func() string
	keyGen    func(int) (string, error)
	now       func() time.Time
}

type App struct {
	ID                    string     `json:"id"`
	OrganizationID        string     `json:"organizationId"`
	Name                  string     `json:"name"`
	Description           *string    `json:"description"`
	PictureID             *string    `json:"pictureId"`
	RedirectURL           string     `json:"redirectUrl"`
	ClientID              string     `json:"clientId"`
	EncryptedClientSecret string     `json:"-"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
	DeletedAt             *time.Time `json:"deletedAt"`
	Picture               *Picture   `json:"picture"`
}

type Picture struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

type Authorization struct {
	ID                string     `json:"id"`
	OAuthAppID        string     `json:"oauthAppId"`
	UserID            string     `json:"userId"`
	OrganizationID    string     `json:"organizationId"`
	AccessToken       *string    `json:"accessToken"`
	AuthorizationCode *string    `json:"authorizationCode"`
	CodeExpiresAt     *time.Time `json:"codeExpiresAt"`
	RevokedAt         *time.Time `json:"revokedAt"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

type AuthorizationRecord struct {
	ID             string
	OAuthAppID     string
	UserID         string
	OrganizationID string
	EncryptedCode  string
	CodeExpiresAt  time.Time
}

type CreateRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	PictureID   *string `json:"pictureId"`
	RedirectURL string  `json:"redirectUrl"`
}

type UpdateRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	PictureID   *string `json:"pictureId"`
	RedirectURL *string `json:"redirectUrl"`
}

type CreateRecord struct {
	ID                    string
	Name                  string
	Description           *string
	PictureID             *string
	RedirectURL           string
	ClientID              string
	EncryptedClientSecret string
}

type UpdateRecord struct {
	Name           *string
	Description    *string
	PictureID      *string
	RedirectURL    *string
	HasDescription bool
	HasPictureID   bool
}

type AppWithSecret struct {
	App
	ClientSecret string `json:"clientSecret"`
}

type DeleteResponse struct {
	Success bool `json:"success"`
}

type RotateSecretResponse struct {
	ClientSecret string `json:"clientSecret"`
}

type AuthorizeResponse struct {
	App   AuthorizeApp `json:"app"`
	State string       `json:"state,omitempty"`
}

type AuthorizeApp struct {
	Name        string   `json:"name"`
	Description *string  `json:"description"`
	Picture     *Picture `json:"picture"`
	ClientID    string   `json:"clientId"`
	RedirectURL string   `json:"redirectUrl"`
}

type ApproveRequest struct {
	ClientID string `json:"client_id"`
	State    string `json:"state"`
	Action   string `json:"action"`
}

type RedirectResponse struct {
	Redirect string `json:"redirect"`
}

type TokenRequest struct {
	GrantType    string `json:"grant_type"`
	Code         string `json:"code"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

type TokenResponse struct {
	ID          string  `json:"id"`
	Cus         *string `json:"cus"`
	AccessToken string  `json:"access_token"`
	TokenType   string  `json:"token_type"`
}

type TokenExchangeRecord struct {
	OrganizationID string
	PaymentID      *string
}

func NewService(store Store, jwtSecret string) *Service {
	return &Service{
		store:     store,
		jwtSecret: jwtSecret,
		idGen:     randomUUID,
		keyGen:    randomAlphaNum,
		now:       time.Now,
	}
}

func (s *Service) Get(ctx context.Context, orgID string) (*App, error) {
	if orgID == "" {
		return nil, ErrInvalidApp
	}
	return s.store.GetByOrgID(ctx, orgID)
}

func (s *Service) Create(ctx context.Context, orgID string, req CreateRequest) (AppWithSecret, error) {
	if orgID == "" || !validCreate(req) {
		return AppWithSecret{}, ErrInvalidApp
	}

	existing, err := s.store.GetByOrgID(ctx, orgID)
	if err != nil {
		return AppWithSecret{}, err
	}
	if existing != nil {
		return AppWithSecret{}, ErrOnlyOneApp
	}

	clientIDPart, err := s.keyGen(32)
	if err != nil {
		return AppWithSecret{}, err
	}
	secretPart, err := s.keyGen(48)
	if err != nil {
		return AppWithSecret{}, err
	}
	clientID := "pca_" + clientIDPart
	clientSecret := "pcs_" + secretPart
	encryptedSecret, err := authcompat.FixedEncryption(clientSecret, s.jwtSecret)
	if err != nil {
		return AppWithSecret{}, err
	}

	app, err := s.store.Create(ctx, orgID, CreateRecord{
		ID:                    s.idGen(),
		Name:                  strings.TrimSpace(req.Name),
		Description:           req.Description,
		PictureID:             req.PictureID,
		RedirectURL:           strings.TrimSpace(req.RedirectURL),
		ClientID:              clientID,
		EncryptedClientSecret: encryptedSecret,
	})
	if err != nil {
		return AppWithSecret{}, err
	}
	return AppWithSecret{App: app, ClientSecret: clientSecret}, nil
}

func (s *Service) Update(ctx context.Context, orgID string, req UpdateRequest) (*App, error) {
	if orgID == "" {
		return nil, ErrInvalidApp
	}

	record := UpdateRecord{
		Description:    req.Description,
		PictureID:      req.PictureID,
		HasDescription: req.Description != nil,
		HasPictureID:   req.PictureID != nil,
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		name := strings.TrimSpace(*req.Name)
		if len(name) > 100 {
			return nil, ErrInvalidApp
		}
		record.Name = &name
	}
	if req.RedirectURL != nil && strings.TrimSpace(*req.RedirectURL) != "" {
		redirectURL := strings.TrimSpace(*req.RedirectURL)
		if !validRedirectURL(redirectURL) {
			return nil, ErrInvalidApp
		}
		record.RedirectURL = &redirectURL
	}
	if req.Description != nil && len(*req.Description) > 500 {
		return nil, ErrInvalidApp
	}

	return s.store.Update(ctx, orgID, record)
}

func (s *Service) Delete(ctx context.Context, orgID string) (DeleteResponse, error) {
	if orgID == "" {
		return DeleteResponse{}, ErrInvalidApp
	}
	app, err := s.store.GetByOrgID(ctx, orgID)
	if err != nil {
		return DeleteResponse{}, err
	}
	if app == nil {
		return DeleteResponse{}, ErrNoApp
	}
	if err := s.store.RevokeAllForApp(ctx, app.ID); err != nil {
		return DeleteResponse{}, err
	}
	if err := s.store.Delete(ctx, orgID); err != nil {
		return DeleteResponse{}, err
	}
	return DeleteResponse{Success: true}, nil
}

func (s *Service) RotateSecret(ctx context.Context, orgID string) (RotateSecretResponse, error) {
	if orgID == "" {
		return RotateSecretResponse{}, ErrInvalidApp
	}
	app, err := s.store.GetByOrgID(ctx, orgID)
	if err != nil {
		return RotateSecretResponse{}, err
	}
	if app == nil {
		return RotateSecretResponse{}, ErrNoApp
	}

	secretPart, err := s.keyGen(48)
	if err != nil {
		return RotateSecretResponse{}, err
	}
	clientSecret := "pcs_" + secretPart
	encryptedSecret, err := authcompat.FixedEncryption(clientSecret, s.jwtSecret)
	if err != nil {
		return RotateSecretResponse{}, err
	}
	if err := s.store.RotateSecret(ctx, orgID, encryptedSecret); err != nil {
		return RotateSecretResponse{}, err
	}
	return RotateSecretResponse{ClientSecret: clientSecret}, nil
}

func (s *Service) Authorize(ctx context.Context, clientID string, responseType string, state string) (AuthorizeResponse, error) {
	if strings.TrimSpace(clientID) == "" || responseType != "code" {
		return AuthorizeResponse{}, ErrInvalidApp
	}
	app, err := s.store.GetByClientID(ctx, strings.TrimSpace(clientID))
	if err != nil {
		return AuthorizeResponse{}, err
	}
	if app == nil {
		return AuthorizeResponse{}, ErrInvalidClient
	}
	return AuthorizeResponse{
		App: AuthorizeApp{
			Name:        app.Name,
			Description: app.Description,
			Picture:     app.Picture,
			ClientID:    app.ClientID,
			RedirectURL: app.RedirectURL,
		},
		State: state,
	}, nil
}

func (s *Service) Approve(ctx context.Context, userID string, orgID string, req ApproveRequest) (RedirectResponse, error) {
	if userID == "" || orgID == "" || strings.TrimSpace(req.ClientID) == "" || (req.Action != "approve" && req.Action != "deny") {
		return RedirectResponse{}, ErrInvalidApprove
	}
	app, err := s.store.GetByClientID(ctx, strings.TrimSpace(req.ClientID))
	if err != nil {
		return RedirectResponse{}, err
	}
	if app == nil {
		return RedirectResponse{}, ErrInvalidClient
	}

	if req.Action == "deny" {
		return redirectResponse(app.RedirectURL, map[string]string{
			"error": "access_denied",
			"state": req.State,
		})
	}

	code, err := s.createAuthorizationCode(ctx, app.ID, userID, orgID)
	if err != nil {
		return RedirectResponse{}, err
	}
	return redirectResponse(app.RedirectURL, map[string]string{
		"code":  code,
		"state": req.State,
	})
}

func (s *Service) ExchangeCodeForToken(ctx context.Context, req TokenRequest) (TokenResponse, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.ClientID) == "" || strings.TrimSpace(req.ClientSecret) == "" {
		return TokenResponse{}, ErrInvalidGrant
	}
	app, err := s.store.GetByClientID(ctx, strings.TrimSpace(req.ClientID))
	if err != nil {
		return TokenResponse{}, err
	}
	if app == nil {
		return TokenResponse{}, ErrInvalidClient
	}
	encryptedSecret, err := authcompat.FixedEncryption(req.ClientSecret, s.jwtSecret)
	if err != nil {
		return TokenResponse{}, err
	}
	if app.EncryptedClientSecret != encryptedSecret {
		return TokenResponse{}, ErrInvalidClient
	}

	encryptedCode, err := authcompat.FixedEncryption(req.Code, s.jwtSecret)
	if err != nil {
		return TokenResponse{}, err
	}
	authorization, err := s.store.FindByCode(ctx, encryptedCode)
	if err != nil {
		return TokenResponse{}, err
	}
	if authorization == nil || authorization.OAuthAppID != app.ID {
		return TokenResponse{}, ErrInvalidGrant
	}
	if authorization.CodeExpiresAt == nil || s.now().After(*authorization.CodeExpiresAt) {
		return TokenResponse{}, ErrExpiredGrant
	}

	tokenPart, err := s.keyGen(40)
	if err != nil {
		return TokenResponse{}, err
	}
	token := "pos_" + tokenPart
	encryptedToken, err := authcompat.FixedEncryption(token, s.jwtSecret)
	if err != nil {
		return TokenResponse{}, err
	}
	exchanged, err := s.store.ExchangeCodeForToken(ctx, authorization.ID, encryptedToken)
	if err != nil {
		return TokenResponse{}, err
	}
	return TokenResponse{
		ID:          exchanged.OrganizationID,
		Cus:         exchanged.PaymentID,
		AccessToken: token,
		TokenType:   "bearer",
	}, nil
}

func (s *Service) createAuthorizationCode(ctx context.Context, oauthAppID string, userID string, orgID string) (string, error) {
	code, err := s.keyGen(32)
	if err != nil {
		return "", err
	}
	encryptedCode, err := authcompat.FixedEncryption(code, s.jwtSecret)
	if err != nil {
		return "", err
	}
	if err := s.store.CreateAuthorization(ctx, AuthorizationRecord{
		ID:             s.idGen(),
		OAuthAppID:     oauthAppID,
		UserID:         userID,
		OrganizationID: orgID,
		EncryptedCode:  encryptedCode,
		CodeExpiresAt:  s.now().Add(10 * time.Minute),
	}); err != nil {
		return "", err
	}
	return code, nil
}

func redirectResponse(base string, params map[string]string) (RedirectResponse, error) {
	redirectURL, err := url.Parse(base)
	if err != nil || redirectURL.Scheme == "" || redirectURL.Host == "" {
		return RedirectResponse{}, ErrInvalidApp
	}
	query := redirectURL.Query()
	for key, value := range params {
		if value == "" {
			continue
		}
		query.Set(key, value)
	}
	redirectURL.RawQuery = query.Encode()
	return RedirectResponse{Redirect: redirectURL.String()}, nil
}

func validCreate(req CreateRequest) bool {
	name := strings.TrimSpace(req.Name)
	redirectURL := strings.TrimSpace(req.RedirectURL)
	return name != "" && len(name) <= 100 && lenValue(req.Description) <= 500 && validRedirectURL(redirectURL)
}

func lenValue(value *string) int {
	if value == nil {
		return 0
	}
	return len(*value)
}

func validRedirectURL(value string) bool {
	if value == "" || strings.ContainsAny(value, " \t\r\n") {
		return false
	}
	candidate := value
	if !strings.Contains(candidate, "://") {
		candidate = "https://" + candidate
	}
	parsed, err := url.Parse(candidate)
	if err != nil || parsed.Host == "" {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

func randomAlphaNum(length int) (string, error) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	if length <= 0 {
		return "", nil
	}
	bytes := make([]byte, length)
	random := make([]byte, length)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	for index, value := range random {
		bytes[index] = alphabet[int(value)%len(alphabet)]
	}
	return string(bytes), nil
}

func randomUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
