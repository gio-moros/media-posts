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
