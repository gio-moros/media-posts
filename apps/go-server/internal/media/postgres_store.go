package media

import (
	"context"
	"database/sql"
	"math"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) SaveFile(ctx context.Context, orgID string, name string, path string, originalName string) (Media, error) {
	const query = `INSERT INTO "Media" (name, path, "organizationId", "originalName", "createdAt", "updatedAt") VALUES ($1, $2, $3, NULLIF($4, ''), NOW(), NOW()) RETURNING id, name, "originalName", path, thumbnail, alt, "thumbnailTimestamp"`

	return scanMedia(s.db.QueryRowContext(ctx, query, name, path, orgID, originalName))
}

func (s *PostgresStore) List(ctx context.Context, orgID string, page int, search string) (ListResponse, error) {
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * pageSize

	const countQuery = `SELECT COUNT(*) FROM "Media" WHERE "organizationId" = $1 AND "deletedAt" IS NULL AND ($2 = '' OR COALESCE("originalName", '') ILIKE '%' || $2 || '%')`
	const listQuery = `SELECT id, name, "originalName", path, thumbnail, alt, "thumbnailTimestamp" FROM "Media" WHERE "organizationId" = $1 AND "deletedAt" IS NULL AND ($2 = '' OR COALESCE("originalName", '') ILIKE '%' || $2 || '%') ORDER BY "createdAt" DESC LIMIT $3 OFFSET $4`

	var total int
	if err := s.db.QueryRowContext(ctx, countQuery, orgID, search).Scan(&total); err != nil {
		return ListResponse{}, err
	}

	rows, err := s.db.QueryContext(ctx, listQuery, orgID, search, pageSize, offset)
	if err != nil {
		return ListResponse{}, err
	}
	mediaRows, err := scanMediaRows(rows)
	if err != nil {
		return ListResponse{}, err
	}

	return ListResponse{
		Pages:   int(math.Ceil(float64(total) / float64(pageSize))),
		Results: mediaRows,
	}, nil
}

func (s *PostgresStore) SaveInformation(ctx context.Context, orgID string, req SaveInformationRequest) (Media, error) {
	const query = `UPDATE "Media" SET alt = $3, thumbnail = NULLIF($4, ''), "thumbnailTimestamp" = $5, "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 AND "deletedAt" IS NULL RETURNING id, name, "originalName", path, thumbnail, alt, "thumbnailTimestamp"`

	var thumbnailTimestamp any
	if req.ThumbnailTimestamp != nil {
		thumbnailTimestamp = *req.ThumbnailTimestamp
	}
	return scanMedia(s.db.QueryRowContext(ctx, query, req.ID, orgID, req.Alt, req.Thumbnail, thumbnailTimestamp))
}

func (s *PostgresStore) Delete(ctx context.Context, orgID string, id string) (Media, error) {
	const query = `UPDATE "Media" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 RETURNING id, name, "originalName", path, thumbnail, alt, "thumbnailTimestamp"`

	return scanMedia(s.db.QueryRowContext(ctx, query, id, orgID))
}

func scanMediaRows(rows *sql.Rows) ([]Media, error) {
	defer rows.Close()

	var mediaRows []Media
	for rows.Next() {
		row, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		mediaRows = append(mediaRows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return mediaRows, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanMedia(scanner scanner) (Media, error) {
	var row Media
	var originalName sql.NullString
	var thumbnail sql.NullString
	var alt sql.NullString
	var thumbnailTimestamp sql.NullInt64
	if err := scanner.Scan(
		&row.ID,
		&row.Name,
		&originalName,
		&row.Path,
		&thumbnail,
		&alt,
		&thumbnailTimestamp,
	); err != nil {
		return Media{}, err
	}
	if originalName.Valid {
		row.OriginalName = &originalName.String
	}
	if thumbnail.Valid {
		row.Thumbnail = &thumbnail.String
	}
	if alt.Valid {
		row.Alt = &alt.String
	}
	if thumbnailTimestamp.Valid {
		value := int(thumbnailTimestamp.Int64)
		row.ThumbnailTimestamp = &value
	}
	return row, nil
}
