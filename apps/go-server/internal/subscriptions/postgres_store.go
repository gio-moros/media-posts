package subscriptions

import (
	"context"
	"database/sql"
	"errors"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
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

func (s *PostgresStore) ActiveIntegrationCount(ctx context.Context, orgID string) (int, error) {
	const query = `SELECT COUNT(*) FROM "Integration" WHERE "organizationId" = $1 AND disabled = false AND "deletedAt" IS NULL`
	var total int
	if err := s.db.QueryRowContext(ctx, query, orgID).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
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
