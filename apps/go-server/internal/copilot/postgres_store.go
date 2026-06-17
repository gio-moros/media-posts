package copilot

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

func (s *PostgresStore) Threads(ctx context.Context, orgID string) ([]ThreadSummary, error) {
	const query = `SELECT id, title FROM mastra_threads WHERE "resourceId" = $1 ORDER BY "createdAt" DESC LIMIT 100000`

	rows, err := s.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var threads []ThreadSummary
	for rows.Next() {
		var thread ThreadSummary
		if err := rows.Scan(&thread.ID, &thread.Title); err != nil {
			return nil, err
		}
		threads = append(threads, thread)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return threads, nil
}

func (s *PostgresStore) Messages(ctx context.Context, orgID string, threadID string) ([]Message, error) {
	const query = `SELECT id, role, type, content, "createdAt" FROM mastra_messages WHERE thread_id = $1 AND ("resourceId" = $2 OR "resourceId" IS NULL) AND EXISTS (SELECT 1 FROM mastra_threads t WHERE t.id = mastra_messages.thread_id AND t."resourceId" = $2) ORDER BY "createdAt" ASC`

	rows, err := s.db.QueryContext(ctx, query, threadID, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []Message
	for rows.Next() {
		var message Message
		var content string
		var createdAt sql.NullTime
		if err := rows.Scan(&message.ID, &message.Role, &message.Type, &content, &createdAt); err != nil {
			return nil, err
		}
		message.Content = NormalizeMessageContent(content)
		if createdAt.Valid {
			message.CreatedAt = &createdAt.Time
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return messages, nil
}
