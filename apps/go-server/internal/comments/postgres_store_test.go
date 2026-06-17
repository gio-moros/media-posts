package comments

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreCommentsByPostMapsRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Minute)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, content, "organizationId", "postId", "userId", "createdAt", "updatedAt", "deletedAt" FROM "Comments" WHERE "postId" = $1 ORDER BY "createdAt" ASC`)).
		WithArgs("post_1").
		WillReturnRows(commentRows().AddRow("comment_1", "Looks good", "org_1", "post_1", "user_1", createdAt, updatedAt, nil))

	store := NewPostgresStore(db)

	got, err := store.CommentsByPost(context.Background(), "post_1")
	if err != nil {
		t.Fatalf("comments by post: %v", err)
	}
	if len(got) != 1 || got[0].ID != "comment_1" || got[0].Content != "Looks good" || got[0].UserID != "user_1" {
		t.Fatalf("unexpected comments: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCreateCommentWritesPrismaComment(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	updatedAt := createdAt
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "Comments" (content, "organizationId", "postId", "userId", "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, NOW(), NOW()) RETURNING id, content, "organizationId", "postId", "userId", "createdAt", "updatedAt", "deletedAt"`)).
		WithArgs("Looks good", "org_1", "post_1", "user_1").
		WillReturnRows(commentRows().AddRow("comment_1", "Looks good", "org_1", "post_1", "user_1", createdAt, updatedAt, nil))

	store := NewPostgresStore(db)

	got, err := store.CreateComment(context.Background(), CreateComment{
		OrganizationID: "org_1",
		PostID:         "post_1",
		UserID:         "user_1",
		Content:        "Looks good",
	})
	if err != nil {
		t.Fatalf("create comment: %v", err)
	}
	if got.ID != "comment_1" || got.OrganizationID != "org_1" || got.PostID != "post_1" {
		t.Fatalf("unexpected comment: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func commentRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "content", "organizationId", "postId", "userId", "createdAt", "updatedAt", "deletedAt"})
}
