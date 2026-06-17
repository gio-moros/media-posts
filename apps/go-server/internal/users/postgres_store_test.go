package users

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStorePersonalMapsPicture(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT u.id, u.name, u.bio, m.id, m.path FROM "User" u LEFT JOIN "Media" m ON m.id = u."pictureId" WHERE u.id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "bio", "mediaId", "path"}).
			AddRow("user_1", "Ada", "Computing pioneer", "media_1", "https://cdn.local/avatar.png"))

	store := NewPostgresStore(db, "")
	got, err := store.Personal(context.Background(), "user_1")
	if err != nil {
		t.Fatalf("personal: %v", err)
	}
	if got.ID != "user_1" || got.Picture == nil || got.Picture.ID != "media_1" || got.Name == nil || *got.Name != "Ada" {
		t.Fatalf("unexpected personal row: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdatePersonalWritesProfileFields(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "User" SET name = $2, bio = $3, "pictureId" = NULLIF($4, ''), "updatedAt" = NOW() WHERE id = $1`)).
		WithArgs("user_1", "Ada Lovelace", "Computing pioneer", "media_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db, "")
	err = store.UpdatePersonal(context.Background(), "user_1", PersonalRequest{
		Fullname:  "Ada Lovelace",
		Bio:       "Computing pioneer",
		PictureID: "media_1",
	})
	if err != nil {
		t.Fatalf("update personal: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreEmailNotificationsReadsPreferences(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT "sendSuccessEmails", "sendFailureEmails", "sendStreakEmails" FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{"sendSuccessEmails", "sendFailureEmails", "sendStreakEmails"}).AddRow(true, false, true))

	store := NewPostgresStore(db, "")
	got, err := store.EmailNotifications(context.Background(), "user_1")
	if err != nil {
		t.Fatalf("email notifications: %v", err)
	}
	if !got.SendSuccessEmails || got.SendFailureEmails || !got.SendStreakEmails {
		t.Fatalf("unexpected preferences: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateEmailNotificationsWritesPreferences(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "User" SET "sendSuccessEmails" = $2, "sendFailureEmails" = $3, "sendStreakEmails" = $4, "updatedAt" = NOW() WHERE id = $1`)).
		WithArgs("user_1", true, false, true).
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db, "")
	err = store.UpdateEmailNotifications(context.Background(), "user_1", EmailNotifications{
		SendSuccessEmails: true,
		SendFailureEmails: false,
		SendStreakEmails:  true,
	})
	if err != nil {
		t.Fatalf("update email notifications: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreOrganizationsMapsMembershipRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(sub."subscriptionTier"::text, ''), COALESCE(sub."totalChannels", 0), COALESCE(sub."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" sub ON sub."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime"}).
			AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "PRO", 10, false))

	store := NewPostgresStore(db, "")
	got, err := store.Organizations(context.Background(), "user_1")
	if err != nil {
		t.Fatalf("organizations: %v", err)
	}
	if len(got) != 1 || got[0].ID != "org_1" || got[0].Subscription == nil || got[0].Users[0].Role != "ADMIN" {
		t.Fatalf("unexpected organizations: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreImpersonateUsersMapsMembershipRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	query := `SELECT uo.id, o.id, u.id, u.name, u.email FROM "UserOrganization" uo JOIN "Organization" o ON o.id = uo."organizationId" JOIN "User" u ON u.id = uo."userId" WHERE POSITION($1 IN uo."organizationId") > 0 OR POSITION($1 IN COALESCE(u.name, '')) > 0 OR POSITION($1 IN u.email) > 0 OR POSITION($1 IN u.id) > 0`
	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs("ada").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "userId", "name", "email"}).
			AddRow("membership_1", "org_1", "user_1", "Ada", "user@example.com"))

	store := NewPostgresStore(db, "")
	got, err := store.ImpersonateUsers(context.Background(), "ada")
	if err != nil {
		t.Fatalf("impersonate users: %v", err)
	}
	if len(got) != 1 || got[0].ID != "membership_1" || got[0].Organization.ID != "org_1" || got[0].User.Name == nil || *got[0].User.Name != "Ada" || got[0].User.Email != "user@example.com" {
		t.Fatalf("unexpected impersonate rows: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreRotateAPIKeyUsesLegacyEncryption(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	store := NewPostgresStore(db, "postiz-secret")
	store.randomString = func(length int) (string, error) {
		if length != 20 {
			t.Fatalf("expected random string length 20, got %d", length)
		}
		return "ABCDEFGHIJKLMNOPQRST", nil
	}

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Organization" SET "apiKey" = $1, "updatedAt" = NOW() WHERE id = $2`)).
		WithArgs(sqlmock.AnyArg(), "org_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	got, err := store.RotateAPIKey(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("rotate api key: %v", err)
	}
	if got.APIKey == "" || got.APIKey == "ABCDEFGHIJKLMNOPQRST" {
		t.Fatalf("expected encrypted api key, got %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreAddUserToOrgCreatesMembershipAndMarksInviteUsed(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	store := NewPostgresStore(db, "")
	store.idGenerator = func() string { return "membership_1" }

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT EXISTS(SELECT 1 FROM "User" WHERE "inviteId" = $1)`)).
		WithArgs("invite_1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT s."subscriptionTier"::text FROM "Organization" o LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE o.id = $1 LIMIT 1`)).
		WithArgs("org_2").
		WillReturnRows(sqlmock.NewRows([]string{"subscriptionTier"}).AddRow("PRO"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "UserOrganization" (id, "userId", "organizationId", role, "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, NOW(), NOW())`)).
		WithArgs("membership_1", "user_1", "org_2", "USER").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "User" SET "inviteId" = $2, "updatedAt" = NOW() WHERE id = $1`)).
		WithArgs("user_1", "invite_1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	got, err := store.AddUserToOrg(context.Background(), "user_1", JoinOrganizationRequest{
		InviteID:             "invite_1",
		OrganizationID:       "org_2",
		Role:                 "USER",
		EnforceStandardLimit: true,
	})
	if err != nil {
		t.Fatalf("add user to org: %v", err)
	}
	if got == nil || *got != "org_2" {
		t.Fatalf("unexpected organization id: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreAddUserToOrgReturnsNilWhenInviteAlreadyUsed(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT EXISTS(SELECT 1 FROM "User" WHERE "inviteId" = $1)`)).
		WithArgs("invite_1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	store := NewPostgresStore(db, "")
	got, err := store.AddUserToOrg(context.Background(), "user_1", JoinOrganizationRequest{
		InviteID:       "invite_1",
		OrganizationID: "org_2",
		Role:           "USER",
	})
	if err != nil {
		t.Fatalf("add user to org: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil reused invite id, got %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreAddUserToOrgReturnsNilForStandardTierWhenStripeEnforced(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT EXISTS(SELECT 1 FROM "User" WHERE "inviteId" = $1)`)).
		WithArgs("invite_1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT s."subscriptionTier"::text FROM "Organization" o LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE o.id = $1 LIMIT 1`)).
		WithArgs("org_2").
		WillReturnRows(sqlmock.NewRows([]string{"subscriptionTier"}).AddRow("STANDARD"))

	store := NewPostgresStore(db, "")
	got, err := store.AddUserToOrg(context.Background(), "user_1", JoinOrganizationRequest{
		InviteID:             "invite_1",
		OrganizationID:       "org_2",
		Role:                 "USER",
		EnforceStandardLimit: true,
	})
	if err != nil {
		t.Fatalf("add user to org: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil standard-tier id, got %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}
