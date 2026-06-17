package analytics

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreIntegrationLooksUpOrgScopedIntegration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "internalId", "organizationId", "providerIdentifier", type, token FROM "Integration" WHERE "organizationId" = $1 AND id = $2 AND "deletedAt" IS NULL LIMIT 1`)).
		WithArgs("org_1", "integration_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "internalId", "organizationId", "providerIdentifier", "type", "token"}).
			AddRow("integration_1", "mock-account", "org_1", "mock", "social", "token"))

	store := NewPostgresStore(db)
	got, err := store.Integration(context.Background(), "org_1", "integration_1")
	if err != nil {
		t.Fatalf("integration: %v", err)
	}
	if got == nil || got.ID != "integration_1" || got.Type != "social" {
		t.Fatalf("unexpected integration: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStorePostLooksUpOrgScopedPostWithIntegration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT p.id, p."releaseId", i.id, i."internalId", i."organizationId", i."providerIdentifier", i.type, i.token FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p.id = $2 AND p."organizationId" = $1 AND p."deletedAt" IS NULL AND i."organizationId" = $1 AND i."deletedAt" IS NULL LIMIT 1`)).
		WithArgs("org_1", "post_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "releaseId", "integrationId", "internalId", "organizationId", "providerIdentifier", "type", "token"}).
			AddRow("post_1", "missing", "integration_1", "mock-account", "org_1", "mock", "social", "token"))

	store := NewPostgresStore(db)
	got, err := store.Post(context.Background(), "org_1", "post_1")
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	if got == nil || got.ReleaseID == nil || *got.ReleaseID != "missing" || got.Integration.ID != "integration_1" {
		t.Fatalf("unexpected post: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}
