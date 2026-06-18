package copilot

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"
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

func (s *PostgresStore) SaveRuntimeMessages(ctx context.Context, orgID string, threadID string, title string, messages []Message) error {
	if strings.TrimSpace(orgID) == "" || strings.TrimSpace(threadID) == "" {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	title = strings.TrimSpace(title)
	if title == "" {
		title = "New conversation"
	}
	const threadQuery = `INSERT INTO mastra_threads (id, "resourceId", title, metadata, "createdAt", "updatedAt") VALUES ($1, $2, $3, NULL, NOW(), NOW()) ON CONFLICT (id) DO UPDATE SET "updatedAt" = NOW(), title = CASE WHEN COALESCE(mastra_threads.title, '') = '' THEN EXCLUDED.title ELSE mastra_threads.title END`
	if _, err := tx.ExecContext(ctx, threadQuery, threadID, orgID, title); err != nil {
		return err
	}

	const messageQuery = `INSERT INTO mastra_messages (id, thread_id, content, role, type, "createdAt", "resourceId") VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (id) DO UPDATE SET content = EXCLUDED.content, role = EXCLUDED.role, type = EXCLUDED.type, "resourceId" = EXCLUDED."resourceId"`
	for _, message := range messages {
		id := strings.TrimSpace(message.ID)
		if id == "" || strings.TrimSpace(message.Content.Content) == "" {
			continue
		}
		messageType := strings.TrimSpace(message.Type)
		if messageType == "" {
			messageType = "text"
		}
		content, err := json.Marshal(MessageContent{Content: message.Content.Content})
		if err != nil {
			return err
		}
		createdAtArg := time.Now().UTC()
		if message.CreatedAt != nil {
			createdAtArg = *message.CreatedAt
		}
		if _, err := tx.ExecContext(ctx, messageQuery, id, threadID, string(content), normalizeRole(message.Role), messageType, createdAtArg, orgID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
