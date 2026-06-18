package teams

import (
	"context"
	"crypto/rand"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/email"
)

var (
	ErrInvalidInvite = errors.New("invalid team invite")
	ErrNotMember     = errors.New("User is not part of this organization")
	ErrForbidden     = errors.New("You do not have permission to delete this user")
)

type Store interface {
	List(ctx context.Context, orgID string) (TeamResponse, error)
	Membership(ctx context.Context, orgID string, userID string) (*UserOrganization, error)
	DeleteMember(ctx context.Context, orgID string, userID string) (UserOrganization, error)
}

type Service struct {
	store       Store
	frontendURL string
	jwtSecret   string
	emailSender email.Sender
	idGen       func(int) (string, error)
	now         func() time.Time
}

type TeamResponse struct {
	Users []Member `json:"users"`
}

type Member struct {
	Role string   `json:"role"`
	User TeamUser `json:"user"`
}

type TeamUser struct {
	ID                string `json:"id"`
	Email             string `json:"email"`
	SendSuccessEmails bool   `json:"sendSuccessEmails"`
	SendFailureEmails bool   `json:"sendFailureEmails"`
	SendStreakEmails  bool   `json:"sendStreakEmails"`
}

type InviteRequest struct {
	Email     string `json:"email"`
	Role      string `json:"role"`
	SendEmail bool   `json:"sendEmail"`
}

type InviteResponse struct {
	URL string `json:"url"`
}

type UserOrganization struct {
	ID             string    `json:"id"`
	UserID         string    `json:"userId"`
	OrganizationID string    `json:"organizationId"`
	Disabled       bool      `json:"disabled"`
	Role           string    `json:"role"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

func NewService(store Store, frontendURL string, jwtSecret string) *Service {
	return &Service{
		store:       store,
		frontendURL: strings.TrimRight(frontendURL, "/"),
		jwtSecret:   jwtSecret,
		idGen:       randomAlphaNum,
		now:         time.Now,
	}
}

func NewServiceWithEmailSender(store Store, frontendURL string, jwtSecret string, emailSender email.Sender) *Service {
	service := NewService(store, frontendURL, jwtSecret)
	service.emailSender = emailSender
	return service
}

func (s *Service) List(ctx context.Context, orgID string) (TeamResponse, error) {
	if orgID == "" {
		return TeamResponse{}, ErrInvalidInvite
	}
	return s.store.List(ctx, orgID)
}

func (s *Service) Invite(ctx context.Context, orgID string, req InviteRequest) (InviteResponse, error) {
	if orgID == "" || !validInvite(req) {
		return InviteResponse{}, ErrInvalidInvite
	}
	id, err := s.idGen(5)
	if err != nil {
		return InviteResponse{}, err
	}
	payload := map[string]any{
		"email":     req.Email,
		"role":      req.Role,
		"sendEmail": req.SendEmail,
		"orgId":     orgID,
		"timeLimit": s.now().Add(time.Hour).Format("2006-01-02 15:04:05"),
		"id":        id,
	}
	token, err := authcompat.SignJWT(payload, s.jwtSecret)
	if err != nil {
		return InviteResponse{}, err
	}
	url := s.frontendURL + "/?org=" + token
	if req.SendEmail && s.emailSender != nil {
		if err := s.emailSender.SendEmail(ctx, email.Message{
			To:      req.Email,
			Subject: "You have been invited to join an organization",
			HTML:    `You have been invited to join an organization. Click <a href="` + url + `">here</a> to join.<br />The link will expire in 1 hour.`,
		}); err != nil {
			return InviteResponse{}, err
		}
	}
	return InviteResponse{URL: url}, nil
}

func (s *Service) Delete(ctx context.Context, orgID string, currentRole string, userID string) (UserOrganization, error) {
	if orgID == "" || userID == "" {
		return UserOrganization{}, ErrNotMember
	}
	membership, err := s.store.Membership(ctx, orgID, userID)
	if err != nil {
		return UserOrganization{}, err
	}
	if membership == nil {
		return UserOrganization{}, ErrNotMember
	}
	if roleLevel(currentRole) < roleLevel(membership.Role) {
		return UserOrganization{}, ErrForbidden
	}
	return s.store.DeleteMember(ctx, orgID, userID)
}

func validInvite(req InviteRequest) bool {
	if req.Role != "USER" && req.Role != "ADMIN" && req.Role != "COMPLIANCE" {
		return false
	}
	if !req.SendEmail {
		return true
	}
	_, err := mail.ParseAddress(req.Email)
	return err == nil
}

func roleLevel(role string) int {
	switch role {
	case "SUPERADMIN":
		return 2
	case "ADMIN":
		return 1
	case "COMPLIANCE":
		return 0
	default:
		return 0
	}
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
