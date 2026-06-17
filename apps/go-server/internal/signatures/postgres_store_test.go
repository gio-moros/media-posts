package signatures

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreListReturnsActiveSignatures(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Minute)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", content, "autoAdd", "createdAt", "updatedAt", "deletedAt" FROM "Signatures" WHERE "organizationId" = $1 AND "deletedAt" IS NULL`)).
		WithArgs("org_1").
		WillReturnRows(signatureRows().AddRow("signature_1", "org_1", "Thanks", true, createdAt, updatedAt, nil))

	store := NewPostgresStore(db)
	got, err := store.List(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 1 || got[0].ID != "signature_1" || !got[0].AutoAdd {
		t.Fatalf("unexpected signatures: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreDefaultReturnsNilWhenMissing(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", content, "autoAdd", "createdAt", "updatedAt", "deletedAt" FROM "Signatures" WHERE "organizationId" = $1 AND "autoAdd" = true AND "deletedAt" IS NULL LIMIT 1`)).
		WithArgs("org_1").
		WillReturnRows(signatureRows())

	store := NewPostgresStore(db)
	got, err := store.Default(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("default: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil default, got %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCreateOrUpdateResetsOtherAutoAddRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	const upsertQuery = `WITH updated AS (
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

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(upsertQuery)).
		WithArgs("signature_1", "org_1", "Thanks", true, "generated_1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("signature_1"))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Signatures" SET "autoAdd" = false, "updatedAt" = NOW() WHERE "organizationId" = $1 AND id <> $2`)).
		WithArgs("org_1", "signature_1").
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	store := NewPostgresStore(db)
	got, err := store.CreateOrUpdate(context.Background(), "org_1", SaveRequest{
		ID:       "signature_1",
		CreateID: "generated_1",
		Content:  "Thanks",
		AutoAdd:  true,
	})
	if err != nil {
		t.Fatalf("create or update: %v", err)
	}
	if got.ID != "signature_1" {
		t.Fatalf("unexpected mutation result: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreDeleteSoftDeletesSignature(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	deletedAt := createdAt.Add(time.Hour)
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Signatures" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 RETURNING id, "organizationId", content, "autoAdd", "createdAt", "updatedAt", "deletedAt"`)).
		WithArgs("signature_1", "org_1").
		WillReturnRows(signatureRows().AddRow("signature_1", "org_1", "Thanks", false, createdAt, deletedAt, deletedAt))

	store := NewPostgresStore(db)
	got, err := store.Delete(context.Background(), "org_1", "signature_1")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got.ID != "signature_1" || got.DeletedAt == nil {
		t.Fatalf("unexpected deleted signature: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func signatureRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "organizationId", "content", "autoAdd", "createdAt", "updatedAt", "deletedAt"})
}
