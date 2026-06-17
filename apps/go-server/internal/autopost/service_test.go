package autopost

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestServiceCreateStoresIntegrationJSONAndStartsWorkflow(t *testing.T) {
	store := &memoryStore{}
	workflow := &memoryWorkflow{}
	service := NewServiceWithWorkflowController(store, workflow)
	service.idGen = func() string { return "autopost_1" }

	result, err := service.Create(context.Background(), "org_1", Request{
		Title:           "RSS",
		URL:             "https://example.com/feed.xml",
		Active:          true,
		AddPicture:      true,
		GenerateContent: true,
		Integrations:    []IntegrationRef{{ID: "integration_1"}},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if result.ID != "autopost_1" || !result.Active {
		t.Fatalf("unexpected result: %#v", result)
	}
	if store.saved.Integrations != `[{"id":"integration_1"}]` {
		t.Fatalf("unexpected integrations JSON: %q", store.saved.Integrations)
	}
	if workflow.startedID != "autopost_1" || workflow.startedOrgID != "org_1" {
		t.Fatalf("workflow not started: %#v", workflow)
	}
}

func TestServiceChangeActiveStopsWorkflow(t *testing.T) {
	workflow := &memoryWorkflow{}
	service := NewServiceWithWorkflowController(&memoryStore{row: sampleAutoPost("autopost_1")}, workflow)

	_, err := service.ChangeActive(context.Background(), "org_1", "autopost_1", false)
	if err != nil {
		t.Fatalf("change active: %v", err)
	}
	if workflow.stoppedID != "autopost_1" {
		t.Fatalf("workflow not stopped: %#v", workflow)
	}
}

func TestServiceLoadXMLReturnsLatestRSSItem(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<rss><channel>
<item><title>Old</title><link>https://example.com/old</link><pubDate>Mon, 15 Jun 2026 10:00:00 +0000</pubDate><description><![CDATA[<p>Old post</p>]]></description></item>
<item><title>New</title><link>https://example.com/new</link><pubDate>Wed, 17 Jun 2026 10:00:00 +0000</pubDate><description><![CDATA[<p>New &amp; useful</p>]]></description></item>
</channel></rss>`))
	}))
	defer server.Close()

	service := NewService(&memoryStore{})
	result := service.LoadXML(context.Background(), server.URL)
	if !result.Success || result.URL != "https://example.com/new" || result.Description != "New & useful" {
		t.Fatalf("unexpected RSS result: %#v", result)
	}
}

func TestServiceRejectsInvalidAutopost(t *testing.T) {
	service := NewService(&memoryStore{})
	if _, err := service.Create(context.Background(), "org_1", Request{Title: "RSS", URL: "file:///etc/passwd"}); err == nil {
		t.Fatal("expected invalid URL to be rejected")
	}
}

type memoryStore struct {
	row     AutoPost
	saved   SaveRequest
	active  bool
	deleted string
}

func (s *memoryStore) List(_ context.Context, _ string) ([]AutoPost, error) {
	return []AutoPost{s.row}, nil
}

func (s *memoryStore) Create(_ context.Context, _ string, req SaveRequest) (MutationResult, error) {
	s.saved = req
	return MutationResult{ID: req.CreateID, Active: req.Active}, nil
}

func (s *memoryStore) Delete(_ context.Context, _ string, id string) (AutoPost, error) {
	s.deleted = id
	return s.row, nil
}

func (s *memoryStore) ChangeActive(_ context.Context, _ string, _ string, active bool) (AutoPost, error) {
	s.active = active
	s.row.Active = active
	return s.row, nil
}

type memoryWorkflow struct {
	startedOrgID string
	startedID    string
	stoppedID    string
}

func (w *memoryWorkflow) StartAutopost(_ context.Context, orgID string, id string) error {
	w.startedOrgID = orgID
	w.startedID = id
	return nil
}

func (w *memoryWorkflow) StopAutopost(_ context.Context, id string) error {
	w.stoppedID = id
	return nil
}

func sampleAutoPost(id string) AutoPost {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	return AutoPost{
		ID:              id,
		OrganizationID:  "org_1",
		Title:           "RSS",
		URL:             "https://example.com/feed.xml",
		LastURL:         "https://example.com/latest",
		Active:          true,
		GenerateContent: true,
		Integrations:    "[]",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
}
