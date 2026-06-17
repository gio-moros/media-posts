package subscriptions

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreSubscriptionByOrganizationLooksUpActiveSubscription(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", "subscriptionTier"::text, identifier, "cancelAt", period::text, "totalChannels", "isLifetime", "createdAt", "updatedAt", "deletedAt" FROM "Subscription" WHERE "organizationId" = $1 AND "deletedAt" IS NULL LIMIT 1`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "subscriptionTier", "identifier", "cancelAt", "period", "totalChannels", "isLifetime", "createdAt", "updatedAt", "deletedAt"}).
			AddRow("sub_1", "org_1", "PRO", "stripe_sub_1", nil, "MONTHLY", 30, false, now, now, nil))

	store := NewPostgresStore(db)
	got, err := store.SubscriptionByOrganization(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("subscription: %v", err)
	}
	if got == nil || got.ID != "sub_1" || got.Identifier == nil || *got.Identifier != "stripe_sub_1" || got.TotalChannels != 30 {
		t.Fatalf("unexpected subscription: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreSubscriptionByOrganizationReturnsNilForMissingSubscription(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", "subscriptionTier"::text, identifier, "cancelAt", period::text, "totalChannels", "isLifetime", "createdAt", "updatedAt", "deletedAt" FROM "Subscription" WHERE "organizationId" = $1 AND "deletedAt" IS NULL LIMIT 1`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "subscriptionTier", "identifier", "cancelAt", "period", "totalChannels", "isLifetime", "createdAt", "updatedAt", "deletedAt"}))

	store := NewPostgresStore(db)
	got, err := store.SubscriptionByOrganization(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("subscription: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil subscription, got %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreActiveIntegrationCount(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM "Integration" WHERE "organizationId" = $1 AND disabled = false AND "deletedAt" IS NULL`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(7))

	store := NewPostgresStore(db)
	got, err := store.ActiveIntegrationCount(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("active integration count: %v", err)
	}
	if got != 7 {
		t.Fatalf("unexpected active count: %d", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreDisableIntegrationsUsesLimitedSelection(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	query := `WITH selected AS (SELECT id FROM "Integration" WHERE "organizationId" = $1 AND disabled = false AND "deletedAt" IS NULL LIMIT $2) UPDATE "Integration" SET disabled = true, "updatedAt" = NOW() WHERE id IN (SELECT id FROM selected)`
	mock.ExpectExec(regexp.QuoteMeta(query)).
		WithArgs("org_1", 2).
		WillReturnResult(sqlmock.NewResult(0, 2))

	store := NewPostgresStore(db)
	if err := store.DisableIntegrations(context.Background(), "org_1", 2); err != nil {
		t.Fatalf("disable integrations: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreSetNonSuperAdminUsersDisabled(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "UserOrganization" SET disabled = $2, "updatedAt" = NOW() WHERE "organizationId" = $1 AND role <> 'SUPERADMIN'`)).
		WithArgs("org_1", true).
		WillReturnResult(sqlmock.NewResult(0, 2))

	store := NewPostgresStore(db)
	if err := store.SetNonSuperAdminUsersDisabled(context.Background(), "org_1", true); err != nil {
		t.Fatalf("set non-superadmin users disabled: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}
