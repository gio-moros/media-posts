package webhooks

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

func (s *PostgresStore) List(ctx context.Context, orgID string) ([]Webhook, error) {
	const query = `SELECT w.id, w.name, w."organizationId", w.url, w."deletedAt", w."createdAt", w."updatedAt", i.id, i.picture, i.name FROM "Webhooks" w LEFT JOIN "IntegrationsWebhooks" iw ON iw."webhookId" = w.id LEFT JOIN "Integration" i ON i.id = iw."integrationId" WHERE w."organizationId" = $1 AND w."deletedAt" IS NULL`

	rows, err := s.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byID := map[string]int{}
	var result []Webhook
	for rows.Next() {
		row, integration, hasIntegration, err := scanWebhookListRow(rows)
		if err != nil {
			return nil, err
		}
		index, ok := byID[row.ID]
		if !ok {
			byID[row.ID] = len(result)
			result = append(result, row)
			index = len(result) - 1
		}
		if hasIntegration {
			result[index].Integrations = append(result[index].Integrations, WebhookIntegration{Integration: integration})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *PostgresStore) Create(ctx context.Context, orgID string, req SaveRequest) (MutationResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MutationResult{}, err
	}
	defer tx.Rollback()

	const query = `WITH updated AS (
  UPDATE "Webhooks"
  SET name = $3, url = $4, "updatedAt" = NOW()
  WHERE id = $1 AND "organizationId" = $2
  RETURNING id
), inserted AS (
  INSERT INTO "Webhooks" (id, "organizationId", name, url, "createdAt", "updatedAt")
  SELECT $5, $2, $3, $4, NOW(), NOW()
  WHERE NOT EXISTS (SELECT 1 FROM updated)
  RETURNING id
)
SELECT id FROM updated UNION ALL SELECT id FROM inserted`

	var result MutationResult
	if err := tx.QueryRowContext(ctx, query, req.ID, orgID, req.Name, req.URL, req.CreateID).Scan(&result.ID); err != nil {
		return MutationResult{}, err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM "IntegrationsWebhooks" WHERE "webhookId" = $1`, result.ID); err != nil {
		return MutationResult{}, err
	}
	for _, integration := range req.Integrations {
		if integration.ID == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO "IntegrationsWebhooks" ("integrationId", "webhookId") VALUES ($1, $2) ON CONFLICT DO NOTHING`, integration.ID, result.ID); err != nil {
			return MutationResult{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return MutationResult{}, err
	}
	return result, nil
}

func (s *PostgresStore) Delete(ctx context.Context, orgID string, id string) (Webhook, error) {
	const query = `UPDATE "Webhooks" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 RETURNING id, name, "organizationId", url, "deletedAt", "createdAt", "updatedAt"`

	return scanWebhook(s.db.QueryRowContext(ctx, query, id, orgID))
}

type webhookScanner interface {
	Scan(dest ...any) error
}

func scanWebhook(scanner webhookScanner) (Webhook, error) {
	var row Webhook
	var deletedAt sql.NullTime
	if err := scanner.Scan(&row.ID, &row.Name, &row.OrganizationID, &row.URL, &deletedAt, &row.CreatedAt, &row.UpdatedAt); err != nil {
		return Webhook{}, err
	}
	if deletedAt.Valid {
		row.DeletedAt = &deletedAt.Time
	}
	return row, nil
}

func scanWebhookListRow(scanner webhookScanner) (Webhook, Integration, bool, error) {
	var row Webhook
	var deletedAt sql.NullTime
	var integrationID sql.NullString
	var integrationPicture sql.NullString
	var integrationName sql.NullString
	if err := scanner.Scan(
		&row.ID,
		&row.Name,
		&row.OrganizationID,
		&row.URL,
		&deletedAt,
		&row.CreatedAt,
		&row.UpdatedAt,
		&integrationID,
		&integrationPicture,
		&integrationName,
	); err != nil {
		return Webhook{}, Integration{}, false, err
	}
	if deletedAt.Valid {
		row.DeletedAt = &deletedAt.Time
	}
	if !integrationID.Valid {
		return row, Integration{}, false, nil
	}
	integration := Integration{ID: integrationID.String, Name: integrationName.String}
	if integrationPicture.Valid {
		integration.Picture = &integrationPicture.String
	}
	return row, integration, true, nil
}
