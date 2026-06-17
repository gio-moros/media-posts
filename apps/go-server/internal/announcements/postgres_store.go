package announcements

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

func (s *PostgresStore) List(ctx context.Context) ([]Announcement, error) {
	const query = `SELECT id, title, description, color, "createdAt" FROM "Announcement" ORDER BY "createdAt" DESC`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var announcements []Announcement
	for rows.Next() {
		row, err := scanAnnouncement(rows)
		if err != nil {
			return nil, err
		}
		announcements = append(announcements, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if announcements == nil {
		return []Announcement{}, nil
	}
	return announcements, nil
}

func (s *PostgresStore) Create(ctx context.Context, req CreateRecord) (Announcement, error) {
	const query = `INSERT INTO "Announcement" (id, title, description, color, "createdAt") VALUES ($1, $2, $3, $4, NOW()) RETURNING id, title, description, color, "createdAt"`

	return scanAnnouncement(s.db.QueryRowContext(ctx, query, req.ID, req.Title, req.Description, req.Color))
}

func (s *PostgresStore) Delete(ctx context.Context, id string) (Announcement, error) {
	const query = `DELETE FROM "Announcement" WHERE id = $1 RETURNING id, title, description, color, "createdAt"`

	return scanAnnouncement(s.db.QueryRowContext(ctx, query, id))
}

type announcementScanner interface {
	Scan(dest ...any) error
}

func scanAnnouncement(scanner announcementScanner) (Announcement, error) {
	var row Announcement
	if err := scanner.Scan(&row.ID, &row.Title, &row.Description, &row.Color, &row.CreatedAt); err != nil {
		return Announcement{}, err
	}
	return row, nil
}
