package oauthapps

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreGetByOrgIDScansAppWithPicture(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	description := "Developer app"
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT app.id, app."organizationId", app.name, app.description, app."pictureId", app."redirectUrl", app."clientId", app."clientSecret", app."createdAt", app."updatedAt", app."deletedAt", m.id, m.path FROM "OAuthApp" app LEFT JOIN "Media" m ON m.id = app."pictureId" WHERE app."organizationId" = $1 AND app."deletedAt" IS NULL LIMIT 1`)).
		WithArgs("org_1").
		WillReturnRows(appRows().AddRow("oauth_app_1", "org_1", "My App", description, "media_1", "https://example.com/callback", "pca_client", "encrypted", now, now, nil, "media_1", "/uploads/app.png"))

	store := NewPostgresStore(db)
	got, err := store.GetByOrgID(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got == nil || got.ID != "oauth_app_1" || got.Picture == nil || got.Picture.Path != "/uploads/app.png" {
		t.Fatalf("unexpected app: %#v", got)
	}
	if got.Description == nil || *got.Description != description {
		t.Fatalf("unexpected description: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreGetByClientIDScansApp(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT app.id, app."organizationId", app.name, app.description, app."pictureId", app."redirectUrl", app."clientId", app."clientSecret", app."createdAt", app."updatedAt", app."deletedAt", m.id, m.path FROM "OAuthApp" app LEFT JOIN "Media" m ON m.id = app."pictureId" WHERE app."clientId" = $1 AND app."deletedAt" IS NULL LIMIT 1`)).
		WithArgs("pca_client").
		WillReturnRows(appRows().AddRow("oauth_app_1", "org_1", "My App", nil, nil, "https://example.com/callback", "pca_client", "encrypted", now, now, nil, nil, nil))

	store := NewPostgresStore(db)
	got, err := store.GetByClientID(context.Background(), "pca_client")
	if err != nil {
		t.Fatalf("get by client id: %v", err)
	}
	if got == nil || got.ID != "oauth_app_1" || got.ClientID != "pca_client" {
		t.Fatalf("unexpected app: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreCreateInsertsApp(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	description := "Developer app"
	const query = `WITH inserted AS (
  INSERT INTO "OAuthApp" (id, "organizationId", name, description, "pictureId", "redirectUrl", "clientId", "clientSecret", "createdAt", "updatedAt")
  VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW(), NOW())
  RETURNING id, "organizationId", name, description, "pictureId", "redirectUrl", "clientId", "clientSecret", "createdAt", "updatedAt", "deletedAt"
)
SELECT app.id, app."organizationId", app.name, app.description, app."pictureId", app."redirectUrl", app."clientId", app."clientSecret", app."createdAt", app."updatedAt", app."deletedAt", m.id, m.path FROM inserted app LEFT JOIN "Media" m ON m.id = app."pictureId"`
	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs("oauth_app_1", "org_1", "My App", description, nil, "https://example.com/callback", "pca_client", "encrypted").
		WillReturnRows(appRows().AddRow("oauth_app_1", "org_1", "My App", description, nil, "https://example.com/callback", "pca_client", "encrypted", now, now, nil, nil, nil))

	store := NewPostgresStore(db)
	got, err := store.Create(context.Background(), "org_1", CreateRecord{
		ID:                    "oauth_app_1",
		Name:                  "My App",
		Description:           &description,
		RedirectURL:           "https://example.com/callback",
		ClientID:              "pca_client",
		EncryptedClientSecret: "encrypted",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.ID != "oauth_app_1" || got.ClientID != "pca_client" || got.EncryptedClientSecret != "encrypted" {
		t.Fatalf("unexpected app: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreUpdateUsesPartialFieldFlags(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	description := ""
	redirectURL := "https://example.com/new"
	const query = `WITH updated AS (
  UPDATE "OAuthApp"
  SET name = COALESCE($2, name),
      description = CASE WHEN $3 THEN $4 ELSE description END,
      "pictureId" = CASE WHEN $5 THEN $6 ELSE "pictureId" END,
      "redirectUrl" = COALESCE($7, "redirectUrl"),
      "updatedAt" = NOW()
  WHERE "organizationId" = $1 AND "deletedAt" IS NULL
  RETURNING id, "organizationId", name, description, "pictureId", "redirectUrl", "clientId", "clientSecret", "createdAt", "updatedAt", "deletedAt"
)
SELECT app.id, app."organizationId", app.name, app.description, app."pictureId", app."redirectUrl", app."clientId", app."clientSecret", app."createdAt", app."updatedAt", app."deletedAt", m.id, m.path FROM updated app LEFT JOIN "Media" m ON m.id = app."pictureId"`
	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs("org_1", nil, true, description, false, nil, redirectURL).
		WillReturnRows(appRows().AddRow("oauth_app_1", "org_1", "My App", description, nil, redirectURL, "pca_client", "encrypted", now, now, nil, nil, nil))

	store := NewPostgresStore(db)
	got, err := store.Update(context.Background(), "org_1", UpdateRecord{
		Description:    &description,
		RedirectURL:    &redirectURL,
		HasDescription: true,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if got == nil || got.RedirectURL != redirectURL {
		t.Fatalf("unexpected update result: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreDeleteRotateAndRevoke(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "OAuthAuthorization" SET "revokedAt" = NOW(), "updatedAt" = NOW() WHERE "oauthAppId" = $1 AND "revokedAt" IS NULL`)).
		WithArgs("oauth_app_1").
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "OAuthApp" SET "clientSecret" = $2, "updatedAt" = NOW() WHERE "organizationId" = $1 AND "deletedAt" IS NULL`)).
		WithArgs("org_1", "encrypted_new").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "OAuthApp" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE "organizationId" = $1 AND "deletedAt" IS NULL`)).
		WithArgs("org_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	store := NewPostgresStore(db)
	if err := store.RevokeAllForApp(context.Background(), "oauth_app_1"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if err := store.RotateSecret(context.Background(), "org_1", "encrypted_new"); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if err := store.Delete(context.Background(), "org_1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreAuthorizationCodeLifecycle(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	expiresAt := now.Add(10 * time.Minute)
	const upsertQuery = `INSERT INTO "OAuthAuthorization" (id, "oauthAppId", "userId", "organizationId", "authorizationCode", "codeExpiresAt", "createdAt", "updatedAt")
VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
ON CONFLICT ("oauthAppId", "userId", "organizationId")
DO UPDATE SET "authorizationCode" = EXCLUDED."authorizationCode", "codeExpiresAt" = EXCLUDED."codeExpiresAt", "accessToken" = NULL, "revokedAt" = NULL, "updatedAt" = NOW()`
	mock.ExpectExec(regexp.QuoteMeta(upsertQuery)).
		WithArgs("authorization_1", "oauth_app_1", "user_1", "org_1", "encrypted_code", expiresAt).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "oauthAppId", "userId", "organizationId", "accessToken", "authorizationCode", "codeExpiresAt", "revokedAt", "createdAt", "updatedAt" FROM "OAuthAuthorization" WHERE "authorizationCode" = $1 AND "revokedAt" IS NULL LIMIT 1`)).
		WithArgs("encrypted_code").
		WillReturnRows(authorizationRows().AddRow("authorization_1", "oauth_app_1", "user_1", "org_1", nil, "encrypted_code", expiresAt, nil, now, now))
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE "OAuthAuthorization" a SET "accessToken" = $2, "authorizationCode" = NULL, "codeExpiresAt" = NULL, "updatedAt" = NOW() FROM "Organization" o WHERE a.id = $1 AND o.id = a."organizationId" RETURNING a."organizationId", o."paymentId"`)).
		WithArgs("authorization_1", "encrypted_token").
		WillReturnRows(sqlmock.NewRows([]string{"organizationId", "paymentId"}).AddRow("org_1", "cus_123"))

	store := NewPostgresStore(db)
	err = store.CreateAuthorization(context.Background(), AuthorizationRecord{
		ID:             "authorization_1",
		OAuthAppID:     "oauth_app_1",
		UserID:         "user_1",
		OrganizationID: "org_1",
		EncryptedCode:  "encrypted_code",
		CodeExpiresAt:  expiresAt,
	})
	if err != nil {
		t.Fatalf("create authorization: %v", err)
	}
	authorization, err := store.FindByCode(context.Background(), "encrypted_code")
	if err != nil {
		t.Fatalf("find by code: %v", err)
	}
	if authorization == nil || authorization.ID != "authorization_1" || authorization.CodeExpiresAt == nil {
		t.Fatalf("unexpected authorization: %#v", authorization)
	}
	exchanged, err := store.ExchangeCodeForToken(context.Background(), "authorization_1", "encrypted_token")
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if exchanged.OrganizationID != "org_1" || exchanged.PaymentID == nil || *exchanged.PaymentID != "cus_123" {
		t.Fatalf("unexpected exchange record: %#v", exchanged)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func appRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "organizationId", "name", "description", "pictureId", "redirectUrl", "clientId", "clientSecret", "createdAt", "updatedAt", "deletedAt", "mediaId", "path"})
}

func authorizationRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "oauthAppId", "userId", "organizationId", "accessToken", "authorizationCode", "codeExpiresAt", "revokedAt", "createdAt", "updatedAt"})
}
