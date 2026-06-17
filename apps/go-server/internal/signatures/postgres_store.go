package signatures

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

func (s *PostgresStore) List(ctx context.Context, orgID string) ([]Signature, error) {
	const query = `SELECT id, "organizationId", content, "autoAdd", "createdAt", "updatedAt", "deletedAt" FROM "Signatures" WHERE "organizationId" = $1 AND "deletedAt" IS NULL`

	rows, err := s.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	return scanSignatures(rows)
}

func (s *PostgresStore) Default(ctx context.Context, orgID string) (*Signature, error) {
	const query = `SELECT id, "organizationId", content, "autoAdd", "createdAt", "updatedAt", "deletedAt" FROM "Signatures" WHERE "organizationId" = $1 AND "autoAdd" = true AND "deletedAt" IS NULL LIMIT 1`

	row, err := scanSignature(s.db.QueryRowContext(ctx, query, orgID))
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

func (s *PostgresStore) CreateOrUpdate(ctx context.Context, orgID string, req SaveRequest) (MutationResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MutationResult{}, err
	}
	defer tx.Rollback()

	const query = `WITH updated AS (
  UPDATE "Signatures"
  SET "organizationId" = $2, content = $3, "autoAdd" = $4, "updatedAt" = NOW()
  WHERE id = $1 AND "organizationId" = $2
  RETURNING id
), inserted AS (
  INSERT INTO "Signatures" (id, "organizationId", content, "autoAdd", "createdAt", "updatedAt")
  SELECT $5, $2, $3, $4, NOW(), NOW()
  WHERE NOT EXISTS (SELECT 1 FROM updated)
  RETURNING id
)
SELECT id FROM updated UNION ALL SELECT id FROM inserted`

	var result MutationResult
	if err := tx.QueryRowContext(ctx, query, req.ID, orgID, req.Content, req.AutoAdd, req.CreateID).Scan(&result.ID); err != nil {
		return MutationResult{}, err
	}

	if req.AutoAdd {
		const resetQuery = `UPDATE "Signatures" SET "autoAdd" = false, "updatedAt" = NOW() WHERE "organizationId" = $1 AND id <> $2`
		if _, err := tx.ExecContext(ctx, resetQuery, orgID, result.ID); err != nil {
			return MutationResult{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return MutationResult{}, err
	}
	return result, nil
}

func (s *PostgresStore) Delete(ctx context.Context, orgID string, id string) (Signature, error) {
	const query = `UPDATE "Signatures" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 RETURNING id, "organizationId", content, "autoAdd", "createdAt", "updatedAt", "deletedAt"`

	return scanSignature(s.db.QueryRowContext(ctx, query, id, orgID))
}

func scanSignatures(rows *sql.Rows) ([]Signature, error) {
	defer rows.Close()

	var signatures []Signature
	for rows.Next() {
		signature, err := scanSignature(rows)
		if err != nil {
			return nil, err
		}
		signatures = append(signatures, signature)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return signatures, nil
}

type signatureScanner interface {
	Scan(dest ...any) error
}

func scanSignature(scanner signatureScanner) (Signature, error) {
	var signature Signature
	var deletedAt sql.NullTime
	if err := scanner.Scan(
		&signature.ID,
		&signature.OrganizationID,
		&signature.Content,
		&signature.AutoAdd,
		&signature.CreatedAt,
		&signature.UpdatedAt,
		&deletedAt,
	); err != nil {
		return Signature{}, err
	}
	if deletedAt.Valid {
		signature.DeletedAt = &deletedAt.Time
	}
	return signature, nil
}
