package settings

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreShortlinkReadsOrganizationPreference(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT shortlink FROM "Organization" WHERE id = $1 LIMIT 1`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"shortlink"}).AddRow("YES"))

	store := NewPostgresStore(db)
	got, err := store.Shortlink(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("shortlink: %v", err)
	}
	if got.Shortlink != "YES" {
		t.Fatalf("unexpected shortlink: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateShortlinkReturnsOrganization(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Minute)
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Organization" SET shortlink = $2, "updatedAt" = NOW() WHERE id = $1 RETURNING id, name, description, "apiKey", "paymentId", "streakSince", "createdAt", "updatedAt", "allowTrial", "isTrailing", shortlink`)).
		WithArgs("org_1", "NO").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "description", "apiKey", "paymentId", "streakSince", "createdAt", "updatedAt", "allowTrial", "isTrailing", "shortlink"}).
			AddRow("org_1", "Acme", nil, "api-key", nil, nil, createdAt, updatedAt, true, false, "NO"))

	store := NewPostgresStore(db)
	got, err := store.UpdateShortlink(context.Background(), "org_1", "NO")
	if err != nil {
		t.Fatalf("update shortlink: %v", err)
	}
	if got.ID != "org_1" || got.Shortlink != "NO" || got.APIKey == nil || *got.APIKey != "api-key" {
		t.Fatalf("unexpected organization: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}
