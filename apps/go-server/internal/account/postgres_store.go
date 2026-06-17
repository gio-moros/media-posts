package account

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

const randomAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

type PostgresStore struct {
	db           *sql.DB
	jwtSecret    string
	idGenerator  func() string
	randomString func(length int) (string, error)
}

func NewPostgresStore(db *sql.DB, jwtSecret string) *PostgresStore {
	return &PostgresStore{
		db:           db,
		jwtSecret:    jwtSecret,
		idGenerator:  newUUID,
		randomString: makeRandomString,
	}
}

func (s *PostgresStore) OrganizationCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Organization"`).Scan(&count)
	return count, err
}

func (s *PostgresStore) FindLocalUserByEmail(ctx context.Context, email string) (*User, error) {
	const query = `SELECT id, email, password, "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE email = $1 AND "providerName" = $2 LIMIT 1`

	var user User
	var password sql.NullString
	err := s.db.QueryRowContext(ctx, query, email, ProviderLocal).Scan(
		&user.ID,
		&user.Email,
		&password,
		&user.ProviderName,
		&user.Activated,
		&user.IsSuperAdmin,
		&user.Name,
		&user.LastName,
		&user.Timezone,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	user.PasswordHash = password.String
	return &user, nil
}

func (s *PostgresStore) FindProviderUserByProviderID(ctx context.Context, providerID string, provider string) (*User, error) {
	const query = `SELECT id, email, COALESCE(password, ''), "providerName", "providerId", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE "providerId" = $1 AND "providerName" = $2 LIMIT 1`

	var user User
	err := s.db.QueryRowContext(ctx, query, providerID, provider).Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.ProviderName,
		&user.ProviderID,
		&user.Activated,
		&user.IsSuperAdmin,
		&user.Name,
		&user.LastName,
		&user.Timezone,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &user, nil
}

func (s *PostgresStore) UserByID(ctx context.Context, id string) (*User, error) {
	const query = `SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`

	var user User
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.ProviderName,
		&user.Activated,
		&user.IsSuperAdmin,
		&user.Name,
		&user.LastName,
		&user.Timezone,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &user, nil
}

func (s *PostgresStore) ActivateUser(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE "User" SET activated = true, "updatedAt" = NOW() WHERE id = $1`, id)
	return err
}

func (s *PostgresStore) UpdateLocalUserPassword(ctx context.Context, id string, password string) (bool, error) {
	passwordHash, err := authcompat.HashPassword(password)
	if err != nil {
		return false, err
	}

	result, err := s.db.ExecContext(ctx, `UPDATE "User" SET password = $1, "updatedAt" = NOW() WHERE id = $2 AND "providerName" = $3`, passwordHash, id, ProviderLocal)
	if err != nil {
		return false, err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (s *PostgresStore) OrganizationsByUserID(ctx context.Context, userID string) ([]Organization, error) {
	const query = `SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`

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

func (s *PostgresStore) OrganizationByAPIKey(ctx context.Context, apiKey string) (*Organization, error) {
	const query = `SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE o."apiKey" = $1 LIMIT 1`

	return scanPublicOrganization(s.db.QueryRowContext(ctx, query, apiKey))
}

func (s *PostgresStore) OrganizationByOAuthToken(ctx context.Context, token string) (*Organization, error) {
	encrypted, err := authcompat.FixedEncryption(token, s.jwtSecret)
	if err != nil {
		return nil, err
	}

	const query = `SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "OAuthAuthorization" a JOIN "Organization" o ON o.id = a."organizationId" LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE a."accessToken" = $1 AND a."revokedAt" IS NULL LIMIT 1`

	return scanPublicOrganization(s.db.QueryRowContext(ctx, query, encrypted))
}

func (s *PostgresStore) UpdateOrganizationAPIKey(ctx context.Context, orgID string) (string, error) {
	apiKeyPlain, err := s.randomString(20)
	if err != nil {
		return "", err
	}
	apiKey, err := authcompat.FixedEncryption(apiKeyPlain, s.jwtSecret)
	if err != nil {
		return "", err
	}

	_, err = s.db.ExecContext(ctx, `UPDATE "Organization" SET "apiKey" = $1, "updatedAt" = NOW() WHERE id = $2`, apiKey, orgID)
	if err != nil {
		return "", err
	}

	return apiKey, nil
}

type publicOrganizationScanner interface {
	Scan(dest ...any) error
}

func scanPublicOrganization(scanner publicOrganizationScanner) (*Organization, error) {
	var org Organization
	var subscriptionTier string
	var totalChannels int
	var isLifetime bool

	err := scanner.Scan(
		&org.ID,
		&org.Name,
		&org.APIKey,
		&org.IsTrailing,
		&org.AllowTrial,
		&subscriptionTier,
		&totalChannels,
		&isLifetime,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	org.Users = []OrganizationUser{{Role: "SUPERADMIN"}}
	if subscriptionTier != "" {
		org.Subscription = &Subscription{
			SubscriptionTier: subscriptionTier,
			TotalChannels:    totalChannels,
			IsLifetime:       isLifetime,
		}
	}
	return &org, nil
}

func (s *PostgresStore) CreateLocalOrganizationAndUser(ctx context.Context, create CreateLocalOrgUser) (CreatedOrgUser, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CreatedOrgUser{}, err
	}
	defer tx.Rollback()

	apiKeyPlain, err := s.randomString(20)
	if err != nil {
		return CreatedOrgUser{}, err
	}
	apiKey, err := authcompat.FixedEncryption(apiKeyPlain, s.jwtSecret)
	if err != nil {
		return CreatedOrgUser{}, err
	}
	passwordHash, err := authcompat.HashPassword(create.Password)
	if err != nil {
		return CreatedOrgUser{}, err
	}

	orgID := s.idGenerator()
	userID := s.idGenerator()
	userOrganizationID := s.idGenerator()

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO "Organization" (id, name, "apiKey", "allowTrial", "isTrailing", "createdAt", "updatedAt") VALUES ($1, $2, $3, true, true, NOW(), NOW())`,
		orgID,
		create.Company,
		apiKey,
	); err != nil {
		return CreatedOrgUser{}, err
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO "User" (id, email, password, "providerName", "providerId", timezone, ip, agent, activated, "createdAt", "updatedAt", "lastReadNotifications", "lastOnline") VALUES ($1, $2, $3, $4, '', 0, $5, $6, $7, NOW(), NOW(), NOW(), NOW())`,
		userID,
		create.Email,
		passwordHash,
		ProviderLocal,
		create.IPAddress,
		create.UserAgent,
		create.Activated,
	); err != nil {
		return CreatedOrgUser{}, err
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO "UserOrganization" (id, "userId", "organizationId", role, "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, NOW(), NOW())`,
		userOrganizationID,
		userID,
		orgID,
		"SUPERADMIN",
	); err != nil {
		return CreatedOrgUser{}, err
	}

	if err := tx.Commit(); err != nil {
		return CreatedOrgUser{}, err
	}

	return CreatedOrgUser{
		OrganizationID: orgID,
		User: User{
			ID:           userID,
			Email:        create.Email,
			PasswordHash: passwordHash,
			ProviderName: ProviderLocal,
			Activated:    create.Activated,
			Timezone:     0,
		},
	}, nil
}

func (s *PostgresStore) CreateProviderOrganizationAndUser(ctx context.Context, create CreateProviderOrgUser) (CreatedOrgUser, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CreatedOrgUser{}, err
	}
	defer tx.Rollback()

	apiKeyPlain, err := s.randomString(20)
	if err != nil {
		return CreatedOrgUser{}, err
	}
	apiKey, err := authcompat.FixedEncryption(apiKeyPlain, s.jwtSecret)
	if err != nil {
		return CreatedOrgUser{}, err
	}

	orgID := s.idGenerator()
	userID := s.idGenerator()
	userOrganizationID := s.idGenerator()

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO "Organization" (id, name, "apiKey", "allowTrial", "isTrailing", "createdAt", "updatedAt") VALUES ($1, $2, $3, true, true, NOW(), NOW())`,
		orgID,
		create.Company,
		apiKey,
	); err != nil {
		return CreatedOrgUser{}, err
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO "User" (id, email, password, "providerName", "providerId", timezone, ip, agent, activated, "createdAt", "updatedAt", "lastReadNotifications", "lastOnline") VALUES ($1, $2, '', $3, $4, 0, $5, $6, true, NOW(), NOW(), NOW(), NOW())`,
		userID,
		create.Email,
		create.Provider,
		create.ProviderID,
		create.IPAddress,
		create.UserAgent,
	); err != nil {
		return CreatedOrgUser{}, err
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO "UserOrganization" (id, "userId", "organizationId", role, "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, NOW(), NOW())`,
		userOrganizationID,
		userID,
		orgID,
		"SUPERADMIN",
	); err != nil {
		return CreatedOrgUser{}, err
	}

	if err := tx.Commit(); err != nil {
		return CreatedOrgUser{}, err
	}

	return CreatedOrgUser{
		OrganizationID: orgID,
		User: User{
			ID:           userID,
			Email:        create.Email,
			ProviderName: create.Provider,
			ProviderID:   create.ProviderID,
			Activated:    true,
			Timezone:     0,
		},
	}, nil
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

func makeRandomString(length int) (string, error) {
	output := make([]byte, length)
	max := big.NewInt(int64(len(randomAlphabet)))

	for i := range output {
		index, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		output[i] = randomAlphabet[index.Int64()]
	}

	return string(output), nil
}
