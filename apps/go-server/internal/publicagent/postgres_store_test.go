package publicagent

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreCreatePopularPostInsertsPrismaRow(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "PopularPosts" (id, category, topic, content, hook, "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, $5, NOW(), NOW()) RETURNING id, category, topic, content, hook`)).
		WithArgs("popular_1", "category", "topic", "content", "hook").
		WillReturnRows(sqlmock.NewRows([]string{"id", "category", "topic", "content", "hook"}).
			AddRow("popular_1", "category", "topic", "content", "hook"))

	store := NewPostgresStore(db)
	store.idGenerator = func() string { return "popular_1" }

	got, err := store.CreatePopularPost(context.Background(), PopularPost{
		Category: "category",
		Topic:    "topic",
		Content:  "content",
		Hook:     "hook",
	})
	if err != nil {
		t.Fatalf("create popular post: %v", err)
	}
	if got.ID != "popular_1" || got.Content != "content" {
		t.Fatalf("unexpected popular post: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}
