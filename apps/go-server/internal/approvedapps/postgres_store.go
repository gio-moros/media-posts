package approvedapps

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

func (s *PostgresStore) List(ctx context.Context, userID string) ([]Authorization, error) {
	const query = `SELECT a.id, a."oauthAppId", a."userId", a."organizationId", a."accessToken", a."authorizationCode", a."codeExpiresAt", a."revokedAt", a."createdAt", a."updatedAt", app.id, app."organizationId", app.name, app.description, app."pictureId", app."redirectUrl", app."clientId", app."clientSecret", app."createdAt", app."updatedAt", app."deletedAt", m.id, m.path FROM "OAuthAuthorization" a JOIN "OAuthApp" app ON app.id = a."oauthAppId" LEFT JOIN "Media" m ON m.id = app."pictureId" WHERE a."userId" = $1 AND a."revokedAt" IS NULL AND a."accessToken" IS NOT NULL ORDER BY a."createdAt" DESC`

	rows, err := s.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var authorizations []Authorization
	for rows.Next() {
		row, err := scanAuthorization(rows)
		if err != nil {
			return nil, err
		}
		authorizations = append(authorizations, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return authorizations, nil
}

func (s *PostgresStore) Revoke(ctx context.Context, userID string, id string) error {
	const query = `UPDATE "OAuthAuthorization" SET "revokedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "userId" = $2`

	_, err := s.db.ExecContext(ctx, query, id, userID)
	return err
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
	var description sql.NullString
	var pictureID sql.NullString
	var deletedAt sql.NullTime
	var mediaID sql.NullString
	var mediaPath sql.NullString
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
		&row.OAuthApp.ID,
		&row.OAuthApp.OrganizationID,
		&row.OAuthApp.Name,
		&description,
		&pictureID,
		&row.OAuthApp.RedirectURL,
		&row.OAuthApp.ClientID,
		&row.OAuthApp.ClientSecret,
		&row.OAuthApp.CreatedAt,
		&row.OAuthApp.UpdatedAt,
		&deletedAt,
		&mediaID,
		&mediaPath,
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
	if description.Valid {
		row.OAuthApp.Description = &description.String
	}
	if pictureID.Valid {
		row.OAuthApp.PictureID = &pictureID.String
	}
	if deletedAt.Valid {
		row.OAuthApp.DeletedAt = &deletedAt.Time
	}
	if mediaID.Valid {
		row.OAuthApp.Picture = &Picture{ID: mediaID.String, Path: mediaPath.String}
	}
	return row, nil
}
