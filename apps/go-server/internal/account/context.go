package account

import (
	"context"
	"errors"
	"strings"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

var (
	ErrForbidden         = errors.New("Forbidden")
	ErrNoAPIKey          = errors.New("No API Key found")
	ErrInvalidAPIKey     = errors.New("Invalid API key")
	ErrInvalidOAuthToken = errors.New("Invalid OAuth token")
)

type ContextConfig struct {
	JWTSecret string
}

type AuthContextRequest struct {
	Token              string
	ShowOrganizationID string
	ImpersonateID      string
}

type AuthContext struct {
	User          User
	Organization  Organization
	Impersonating bool
}

type Organization struct {
	ID           string
	Name         string
	APIKey       string
	IsTrailing   bool
	AllowTrial   bool
	StreakSince  *string
	Users        []OrganizationUser
	Subscription *Subscription
}

type OrganizationUser struct {
	Role     string
	Disabled bool
	UserID   string
}

type Subscription struct {
	SubscriptionTier string
	TotalChannels    int
	IsLifetime       bool
}

type ContextStore interface {
	UserByID(ctx context.Context, id string) (*User, error)
	OrganizationsByUserID(ctx context.Context, userID string) ([]Organization, error)
	UpdateOrganizationAPIKey(ctx context.Context, orgID string) (string, error)
}

type PublicContextStore interface {
	OrganizationByAPIKey(ctx context.Context, apiKey string) (*Organization, error)
	OrganizationByOAuthToken(ctx context.Context, token string) (*Organization, error)
}

type ContextResolver struct {
	cfg   ContextConfig
	store ContextStore
}

func NewContextResolver(cfg ContextConfig, store ContextStore) *ContextResolver {
	return &ContextResolver{cfg: cfg, store: store}
}

func (r *ContextResolver) Resolve(ctx context.Context, req AuthContextRequest) (AuthContext, error) {
	claims, err := authcompat.VerifyJWT(req.Token, r.cfg.JWTSecret)
	if err != nil {
		return AuthContext{}, ErrForbidden
	}

	userID, ok := claims["id"].(string)
	if !ok || userID == "" {
		return AuthContext{}, ErrForbidden
	}

	user, err := r.store.UserByID(ctx, userID)
	if err != nil {
		return AuthContext{}, err
	}
	if user == nil || !user.Activated {
		return AuthContext{}, ErrForbidden
	}

	orgs, err := r.store.OrganizationsByUserID(ctx, user.ID)
	if err != nil {
		return AuthContext{}, err
	}

	enabled := make([]Organization, 0, len(orgs))
	for _, org := range orgs {
		if len(org.Users) == 0 || org.Users[0].Disabled {
			continue
		}
		enabled = append(enabled, org)
	}
	if len(enabled) == 0 {
		return AuthContext{}, ErrForbidden
	}

	selected := enabled[0]
	if req.ShowOrganizationID != "" {
		for _, org := range enabled {
			if org.ID == req.ShowOrganizationID {
				selected = org
				break
			}
		}
	}

	if selected.APIKey == "" {
		apiKey, err := r.store.UpdateOrganizationAPIKey(ctx, selected.ID)
		if err != nil {
			return AuthContext{}, err
		}
		selected.APIKey = apiKey
	}

	return AuthContext{
		User:          *user,
		Organization:  selected,
		Impersonating: req.ImpersonateID != "",
	}, nil
}

func (r *ContextResolver) ResolvePublic(ctx context.Context, authorization string) (AuthContext, error) {
	token := strings.TrimSpace(authorization)
	if token == "" {
		return AuthContext{}, ErrNoAPIKey
	}

	store, ok := r.store.(PublicContextStore)
	if !ok {
		return AuthContext{}, ErrForbidden
	}

	var (
		org *Organization
		err error
	)
	if strings.HasPrefix(token, "pos_") {
		org, err = store.OrganizationByOAuthToken(ctx, token)
		if err != nil {
			return AuthContext{}, err
		}
		if org == nil {
			return AuthContext{}, ErrInvalidOAuthToken
		}
	} else {
		org, err = store.OrganizationByAPIKey(ctx, token)
		if err != nil {
			return AuthContext{}, err
		}
		if org == nil {
			return AuthContext{}, ErrInvalidAPIKey
		}
	}

	if len(org.Users) == 0 {
		org.Users = []OrganizationUser{{Role: "SUPERADMIN"}}
	}

	return AuthContext{
		User: User{
			ID:           "public-api",
			Activated:    true,
			IsSuperAdmin: true,
			ProviderName: ProviderGeneric,
		},
		Organization: *org,
	}, nil
}
