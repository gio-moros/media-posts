package thirdparty

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreListSaved(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, identifier FROM "ThirdParty" WHERE "organizationId" = $1 AND "deletedAt" IS NULL ORDER BY "createdAt" DESC`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "identifier"}).AddRow("third_1", "HeyGen", "heygen"))

	store := NewPostgresStore(db)
	got, err := store.ListSaved(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("list saved: %v", err)
	}
	if len(got) != 1 || got[0].ID != "third_1" || got[0].Identifier != "heygen" {
		t.Fatalf("unexpected saved rows: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreGetSaveAndDelete(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", identifier, name, "internalId", "apiKey", "createdAt", "updatedAt", "deletedAt" FROM "ThirdParty" WHERE id = $1 AND "organizationId" = $2 AND "deletedAt" IS NULL LIMIT 1`)).
		WithArgs("third_1", "org_1").
		WillReturnRows(thirdPartyRows().AddRow("third_1", "org_1", "heygen", "HeyGen", "internal_1", "encrypted", now, now, nil))
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "ThirdParty" ("organizationId", identifier, name, "internalId", "apiKey", "deletedAt", "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, $5, NULL, NOW(), NOW()) ON CONFLICT ("organizationId", "internalId") DO UPDATE SET identifier = EXCLUDED.identifier, name = EXCLUDED.name, "apiKey" = EXCLUDED."apiKey", "deletedAt" = NULL, "updatedAt" = NOW() RETURNING id, "organizationId", identifier, name, "internalId", "apiKey", "createdAt", "updatedAt", "deletedAt"`)).
		WithArgs("org_1", "heygen", "HeyGen", "internal_1", "encrypted").
		WillReturnRows(thirdPartyRows().AddRow("third_1", "org_1", "heygen", "HeyGen", "internal_1", "encrypted", now, now, nil))
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "ThirdParty" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 RETURNING id, "organizationId", identifier, name, "internalId", "apiKey", "createdAt", "updatedAt", "deletedAt"`)).
		WithArgs("third_1", "org_1").
		WillReturnRows(thirdPartyRows().AddRow("third_1", "org_1", "heygen", "HeyGen", "internal_1", "encrypted", now, now, now))

	store := NewPostgresStore(db)
	got, err := store.GetByID(context.Background(), "org_1", "third_1")
	if err != nil {
		t.Fatalf("get by id: %v", err)
	}
	if got == nil || got.ID != "third_1" || got.DeletedAt != nil {
		t.Fatalf("unexpected get result: %#v", got)
	}
	saved, err := store.Save(context.Background(), "org_1", SaveRecord{Identifier: "heygen", Name: "HeyGen", InternalID: "internal_1", APIKey: "encrypted"})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if saved.ID != "third_1" || saved.APIKey != "encrypted" {
		t.Fatalf("unexpected save result: %#v", saved)
	}
	deleted, err := store.Delete(context.Background(), "org_1", "third_1")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if deleted.DeletedAt == nil {
		t.Fatalf("expected deletedAt: %#v", deleted)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func thirdPartyRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "organizationId", "identifier", "name", "internalId", "apiKey", "createdAt", "updatedAt", "deletedAt"})
}
