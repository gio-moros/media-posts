package integration

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreListByOrganizationMapsIntegrationRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT i.id, i."internalId", i."organizationId", i.name, COALESCE(i.picture, ''), i."providerIdentifier", i.type, i.token, i.disabled, COALESCE(i."refreshToken", ''), COALESCE(i.profile, ''), i."inBetweenSteps", i."refreshNeeded", i."postingTimes", COALESCE(i."additionalSettings", '[]'), COALESCE(c.id, ''), COALESCE(c.name, '') FROM "Integration" i LEFT JOIN "Customer" c ON c.id = i."customerId" AND c."deletedAt" IS NULL WHERE i."organizationId" = $1 AND i."deletedAt" IS NULL ORDER BY i."createdAt" DESC`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "internalId", "organizationId", "name", "picture", "providerIdentifier", "type", "token", "disabled", "refreshToken", "profile", "inBetweenSteps", "refreshNeeded", "postingTimes", "additionalSettings", "customerId", "customerName",
		}).AddRow("integration_1", "mock-account", "org_1", "Mock Channel", "", ProviderMock, "social", "mock-token", false, "", "mock.profile", false, false, DefaultPostingTimes, "[]", "customer_1", "Acme"))

	store := NewPostgresStore(db)

	got, err := store.ListByOrganization(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("list by organization: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected one integration, got %#v", got)
	}
	if got[0].ID != "integration_1" || got[0].InternalID != "mock-account" || got[0].OrganizationID != "org_1" {
		t.Fatalf("unexpected identifiers: %#v", got[0])
	}
	if got[0].ProviderIdentifier != ProviderMock || got[0].Type != "social" || got[0].Token != "mock-token" {
		t.Fatalf("unexpected provider data: %#v", got[0])
	}
	if got[0].PostingTimes != DefaultPostingTimes || got[0].AdditionalSettings != "[]" {
		t.Fatalf("unexpected settings data: %#v", got[0])
	}
	if got[0].Customer == nil || got[0].Customer.ID != "customer_1" || got[0].Customer.Name != "Acme" {
		t.Fatalf("unexpected customer data: %#v", got[0].Customer)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreIntegrationByIDFiltersOrganizationAndActiveChannel(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	query := `SELECT i.id, i."internalId", i."organizationId", i.name, COALESCE(i.picture, ''), i."providerIdentifier", i.type, i.token, i.disabled, COALESCE(i."refreshToken", ''), COALESCE(i.profile, ''), i."inBetweenSteps", i."refreshNeeded", i."postingTimes", COALESCE(i."additionalSettings", '[]'), COALESCE(c.id, ''), COALESCE(c.name, '') FROM "Integration" i LEFT JOIN "Customer" c ON c.id = i."customerId" AND c."deletedAt" IS NULL WHERE i."organizationId" = $1 AND i.id = $2 AND i."deletedAt" IS NULL LIMIT 1`
	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs("org_1", "integration_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "internalId", "organizationId", "name", "picture", "providerIdentifier", "type", "token", "disabled", "refreshToken", "profile", "inBetweenSteps", "refreshNeeded", "postingTimes", "additionalSettings", "customerId", "customerName",
		}).AddRow("integration_1", "mock-account", "org_1", "Mock Channel", "", ProviderMock, "social", "mock-token", false, "", "mock.profile", false, false, DefaultPostingTimes, "[]", "", ""))

	store := NewPostgresStore(db)

	got, err := store.IntegrationByID(context.Background(), "org_1", "integration_1")
	if err != nil {
		t.Fatalf("integration by id: %v", err)
	}
	if got == nil || got.ID != "integration_1" || got.OrganizationID != "org_1" || got.ProviderIdentifier != ProviderMock {
		t.Fatalf("unexpected integration: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpsertIntegrationUsesPrismaUniqueKey(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "Integration" (id, "internalId", "organizationId", name, picture, "providerIdentifier", type, token, disabled, "refreshToken", profile, "inBetweenSteps", "refreshNeeded", "postingTimes", "rootInternalId", "additionalSettings", "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, false, $9, $10, $11, false, $12, $2, $13, NOW(), NOW()) ON CONFLICT ("organizationId", "internalId") DO UPDATE SET type = EXCLUDED.type, name = EXCLUDED.name, picture = COALESCE(EXCLUDED.picture, "Integration".picture), "providerIdentifier" = EXCLUDED."providerIdentifier", token = EXCLUDED.token, "refreshToken" = EXCLUDED."refreshToken", profile = EXCLUDED.profile, "inBetweenSteps" = EXCLUDED."inBetweenSteps", "refreshNeeded" = false, "additionalSettings" = EXCLUDED."additionalSettings", "deletedAt" = NULL, "updatedAt" = NOW() RETURNING id, "internalId", "organizationId", name, COALESCE(picture, ''), "providerIdentifier", type, token, disabled, COALESCE("refreshToken", ''), COALESCE(profile, ''), "inBetweenSteps", "refreshNeeded", "postingTimes", COALESCE("additionalSettings", '[]'), '', ''`)).
		WithArgs("integration_1", "mock-account", "org_1", "Mock Channel", "", ProviderMock, "social", "mock-token", "", "mock.profile", false, DefaultPostingTimes, "[]").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "internalId", "organizationId", "name", "picture", "providerIdentifier", "type", "token", "disabled", "refreshToken", "profile", "inBetweenSteps", "refreshNeeded", "postingTimes", "additionalSettings", "customerId", "customerName",
		}).AddRow("integration_1", "mock-account", "org_1", "Mock Channel", "", ProviderMock, "social", "mock-token", false, "", "mock.profile", false, false, DefaultPostingTimes, "[]", "", ""))

	store := NewPostgresStore(db)
	store.idGenerator = func() string { return "integration_1" }

	got, err := store.UpsertIntegration(context.Background(), UpsertIntegration{
		OrganizationID:     "org_1",
		InternalID:         "mock-account",
		Name:               "Mock Channel",
		ProviderIdentifier: ProviderMock,
		Type:               "social",
		Token:              "mock-token",
		Profile:            "mock.profile",
		PostingTimes:       DefaultPostingTimes,
		AdditionalSettings: "[]",
	})
	if err != nil {
		t.Fatalf("upsert integration: %v", err)
	}
	if got.ID != "integration_1" || got.InternalID != "mock-account" || got.OrganizationID != "org_1" {
		t.Fatalf("unexpected result: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreIntegrationForOrderChecksOrderVisibility(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	query := `SELECT i.id, i.name, COALESCE(i.picture, ''), i."inBetweenSteps", i."providerIdentifier" FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" JOIN "Orders" o ON o.id = p."submittedForOrderId" JOIN "MessagesGroup" mg ON mg.id = o."messageGroupId" WHERE p."integrationId" = $1 AND o.id = $2 AND (mg."sellerId" = $3 OR mg."buyerId" = $3 OR mg."buyerOrganizationId" = $4) LIMIT 1`
	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs("integration_1", "order_1", "user_1", "org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "picture", "inBetweenSteps", "providerIdentifier"}).
			AddRow("integration_1", "Mock Channel", "/picture.png", false, ProviderMock))

	store := NewPostgresStore(db)
	got, err := store.IntegrationForOrder(context.Background(), "integration_1", "order_1", "user_1", "org_1")
	if err != nil {
		t.Fatalf("integration for order: %v", err)
	}
	if got == nil || got.ID != "integration_1" || got.Picture != "/picture.png" || got.ProviderIdentifier != ProviderMock {
		t.Fatalf("unexpected order integration: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreSaveProviderPageMergesDuplicatePageIntegration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM "Integration" WHERE "organizationId" = $1 AND "internalId" = $2 LIMIT 1`)).
		WithArgs("org_1", "page_1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("existing_1"))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Post" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE "organizationId" = $1 AND "integrationId" = $2 AND "deletedAt" IS NULL`)).
		WithArgs("org_1", "integration_1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Integration" SET "internalId" = $3, "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2`)).
		WithArgs("integration_1", "org_1", "deleted_page_1_suffix").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Integration" SET picture = NULLIF($3, ''), "internalId" = $4, name = $5, "inBetweenSteps" = false, token = $6, profile = $7, disabled = false, "deletedAt" = NULL, "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2`)).
		WithArgs("existing_1", "org_1", "https://cdn.local/page.png", "page_1", "Page One", "page-token", "page.one").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	store := NewPostgresStore(db)
	store.idGenerator = func() string { return "suffix" }
	err = store.SaveProviderPage(context.Background(), "org_1", "integration_1", ProviderPageInformation{
		ID:          "page_1",
		Picture:     "https://cdn.local/page.png",
		Name:        "Page One",
		AccessToken: "page-token",
		Username:    "page.one",
	})
	if err != nil {
		t.Fatalf("save provider page: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreProviderIdentifierReadsActiveIntegration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT "providerIdentifier" FROM "Integration" WHERE id = $2 AND "organizationId" = $1 AND "deletedAt" IS NULL LIMIT 1`)).
		WithArgs("org_1", "integration_1").
		WillReturnRows(sqlmock.NewRows([]string{"providerIdentifier"}).AddRow(ProviderMock))

	store := NewPostgresStore(db)
	got, err := store.ProviderIdentifier(context.Background(), "org_1", "integration_1")
	if err != nil {
		t.Fatalf("provider identifier: %v", err)
	}
	if got != ProviderMock {
		t.Fatalf("unexpected provider identifier: %q", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreMentionsSearchesCachedRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	query := `SELECT name, username, image FROM "Mentions" WHERE platform = $1 AND (LOWER(name) LIKE '%' || LOWER($2) || '%' OR LOWER(username) LIKE '%' || LOWER($2) || '%') ORDER BY name ASC LIMIT 100`
	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs(ProviderMock, "ada").
		WillReturnRows(sqlmock.NewRows([]string{"name", "username", "image"}).
			AddRow("Ada Lovelace", "ada", "/ada.png"))

	store := NewPostgresStore(db)
	got, err := store.Mentions(context.Background(), ProviderMock, "ada")
	if err != nil {
		t.Fatalf("mentions: %v", err)
	}
	if len(got) != 1 || got[0].Name != "Ada Lovelace" || got[0].Username != "ada" {
		t.Fatalf("unexpected mentions: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateProviderSettings(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Integration" SET "additionalSettings" = $3, "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1`)).
		WithArgs("org_1", "integration_1", `[{"name":"setting"}]`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)
	if err := store.UpdateProviderSettings(context.Background(), "org_1", "integration_1", `[{"name":"setting"}]`); err != nil {
		t.Fatalf("update provider settings: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateNameAndURLReturnsID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Integration" SET name = COALESCE(NULLIF($3, ''), name), picture = COALESCE(NULLIF($4, ''), picture), "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1 RETURNING id`)).
		WithArgs("org_1", "integration_1", "New name", "https://cdn.local/pic.png").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("integration_1"))

	store := NewPostgresStore(db)
	got, err := store.UpdateNameAndURL(context.Background(), "org_1", "integration_1", NameAndURLRequest{
		Name:    "New name",
		Picture: "https://cdn.local/pic.png",
	})
	if err != nil {
		t.Fatalf("update name and url: %v", err)
	}
	if got.ID != "integration_1" {
		t.Fatalf("unexpected update result: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreSetPostingTimes(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Integration" SET "postingTimes" = $3, "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1 RETURNING id`)).
		WithArgs("org_1", "integration_1", `[{"time":120},{"time":400}]`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("integration_1"))

	store := NewPostgresStore(db)
	got, err := store.SetPostingTimes(context.Background(), "org_1", "integration_1", []PostingTime{{Time: 120}, {Time: 400}})
	if err != nil {
		t.Fatalf("set posting times: %v", err)
	}
	if got.ID != "integration_1" {
		t.Fatalf("unexpected result: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreSetDisabled(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Integration" SET disabled = $3, "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1`)).
		WithArgs("org_1", "integration_1", true).
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)
	if err := store.SetDisabled(context.Background(), "org_1", "integration_1", true); err != nil {
		t.Fatalf("set disabled: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreDeleteChannelSoftDeletesPostsAndIntegration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	deletePosts := `WITH affected_groups AS (SELECT DISTINCT "group" FROM "Post" WHERE "organizationId" = $1 AND "integrationId" = $2 AND "deletedAt" IS NULL) UPDATE "Post" p SET "deletedAt" = NOW(), "updatedAt" = NOW() FROM affected_groups g WHERE p."organizationId" = $1 AND p."group" = g."group"`
	deleteIntegration := `UPDATE "Integration" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1`
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(deletePosts)).
		WithArgs("org_1", "integration_1").
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(regexp.QuoteMeta(deleteIntegration)).
		WithArgs("org_1", "integration_1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	store := NewPostgresStore(db)
	if err := store.DeleteChannel(context.Background(), "org_1", "integration_1"); err != nil {
		t.Fatalf("delete channel: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStorePlugsByIntegrationMapsRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", "plugFunction", data, "integrationId", activated FROM "Plugs" WHERE "organizationId" = $1 AND "integrationId" = $2`)).
		WithArgs("org_1", "integration_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "plugFunction", "data", "integrationId", "activated"}).
			AddRow("plug_1", "org_1", "autoThread", `[{"name":"count","value":"2"}]`, "integration_1", true))

	store := NewPostgresStore(db)
	got, err := store.PlugsByIntegration(context.Background(), "org_1", "integration_1")
	if err != nil {
		t.Fatalf("plugs by integration: %v", err)
	}
	if len(got) != 1 || got[0].ID != "plug_1" || got[0].PlugFunction != "autoThread" || !got[0].Activated {
		t.Fatalf("unexpected plugs: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCreateOrUpdatePlugUpsertsFields(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	store := NewPostgresStore(db)
	store.idGenerator = func() string { return "plug_1" }

	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "Plugs" (id, "organizationId", "plugFunction", data, "integrationId", activated) VALUES ($1, $2, $3, $4, $5, true) ON CONFLICT ("plugFunction", "integrationId") DO UPDATE SET data = EXCLUDED.data RETURNING activated`)).
		WithArgs("plug_1", "org_1", "autoThread", `[{"name":"count","value":"2"}]`, "integration_1").
		WillReturnRows(sqlmock.NewRows([]string{"activated"}).AddRow(true))

	got, err := store.CreateOrUpdatePlug(context.Background(), "org_1", "integration_1", PlugRequest{
		Function: "autoThread",
		Fields:   []PlugField{{Name: "count", Value: "2"}},
	})
	if err != nil {
		t.Fatalf("create or update plug: %v", err)
	}
	if !got.Activated {
		t.Fatalf("expected activated=true, got %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreSetPlugActivatedReturnsID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Plugs" SET activated = $3 WHERE "organizationId" = $1 AND id = $2 RETURNING id`)).
		WithArgs("org_1", "plug_1", false).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("plug_1"))

	store := NewPostgresStore(db)
	got, err := store.SetPlugActivated(context.Background(), "org_1", "plug_1", false)
	if err != nil {
		t.Fatalf("set plug activated: %v", err)
	}
	if got.ID != "plug_1" {
		t.Fatalf("unexpected activation result: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCustomersListsActiveCustomers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, "orgId", "createdAt", "updatedAt", "deletedAt" FROM "Customer" WHERE "orgId" = $1 AND "deletedAt" IS NULL ORDER BY name ASC`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "orgId", "createdAt", "updatedAt", "deletedAt"}).
			AddRow("customer_1", "Acme", "org_1", createdAt, createdAt, nil))

	store := NewPostgresStore(db)
	got, err := store.Customers(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("customers: %v", err)
	}
	if len(got) != 1 || got[0].ID != "customer_1" || got[0].Name != "Acme" {
		t.Fatalf("unexpected customers: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateIntegrationGroup(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Integration" SET "customerId" = NULLIF($3, ''), "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1 RETURNING id`)).
		WithArgs("org_1", "integration_1", "customer_1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("integration_1"))

	store := NewPostgresStore(db)
	got, err := store.UpdateIntegrationGroup(context.Background(), "org_1", "integration_1", "customer_1")
	if err != nil {
		t.Fatalf("update integration group: %v", err)
	}
	if got.ID != "integration_1" {
		t.Fatalf("unexpected update result: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateCustomerNameCreatesAndAssignsCustomer(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM "Customer" WHERE "orgId" = $1 AND name = $2 AND "deletedAt" IS NULL LIMIT 1`)).
		WithArgs("org_1", "Acme").
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "Customer" (name, "orgId", "createdAt", "updatedAt") VALUES ($1, $2, NOW(), NOW()) RETURNING id`)).
		WithArgs("Acme", "org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("customer_1"))
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "Integration" SET "customerId" = $3, "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1 RETURNING id`)).
		WithArgs("org_1", "integration_1", "customer_1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("integration_1"))
	mock.ExpectCommit()

	store := NewPostgresStore(db)
	got, err := store.UpdateCustomerName(context.Background(), "org_1", "integration_1", "Acme")
	if err != nil {
		t.Fatalf("update customer name: %v", err)
	}
	if got.ID != "integration_1" {
		t.Fatalf("unexpected update result: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}
