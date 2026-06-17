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

func TestPostgresStoreSubscriptionByCustomerIDLooksUpActiveSubscription(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT s.id, s."organizationId", s."subscriptionTier"::text, s.identifier, s."cancelAt", s.period::text, s."totalChannels", s."isLifetime", s."createdAt", s."updatedAt", s."deletedAt" FROM "Subscription" s JOIN "Organization" o ON o.id = s."organizationId" WHERE o."paymentId" = $1 AND s."deletedAt" IS NULL LIMIT 1`)).
		WithArgs("cus_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "subscriptionTier", "identifier", "cancelAt", "period", "totalChannels", "isLifetime", "createdAt", "updatedAt", "deletedAt"}).
			AddRow("sub_1", "org_1", "PRO", "checkout_1", nil, "MONTHLY", 30, false, now, now, nil))

	store := NewPostgresStore(db)
	got, err := store.SubscriptionByCustomerID(context.Background(), "cus_1")
	if err != nil {
		t.Fatalf("subscription by customer: %v", err)
	}
	if got == nil || got.OrganizationID != "org_1" || got.Identifier == nil || *got.Identifier != "checkout_1" {
		t.Fatalf("unexpected subscription: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreOrganizationIDByCustomerID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM "Organization" WHERE "paymentId" = $1 LIMIT 1`)).
		WithArgs("cus_1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("org_1"))

	store := NewPostgresStore(db)
	got, err := store.OrganizationIDByCustomerID(context.Background(), "cus_1")
	if err != nil {
		t.Fatalf("organization by customer: %v", err)
	}
	if got != "org_1" {
		t.Fatalf("expected org_1, got %q", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreOrganizationPaymentID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE("paymentId", '') FROM "Organization" WHERE id = $1 LIMIT 1`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"paymentId"}).AddRow("cus_1"))

	store := NewPostgresStore(db)
	got, err := store.OrganizationPaymentID(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("organization payment id: %v", err)
	}
	if got != "cus_1" {
		t.Fatalf("expected cus_1, got %q", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateOrganizationPaymentID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Organization" SET "paymentId" = $2, "updatedAt" = NOW() WHERE id = $1`)).
		WithArgs("org_1", "cus_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)
	if err := store.UpdateOrganizationPaymentID(context.Background(), "org_1", "cus_1"); err != nil {
		t.Fatalf("update organization payment id: %v", err)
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

func TestPostgresStoreUpsertStripeSubscription(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	cancelAt := time.Date(2026, 6, 18, 10, 0, 0, 0, time.UTC)
	query := `INSERT INTO "Subscription" (id, "organizationId", "subscriptionTier", identifier, "cancelAt", period, "totalChannels", "isLifetime", "createdAt", "updatedAt", "deletedAt") VALUES ($1, $2, $3, $4, $5, $6, $7, false, NOW(), NOW(), NULL) ON CONFLICT ("organizationId") DO UPDATE SET "subscriptionTier" = EXCLUDED."subscriptionTier", identifier = EXCLUDED.identifier, "cancelAt" = EXCLUDED."cancelAt", period = EXCLUDED.period, "totalChannels" = EXCLUDED."totalChannels", "isLifetime" = false, "updatedAt" = NOW(), "deletedAt" = NULL`
	mock.ExpectExec(regexp.QuoteMeta(query)).
		WithArgs("sub_generated", "org_1", "PRO", "checkout_1", &cancelAt, "MONTHLY", 30).
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)
	store.idGenerator = func() string { return "sub_generated" }
	if err := store.UpsertStripeSubscription(context.Background(), StripeSubscriptionMutation{
		OrganizationID:   "org_1",
		SubscriptionTier: "PRO",
		Identifier:       "checkout_1",
		Period:           "MONTHLY",
		TotalChannels:    30,
		CancelAt:         &cancelAt,
	}); err != nil {
		t.Fatalf("upsert stripe subscription: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateOrganizationTrialState(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Organization" SET "isTrailing" = $2, "allowTrial" = false, "updatedAt" = NOW() WHERE id = $1`)).
		WithArgs("org_1", true).
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)
	if err := store.UpdateOrganizationTrialState(context.Background(), "org_1", true); err != nil {
		t.Fatalf("update org trial state: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreDeleteSubscriptionByCustomerID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM "Subscription" s USING "Organization" o WHERE s."organizationId" = o.id AND o."paymentId" = $1`)).
		WithArgs("cus_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)
	if err := store.DeleteSubscriptionByCustomerID(context.Background(), "cus_1"); err != nil {
		t.Fatalf("delete subscription by customer: %v", err)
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
