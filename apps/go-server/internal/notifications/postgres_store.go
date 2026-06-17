package notifications

import (
	"context"
	"database/sql"
	"time"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) LastRead(ctx context.Context, userID string) (time.Time, error) {
	const query = `SELECT "lastReadNotifications" FROM "User" WHERE id = $1 LIMIT 1`

	var lastRead time.Time
	if err := s.db.QueryRowContext(ctx, query, userID).Scan(&lastRead); err != nil {
		return time.Time{}, err
	}
	return lastRead, nil
}

func (s *PostgresStore) CountSince(ctx context.Context, orgID string, since time.Time) (int, error) {
	const query = `SELECT COUNT(*) FROM "Notifications" WHERE "organizationId" = $1 AND "createdAt" > $2`

	var total int
	if err := s.db.QueryRowContext(ctx, query, orgID, since).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func (s *PostgresStore) ListRecent(ctx context.Context, orgID string, limit int) ([]Notification, error) {
	const query = `SELECT "createdAt", content FROM "Notifications" WHERE "organizationId" = $1 ORDER BY "createdAt" DESC LIMIT $2`

	rows, err := s.db.QueryContext(ctx, query, orgID, limit)
	if err != nil {
		return nil, err
	}
	return scanNotifications(rows)
}

func (s *PostgresStore) ListPaginated(ctx context.Context, orgID string, page int, limit int) (PaginatedResponse, error) {
	if page < 0 {
		page = 0
	}
	if limit <= 0 {
		limit = 100
	}
	offset := page * limit
	const listQuery = `SELECT id, content, link, "createdAt" FROM "Notifications" WHERE "organizationId" = $1 AND "deletedAt" IS NULL ORDER BY "createdAt" DESC LIMIT $2 OFFSET $3`

	rows, err := s.db.QueryContext(ctx, listQuery, orgID, limit, offset)
	if err != nil {
		return PaginatedResponse{}, err
	}
	notifications, err := scanPublicNotifications(rows)
	if err != nil {
		return PaginatedResponse{}, err
	}

	const countQuery = `SELECT COUNT(*) FROM "Notifications" WHERE "organizationId" = $1 AND "deletedAt" IS NULL`
	var total int
	if err := s.db.QueryRowContext(ctx, countQuery, orgID).Scan(&total); err != nil {
		return PaginatedResponse{}, err
	}

	return PaginatedResponse{
		Notifications: notifications,
		Total:         total,
		Page:          page,
		Limit:         limit,
		HasMore:       offset+len(notifications) < total,
	}, nil
}

func (s *PostgresStore) UpdateLastRead(ctx context.Context, userID string, when time.Time) error {
	const query = `UPDATE "User" SET "lastReadNotifications" = $2 WHERE id = $1`

	_, err := s.db.ExecContext(ctx, query, userID, when)
	return err
}

func scanNotifications(rows *sql.Rows) ([]Notification, error) {
	defer rows.Close()

	var notifications []Notification
	for rows.Next() {
		var notification Notification
		if err := rows.Scan(&notification.CreatedAt, &notification.Content); err != nil {
			return nil, err
		}
		notifications = append(notifications, notification)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return notifications, nil
}

func scanPublicNotifications(rows *sql.Rows) ([]PublicNotification, error) {
	defer rows.Close()

	var notifications []PublicNotification
	for rows.Next() {
		var notification PublicNotification
		var link sql.NullString
		if err := rows.Scan(&notification.ID, &notification.Content, &link, &notification.CreatedAt); err != nil {
			return nil, err
		}
		if link.Valid {
			notification.Link = &link.String
		}
		notifications = append(notifications, notification)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return notifications, nil
}
