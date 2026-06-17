package media

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreSaveFileInsertsMediaRow(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "Media" (name, path, "organizationId", "originalName", "createdAt", "updatedAt") VALUES ($1, $2, $3, NULLIF($4, ''), NOW(), NOW()) RETURNING id, name, "originalName", path, thumbnail, alt, "thumbnailTimestamp"`)).
		WithArgs("media.png", "https://cdn.local/media.png", "org_1", "Original.png").
		WillReturnRows(mediaRows().AddRow("media_1", "media.png", "Original.png", "https://cdn.local/media.png", nil, nil, nil))

	store := NewPostgresStore(db)
	got, err := store.SaveFile(context.Background(), "org_1", "media.png", "https://cdn.local/media.png", "Original.png")
	if err != nil {
		t.Fatalf("save file: %v", err)
	}
	if got.ID != "media_1" || got.OriginalName == nil || *got.OriginalName != "Original.png" {
		t.Fatalf("unexpected media: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreListReturnsPagesAndResults(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM "Media" WHERE "organizationId" = $1 AND "deletedAt" IS NULL AND ($2 = '' OR COALESCE("originalName", '') ILIKE '%' || $2 || '%')`)).
		WithArgs("org_1", "logo").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(19))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, "originalName", path, thumbnail, alt, "thumbnailTimestamp" FROM "Media" WHERE "organizationId" = $1 AND "deletedAt" IS NULL AND ($2 = '' OR COALESCE("originalName", '') ILIKE '%' || $2 || '%') ORDER BY "createdAt" DESC LIMIT $3 OFFSET $4`)).
		WithArgs("org_1", "logo", 18, 18).
		WillReturnRows(mediaRows().AddRow("media_2", "logo.png", "Logo.png", "https://cdn.local/logo.png", nil, "Logo alt", 3))

	store := NewPostgresStore(db)
	got, err := store.List(context.Background(), "org_1", 2, "logo")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if got.Pages != 2 || len(got.Results) != 1 || got.Results[0].ThumbnailTimestamp == nil || *got.Results[0].ThumbnailTimestamp != 3 {
		t.Fatalf("unexpected list response: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreSaveInformationUpdatesMetadata(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	timestamp := 12
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Media" SET alt = $3, thumbnail = NULLIF($4, ''), "thumbnailTimestamp" = $5, "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 AND "deletedAt" IS NULL RETURNING id, name, "originalName", path, thumbnail, alt, "thumbnailTimestamp"`)).
		WithArgs("media_1", "org_1", "Alt", "https://cdn.local/thumb.png", timestamp).
		WillReturnRows(mediaRows().AddRow("media_1", "media.png", nil, "https://cdn.local/media.png", "https://cdn.local/thumb.png", "Alt", timestamp))

	store := NewPostgresStore(db)
	got, err := store.SaveInformation(context.Background(), "org_1", SaveInformationRequest{
		ID:                 "media_1",
		Alt:                "Alt",
		Thumbnail:          "https://cdn.local/thumb.png",
		ThumbnailTimestamp: &timestamp,
	})
	if err != nil {
		t.Fatalf("save information: %v", err)
	}
	if got.Alt == nil || *got.Alt != "Alt" || got.Thumbnail == nil {
		t.Fatalf("unexpected media: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreDeleteSoftDeletesMedia(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Media" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 RETURNING id, name, "originalName", path, thumbnail, alt, "thumbnailTimestamp"`)).
		WithArgs("media_1", "org_1").
		WillReturnRows(mediaRows().AddRow("media_1", "media.png", nil, "https://cdn.local/media.png", nil, nil, nil))

	store := NewPostgresStore(db)
	got, err := store.Delete(context.Background(), "org_1", "media_1")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got.ID != "media_1" {
		t.Fatalf("unexpected media: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func mediaRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "name", "originalName", "path", "thumbnail", "alt", "thumbnailTimestamp"})
}
