package account

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

const (
	ProviderLocal   = "LOCAL"
	ProviderGeneric = "GENERIC"
)

var (
	ErrEmailAlreadyExists   = errors.New("Email already exists")
	ErrInvalidCredentials   = errors.New("Invalid user name or password")
	ErrPlusEmailNotAllowed  = errors.New("Email with plus sign is not allowed")
	ErrRegistrationDisabled = errors.New("Registration is disabled")
	ErrUserNotActivated     = errors.New("User is not activated")
)

type Config struct {
	JWTSecret           string
	DisableRegistration bool
	DisallowPlus        bool
	HasEmailProvider    bool
}

type Store interface {
	OrganizationCount(ctx context.Context) (int, error)
	FindLocalUserByEmail(ctx context.Context, email string) (*User, error)
	ActivateUser(ctx context.Context, id string) error
	UpdateLocalUserPassword(ctx context.Context, id string, password string) (bool, error)
	CreateLocalOrganizationAndUser(ctx context.Context, create CreateLocalOrgUser) (CreatedOrgUser, error)
}

type Service struct {
	cfg   Config
	store Store
}

type User struct {
	ID           string
	Email        string
	PasswordHash string
	ProviderName string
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

type AuthResult struct {
	JWT                string
	OrganizationID     string
	ActivationRequired bool
}

type LoginLocalRequest struct {
	Email    string
	Password string
}

func NewService(cfg Config, store Store) *Service {
	return &Service{
		cfg:   cfg,
		store: store,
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
	if !ok || expiresAt.Before(time.Now()) {
		return false, nil
	}

	return s.store.UpdateLocalUserPassword(ctx, userID, password)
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
