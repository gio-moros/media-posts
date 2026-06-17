package account

import (
	"context"
	"database/sql/driver"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
)

func TestPostgresStoreFindLocalUserByEmailMapsPrismaUserFields(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	hash, err := authcompat.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, password, "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE email = $1 AND "providerName" = $2 LIMIT 1`)).
		WithArgs("user@example.com", ProviderLocal).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"email",
			"password",
			"providerName",
			"activated",
			"isSuperAdmin",
			"name",
			"lastName",
			"timezone",
		}).AddRow("user_1", "user@example.com", hash, ProviderLocal, true, false, "Ada", "Lovelace", 0))

	store := NewPostgresStore(db, "postiz-secret")
	user, err := store.FindLocalUserByEmail(context.Background(), "user@example.com")
	if err != nil {
		t.Fatalf("find user: %v", err)
	}
	if user == nil {
		t.Fatal("expected user")
	}
	if user.ID != "user_1" || user.Email != "user@example.com" || user.PasswordHash != hash {
		t.Fatalf("unexpected user mapping: %#v", user)
	}
	if user.Name != "Ada" || user.LastName != "Lovelace" {
		t.Fatalf("unexpected user names: %#v", user)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCreateLocalOrganizationAndUserMatchesPrismaSchema(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "Organization" (id, name, "apiKey", "allowTrial", "isTrailing", "createdAt", "updatedAt") VALUES ($1, $2, $3, true, true, NOW(), NOW())`)).
		WithArgs("org_1", "Acme", anyString{}).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "User" (id, email, password, "providerName", "providerId", timezone, ip, agent, activated, "createdAt", "updatedAt", "lastReadNotifications", "lastOnline") VALUES ($1, $2, $3, $4, '', 0, $5, $6, $7, NOW(), NOW(), NOW(), NOW())`)).
		WithArgs("user_1", "user@example.com", anyString{}, ProviderLocal, "127.0.0.1", "test-agent", true).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "UserOrganization" (id, "userId", "organizationId", role, "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, NOW(), NOW())`)).
		WithArgs("user_org_1", "user_1", "org_1", "SUPERADMIN").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	store := NewPostgresStore(db, "postiz-secret")
	generatedIDs := 0
	store.idGenerator = func() string {
		switch generatedIDs {
		case 0:
			generatedIDs++
			return "org_1"
		case 1:
			generatedIDs++
			return "user_1"
		default:
			generatedIDs++
			return "user_org_1"
		}
	}
	store.randomString = func(length int) (string, error) {
		if length != 20 {
			t.Fatalf("expected api key random string length 20, got %d", length)
		}
		return "ABCDEFGHIJKLMNOPQRST", nil
	}

	created, err := store.CreateLocalOrganizationAndUser(context.Background(), CreateLocalOrgUser{
		Email:     "user@example.com",
		Password:  "password123",
		Company:   "Acme",
		Activated: true,
		IPAddress: "127.0.0.1",
		UserAgent: "test-agent",
	})
	if err != nil {
		t.Fatalf("create org and user: %v", err)
	}
	if created.OrganizationID != "org_1" {
		t.Fatalf("expected org_1, got %q", created.OrganizationID)
	}
	if created.User.ID != "user_1" {
		t.Fatalf("expected user_1, got %q", created.User.ID)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreFindProviderUserByProviderIDMapsPrismaUserFields(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", "providerId", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE "providerId" = $1 AND "providerName" = $2 LIMIT 1`)).
		WithArgs("generic_1", ProviderGeneric).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"email",
			"password",
			"providerName",
			"providerId",
			"activated",
			"isSuperAdmin",
			"name",
			"lastName",
			"timezone",
		}).AddRow("user_1", "user@example.com", "", ProviderGeneric, "generic_1", true, false, "Ada", "Lovelace", 0))

	store := NewPostgresStore(db, "postiz-secret")
	user, err := store.FindProviderUserByProviderID(context.Background(), "generic_1", ProviderGeneric)
	if err != nil {
		t.Fatalf("find provider user: %v", err)
	}
	if user == nil {
		t.Fatal("expected user")
	}
	if user.ID != "user_1" || user.Email != "user@example.com" || user.ProviderName != ProviderGeneric || user.ProviderID != "generic_1" {
		t.Fatalf("unexpected user mapping: %#v", user)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCreateProviderOrganizationAndUserMatchesPrismaSchema(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "Organization" (id, name, "apiKey", "allowTrial", "isTrailing", "createdAt", "updatedAt") VALUES ($1, $2, $3, true, true, NOW(), NOW())`)).
		WithArgs("org_1", "Acme", anyString{}).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "User" (id, email, password, "providerName", "providerId", timezone, ip, agent, activated, "createdAt", "updatedAt", "lastReadNotifications", "lastOnline") VALUES ($1, $2, '', $3, $4, 0, $5, $6, true, NOW(), NOW(), NOW(), NOW())`)).
		WithArgs("user_1", "user@example.com", ProviderGeneric, "generic_1", "127.0.0.1", "test-agent").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "UserOrganization" (id, "userId", "organizationId", role, "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, NOW(), NOW())`)).
		WithArgs("user_org_1", "user_1", "org_1", "SUPERADMIN").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	store := NewPostgresStore(db, "postiz-secret")
	generatedIDs := 0
	store.idGenerator = func() string {
		switch generatedIDs {
		case 0:
			generatedIDs++
			return "org_1"
		case 1:
			generatedIDs++
			return "user_1"
		default:
			generatedIDs++
			return "user_org_1"
		}
	}
	store.randomString = func(length int) (string, error) {
		if length != 20 {
			t.Fatalf("expected api key random string length 20, got %d", length)
		}
		return "ABCDEFGHIJKLMNOPQRST", nil
	}

	created, err := store.CreateProviderOrganizationAndUser(context.Background(), CreateProviderOrgUser{
		Email:      "user@example.com",
		Provider:   ProviderGeneric,
		ProviderID: "generic_1",
		Company:    "Acme",
		IPAddress:  "127.0.0.1",
		UserAgent:  "test-agent",
	})
	if err != nil {
		t.Fatalf("create provider org and user: %v", err)
	}
	if created.OrganizationID != "org_1" {
		t.Fatalf("expected org_1, got %q", created.OrganizationID)
	}
	if created.User.ProviderName != ProviderGeneric || created.User.ProviderID != "generic_1" || !created.User.Activated {
		t.Fatalf("unexpected created user: %#v", created.User)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUserByIDMapsActivatedUser(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", ProviderLocal, true, true, "Ada", "Lovelace", 0))

	store := NewPostgresStore(db, "postiz-secret")
	user, err := store.UserByID(context.Background(), "user_1")
	if err != nil {
		t.Fatalf("user by id: %v", err)
	}
	if user == nil {
		t.Fatal("expected user")
	}
	if user.ID != "user_1" || !user.IsSuperAdmin || !user.Activated {
		t.Fatalf("unexpected user mapping: %#v", user)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreActivateUserMarksUserActivated(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "User" SET activated = true, "updatedAt" = NOW() WHERE id = $1`)).
		WithArgs("user_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db, "postiz-secret")
	if err := store.ActivateUser(context.Background(), "user_1"); err != nil {
		t.Fatalf("activate user: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateLocalUserPasswordHashesPassword(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "User" SET password = $1, "updatedAt" = NOW() WHERE id = $2 AND "providerName" = $3`)).
		WithArgs(anyString{}, "user_1", ProviderLocal).
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db, "postiz-secret")
	ok, err := store.UpdateLocalUserPassword(context.Background(), "user_1", "new-password")
	if err != nil {
		t.Fatalf("update local password: %v", err)
	}
	if !ok {
		t.Fatal("expected password update to affect a row")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreOrganizationsByUserIDMapsMembershipAndSubscription(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).
			AddRow("org_1", "Acme", "api", true, true, "SUPERADMIN", false, "user_1", "ULTIMATE", 100, true).
			AddRow("org_2", "Other", "", false, false, "USER", true, "user_1", "", 0, false))

	store := NewPostgresStore(db, "postiz-secret")
	orgs, err := store.OrganizationsByUserID(context.Background(), "user_1")
	if err != nil {
		t.Fatalf("organizations by user id: %v", err)
	}
	if len(orgs) != 2 {
		t.Fatalf("expected 2 orgs, got %d", len(orgs))
	}
	if orgs[0].ID != "org_1" || orgs[0].Users[0].Role != "SUPERADMIN" || orgs[0].Subscription == nil {
		t.Fatalf("unexpected first org mapping: %#v", orgs[0])
	}
	if orgs[0].Subscription.SubscriptionTier != "ULTIMATE" || orgs[0].Subscription.TotalChannels != 100 || !orgs[0].Subscription.IsLifetime {
		t.Fatalf("unexpected subscription mapping: %#v", orgs[0].Subscription)
	}
	if !orgs[1].Users[0].Disabled || orgs[1].Subscription != nil {
		t.Fatalf("unexpected second org mapping: %#v", orgs[1])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreOrganizationByAPIKeyMapsPublicOrganization(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE o."apiKey" = $1 LIMIT 1`)).
		WithArgs("api_key").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api_key", true, true, "TEAM", 30, false))

	store := NewPostgresStore(db, "postiz-secret")
	org, err := store.OrganizationByAPIKey(context.Background(), "api_key")
	if err != nil {
		t.Fatalf("organization by api key: %v", err)
	}
	if org == nil || org.ID != "org_1" || org.Subscription == nil || org.Users[0].Role != "SUPERADMIN" {
		t.Fatalf("unexpected org mapping: %#v", org)
	}
	if org.Subscription.SubscriptionTier != "TEAM" || org.Subscription.TotalChannels != 30 {
		t.Fatalf("unexpected subscription mapping: %#v", org.Subscription)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreOrganizationByOAuthTokenEncryptsTokenBeforeLookup(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	encrypted, err := authcompat.FixedEncryption("pos_token", "postiz-secret")
	if err != nil {
		t.Fatalf("encrypt token: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "OAuthAuthorization" a JOIN "Organization" o ON o.id = a."organizationId" LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE a."accessToken" = $1 AND a."revokedAt" IS NULL LIMIT 1`)).
		WithArgs(encrypted).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api_key", false, true, "", 0, false))

	store := NewPostgresStore(db, "postiz-secret")
	org, err := store.OrganizationByOAuthToken(context.Background(), "pos_token")
	if err != nil {
		t.Fatalf("organization by oauth token: %v", err)
	}
	if org == nil || org.ID != "org_1" || org.Subscription != nil {
		t.Fatalf("unexpected org mapping: %#v", org)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateOrganizationAPIKeyUsesLegacyEncryption(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Organization" SET "apiKey" = $1, "updatedAt" = NOW() WHERE id = $2`)).
		WithArgs(anyString{}, "org_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db, "postiz-secret")
	store.randomString = func(length int) (string, error) {
		if length != 20 {
			t.Fatalf("expected random string length 20, got %d", length)
		}
		return "ABCDEFGHIJKLMNOPQRST", nil
	}

	apiKey, err := store.UpdateOrganizationAPIKey(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("update api key: %v", err)
	}
	decrypted, err := authcompat.FixedDecryption(apiKey, "postiz-secret")
	if err != nil {
		t.Fatalf("decrypt api key: %v", err)
	}
	if decrypted != "ABCDEFGHIJKLMNOPQRST" {
		t.Fatalf("expected decrypted api key fixture, got %q", decrypted)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

type anyString struct{}

func (anyString) Match(value driver.Value) bool {
	_, ok := value.(string)
	return ok
}
