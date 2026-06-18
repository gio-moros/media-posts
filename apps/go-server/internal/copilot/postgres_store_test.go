package copilot

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreThreadsListsMastraThreadsByOrg(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, title FROM mastra_threads WHERE "resourceId" = $1 ORDER BY "createdAt" DESC LIMIT 100000`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "title"}).
			AddRow("thread_2", "New launch").
			AddRow("thread_1", "Older launch"))

	store := NewPostgresStore(db)

	got, err := store.Threads(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("threads: %v", err)
	}
	if len(got) != 2 || got[0].ID != "thread_2" || got[1].Title != "Older launch" {
		t.Fatalf("unexpected threads: %#v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreMessagesLoadsMastraMessagesForOwnedThread(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, role, type, content, "createdAt" FROM mastra_messages WHERE thread_id = $1 AND ("resourceId" = $2 OR "resourceId" IS NULL) AND EXISTS (SELECT 1 FROM mastra_threads t WHERE t.id = mastra_messages.thread_id AND t."resourceId" = $2) ORDER BY "createdAt" ASC`)).
		WithArgs("thread_1", "org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "role", "type", "content", "createdAt"}).
			AddRow("message_1", "user", "text", `{"content":"Write a launch post"}`, createdAt).
			AddRow("message_2", "assistant", "text", `"Here is a draft."`, createdAt.Add(time.Second)))

	store := NewPostgresStore(db)

	got, err := store.Messages(context.Background(), "org_1", "thread_1")
	if err != nil {
		t.Fatalf("messages: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected two messages, got %#v", got)
	}
	if got[0].ID != "message_1" || got[0].Content.Content != "Write a launch post" || got[1].Content.Content != "Here is a draft." {
		t.Fatalf("unexpected messages: %#v", got)
	}
	if got[0].CreatedAt == nil || !got[0].CreatedAt.Equal(createdAt) {
		t.Fatalf("unexpected createdAt: %#v", got[0].CreatedAt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestPostgresStoreSaveRuntimeMessagesUpsertsMastraMemory(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO mastra_threads (id, "resourceId", title, metadata, "createdAt", "updatedAt") VALUES ($1, $2, $3, NULL, NOW(), NOW()) ON CONFLICT (id) DO UPDATE SET "updatedAt" = NOW(), title = CASE WHEN COALESCE(mastra_threads.title, '') = '' THEN EXCLUDED.title ELSE mastra_threads.title END`)).
		WithArgs("thread_1", "org_1", "Launch plan").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO mastra_messages (id, thread_id, content, role, type, "createdAt", "resourceId") VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (id) DO UPDATE SET content = EXCLUDED.content, role = EXCLUDED.role, type = EXCLUDED.type, "resourceId" = EXCLUDED."resourceId"`)).
		WithArgs("message_1", "thread_1", `{"content":"Write a launch post"}`, "user", "text", createdAt, "org_1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	store := NewPostgresStore(db)

	if err := store.SaveRuntimeMessages(context.Background(), "org_1", "thread_1", "Launch plan", []Message{{
		ID:        "message_1",
		Role:      "user",
		Type:      "text",
		Content:   MessageContent{Content: "Write a launch post"},
		CreatedAt: &createdAt,
	}}); err != nil {
		t.Fatalf("save runtime messages: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}
