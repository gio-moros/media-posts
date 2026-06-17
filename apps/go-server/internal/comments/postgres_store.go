package comments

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

func (s *PostgresStore) CommentsByPost(ctx context.Context, postID string) ([]Comment, error) {
	const query = `SELECT id, content, "organizationId", "postId", "userId", "createdAt", "updatedAt", "deletedAt" FROM "Comments" WHERE "postId" = $1 ORDER BY "createdAt" ASC`

	rows, err := s.db.QueryContext(ctx, query, postID)
	if err != nil {
		return nil, err
	}
	return scanComments(rows)
}

func (s *PostgresStore) CreateComment(ctx context.Context, req CreateComment) (Comment, error) {
	const query = `INSERT INTO "Comments" (content, "organizationId", "postId", "userId", "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, NOW(), NOW()) RETURNING id, content, "organizationId", "postId", "userId", "createdAt", "updatedAt", "deletedAt"`

	return scanComment(s.db.QueryRowContext(ctx, query, req.Content, req.OrganizationID, req.PostID, req.UserID))
}

func scanComments(rows *sql.Rows) ([]Comment, error) {
	defer rows.Close()

	var comments []Comment
	for rows.Next() {
		comment, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, comment)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return comments, nil
}

type commentScanner interface {
	Scan(dest ...any) error
}

func scanComment(scanner commentScanner) (Comment, error) {
	var comment Comment
	var deletedAt sql.NullTime
	if err := scanner.Scan(
		&comment.ID,
		&comment.Content,
		&comment.OrganizationID,
		&comment.PostID,
		&comment.UserID,
		&comment.CreatedAt,
		&comment.UpdatedAt,
		&deletedAt,
	); err != nil {
		return Comment{}, err
	}
	if deletedAt.Valid {
		comment.DeletedAt = &deletedAt.Time
	}
	return comment, nil
}
