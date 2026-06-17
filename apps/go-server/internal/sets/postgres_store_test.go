package sets

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreListOrdersByCreatedAtDesc(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", name, content, "createdAt", "updatedAt" FROM "Sets" WHERE "organizationId" = $1 ORDER BY "createdAt" DESC`)).
		WithArgs("org_1").
		WillReturnRows(setRows().AddRow("set_1", "org_1", "Launch set", `[]`, createdAt, createdAt))

	store := NewPostgresStore(db)
	got, err := store.List(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 1 || got[0].ID != "set_1" || got[0].Name != "Launch set" {
		t.Fatalf("unexpected sets: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCreateUpsertsSet(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	const upsertQuery = `WITH updated AS (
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

	mock.ExpectQuery(regexp.QuoteMeta(upsertQuery)).
		WithArgs("set_1", "org_1", "Launch set", `[{"content":"Hello"}]`, "set_1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("set_1"))

	store := NewPostgresStore(db)
	got, err := store.Create(context.Background(), "org_1", SaveRequest{
		ID:       "set_1",
		CreateID: "set_1",
		Name:     "Launch set",
		Content:  `[{"content":"Hello"}]`,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.ID != "set_1" {
		t.Fatalf("unexpected mutation result: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreDeleteHardDeletesSet(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`DELETE FROM "Sets" WHERE id = $1 AND "organizationId" = $2 RETURNING id, "organizationId", name, content, "createdAt", "updatedAt"`)).
		WithArgs("set_1", "org_1").
		WillReturnRows(setRows().AddRow("set_1", "org_1", "Launch set", `[]`, createdAt, createdAt))

	store := NewPostgresStore(db)
	got, err := store.Delete(context.Background(), "org_1", "set_1")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got.ID != "set_1" {
		t.Fatalf("unexpected deleted set: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func setRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "organizationId", "name", "content", "createdAt", "updatedAt"})
}
