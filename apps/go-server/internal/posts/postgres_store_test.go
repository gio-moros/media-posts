package posts

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreIntegrationByIDUsesOrganizationAndActiveChannel(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", "providerIdentifier", name, COALESCE(picture, '') FROM "Integration" WHERE id = $1 AND "organizationId" = $2 AND "deletedAt" IS NULL AND disabled = false LIMIT 1`)).
		WithArgs("integration_1", "org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "providerIdentifier", "name", "picture"}).
			AddRow("integration_1", "org_1", "mock", "Mock Channel", ""))

	store := NewPostgresStore(db)

	got, err := store.IntegrationByID(context.Background(), "org_1", "integration_1")
	if err != nil {
		t.Fatalf("integration by id: %v", err)
	}
	if got == nil || got.ID != "integration_1" || got.ProviderIdentifier != "mock" {
		t.Fatalf("unexpected integration: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreActiveIntegrationsFiltersInactiveAndReddit(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", "providerIdentifier", name, COALESCE(picture, '') FROM "Integration" WHERE "organizationId" = $1 AND "deletedAt" IS NULL AND disabled = false AND "providerIdentifier" <> 'reddit' ORDER BY "createdAt" DESC`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "providerIdentifier", "name", "picture"}).
			AddRow("integration_1", "org_1", "mock", "Mock Channel", ""))

	store := NewPostgresStore(db)

	got, err := store.ActiveIntegrations(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("active integrations: %v", err)
	}
	if len(got) != 1 || got[0].ID != "integration_1" || got[0].ProviderIdentifier != "mock" {
		t.Fatalf("unexpected active integrations: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpsertPostWritesPrismaPostRow(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "Post" (id, state, "publishDate", "organizationId", "integrationId", content, delay, "group", "parentPostId", settings, image, "creationMethod", "intervalInDays", "approvedSubmitForOrder", "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10, $11, $12, $13, 'NO', NOW(), NOW()) ON CONFLICT (id) DO UPDATE SET state = EXCLUDED.state, "publishDate" = EXCLUDED."publishDate", "integrationId" = EXCLUDED."integrationId", content = EXCLUDED.content, delay = EXCLUDED.delay, "group" = EXCLUDED."group", "parentPostId" = EXCLUDED."parentPostId", settings = EXCLUDED.settings, image = EXCLUDED.image, "creationMethod" = EXCLUDED."creationMethod", "intervalInDays" = EXCLUDED."intervalInDays", "lastMessageId" = NULL, "submittedForOrderId" = NULL, "updatedAt" = NOW() RETURNING id`)).
		WithArgs("post_1", StateQueue, publishDate, "org_1", "integration_1", "Scheduled content", 0, "group_1", "", `{"__type":"mock"}`, "[]", CreationMethodWeb, nil).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("post_1"))

	store := NewPostgresStore(db)

	got, err := store.UpsertPost(context.Background(), UpsertPost{
		ID:             "post_1",
		OrganizationID: "org_1",
		IntegrationID:  "integration_1",
		PublishDate:    publishDate,
		Content:        "Scheduled content",
		Group:          "group_1",
		State:          StateQueue,
		Settings:       `{"__type":"mock"}`,
		Image:          "[]",
		CreationMethod: CreationMethodWeb,
	})
	if err != nil {
		t.Fatalf("upsert post: %v", err)
	}
	if got.ID != "post_1" {
		t.Fatalf("unexpected post row: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCalendarPostsMapsJoinedRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	start := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 6, 18, 0, 0, 0, 0, time.UTC)
	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT p.id, p.content, p."publishDate", p."releaseURL", p."releaseId", p.state, p."intervalInDays", p."group", p."creationMethod", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, '') FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p."organizationId" = $1 AND p."deletedAt" IS NULL AND p."parentPostId" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 AND p."publishDate" >= $2 AND p."publishDate" <= $3 ORDER BY p."publishDate" ASC`)).
		WithArgs("org_1", start, end).
		WillReturnRows(postListRows().AddRow("post_1", "Scheduled content", publishDate, nil, nil, StateQueue, nil, "group_1", CreationMethodWeb, "integration_1", "mock", "Mock Channel", ""))

	store := NewPostgresStore(db)

	got, err := store.CalendarPosts(context.Background(), "org_1", CalendarQuery{
		StartDate: "2026-06-17T00:00:00Z",
		EndDate:   "2026-06-18T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("calendar posts: %v", err)
	}
	if len(got) != 1 || got[0].ID != "post_1" || got[0].Integration.ProviderIdentifier != "mock" {
		t.Fatalf("unexpected calendar rows: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreListPostsMapsPagination(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT p.id, p.content, p."publishDate", p."releaseURL", p."releaseId", p.state, p."intervalInDays", p."group", p."creationMethod", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, '') FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p."organizationId" = $1 AND p."deletedAt" IS NULL AND p."parentPostId" IS NULL AND p."intervalInDays" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 AND p.state IN ('QUEUE', 'DRAFT', 'PUBLISHED', 'ERROR') AND p."publishDate" >= $2 ORDER BY p."publishDate" ASC LIMIT $3 OFFSET $4`)).
		WithArgs("org_1", now, 100, 0).
		WillReturnRows(postListRows().AddRow("post_1", "Scheduled content", publishDate, nil, nil, StateQueue, nil, "group_1", CreationMethodWeb, "integration_1", "mock", "Mock Channel", ""))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p."organizationId" = $1 AND p."deletedAt" IS NULL AND p."parentPostId" IS NULL AND p."intervalInDays" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 AND p.state IN ('QUEUE', 'DRAFT', 'PUBLISHED', 'ERROR') AND p."publishDate" >= $2`)).
		WithArgs("org_1", now).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	store := NewPostgresStore(db)
	store.now = func() time.Time { return now }

	got, err := store.ListPosts(context.Background(), "org_1", ListQuery{Page: 0, Limit: 100, State: "all"})
	if err != nil {
		t.Fatalf("list posts: %v", err)
	}
	if got.Total != 1 || got.Page != 0 || got.Limit != 100 || got.HasMore {
		t.Fatalf("unexpected pagination: %#v", got)
	}
	if len(got.Posts) != 1 || got.Posts[0].ID != "post_1" {
		t.Fatalf("unexpected posts: %#v", got.Posts)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreOldPostsMapsSelectorRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT p.id, p.content, p."publishDate", p."releaseURL", p.state, i.id, i.name, i."providerIdentifier", COALESCE(i.picture, ''), i.type FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p."organizationId" = $1 AND p."publishDate" <= $2 AND p."deletedAt" IS NULL AND p."parentPostId" IS NULL AND i."deletedAt" IS NULL AND i.disabled = false AND i."refreshNeeded" = false AND i."inBetweenSteps" = false ORDER BY p."publishDate" DESC`)).
		WithArgs("org_1", time.Date(2026, 6, 18, 0, 0, 0, 0, time.UTC)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "content", "publishDate", "releaseURL", "state", "integrationId", "name", "providerIdentifier", "picture", "type"}).
			AddRow("post_1", "Previous", publishDate, "https://mock.local/post_1", StatePublished, "integration_1", "Mock Channel", "mock", "/picture.png", "social"))

	store := NewPostgresStore(db)

	got, err := store.OldPosts(context.Background(), "org_1", "2026-06-18T00:00:00")
	if err != nil {
		t.Fatalf("old posts: %v", err)
	}
	if len(got) != 1 || got[0].ID != "post_1" || got[0].ReleaseURL == nil || got[0].Integration.Type != "social" {
		t.Fatalf("unexpected old posts: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStorePostsByGroupMapsDetailRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT p.id, p.content, p."publishDate", p."releaseURL", p."releaseId", p.state, p."intervalInDays", p."group", p."creationMethod", p.delay, p."integrationId", COALESCE(p."parentPostId", ''), COALESCE(p.image, ''), COALESCE(p.settings, ''), p."approvedSubmitForOrder", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, ''), COALESCE((SELECT json_agg(json_build_object('tag', json_build_object('id', t.id, 'name', t.name, 'color', t.color, 'orgId', t."orgId"))) FROM "TagsPosts" tp JOIN "Tags" t ON t.id = tp."tagId" WHERE tp."postId" = p.id AND t."deletedAt" IS NULL), '[]'::json)::text, COALESCE(p.error, '') FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p."organizationId" = $1 AND p."group" = $2 AND p."deletedAt" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 ORDER BY p."parentPostId" NULLS FIRST, p."createdAt" ASC`)).
		WithArgs("org_1", "group_1").
		WillReturnRows(postDetailRows().
			AddRow("post_1", "Scheduled content", publishDate, nil, nil, StateQueue, nil, "group_1", CreationMethodWeb, 3, "integration_1", "", `[{"path":"/uploads/media.png"}]`, `{"__type":"mock"}`, "NO", "integration_1", "mock", "Mock Channel", "/picture.png", `[{"tag":{"id":"tag_1","name":"Launch","color":"red","orgId":"org_1"}}]`, ""))

	store := NewPostgresStore(db)

	got, err := store.PostsByGroup(context.Background(), "org_1", "group_1")
	if err != nil {
		t.Fatalf("posts by group: %v", err)
	}
	if len(got) != 1 || got[0].ID != "post_1" || got[0].Delay != 3 || got[0].IntegrationID != "integration_1" {
		t.Fatalf("unexpected detail rows: %#v", got)
	}
	if got[0].Image != `[{"path":"/uploads/media.png"}]` || got[0].Settings != `{"__type":"mock"}` {
		t.Fatalf("expected raw image/settings fields, got %#v", got[0])
	}
	if len(got[0].Tags) != 1 {
		t.Fatalf("expected parsed tag relationship, got %#v", got[0].Tags)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStorePostThreadByIDMapsDetailRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`WITH RECURSIVE thread AS (SELECT * FROM "Post" WHERE id = $2 AND "organizationId" = $1 AND "deletedAt" IS NULL UNION ALL SELECT child.* FROM "Post" child JOIN thread parent ON child."parentPostId" = parent.id WHERE child."deletedAt" IS NULL) SELECT p.id, p.content, p."publishDate", p."releaseURL", p."releaseId", p.state, p."intervalInDays", p."group", p."creationMethod", p.delay, p."integrationId", COALESCE(p."parentPostId", ''), COALESCE(p.image, ''), COALESCE(p.settings, ''), p."approvedSubmitForOrder", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, ''), COALESCE((SELECT json_agg(json_build_object('tag', json_build_object('id', t.id, 'name', t.name, 'color', t.color, 'orgId', t."orgId"))) FROM "TagsPosts" tp JOIN "Tags" t ON t.id = tp."tagId" WHERE tp."postId" = p.id AND t."deletedAt" IS NULL), '[]'::json)::text, COALESCE(p.error, '') FROM thread p JOIN "Integration" i ON i.id = p."integrationId" WHERE i."deletedAt" IS NULL AND i."organizationId" = $1 ORDER BY p."parentPostId" NULLS FIRST, p."createdAt" ASC`)).
		WithArgs("org_1", "post_1").
		WillReturnRows(postDetailRows().
			AddRow("post_1", "First", publishDate, nil, nil, StateQueue, nil, "group_1", CreationMethodWeb, 0, "integration_1", "", `[]`, `{"__type":"mock"}`, "NO", "integration_1", "mock", "Mock Channel", "", `[]`, "").
			AddRow("post_2", "Reply", publishDate, nil, nil, StateQueue, nil, "group_1", CreationMethodWeb, 2, "integration_1", "post_1", `[]`, `{"__type":"mock"}`, "NO", "integration_1", "mock", "Mock Channel", "", `[]`, ""))

	store := NewPostgresStore(db)

	got, err := store.PostThreadByID(context.Background(), "org_1", "post_1")
	if err != nil {
		t.Fatalf("post thread by id: %v", err)
	}
	if len(got) != 2 || got[1].ParentPostID != "post_1" || got[1].Delay != 2 {
		t.Fatalf("unexpected thread rows: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreErrorsByPostIDsReturnsRecentErrors(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT message, platform, body, "createdAt" FROM "Errors" WHERE "postId" IN ($1, $2) ORDER BY "createdAt" DESC`)).
		WithArgs("post_1", "post_2").
		WillReturnRows(sqlmock.NewRows([]string{"message", "platform", "body", "createdAt"}).
			AddRow("failed", "mock", `{"status":500}`, createdAt))

	store := NewPostgresStore(db)

	got, err := store.ErrorsByPostIDs(context.Background(), []string{"post_1", "post_2"})
	if err != nil {
		t.Fatalf("errors by post ids: %v", err)
	}
	if len(got) != 1 || got[0].Message != "failed" || got[0].Platform != "mock" {
		t.Fatalf("unexpected errors: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStorePublicPostThreadByIDMapsPreviewRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`WITH RECURSIVE thread AS (SELECT * FROM "Post" WHERE id = $1 AND "deletedAt" IS NULL UNION ALL SELECT child.* FROM "Post" child JOIN thread parent ON child."parentPostId" = parent.id WHERE child."deletedAt" IS NULL) SELECT p.id, p.content, p."publishDate", p."releaseURL", p."releaseId", p.state, p."intervalInDays", p."group", p."creationMethod", p.delay, p."integrationId", COALESCE(p."parentPostId", ''), COALESCE(p.image, ''), COALESCE(p.settings, ''), p."approvedSubmitForOrder", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, ''), COALESCE(i.profile, '') FROM thread p JOIN "Integration" i ON i.id = p."integrationId" WHERE i."deletedAt" IS NULL ORDER BY p."parentPostId" NULLS FIRST, p."createdAt" ASC`)).
		WithArgs("post_1").
		WillReturnRows(postPreviewRows().
			AddRow("post_1", "Preview", publishDate, nil, nil, StatePublished, nil, "group_1", CreationMethodWeb, 0, "integration_1", "", `[{"path":"/uploads/media.png"}]`, `{"__type":"mock"}`, "NO", "integration_1", "mock", "Mock Channel", "/picture.png", "mock.profile"))

	store := NewPostgresStore(db)

	got, err := store.PublicPostThreadByID(context.Background(), "post_1")
	if err != nil {
		t.Fatalf("public post thread by id: %v", err)
	}
	if len(got) != 1 || got[0].ID != "post_1" || got[0].Integration.Profile != "mock.profile" || got[0].Image == "" {
		t.Fatalf("unexpected preview rows: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreDeletePostGroupSoftDeletesGroupAndReturnsRootPost(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Post" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE "organizationId" = $1 AND "group" = $2`)).
		WithArgs("org_1", "group_1").
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM "Post" WHERE "organizationId" = $1 AND "group" = $2 AND "parentPostId" IS NULL ORDER BY "createdAt" ASC LIMIT 1`)).
		WithArgs("org_1", "group_1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("post_1"))

	store := NewPostgresStore(db)

	got, err := store.DeletePostGroup(context.Background(), "org_1", "group_1")
	if err != nil {
		t.Fatalf("delete post group: %v", err)
	}
	if got == nil || got.ID != "post_1" {
		t.Fatalf("unexpected deleted post: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreChangePostDateUpdatesScheduleAndReturnsPost(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	publishDate := time.Date(2026, 6, 18, 9, 30, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Post" p SET "publishDate" = $3, state = CASE WHEN $4 = 'schedule' THEN CASE WHEN existing.state = 'DRAFT' THEN 'DRAFT' ELSE 'QUEUE' END ELSE p.state END, "releaseId" = CASE WHEN $4 = 'schedule' THEN NULL ELSE p."releaseId" END, "releaseURL" = CASE WHEN $4 = 'schedule' THEN NULL ELSE p."releaseURL" END, "updatedAt" = NOW() FROM "Post" existing JOIN "Integration" i ON i.id = existing."integrationId" WHERE p.id = existing.id AND existing."organizationId" = $1 AND existing.id = $2 AND existing."deletedAt" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 RETURNING p.id, p.state, p."publishDate", p."integrationId", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, '')`)).
		WithArgs("org_1", "post_1", publishDate, "schedule").
		WillReturnRows(sqlmock.NewRows([]string{"id", "state", "publishDate", "integrationId", "providerIntegrationId", "providerIdentifier", "integrationName", "picture"}).
			AddRow("post_1", StateQueue, publishDate, "integration_1", "integration_1", "mock", "Mock Channel", ""))

	store := NewPostgresStore(db)

	got, err := store.ChangePostDate(context.Background(), "org_1", "post_1", publishDate, "schedule")
	if err != nil {
		t.Fatalf("change post date: %v", err)
	}
	if got.ID != "post_1" || got.State != StateQueue || got.Integration.ProviderIdentifier != "mock" || !got.PublishDate.Equal(publishDate) {
		t.Fatalf("unexpected changed post: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreChangePostStatusUpdatesStateAndReturnsProvider(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	query := `UPDATE "Post" p SET state = $3, "updatedAt" = NOW() FROM "Integration" i WHERE i.id = p."integrationId" AND p."organizationId" = $1 AND p.id = $2 AND p."deletedAt" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 RETURNING p.id, p.state, p."integrationId", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, '')`
	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs("org_1", "post_1", StateQueue).
		WillReturnRows(sqlmock.NewRows([]string{"id", "state", "integrationId", "providerIntegrationId", "providerIdentifier", "integrationName", "picture"}).
			AddRow("post_1", StateQueue, "integration_1", "integration_1", "mock", "Mock Channel", ""))

	store := NewPostgresStore(db)
	got, err := store.ChangePostStatus(context.Background(), "org_1", "post_1", StateQueue)
	if err != nil {
		t.Fatalf("change post status: %v", err)
	}
	if got.ID != "post_1" || got.State != StateQueue || got.Integration.ProviderIdentifier != "mock" {
		t.Fatalf("unexpected status row: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateReleaseIDOnlyConnectsMissingPosts(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Post" SET "releaseId" = $3, "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1 AND "releaseId" = 'missing' RETURNING id, "releaseId"`)).
		WithArgs("org_1", "post_1", "provider-post-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "releaseId"}).AddRow("post_1", "provider-post-1"))

	store := NewPostgresStore(db)

	got, err := store.UpdateReleaseID(context.Background(), "org_1", "post_1", "provider-post-1")
	if err != nil {
		t.Fatalf("update release id: %v", err)
	}
	if got.ID != "post_1" || got.ReleaseID == nil || *got.ReleaseID != "provider-post-1" {
		t.Fatalf("unexpected updated post: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreTagsListsActiveOrgTags(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Minute)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, color, "orgId", "createdAt", "updatedAt", "deletedAt" FROM "Tags" WHERE "orgId" = $1 AND "deletedAt" IS NULL ORDER BY "createdAt" ASC`)).
		WithArgs("org_1").
		WillReturnRows(tagRows().AddRow("tag_1", "Launch", "#ff0000", "org_1", createdAt, updatedAt, nil))

	store := NewPostgresStore(db)

	got, err := store.Tags(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("list tags: %v", err)
	}
	if len(got) != 1 || got[0].ID != "tag_1" || got[0].Name != "Launch" || got[0].OrgID != "org_1" {
		t.Fatalf("unexpected tags: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCreateTagWritesPrismaTag(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	updatedAt := createdAt
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "Tags" ("orgId", name, color, "createdAt", "updatedAt") VALUES ($1, $2, $3, NOW(), NOW()) RETURNING id, name, color, "orgId", "createdAt", "updatedAt", "deletedAt"`)).
		WithArgs("org_1", "Launch", "#ff0000").
		WillReturnRows(tagRows().AddRow("tag_1", "Launch", "#ff0000", "org_1", createdAt, updatedAt, nil))

	store := NewPostgresStore(db)

	got, err := store.CreateTag(context.Background(), "org_1", TagRequest{Name: "Launch", Color: "#ff0000"})
	if err != nil {
		t.Fatalf("create tag: %v", err)
	}
	if got.ID != "tag_1" || got.Name != "Launch" || got.Color != "#ff0000" {
		t.Fatalf("unexpected tag: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreEditTagUpdatesOwnedActiveTag(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Minute)
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Tags" SET name = $3, color = $4, "updatedAt" = NOW() WHERE id = $1 AND "orgId" = $2 AND "deletedAt" IS NULL RETURNING id, name, color, "orgId", "createdAt", "updatedAt", "deletedAt"`)).
		WithArgs("tag_1", "org_1", "Updated", "#0000ff").
		WillReturnRows(tagRows().AddRow("tag_1", "Updated", "#0000ff", "org_1", createdAt, updatedAt, nil))

	store := NewPostgresStore(db)

	got, err := store.EditTag(context.Background(), "org_1", "tag_1", TagRequest{Name: "Updated", Color: "#0000ff"})
	if err != nil {
		t.Fatalf("edit tag: %v", err)
	}
	if got.ID != "tag_1" || got.Name != "Updated" || got.Color != "#0000ff" {
		t.Fatalf("unexpected tag: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreDeleteTagSoftDeletesOwnedTag(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Minute)
	deletedAt := updatedAt
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Tags" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "orgId" = $2 RETURNING id, name, color, "orgId", "createdAt", "updatedAt", "deletedAt"`)).
		WithArgs("tag_1", "org_1").
		WillReturnRows(tagRows().AddRow("tag_1", "Updated", "#0000ff", "org_1", createdAt, updatedAt, deletedAt))

	store := NewPostgresStore(db)

	got, err := store.DeleteTag(context.Background(), "org_1", "tag_1")
	if err != nil {
		t.Fatalf("delete tag: %v", err)
	}
	if got.ID != "tag_1" || got.DeletedAt == nil || !got.DeletedAt.Equal(deletedAt) {
		t.Fatalf("unexpected tag: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func postListRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "content", "publishDate", "releaseURL", "releaseId", "state", "intervalInDays", "group", "creationMethod", "integrationId", "providerIdentifier", "integrationName", "picture",
	})
}

func postDetailRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "content", "publishDate", "releaseURL", "releaseId", "state", "intervalInDays", "group", "creationMethod", "delay", "integrationId", "parentPostId", "image", "settings", "approvedSubmitForOrder", "providerIntegrationId", "providerIdentifier", "integrationName", "picture", "tags", "error",
	})
}

func tagRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "name", "color", "orgId", "createdAt", "updatedAt", "deletedAt"})
}

func postPreviewRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "content", "publishDate", "releaseURL", "releaseId", "state", "intervalInDays", "group", "creationMethod", "delay", "integrationId", "parentPostId", "image", "settings", "approvedSubmitForOrder", "providerIntegrationId", "providerIdentifier", "integrationName", "picture", "profile",
	})
}
