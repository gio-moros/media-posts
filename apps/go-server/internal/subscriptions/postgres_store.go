package subscriptions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
)

type PostgresStore struct {
	db          *sql.DB
	idGenerator func() string
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db, idGenerator: newSubscriptionID}
}

func (s *PostgresStore) SubscriptionByOrganization(ctx context.Context, orgID string) (*Subscription, error) {
	const query = `SELECT id, "organizationId", "subscriptionTier"::text, identifier, "cancelAt", period::text, "totalChannels", "isLifetime", "createdAt", "updatedAt", "deletedAt" FROM "Subscription" WHERE "organizationId" = $1 AND "deletedAt" IS NULL LIMIT 1`

	var row Subscription
	if err := s.db.QueryRowContext(ctx, query, orgID).Scan(
		&row.ID,
		&row.OrganizationID,
		&row.SubscriptionTier,
		&row.Identifier,
		&row.CancelAt,
		&row.Period,
		&row.TotalChannels,
		&row.IsLifetime,
		&row.CreatedAt,
		&row.UpdatedAt,
		&row.DeletedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

func (s *PostgresStore) SubscriptionByCustomerID(ctx context.Context, customerID string) (*Subscription, error) {
	const query = `SELECT s.id, s."organizationId", s."subscriptionTier"::text, s.identifier, s."cancelAt", s.period::text, s."totalChannels", s."isLifetime", s."createdAt", s."updatedAt", s."deletedAt" FROM "Subscription" s JOIN "Organization" o ON o.id = s."organizationId" WHERE o."paymentId" = $1 AND s."deletedAt" IS NULL LIMIT 1`

	var row Subscription
	if err := s.db.QueryRowContext(ctx, query, customerID).Scan(
		&row.ID,
		&row.OrganizationID,
		&row.SubscriptionTier,
		&row.Identifier,
		&row.CancelAt,
		&row.Period,
		&row.TotalChannels,
		&row.IsLifetime,
		&row.CreatedAt,
		&row.UpdatedAt,
		&row.DeletedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

func (s *PostgresStore) OrganizationIDByCustomerID(ctx context.Context, customerID string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM "Organization" WHERE "paymentId" = $1 LIMIT 1`, customerID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (s *PostgresStore) OrganizationPaymentID(ctx context.Context, orgID string) (string, error) {
	var paymentID string
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE("paymentId", '') FROM "Organization" WHERE id = $1 LIMIT 1`, orgID).Scan(&paymentID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return paymentID, err
}

func (s *PostgresStore) UpdateOrganizationPaymentID(ctx context.Context, orgID string, paymentID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE "Organization" SET "paymentId" = $2, "updatedAt" = NOW() WHERE id = $1`, orgID, paymentID)
	return err
}

func (s *PostgresStore) ActiveIntegrationCount(ctx context.Context, orgID string) (int, error) {
	const query = `SELECT COUNT(*) FROM "Integration" WHERE "organizationId" = $1 AND disabled = false AND "deletedAt" IS NULL`
	var total int
	if err := s.db.QueryRowContext(ctx, query, orgID).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func (s *PostgresStore) UpsertStripeSubscription(ctx context.Context, req StripeSubscriptionMutation) error {
	id := s.idGenerator()
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO "Subscription" (id, "organizationId", "subscriptionTier", identifier, "cancelAt", period, "totalChannels", "isLifetime", "createdAt", "updatedAt", "deletedAt") VALUES ($1, $2, $3, $4, $5, $6, $7, false, NOW(), NOW(), NULL) ON CONFLICT ("organizationId") DO UPDATE SET "subscriptionTier" = EXCLUDED."subscriptionTier", identifier = EXCLUDED.identifier, "cancelAt" = EXCLUDED."cancelAt", period = EXCLUDED.period, "totalChannels" = EXCLUDED."totalChannels", "isLifetime" = false, "updatedAt" = NOW(), "deletedAt" = NULL`,
		id,
		req.OrganizationID,
		req.SubscriptionTier,
		req.Identifier,
		req.CancelAt,
		req.Period,
		req.TotalChannels,
	)
	return err
}

func (s *PostgresStore) UpdateOrganizationTrialState(ctx context.Context, orgID string, isTrailing bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE "Organization" SET "isTrailing" = $2, "allowTrial" = false, "updatedAt" = NOW() WHERE id = $1`, orgID, isTrailing)
	return err
}

func (s *PostgresStore) DeleteSubscriptionByCustomerID(ctx context.Context, customerID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM "Subscription" s USING "Organization" o WHERE s."organizationId" = o.id AND o."paymentId" = $1`, customerID)
	return err
}

func (s *PostgresStore) DisableIntegrations(ctx context.Context, orgID string, count int) error {
	if count <= 0 {
		return nil
	}
	const query = `WITH selected AS (SELECT id FROM "Integration" WHERE "organizationId" = $1 AND disabled = false AND "deletedAt" IS NULL LIMIT $2) UPDATE "Integration" SET disabled = true, "updatedAt" = NOW() WHERE id IN (SELECT id FROM selected)`
	_, err := s.db.ExecContext(ctx, query, orgID, count)
	return err
}

func (s *PostgresStore) SetNonSuperAdminUsersDisabled(ctx context.Context, orgID string, disabled bool) error {
	const query = `UPDATE "UserOrganization" SET disabled = $2, "updatedAt" = NOW() WHERE "organizationId" = $1 AND role <> 'SUPERADMIN'`
	_, err := s.db.ExecContext(ctx, query, orgID, disabled)
	return err
}

func newSubscriptionID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(fmt.Sprintf("generate subscription id: %v", err))
	}

	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80

	encoded := hex.EncodeToString(value[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}
