package thirdparty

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

func (s *PostgresStore) ListSaved(ctx context.Context, orgID string) ([]SavedIntegration, error) {
	const query = `SELECT id, name, identifier FROM "ThirdParty" WHERE "organizationId" = $1 AND "deletedAt" IS NULL ORDER BY "createdAt" DESC`

	rows, err := s.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []SavedIntegration
	for rows.Next() {
		var row SavedIntegration
		if err := rows.Scan(&row.ID, &row.Name, &row.Identifier); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *PostgresStore) GetByID(ctx context.Context, orgID string, id string) (*Integration, error) {
	const query = `SELECT id, "organizationId", identifier, name, "internalId", "apiKey", "createdAt", "updatedAt", "deletedAt" FROM "ThirdParty" WHERE id = $1 AND "organizationId" = $2 AND "deletedAt" IS NULL LIMIT 1`

	row, err := scanIntegration(s.db.QueryRowContext(ctx, query, id, orgID))
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

func (s *PostgresStore) Save(ctx context.Context, orgID string, req SaveRecord) (Integration, error) {
	const query = `INSERT INTO "ThirdParty" ("organizationId", identifier, name, "internalId", "apiKey", "deletedAt", "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, $5, NULL, NOW(), NOW()) ON CONFLICT ("organizationId", "internalId") DO UPDATE SET identifier = EXCLUDED.identifier, name = EXCLUDED.name, "apiKey" = EXCLUDED."apiKey", "deletedAt" = NULL, "updatedAt" = NOW() RETURNING id, "organizationId", identifier, name, "internalId", "apiKey", "createdAt", "updatedAt", "deletedAt"`

	return scanIntegration(s.db.QueryRowContext(ctx, query, orgID, req.Identifier, req.Name, req.InternalID, req.APIKey))
}

func (s *PostgresStore) Delete(ctx context.Context, orgID string, id string) (Integration, error) {
	const query = `UPDATE "ThirdParty" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 RETURNING id, "organizationId", identifier, name, "internalId", "apiKey", "createdAt", "updatedAt", "deletedAt"`

	return scanIntegration(s.db.QueryRowContext(ctx, query, id, orgID))
}

type integrationScanner interface {
	Scan(dest ...any) error
}

func scanIntegration(scanner integrationScanner) (Integration, error) {
	var row Integration
	var deletedAt sql.NullTime
	if err := scanner.Scan(
		&row.ID,
		&row.OrganizationID,
		&row.Identifier,
		&row.Name,
		&row.InternalID,
		&row.APIKey,
		&row.CreatedAt,
		&row.UpdatedAt,
		&deletedAt,
	); err != nil {
		return Integration{}, err
	}
	if deletedAt.Valid {
		row.DeletedAt = &deletedAt.Time
	}
	return row, nil
}
