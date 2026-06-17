package sets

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

func (s *PostgresStore) List(ctx context.Context, orgID string) ([]Set, error) {
	const query = `SELECT id, "organizationId", name, content, "createdAt", "updatedAt" FROM "Sets" WHERE "organizationId" = $1 ORDER BY "createdAt" DESC`

	rows, err := s.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	return scanSets(rows)
}

func (s *PostgresStore) Create(ctx context.Context, orgID string, req SaveRequest) (MutationResult, error) {
	const query = `WITH updated AS (
  UPDATE "Sets"
  SET name = $3, content = $4, "updatedAt" = NOW()
  WHERE id = $1 AND "organizationId" = $2
  RETURNING id
), inserted AS (
  INSERT INTO "Sets" (id, "organizationId", name, content, "createdAt", "updatedAt")
  SELECT $5, $2, $3, $4, NOW(), NOW()
  WHERE NOT EXISTS (SELECT 1 FROM updated)
  RETURNING id
)
SELECT id FROM updated UNION ALL SELECT id FROM inserted`

	var result MutationResult
	if err := s.db.QueryRowContext(ctx, query, req.ID, orgID, req.Name, req.Content, req.CreateID).Scan(&result.ID); err != nil {
		return MutationResult{}, err
	}
	return result, nil
}

func (s *PostgresStore) Delete(ctx context.Context, orgID string, id string) (Set, error) {
	const query = `DELETE FROM "Sets" WHERE id = $1 AND "organizationId" = $2 RETURNING id, "organizationId", name, content, "createdAt", "updatedAt"`

	return scanSet(s.db.QueryRowContext(ctx, query, id, orgID))
}

func scanSets(rows *sql.Rows) ([]Set, error) {
	defer rows.Close()

	var sets []Set
	for rows.Next() {
		set, err := scanSet(rows)
		if err != nil {
			return nil, err
		}
		sets = append(sets, set)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return sets, nil
}

type setScanner interface {
	Scan(dest ...any) error
}

func scanSet(scanner setScanner) (Set, error) {
	var set Set
	if err := scanner.Scan(
		&set.ID,
		&set.OrganizationID,
		&set.Name,
		&set.Content,
		&set.CreatedAt,
		&set.UpdatedAt,
	); err != nil {
		return Set{}, err
	}
	return set, nil
}
