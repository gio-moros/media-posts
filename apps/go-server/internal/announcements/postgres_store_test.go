package announcements

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreListCreateAndDelete(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, title, description, color, "createdAt" FROM "Announcement" ORDER BY "createdAt" DESC`)).
		WillReturnRows(announcementRows().AddRow("announcement_1", "Update", "Details", "INFO", now))
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "Announcement" (id, title, description, color, "createdAt") VALUES ($1, $2, $3, $4, NOW()) RETURNING id, title, description, color, "createdAt"`)).
		WithArgs("announcement_2", "Warning", "Careful", "WARNING").
		WillReturnRows(announcementRows().AddRow("announcement_2", "Warning", "Careful", "WARNING", now))
	mock.ExpectQuery(regexp.QuoteMeta(`DELETE FROM "Announcement" WHERE id = $1 RETURNING id, title, description, color, "createdAt"`)).
		WithArgs("announcement_1").
		WillReturnRows(announcementRows().AddRow("announcement_1", "Update", "Details", "INFO", now))

	store := NewPostgresStore(db)
	rows, err := store.List(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != "announcement_1" {
		t.Fatalf("unexpected list: %#v", rows)
	}
	created, err := store.Create(context.Background(), CreateRecord{ID: "announcement_2", Title: "Warning", Description: "Careful", Color: "WARNING"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID != "announcement_2" || created.Color != "WARNING" {
		t.Fatalf("unexpected created announcement: %#v", created)
	}
	deleted, err := store.Delete(context.Background(), "announcement_1")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if deleted.ID != "announcement_1" {
		t.Fatalf("unexpected deleted announcement: %#v", deleted)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func announcementRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "title", "description", "color", "createdAt"})
}
