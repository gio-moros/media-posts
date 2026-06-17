package admin

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreListErrorsIncludesNestedOrgUsersAndPost(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM "Errors" e JOIN "Organization" o ON o.id = e."organizationId" WHERE ($1 = '' OR e.platform = $1) AND ($2 = '' OR EXISTS (SELECT 1 FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = o.id AND u.email ILIKE '%' || $2 || '%'))`)).
		WithArgs("mock", "user@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT e.id, e.message, e.platform, e."organizationId", e."postId", e.body, e."createdAt", e."updatedAt", o.id, o.name, COALESCE((SELECT json_agg(json_build_object('user', json_build_object('id', u.id, 'email', u.email, 'name', u.name))) FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = o.id), '[]'::json)::text, p.id, p.content FROM "Errors" e JOIN "Organization" o ON o.id = e."organizationId" JOIN "Post" p ON p.id = e."postId" WHERE ($1 = '' OR e.platform = $1) AND ($2 = '' OR EXISTS (SELECT 1 FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = o.id AND u.email ILIKE '%' || $2 || '%')) ORDER BY CASE WHEN $3::boolean AND e.message LIKE '%' || $4 || '%' THEN 0 ELSE 1 END, e."createdAt" DESC LIMIT $5 OFFSET $6`)).
		WithArgs("mock", "user@example.com", true, unknownListToken, 20, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "message", "platform", "organizationId", "postId", "body", "createdAt", "updatedAt", "orgId", "orgName", "users", "postRowId", "postContent"}).
			AddRow("err_1", `{"message":"Unknown Error"}`, "mock", "org_1", "post_1", `{"raw":true}`, now, now, "org_1", "Acme", `[{"user":{"id":"user_1","email":"user@example.com","name":"Ada"}}]`, "post_1", "Hello"))

	store := NewPostgresStore(db)
	got, err := store.ListErrors(context.Background(), ListErrorsParams{Platform: "mock", Email: "user@example.com", UnknownFirst: true, Limit: 20})
	if err != nil {
		t.Fatalf("list errors: %v", err)
	}
	if got.Total != 1 || len(got.Items) != 1 || got.Items[0].Organization.Users[0].User.Email != "user@example.com" {
		t.Fatalf("unexpected errors result: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreListPlatforms(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT DISTINCT platform FROM "Errors" ORDER BY platform ASC`)).
		WillReturnRows(sqlmock.NewRows([]string{"platform"}).AddRow("facebook").AddRow("mock"))

	store := NewPostgresStore(db)
	got, err := store.ListPlatforms(context.Background())
	if err != nil {
		t.Fatalf("list platforms: %v", err)
	}
	if len(got) != 2 || got[0] != "facebook" || got[1] != "mock" {
		t.Fatalf("unexpected platforms: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreStats(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 6, 17, 23, 59, 59, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM "Errors" WHERE "createdAt" >= $1 AND "createdAt" <= $2 AND ($3::boolean = false OR message LIKE '%' || $4 || '%')`)).
		WithArgs(from, to, true, unknownStatsToken).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT platform, COUNT(*) FROM "Errors" WHERE "createdAt" >= $1 AND "createdAt" <= $2 AND ($3::boolean = false OR message LIKE '%' || $4 || '%') GROUP BY platform ORDER BY COUNT(*) DESC, platform ASC`)).
		WithArgs(from, to, true, unknownStatsToken).
		WillReturnRows(sqlmock.NewRows([]string{"platform", "count"}).AddRow("mock", 2))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM "Post" p WHERE p.state = 'PUBLISHED' AND p."parentPostId" IS NULL AND p."deletedAt" IS NULL AND p."publishDate" >= $1 AND p."publishDate" <= $2`)).
		WithArgs(from, to).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(i."providerIdentifier", 'unknown') AS provider, COUNT(*) FROM "Post" p LEFT JOIN "Integration" i ON i.id = p."integrationId" WHERE p.state = 'PUBLISHED' AND p."parentPostId" IS NULL AND p."deletedAt" IS NULL AND p."publishDate" >= $1 AND p."publishDate" <= $2 GROUP BY COALESCE(i."providerIdentifier", 'unknown') ORDER BY COUNT(*) DESC, provider ASC`)).
		WithArgs(from, to).
		WillReturnRows(sqlmock.NewRows([]string{"provider", "count"}).AddRow("mock", 3))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM "Integration" WHERE "deletedAt" IS NULL AND "createdAt" >= $1 AND "createdAt" <= $2`)).
		WithArgs(from, to).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT "providerIdentifier", COUNT(*) FROM "Integration" WHERE "deletedAt" IS NULL AND "createdAt" >= $1 AND "createdAt" <= $2 GROUP BY "providerIdentifier" ORDER BY COUNT(*) DESC, "providerIdentifier" ASC`)).
		WithArgs(from, to).
		WillReturnRows(sqlmock.NewRows([]string{"providerIdentifier", "count"}).AddRow("mock", 4))

	store := NewPostgresStore(db)
	got, err := store.Stats(context.Background(), StatsParams{From: from, To: to, UnknownOnly: true})
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if got.Errors.Total != 2 || got.Posts.Total != 3 || got.Connected.Total != 4 || got.Errors.PerSocial[0].Provider != "mock" {
		t.Fatalf("unexpected stats: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}
