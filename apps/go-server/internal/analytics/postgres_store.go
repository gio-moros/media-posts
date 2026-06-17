package analytics

import (
	"context"
	"database/sql"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) Integration(ctx context.Context, orgID string, integrationID string) (*Integration, error) {
	const query = `SELECT id, "internalId", "organizationId", "providerIdentifier", type, token FROM "Integration" WHERE "organizationId" = $1 AND id = $2 AND "deletedAt" IS NULL LIMIT 1`

	var row Integration
	if err := s.db.QueryRowContext(ctx, query, orgID, integrationID).Scan(&row.ID, &row.InternalID, &row.OrganizationID, &row.ProviderIdentifier, &row.Type, &row.Token); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

func (s *PostgresStore) Post(ctx context.Context, orgID string, postID string) (*Post, error) {
	const query = `SELECT p.id, p."releaseId", i.id, i."internalId", i."organizationId", i."providerIdentifier", i.type, i.token FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p.id = $2 AND p."organizationId" = $1 AND p."deletedAt" IS NULL AND i."organizationId" = $1 AND i."deletedAt" IS NULL LIMIT 1`

	var row Post
	var releaseID sql.NullString
	if err := s.db.QueryRowContext(ctx, query, orgID, postID).Scan(
		&row.ID,
		&releaseID,
		&row.Integration.ID,
		&row.Integration.InternalID,
		&row.Integration.OrganizationID,
		&row.Integration.ProviderIdentifier,
		&row.Integration.Type,
		&row.Integration.Token,
	); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if releaseID.Valid {
		row.ReleaseID = &releaseID.String
	}
	return &row, nil
}
