package approvedapps

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreListMapsOAuthAppPicture(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT a.id, a."oauthAppId", a."userId", a."organizationId", a."accessToken", a."authorizationCode", a."codeExpiresAt", a."revokedAt", a."createdAt", a."updatedAt", app.id, app."organizationId", app.name, app.description, app."pictureId", app."redirectUrl", app."clientId", app."clientSecret", app."createdAt", app."updatedAt", app."deletedAt", m.id, m.path FROM "OAuthAuthorization" a JOIN "OAuthApp" app ON app.id = a."oauthAppId" LEFT JOIN "Media" m ON m.id = app."pictureId" WHERE a."userId" = $1 AND a."revokedAt" IS NULL AND a."accessToken" IS NOT NULL ORDER BY a."createdAt" DESC`)).
		WithArgs("user_1").
		WillReturnRows(approvedAppRows().AddRow("auth_1", "app_1", "user_1", "org_1", "token", nil, nil, nil, now, now, "app_1", "org_2", "Client App", "Description", "media_1", "https://client.local/callback", "client-id", "client-secret", now, now, nil, "media_1", "https://cdn.local/app.png"))

	store := NewPostgresStore(db)
	got, err := store.List(context.Background(), "user_1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 1 || got[0].OAuthApp.Name != "Client App" || got[0].OAuthApp.Picture == nil || got[0].OAuthApp.Picture.Path == "" {
		t.Fatalf("unexpected authorizations: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreRevokeMarksAuthorizationRevoked(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "OAuthAuthorization" SET "revokedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "userId" = $2`)).
		WithArgs("auth_1", "user_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)
	if err := store.Revoke(context.Background(), "user_1", "auth_1"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func approvedAppRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "oauthAppId", "userId", "organizationId", "accessToken", "authorizationCode", "codeExpiresAt", "revokedAt", "createdAt", "updatedAt",
		"appId", "appOrganizationId", "name", "description", "pictureId", "redirectUrl", "clientId", "clientSecret", "appCreatedAt", "appUpdatedAt", "appDeletedAt", "mediaId", "path",
	})
}
