package settings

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

func (s *PostgresStore) Shortlink(ctx context.Context, orgID string) (ShortlinkResponse, error) {
	const query = `SELECT shortlink FROM "Organization" WHERE id = $1 LIMIT 1`

	var response ShortlinkResponse
	if err := s.db.QueryRowContext(ctx, query, orgID).Scan(&response.Shortlink); err != nil {
		return ShortlinkResponse{}, err
	}
	return response, nil
}

func (s *PostgresStore) UpdateShortlink(ctx context.Context, orgID string, shortlink string) (Organization, error) {
	const query = `UPDATE "Organization" SET shortlink = $2, "updatedAt" = NOW() WHERE id = $1 RETURNING id, name, description, "apiKey", "paymentId", "streakSince", "createdAt", "updatedAt", "allowTrial", "isTrailing", shortlink`

	return scanOrganization(s.db.QueryRowContext(ctx, query, orgID, shortlink))
}

type organizationScanner interface {
	Scan(dest ...any) error
}

func scanOrganization(scanner organizationScanner) (Organization, error) {
	var row Organization
	var description sql.NullString
	var apiKey sql.NullString
	var paymentID sql.NullString
	var streakSince sql.NullTime
	if err := scanner.Scan(
		&row.ID,
		&row.Name,
		&description,
		&apiKey,
		&paymentID,
		&streakSince,
		&row.CreatedAt,
		&row.UpdatedAt,
		&row.AllowTrial,
		&row.IsTrailing,
		&row.Shortlink,
	); err != nil {
		return Organization{}, err
	}
	if description.Valid {
		row.Description = &description.String
	}
	if apiKey.Valid {
		row.APIKey = &apiKey.String
	}
	if paymentID.Valid {
		row.PaymentID = &paymentID.String
	}
	if streakSince.Valid {
		row.StreakSince = &streakSince.Time
	}
	return row, nil
}
