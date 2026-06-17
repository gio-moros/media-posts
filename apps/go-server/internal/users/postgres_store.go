package users

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

type PostgresStore struct {
	db           *sql.DB
	jwtSecret    string
	idGenerator  func() string
	randomString func(int) (string, error)
}

func NewPostgresStore(db *sql.DB, jwtSecret string) *PostgresStore {
	return &PostgresStore{db: db, jwtSecret: jwtSecret, idGenerator: newUUID, randomString: secureRandomString}
}

func (s *PostgresStore) Personal(ctx context.Context, userID string) (Personal, error) {
	const query = `SELECT u.id, u.name, u.bio, m.id, m.path FROM "User" u LEFT JOIN "Media" m ON m.id = u."pictureId" WHERE u.id = $1 LIMIT 1`

	return scanPersonal(s.db.QueryRowContext(ctx, query, userID))
}

func (s *PostgresStore) UpdatePersonal(ctx context.Context, userID string, req PersonalRequest) error {
	const query = `UPDATE "User" SET name = $2, bio = $3, "pictureId" = NULLIF($4, ''), "updatedAt" = NOW() WHERE id = $1`

	_, err := s.db.ExecContext(ctx, query, userID, req.Fullname, req.Bio, req.PictureID)
	return err
}

func (s *PostgresStore) EmailNotifications(ctx context.Context, userID string) (EmailNotifications, error) {
	const query = `SELECT "sendSuccessEmails", "sendFailureEmails", "sendStreakEmails" FROM "User" WHERE id = $1 LIMIT 1`

	var row EmailNotifications
	if err := s.db.QueryRowContext(ctx, query, userID).Scan(&row.SendSuccessEmails, &row.SendFailureEmails, &row.SendStreakEmails); err != nil {
		return EmailNotifications{}, err
	}
	return row, nil
}

func (s *PostgresStore) UpdateEmailNotifications(ctx context.Context, userID string, req EmailNotifications) error {
	const query = `UPDATE "User" SET "sendSuccessEmails" = $2, "sendFailureEmails" = $3, "sendStreakEmails" = $4, "updatedAt" = NOW() WHERE id = $1`

	_, err := s.db.ExecContext(ctx, query, userID, req.SendSuccessEmails, req.SendFailureEmails, req.SendStreakEmails)
	return err
}

func (s *PostgresStore) Organizations(ctx context.Context, userID string) ([]Organization, error) {
	const query = `SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(sub."subscriptionTier"::text, ''), COALESCE(sub."totalChannels", 0), COALESCE(sub."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" sub ON sub."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`

	rows, err := s.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orgs []Organization
	for rows.Next() {
		var org Organization
		var membership OrganizationUser
		var subscriptionTier string
		var totalChannels int
		var isLifetime bool
		if err := rows.Scan(
			&org.ID,
			&org.Name,
			&org.APIKey,
			&org.IsTrailing,
			&org.AllowTrial,
			&membership.Role,
			&membership.Disabled,
			&membership.UserID,
			&subscriptionTier,
			&totalChannels,
			&isLifetime,
		); err != nil {
			return nil, err
		}
		org.Users = []OrganizationUser{membership}
		if subscriptionTier != "" {
			org.Subscription = &Subscription{
				SubscriptionTier: subscriptionTier,
				TotalChannels:    totalChannels,
				IsLifetime:       isLifetime,
			}
		}
		orgs = append(orgs, org)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return orgs, nil
}

func (s *PostgresStore) ImpersonateUsers(ctx context.Context, name string) ([]ImpersonateMembership, error) {
	const query = `SELECT uo.id, o.id, u.id, u.name, u.email FROM "UserOrganization" uo JOIN "Organization" o ON o.id = uo."organizationId" JOIN "User" u ON u.id = uo."userId" WHERE POSITION($1 IN uo."organizationId") > 0 OR POSITION($1 IN COALESCE(u.name, '')) > 0 OR POSITION($1 IN u.email) > 0 OR POSITION($1 IN u.id) > 0`

	rows, err := s.db.QueryContext(ctx, query, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var memberships []ImpersonateMembership
	for rows.Next() {
		var row ImpersonateMembership
		var name sql.NullString
		if err := rows.Scan(
			&row.ID,
			&row.Organization.ID,
			&row.User.ID,
			&name,
			&row.User.Email,
		); err != nil {
			return nil, err
		}
		if name.Valid {
			row.User.Name = &name.String
		}
		memberships = append(memberships, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return memberships, nil
}

func (s *PostgresStore) RotateAPIKey(ctx context.Context, orgID string) (APIKeyResponse, error) {
	if s.jwtSecret == "" {
		return APIKeyResponse{}, errors.New("jwt secret is required to rotate api key")
	}
	plain, err := s.randomString(20)
	if err != nil {
		return APIKeyResponse{}, err
	}
	apiKey, err := authcompat.FixedEncryption(plain, s.jwtSecret)
	if err != nil {
		return APIKeyResponse{}, err
	}

	const query = `UPDATE "Organization" SET "apiKey" = $1, "updatedAt" = NOW() WHERE id = $2`
	if _, err := s.db.ExecContext(ctx, query, apiKey, orgID); err != nil {
		return APIKeyResponse{}, err
	}
	return APIKeyResponse{APIKey: apiKey}, nil
}

func (s *PostgresStore) AddUserToOrg(ctx context.Context, userID string, req JoinOrganizationRequest) (*string, error) {
	var inviteUsed bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM "User" WHERE "inviteId" = $1)`, req.InviteID).Scan(&inviteUsed); err != nil {
		return nil, err
	}
	if inviteUsed {
		return nil, nil
	}

	if req.EnforceStandardLimit {
		var tier sql.NullString
		err := s.db.QueryRowContext(ctx, `SELECT s."subscriptionTier"::text FROM "Organization" o LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE o.id = $1 LIMIT 1`, req.OrganizationID).Scan(&tier)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if tier.Valid && tier.String == "STANDARD" {
			return nil, nil
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	membershipID := s.idGenerator()
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO "UserOrganization" (id, "userId", "organizationId", role, "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, NOW(), NOW())`,
		membershipID,
		userID,
		req.OrganizationID,
		req.Role,
	); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `UPDATE "User" SET "inviteId" = $2, "updatedAt" = NOW() WHERE id = $1`, userID, req.InviteID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &req.OrganizationID, nil
}

func newUUID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(fmt.Sprintf("generate uuid: %v", err))
	}

	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80

	encoded := hex.EncodeToString(value[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}

func secureRandomString(length int) (string, error) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	if length <= 0 {
		return "", nil
	}

	result := make([]byte, length)
	for index := range result {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		result[index] = alphabet[n.Int64()]
	}
	return string(result), nil
}

type personalScanner interface {
	Scan(dest ...any) error
}

func scanPersonal(scanner personalScanner) (Personal, error) {
	var row Personal
	var name sql.NullString
	var bio sql.NullString
	var pictureID sql.NullString
	var picturePath sql.NullString
	if err := scanner.Scan(&row.ID, &name, &bio, &pictureID, &picturePath); err != nil {
		return Personal{}, err
	}
	if name.Valid {
		row.Name = &name.String
	}
	if bio.Valid {
		row.Bio = &bio.String
	}
	if pictureID.Valid {
		row.Picture = &Picture{
			ID:   pictureID.String,
			Path: picturePath.String,
		}
	}
	return row, nil
}
