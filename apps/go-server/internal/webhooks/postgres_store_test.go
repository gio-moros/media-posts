package webhooks

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreListGroupsIntegrations(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT w.id, w.name, w."organizationId", w.url, w."deletedAt", w."createdAt", w."updatedAt", i.id, i.picture, i.name FROM "Webhooks" w LEFT JOIN "IntegrationsWebhooks" iw ON iw."webhookId" = w.id LEFT JOIN "Integration" i ON i.id = iw."integrationId" WHERE w."organizationId" = $1 AND w."deletedAt" IS NULL`)).
		WithArgs("org_1").
		WillReturnRows(webhookListRows().
			AddRow("webhook_1", "Publish webhook", "org_1", "https://hooks.example.com/postiz", nil, now, now, "integration_1", "https://cdn.local/pic.png", "Mock Channel").
			AddRow("webhook_1", "Publish webhook", "org_1", "https://hooks.example.com/postiz", nil, now, now, "integration_2", nil, "Second Channel"))

	store := NewPostgresStore(db)
	got, err := store.List(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 1 || len(got[0].Integrations) != 2 || got[0].Integrations[0].Integration.ID != "integration_1" {
		t.Fatalf("unexpected webhooks: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCreateUpsertsAndReplacesIntegrations(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	const upsertQuery = `WITH updated AS (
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

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(upsertQuery)).
		WithArgs("webhook_1", "org_1", "Publish webhook", "https://hooks.example.com/postiz", "webhook_1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("webhook_1"))
	mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM "IntegrationsWebhooks" WHERE "webhookId" = $1`)).
		WithArgs("webhook_1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "IntegrationsWebhooks" ("integrationId", "webhookId") VALUES ($1, $2) ON CONFLICT DO NOTHING`)).
		WithArgs("integration_1", "webhook_1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	store := NewPostgresStore(db)
	got, err := store.Create(context.Background(), "org_1", SaveRequest{
		ID:       "webhook_1",
		CreateID: "webhook_1",
		Name:     "Publish webhook",
		URL:      "https://hooks.example.com/postiz",
		Integrations: []IntegrationRequest{
			{ID: "integration_1"},
		},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.ID != "webhook_1" {
		t.Fatalf("unexpected mutation result: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreDeleteSoftDeletesWebhook(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Webhooks" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 RETURNING id, name, "organizationId", url, "deletedAt", "createdAt", "updatedAt"`)).
		WithArgs("webhook_1", "org_1").
		WillReturnRows(webhookRows().AddRow("webhook_1", "Publish webhook", "org_1", "https://hooks.example.com/postiz", now, now, now))

	store := NewPostgresStore(db)
	got, err := store.Delete(context.Background(), "org_1", "webhook_1")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got.ID != "webhook_1" || got.DeletedAt == nil {
		t.Fatalf("unexpected deleted webhook: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func webhookRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "name", "organizationId", "url", "deletedAt", "createdAt", "updatedAt"})
}

func webhookListRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "name", "organizationId", "url", "deletedAt", "createdAt", "updatedAt", "integrationId", "picture", "integrationName"})
}
