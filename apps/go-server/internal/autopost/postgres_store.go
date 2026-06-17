package autopost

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

func (s *PostgresStore) List(ctx context.Context, orgID string) ([]AutoPost, error) {
	const query = `SELECT id, "organizationId", title, content, "onSlot", "syncLast", url, "lastUrl", active, "addPicture", "generateContent", integrations, "deletedAt", "createdAt", "updatedAt" FROM "AutoPost" WHERE "organizationId" = $1 AND "deletedAt" IS NULL ORDER BY "createdAt" DESC`

	rows, err := s.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	return scanAutoPosts(rows)
}

func (s *PostgresStore) Create(ctx context.Context, orgID string, req SaveRequest) (MutationResult, error) {
	const query = `WITH updated AS (
  UPDATE "AutoPost"
  SET title = $3, content = NULLIF($4, ''), "onSlot" = $5, "syncLast" = $6, url = $7, "lastUrl" = $8, active = $9, "addPicture" = $10, "generateContent" = $11, integrations = $12, "updatedAt" = NOW()
  WHERE id = $1 AND "organizationId" = $2
  RETURNING id, active
), inserted AS (
  INSERT INTO "AutoPost" (id, "organizationId", title, content, "onSlot", "syncLast", url, "lastUrl", active, "addPicture", "generateContent", integrations, "createdAt", "updatedAt")
  SELECT $13, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9, $10, $11, $12, NOW(), NOW()
  WHERE NOT EXISTS (SELECT 1 FROM updated)
  RETURNING id, active
)
SELECT id, active FROM updated UNION ALL SELECT id, active FROM inserted`

	var result MutationResult
	if err := s.db.QueryRowContext(
		ctx,
		query,
		req.ID,
		orgID,
		req.Title,
		req.Content,
		req.OnSlot,
		req.SyncLast,
		req.URL,
		req.LastURL,
		req.Active,
		req.AddPicture,
		req.GenerateContent,
		req.Integrations,
		req.CreateID,
	).Scan(&result.ID, &result.Active); err != nil {
		return MutationResult{}, err
	}
	return result, nil
}

func (s *PostgresStore) Delete(ctx context.Context, orgID string, id string) (AutoPost, error) {
	const query = `UPDATE "AutoPost" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 RETURNING id, "organizationId", title, content, "onSlot", "syncLast", url, "lastUrl", active, "addPicture", "generateContent", integrations, "deletedAt", "createdAt", "updatedAt"`

	return scanAutoPost(s.db.QueryRowContext(ctx, query, id, orgID))
}

func (s *PostgresStore) ChangeActive(ctx context.Context, orgID string, id string, active bool) (AutoPost, error) {
	const query = `UPDATE "AutoPost" SET active = $3, "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 RETURNING id, "organizationId", title, content, "onSlot", "syncLast", url, "lastUrl", active, "addPicture", "generateContent", integrations, "deletedAt", "createdAt", "updatedAt"`

	return scanAutoPost(s.db.QueryRowContext(ctx, query, id, orgID, active))
}

func scanAutoPosts(rows *sql.Rows) ([]AutoPost, error) {
	defer rows.Close()

	var result []AutoPost
	for rows.Next() {
		row, err := scanAutoPost(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

type autoPostScanner interface {
	Scan(dest ...any) error
}

func scanAutoPost(scanner autoPostScanner) (AutoPost, error) {
	var row AutoPost
	var content sql.NullString
	var deletedAt sql.NullTime
	if err := scanner.Scan(
		&row.ID,
		&row.OrganizationID,
		&row.Title,
		&content,
		&row.OnSlot,
		&row.SyncLast,
		&row.URL,
		&row.LastURL,
		&row.Active,
		&row.AddPicture,
		&row.GenerateContent,
		&row.Integrations,
		&deletedAt,
		&row.CreatedAt,
		&row.UpdatedAt,
	); err != nil {
		return AutoPost{}, err
	}
	if content.Valid {
		row.Content = &content.String
	}
	if deletedAt.Valid {
		row.DeletedAt = &deletedAt.Time
	}
	return row, nil
}
