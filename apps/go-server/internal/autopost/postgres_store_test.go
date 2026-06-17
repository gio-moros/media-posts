package autopost

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

func TestPostgresStoreListAutoposts(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", title, content, "onSlot", "syncLast", url, "lastUrl", active, "addPicture", "generateContent", integrations, "deletedAt", "createdAt", "updatedAt" FROM "AutoPost" WHERE "organizationId" = $1 AND "deletedAt" IS NULL ORDER BY "createdAt" DESC`)).
		WithArgs("org_1").
		WillReturnRows(autoPostRows().AddRow("autopost_1", "org_1", "RSS", "Content", true, false, "https://example.com/feed.xml", "https://example.com/post", true, false, true, "[]", nil, time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC), time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)))

	store := NewPostgresStore(db)
	got, err := store.List(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 1 || got[0].ID != "autopost_1" || got[0].Content == nil || *got[0].Content != "Content" {
		t.Fatalf("unexpected rows: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreGetAutopost(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", title, content, "onSlot", "syncLast", url, "lastUrl", active, "addPicture", "generateContent", integrations, "deletedAt", "createdAt", "updatedAt" FROM "AutoPost" WHERE id = $1 AND "deletedAt" IS NULL LIMIT 1`)).
		WithArgs("autopost_1").
		WillReturnRows(autoPostRows().AddRow("autopost_1", "org_1", "RSS", nil, true, false, "https://example.com/feed.xml", "https://example.com/post", true, false, true, "[]", nil, now, now))

	store := NewPostgresStore(db)
	got, err := store.Get(context.Background(), "autopost_1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got == nil || got.ID != "autopost_1" || got.LastURL != "https://example.com/post" {
		t.Fatalf("unexpected row: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCreateAutopostUpsertsRow(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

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
	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs("", "org_1", "RSS", "Content", true, false, "https://example.com/feed.xml", "", true, false, true, `[{"id":"integration_1"}]`, "autopost_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "active"}).AddRow("autopost_1", true))

	store := NewPostgresStore(db)
	got, err := store.Create(context.Background(), "org_1", SaveRequest{
		CreateID:        "autopost_1",
		Title:           "RSS",
		Content:         "Content",
		OnSlot:          true,
		URL:             "https://example.com/feed.xml",
		Active:          true,
		GenerateContent: true,
		Integrations:    `[{"id":"integration_1"}]`,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.ID != "autopost_1" || !got.Active {
		t.Fatalf("unexpected result: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateLastURL(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "AutoPost" SET "lastUrl" = $2, "updatedAt" = NOW() WHERE id = $1`)).
		WithArgs("autopost_1", "https://example.com/new").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)
	if err := store.UpdateLastURL(context.Background(), "autopost_1", "https://example.com/new"); err != nil {
		t.Fatalf("update last URL: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreActiveIntegrations(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", "providerIdentifier", name, COALESCE(picture, '') FROM "Integration" WHERE "organizationId" = $1 AND "deletedAt" IS NULL AND disabled = false AND "providerIdentifier" <> 'reddit' ORDER BY "createdAt" DESC`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "providerIdentifier", "name", "picture"}).
			AddRow("integration_1", "org_1", "mock", "Mock Channel", "/mock.png"))

	store := NewPostgresStore(db)
	got, err := store.ActiveIntegrations(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("active integrations: %v", err)
	}
	if len(got) != 1 || got[0] != (posts.Integration{ID: "integration_1", OrganizationID: "org_1", ProviderIdentifier: "mock", Name: "Mock Channel", Picture: "/mock.png"}) {
		t.Fatalf("unexpected integrations: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreDeleteAndChangeActive(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "AutoPost" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 RETURNING id, "organizationId", title, content, "onSlot", "syncLast", url, "lastUrl", active, "addPicture", "generateContent", integrations, "deletedAt", "createdAt", "updatedAt"`)).
		WithArgs("autopost_1", "org_1").
		WillReturnRows(autoPostRows().AddRow("autopost_1", "org_1", "RSS", nil, false, false, "https://example.com/feed.xml", "", true, false, true, "[]", now, now, now))
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "AutoPost" SET active = $3, "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 RETURNING id, "organizationId", title, content, "onSlot", "syncLast", url, "lastUrl", active, "addPicture", "generateContent", integrations, "deletedAt", "createdAt", "updatedAt"`)).
		WithArgs("autopost_1", "org_1", false).
		WillReturnRows(autoPostRows().AddRow("autopost_1", "org_1", "RSS", nil, false, false, "https://example.com/feed.xml", "", false, false, true, "[]", nil, now, now))

	store := NewPostgresStore(db)
	deleted, err := store.Delete(context.Background(), "org_1", "autopost_1")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if deleted.DeletedAt == nil {
		t.Fatalf("expected deletedAt in row: %#v", deleted)
	}
	changed, err := store.ChangeActive(context.Background(), "org_1", "autopost_1", false)
	if err != nil {
		t.Fatalf("change active: %v", err)
	}
	if changed.Active {
		t.Fatalf("expected inactive row: %#v", changed)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func autoPostRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "organizationId", "title", "content", "onSlot", "syncLast", "url", "lastUrl", "active", "addPicture", "generateContent", "integrations", "deletedAt", "createdAt", "updatedAt"})
}
