package notifications

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreLastReadReadsUserTimestamp(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	lastRead := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT "lastReadNotifications" FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{"lastReadNotifications"}).AddRow(lastRead))

	store := NewPostgresStore(db)
	got, err := store.LastRead(context.Background(), "user_1")
	if err != nil {
		t.Fatalf("last read: %v", err)
	}
	if !got.Equal(lastRead) {
		t.Fatalf("unexpected last read: %v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCountSinceCountsOrganizationNotifications(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	lastRead := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM "Notifications" WHERE "organizationId" = $1 AND "createdAt" > $2`)).
		WithArgs("org_1", lastRead).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))

	store := NewPostgresStore(db)
	got, err := store.CountSince(context.Background(), "org_1", lastRead)
	if err != nil {
		t.Fatalf("count since: %v", err)
	}
	if got != 2 {
		t.Fatalf("unexpected count: %d", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreListRecentReturnsLatestRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT "createdAt", content FROM "Notifications" WHERE "organizationId" = $1 ORDER BY "createdAt" DESC LIMIT $2`)).
		WithArgs("org_1", 10).
		WillReturnRows(sqlmock.NewRows([]string{"createdAt", "content"}).AddRow(createdAt, "Posted successfully"))

	store := NewPostgresStore(db)
	got, err := store.ListRecent(context.Background(), "org_1", 10)
	if err != nil {
		t.Fatalf("list recent: %v", err)
	}
	if len(got) != 1 || got[0].Content != "Posted successfully" {
		t.Fatalf("unexpected notifications: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreListPaginatedReturnsPublicAPIShape(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	link := "https://app.example.com/posts/post_1"
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, content, link, "createdAt" FROM "Notifications" WHERE "organizationId" = $1 AND "deletedAt" IS NULL ORDER BY "createdAt" DESC LIMIT $2 OFFSET $3`)).
		WithArgs("org_1", 100, 200).
		WillReturnRows(sqlmock.NewRows([]string{"id", "content", "link", "createdAt"}).AddRow("notification_1", "Posted successfully", link, createdAt))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM "Notifications" WHERE "organizationId" = $1 AND "deletedAt" IS NULL`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(250))

	store := NewPostgresStore(db)
	got, err := store.ListPaginated(context.Background(), "org_1", 2, 100)
	if err != nil {
		t.Fatalf("list paginated: %v", err)
	}
	if got.Total != 250 || got.Page != 2 || got.Limit != 100 || !got.HasMore {
		t.Fatalf("unexpected pagination metadata: %#v", got)
	}
	if len(got.Notifications) != 1 || got.Notifications[0].ID != "notification_1" || got.Notifications[0].Link == nil || *got.Notifications[0].Link != link {
		t.Fatalf("unexpected notifications: %#v", got.Notifications)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateLastReadWritesUserTimestamp(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "User" SET "lastReadNotifications" = $2 WHERE id = $1`)).
		WithArgs("user_1", now).
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)
	if err := store.UpdateLastRead(context.Background(), "user_1", now); err != nil {
		t.Fatalf("update last read: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}
