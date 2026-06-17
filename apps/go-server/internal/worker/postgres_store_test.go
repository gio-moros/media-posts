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
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT p.id, p."organizationId", p.content, p.state, p."publishDate", p."intervalInDays", i.id, i."internalId", i."organizationId", i."providerIdentifier", i.name, i.token, i."refreshToken", i.disabled, i."refreshNeeded" FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p.id = $1 AND p."organizationId" = $2 AND p."deletedAt" IS NULL LIMIT 1`)).
		WithArgs("post_1", "org_1").
		WillReturnRows(workflowPostRows().AddRow("post_1", "org_1", "Hello", posts.StateQueue, publishDate, 7, "integration_1", "internal_1", "org_1", "mock", "Mock Channel", "access-token", "refresh-token", false, false))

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
	if got.IntervalInDays == nil || *got.IntervalInDays != 7 {
		t.Fatalf("expected interval 7 days, got %#v", got.IntervalInDays)
	}
	if got.Integration.Token != "access-token" || got.Integration.RefreshToken != "refresh-token" {
		t.Fatalf("unexpected integration tokens: %#v", got.Integration)
	}
	if got.Integration.InternalID != "internal_1" {
		t.Fatalf("expected internal id to be loaded, got %q", got.Integration.InternalID)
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
	mock.ExpectQuery(regexp.QuoteMeta(`WITH RECURSIVE thread AS (SELECT * FROM "Post" WHERE id = $2 AND "organizationId" = $1 AND "deletedAt" IS NULL UNION ALL SELECT child.* FROM "Post" child JOIN thread parent ON child."parentPostId" = parent.id WHERE child."deletedAt" IS NULL) SELECT p.id, p."organizationId", p.content, p.state, p."publishDate", p."intervalInDays", i.id, i."internalId", i."organizationId", i."providerIdentifier", i.name, i.token, i."refreshToken", i.disabled, i."refreshNeeded" FROM thread p JOIN "Integration" i ON i.id = p."integrationId" WHERE i."deletedAt" IS NULL AND i."organizationId" = $1 ORDER BY p."parentPostId" NULLS FIRST, p."createdAt" ASC`)).
		WithArgs("org_1", "post_1").
		WillReturnRows(workflowPostRows().
			AddRow("post_1", "org_1", "Hello", posts.StateQueue, publishDate, nil, "integration_1", "internal_1", "org_1", "mock", "Mock Channel", "access-token", "refresh-token", false, false).
			AddRow("post_2", "org_1", "Thread", posts.StateQueue, publishDate, nil, "integration_1", "internal_1", "org_1", "mock", "Mock Channel", "access-token", "refresh-token", false, false))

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

func TestPostgresStoreUpdateIntegrationTokenPersistsRefreshedToken(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	expiresIn := 3600
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Integration" SET token = $3, "refreshToken" = COALESCE(NULLIF($4, ''), "refreshToken"), "tokenExpiration" = NOW() + ($5 * INTERVAL '1 second'), "refreshNeeded" = false, "inBetweenSteps" = false, "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2`)).
		WithArgs("integration_1", "org_1", "new-access-token", "new-refresh-token", expiresIn).
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)

	err = store.UpdateIntegrationToken(context.Background(), "org_1", "integration_1", WorkflowIntegrationToken{
		AccessToken:      "new-access-token",
		RefreshToken:     "new-refresh-token",
		ExpiresInSeconds: &expiresIn,
	})
	if err != nil {
		t.Fatalf("update integration token: %v", err)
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

func TestPostgresStoreCreateNotificationInsertsContent(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "Notifications" ("organizationId", content, "createdAt", "updatedAt") VALUES ($1, $2, NOW(), NOW())`)).
		WithArgs("org_1", "Your post has been published on Mock at https://mock.postiz.local/posts/post_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)

	err = store.CreateNotification(context.Background(), "org_1", "Your post has been published on Mock at https://mock.postiz.local/posts/post_1")
	if err != nil {
		t.Fatalf("create notification: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreNotificationEmailRecipientsFiltersByType(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT u.email FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = $1 AND uo.disabled = false AND ($2 = 'info' OR ($2 = 'success' AND u."sendSuccessEmails" = true) OR ($2 = 'fail' AND u."sendFailureEmails" = true) OR ($2 = 'streak' AND u."sendStreakEmails" = true)) ORDER BY uo."createdAt" ASC`)).
		WithArgs("org_1", "fail").
		WillReturnRows(sqlmock.NewRows([]string{"email"}).
			AddRow("owner@example.com").
			AddRow("admin@example.com"))

	store := NewPostgresStore(db)

	got, err := store.NotificationEmailRecipients(context.Background(), "org_1", WorkflowNotificationFail)
	if err != nil {
		t.Fatalf("notification email recipients: %v", err)
	}
	if len(got) != 2 || got[0].Email != "owner@example.com" || got[1].Email != "admin@example.com" {
		t.Fatalf("unexpected recipients: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreSetOrganizationStreakStartsWhenUnset(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Organization" SET "streakSince" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "streakSince" IS NULL`)).
		WithArgs("org_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)

	if err := store.SetOrganizationStreak(context.Background(), "org_1", WorkflowStreakStart); err != nil {
		t.Fatalf("set streak start: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreSetOrganizationStreakEnds(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Organization" SET "streakSince" = NULL, "updatedAt" = NOW() WHERE id = $1`)).
		WithArgs("org_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)

	if err := store.SetOrganizationStreak(context.Background(), "org_1", WorkflowStreakEnd); err != nil {
		t.Fatalf("set streak end: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreWebhooksForIntegrationIncludesGlobalAndMatchingWebhooks(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT w.id, w.url FROM "Webhooks" w WHERE w."organizationId" = $1 AND w."deletedAt" IS NULL AND (NOT EXISTS (SELECT 1 FROM "IntegrationsWebhooks" iw WHERE iw."webhookId" = w.id) OR EXISTS (SELECT 1 FROM "IntegrationsWebhooks" iw WHERE iw."webhookId" = w.id AND iw."integrationId" = $2)) ORDER BY w."createdAt" ASC`)).
		WithArgs("org_1", "integration_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "url"}).
			AddRow("webhook_global", "https://hooks.example.test/global").
			AddRow("webhook_integration", "https://hooks.example.test/integration"))

	store := NewPostgresStore(db)

	got, err := store.WebhooksForIntegration(context.Background(), "org_1", "integration_1")
	if err != nil {
		t.Fatalf("webhooks for integration: %v", err)
	}
	if len(got) != 2 || got[0].ID != "webhook_global" || got[1].URL != "https://hooks.example.test/integration" {
		t.Fatalf("unexpected webhooks: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreWebhookPayloadByPostIDUsesPrismaWebhookShape(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	publishDate := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT p.id, p.content, p."publishDate", p."releaseURL", p.state, i.id, i.name, i."providerIdentifier", i.picture, i.type FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p.id = $1 AND p."organizationId" = $2 AND p."deletedAt" IS NULL AND p."parentPostId" IS NULL`)).
		WithArgs("post_1", "org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "content", "publishDate", "releaseURL", "state", "integrationId", "integrationName", "providerIdentifier", "picture", "type"}).
			AddRow("post_1", "Hello", publishDate, "https://mock.postiz.local/posts/post_1", posts.StatePublished, "integration_1", "Mock Channel", "mock", "/picture.png", "social"))

	store := NewPostgresStore(db)

	got, err := store.WebhookPayloadByPostID(context.Background(), "org_1", "post_1")
	if err != nil {
		t.Fatalf("webhook payload: %v", err)
	}
	if len(got) != 1 || got[0].ID != "post_1" || got[0].ReleaseURL == nil || *got[0].ReleaseURL != "https://mock.postiz.local/posts/post_1" {
		t.Fatalf("unexpected payload: %#v", got)
	}
	if got[0].Integration.ID != "integration_1" || got[0].Integration.Picture == nil || *got[0].Integration.Picture != "/picture.png" {
		t.Fatalf("unexpected payload integration: %#v", got[0].Integration)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func workflowPostRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "organizationId", "content", "state", "publishDate", "intervalInDays", "integrationId", "internalId", "integrationOrganizationId", "providerIdentifier", "integrationName", "token", "refreshToken", "disabled", "refreshNeeded",
	})
}
