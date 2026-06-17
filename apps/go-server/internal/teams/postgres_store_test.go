package teams

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreListScansTeamMembers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT uo.role, u.id, u.email, u."sendSuccessEmails", u."sendFailureEmails", u."sendStreakEmails" FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = $1 ORDER BY uo."createdAt" ASC`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"role", "id", "email", "sendSuccessEmails", "sendFailureEmails", "sendStreakEmails"}).
			AddRow("SUPERADMIN", "user_1", "owner@example.com", true, true, true).
			AddRow("USER", "user_2", "member@example.com", false, true, false))

	store := NewPostgresStore(db)
	got, err := store.List(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got.Users) != 2 || got.Users[0].User.Email != "owner@example.com" || got.Users[1].Role != "USER" {
		t.Fatalf("unexpected team response: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreMembershipAndDelete(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "userId", "organizationId", disabled, role, "createdAt", "updatedAt" FROM "UserOrganization" WHERE "organizationId" = $1 AND "userId" = $2 LIMIT 1`)).
		WithArgs("org_1", "user_2").
		WillReturnRows(userOrganizationRows().AddRow("membership_1", "user_2", "org_1", false, "USER", now, now))
	mock.ExpectQuery(regexp.QuoteMeta(`DELETE FROM "UserOrganization" WHERE "userId" = $1 AND "organizationId" = $2 RETURNING id, "userId", "organizationId", disabled, role, "createdAt", "updatedAt"`)).
		WithArgs("user_2", "org_1").
		WillReturnRows(userOrganizationRows().AddRow("membership_1", "user_2", "org_1", false, "USER", now, now))

	store := NewPostgresStore(db)
	membership, err := store.Membership(context.Background(), "org_1", "user_2")
	if err != nil {
		t.Fatalf("membership: %v", err)
	}
	if membership == nil || membership.Role != "USER" {
		t.Fatalf("unexpected membership: %#v", membership)
	}
	deleted, err := store.DeleteMember(context.Background(), "org_1", "user_2")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if deleted.ID != "membership_1" || deleted.UserID != "user_2" {
		t.Fatalf("unexpected deleted membership: %#v", deleted)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func userOrganizationRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "userId", "organizationId", "disabled", "role", "createdAt", "updatedAt"})
}
