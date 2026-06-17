package worker

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

func TestPostgresStoreFirstPostLoadsWorkflowPostWithIntegration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	publishDate := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT p.id, p."organizationId", p.content, p.state, p."publishDate", i.id, i."organizationId", i."providerIdentifier", i.name, i.disabled, i."refreshNeeded" FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p.id = $1 AND p."organizationId" = $2 AND p."deletedAt" IS NULL LIMIT 1`)).
		WithArgs("post_1", "org_1").
		WillReturnRows(workflowPostRows().AddRow("post_1", "org_1", "Hello", posts.StateQueue, publishDate, "integration_1", "org_1", "mock", "Mock Channel", false, false))

	store := NewPostgresStore(db)

	got, err := store.FirstPost(context.Background(), "org_1", "post_1")
	if err != nil {
		t.Fatalf("first post: %v", err)
	}
	if got == nil || got.ID != "post_1" || got.Integration.ProviderIdentifier != "mock" {
		t.Fatalf("unexpected workflow post: %#v", got)
	}
	if !got.PublishDate.Equal(publishDate) {
		t.Fatalf("unexpected publish date: %#v", got.PublishDate)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStorePostThreadUsesRecursiveChildren(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	publishDate := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`WITH RECURSIVE thread AS (SELECT * FROM "Post" WHERE id = $2 AND "organizationId" = $1 AND "deletedAt" IS NULL UNION ALL SELECT child.* FROM "Post" child JOIN thread parent ON child."parentPostId" = parent.id WHERE child."deletedAt" IS NULL) SELECT p.id, p."organizationId", p.content, p.state, p."publishDate", i.id, i."organizationId", i."providerIdentifier", i.name, i.disabled, i."refreshNeeded" FROM thread p JOIN "Integration" i ON i.id = p."integrationId" WHERE i."deletedAt" IS NULL AND i."organizationId" = $1 ORDER BY p."parentPostId" NULLS FIRST, p."createdAt" ASC`)).
		WithArgs("org_1", "post_1").
		WillReturnRows(workflowPostRows().
			AddRow("post_1", "org_1", "Hello", posts.StateQueue, publishDate, "integration_1", "org_1", "mock", "Mock Channel", false, false).
			AddRow("post_2", "org_1", "Thread", posts.StateQueue, publishDate, "integration_1", "org_1", "mock", "Mock Channel", false, false))

	store := NewPostgresStore(db)

	got, err := store.PostThread(context.Background(), "org_1", "post_1")
	if err != nil {
		t.Fatalf("post thread: %v", err)
	}
	if len(got) != 2 || got[0].ID != "post_1" || got[1].ID != "post_2" {
		t.Fatalf("unexpected workflow thread: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreMarkPostPublishedUpdatesReleaseFields(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Post" SET state = 'PUBLISHED', "releaseId" = $2, "releaseURL" = $3, "updatedAt" = NOW() WHERE id = $1`)).
		WithArgs("post_1", "mock-post_1", "https://mock.postiz.local/posts/post_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)

	if err := store.MarkPostPublished(context.Background(), "post_1", "mock-post_1", "https://mock.postiz.local/posts/post_1"); err != nil {
		t.Fatalf("mark post published: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreChangePostStateUpdatesErrorMessage(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Post" SET state = $2, error = NULLIF($3, ''), "updatedAt" = NOW() WHERE id = $1`)).
		WithArgs("post_1", posts.StateError, "Already posted").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)

	if err := store.ChangePostState(context.Background(), "post_1", posts.StateError, "Already posted"); err != nil {
		t.Fatalf("change post state: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func workflowPostRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "organizationId", "content", "state", "publishDate", "integrationId", "integrationOrganizationId", "providerIdentifier", "integrationName", "disabled", "refreshNeeded",
	})
}
