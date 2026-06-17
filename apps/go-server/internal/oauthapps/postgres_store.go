package oauthapps

import (
	"context"
	"database/sql"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) GetByOrgID(ctx context.Context, orgID string) (*App, error) {
	const query = `SELECT app.id, app."organizationId", app.name, app.description, app."pictureId", app."redirectUrl", app."clientId", app."clientSecret", app."createdAt", app."updatedAt", app."deletedAt", m.id, m.path FROM "OAuthApp" app LEFT JOIN "Media" m ON m.id = app."pictureId" WHERE app."organizationId" = $1 AND app."deletedAt" IS NULL LIMIT 1`

	app, err := scanApp(s.db.QueryRowContext(ctx, query, orgID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &app, nil
}

func (s *PostgresStore) GetByClientID(ctx context.Context, clientID string) (*App, error) {
	const query = `SELECT app.id, app."organizationId", app.name, app.description, app."pictureId", app."redirectUrl", app."clientId", app."clientSecret", app."createdAt", app."updatedAt", app."deletedAt", m.id, m.path FROM "OAuthApp" app LEFT JOIN "Media" m ON m.id = app."pictureId" WHERE app."clientId" = $1 AND app."deletedAt" IS NULL LIMIT 1`

	app, err := scanApp(s.db.QueryRowContext(ctx, query, clientID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &app, nil
}

func (s *PostgresStore) Create(ctx context.Context, orgID string, req CreateRecord) (App, error) {
	const query = `WITH inserted AS (
  INSERT INTO "OAuthApp" (id, "organizationId", name, description, "pictureId", "redirectUrl", "clientId", "clientSecret", "createdAt", "updatedAt")
  VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW(), NOW())
  RETURNING id, "organizationId", name, description, "pictureId", "redirectUrl", "clientId", "clientSecret", "createdAt", "updatedAt", "deletedAt"
)
SELECT app.id, app."organizationId", app.name, app.description, app."pictureId", app."redirectUrl", app."clientId", app."clientSecret", app."createdAt", app."updatedAt", app."deletedAt", m.id, m.path FROM inserted app LEFT JOIN "Media" m ON m.id = app."pictureId"`

	return scanApp(s.db.QueryRowContext(ctx, query, req.ID, orgID, req.Name, nullableString(req.Description), nullableString(req.PictureID), req.RedirectURL, req.ClientID, req.EncryptedClientSecret))
}

func (s *PostgresStore) Update(ctx context.Context, orgID string, req UpdateRecord) (*App, error) {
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

	app, err := scanApp(s.db.QueryRowContext(
		ctx,
		query,
		orgID,
		nullableString(req.Name),
		req.HasDescription,
		nullableString(req.Description),
		req.HasPictureID,
		nullableString(req.PictureID),
		nullableString(req.RedirectURL),
	))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &app, nil
}

func (s *PostgresStore) Delete(ctx context.Context, orgID string) error {
	const query = `UPDATE "OAuthApp" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE "organizationId" = $1 AND "deletedAt" IS NULL`

	_, err := s.db.ExecContext(ctx, query, orgID)
	return err
}

func (s *PostgresStore) RotateSecret(ctx context.Context, orgID string, encryptedSecret string) error {
	const query = `UPDATE "OAuthApp" SET "clientSecret" = $2, "updatedAt" = NOW() WHERE "organizationId" = $1 AND "deletedAt" IS NULL`

	_, err := s.db.ExecContext(ctx, query, orgID, encryptedSecret)
	return err
}

func (s *PostgresStore) RevokeAllForApp(ctx context.Context, appID string) error {
	const query = `UPDATE "OAuthAuthorization" SET "revokedAt" = NOW(), "updatedAt" = NOW() WHERE "oauthAppId" = $1 AND "revokedAt" IS NULL`

	_, err := s.db.ExecContext(ctx, query, appID)
	return err
}

func (s *PostgresStore) CreateAuthorization(ctx context.Context, req AuthorizationRecord) error {
	const query = `INSERT INTO "OAuthAuthorization" (id, "oauthAppId", "userId", "organizationId", "authorizationCode", "codeExpiresAt", "createdAt", "updatedAt")
VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
ON CONFLICT ("oauthAppId", "userId", "organizationId")
DO UPDATE SET "authorizationCode" = EXCLUDED."authorizationCode", "codeExpiresAt" = EXCLUDED."codeExpiresAt", "accessToken" = NULL, "revokedAt" = NULL, "updatedAt" = NOW()`

	_, err := s.db.ExecContext(ctx, query, req.ID, req.OAuthAppID, req.UserID, req.OrganizationID, req.EncryptedCode, req.CodeExpiresAt)
	return err
}

func (s *PostgresStore) FindByCode(ctx context.Context, encryptedCode string) (*Authorization, error) {
	const query = `SELECT id, "oauthAppId", "userId", "organizationId", "accessToken", "authorizationCode", "codeExpiresAt", "revokedAt", "createdAt", "updatedAt" FROM "OAuthAuthorization" WHERE "authorizationCode" = $1 AND "revokedAt" IS NULL LIMIT 1`

	row, err := scanAuthorization(s.db.QueryRowContext(ctx, query, encryptedCode))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *PostgresStore) ExchangeCodeForToken(ctx context.Context, authorizationID string, encryptedToken string) (TokenExchangeRecord, error) {
	const query = `UPDATE "OAuthAuthorization" a SET "accessToken" = $2, "authorizationCode" = NULL, "codeExpiresAt" = NULL, "updatedAt" = NOW() FROM "Organization" o WHERE a.id = $1 AND o.id = a."organizationId" RETURNING a."organizationId", o."paymentId"`

	var record TokenExchangeRecord
	var paymentID sql.NullString
	if err := s.db.QueryRowContext(ctx, query, authorizationID, encryptedToken).Scan(&record.OrganizationID, &paymentID); err != nil {
		return TokenExchangeRecord{}, err
	}
	if paymentID.Valid {
		record.PaymentID = &paymentID.String
	}
	return record, nil
}

type appScanner interface {
	Scan(dest ...any) error
}

func scanApp(scanner appScanner) (App, error) {
	var row App
	var description sql.NullString
	var pictureID sql.NullString
	var deletedAt sql.NullTime
	var mediaID sql.NullString
	var mediaPath sql.NullString
	if err := scanner.Scan(
		&row.ID,
		&row.OrganizationID,
		&row.Name,
		&description,
		&pictureID,
		&row.RedirectURL,
		&row.ClientID,
		&row.EncryptedClientSecret,
		&row.CreatedAt,
		&row.UpdatedAt,
		&deletedAt,
		&mediaID,
		&mediaPath,
	); err != nil {
		return App{}, err
	}
	if description.Valid {
		row.Description = &description.String
	}
	if pictureID.Valid {
		row.PictureID = &pictureID.String
	}
	if deletedAt.Valid {
		row.DeletedAt = &deletedAt.Time
	}
	if mediaID.Valid {
		row.Picture = &Picture{ID: mediaID.String, Path: mediaPath.String}
	}
	return row, nil
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

type authorizationScanner interface {
	Scan(dest ...any) error
}

func scanAuthorization(scanner authorizationScanner) (Authorization, error) {
	var row Authorization
	var accessToken sql.NullString
	var authorizationCode sql.NullString
	var codeExpiresAt sql.NullTime
	var revokedAt sql.NullTime
	if err := scanner.Scan(
		&row.ID,
		&row.OAuthAppID,
		&row.UserID,
		&row.OrganizationID,
		&accessToken,
		&authorizationCode,
		&codeExpiresAt,
		&revokedAt,
		&row.CreatedAt,
		&row.UpdatedAt,
	); err != nil {
		return Authorization{}, err
	}
	if accessToken.Valid {
		row.AccessToken = &accessToken.String
	}
	if authorizationCode.Valid {
		row.AuthorizationCode = &authorizationCode.String
	}
	if codeExpiresAt.Valid {
		row.CodeExpiresAt = &codeExpiresAt.Time
	}
	if revokedAt.Valid {
		row.RevokedAt = &revokedAt.Time
	}
	return row, nil
}
