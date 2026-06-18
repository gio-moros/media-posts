package autopost

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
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

func TestServiceRunAutopostCreatesDraftAndUpdatesLastURL(t *testing.T) {
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<rss><channel><item><link>https://example.com/new</link><pubDate>Wed, 17 Jun 2026 10:00:00 +0000</pubDate><description><![CDATA[<p>Feed description</p>]]></description></item></channel></rss>`))
	}))
	defer feed.Close()

	content := "Static intro"
	store := &memoryStore{row: AutoPost{
		ID:              "autopost_1",
		OrganizationID:  "org_1",
		Title:           "RSS",
		Content:         &content,
		URL:             feed.URL,
		LastURL:         "https://example.com/old",
		Active:          true,
		GenerateContent: false,
		Integrations:    `[{"id":"integration_1"}]`,
	}}
	postCreator := &memoryPostCreator{slot: "2026-06-17T11:00:00"}
	service := NewService(store)
	service.SetPostCreator(postCreator)
	service.idGen = func() string { return "order_1" }

	if err := service.RunAutopost(context.Background(), "autopost_1"); err != nil {
		t.Fatalf("run autopost: %v", err)
	}

	if store.updatedLastURL != "https://example.com/new" {
		t.Fatalf("expected last URL update, got %q", store.updatedLastURL)
	}
	if postCreator.orgID != "org_1" || postCreator.creationMethod != "AUTOPOST" {
		t.Fatalf("unexpected create target: %#v", postCreator)
	}
	if postCreator.request.Type != "draft" || postCreator.request.Order != "order_1" || postCreator.request.Date != "2026-06-17T11:00:00" {
		t.Fatalf("unexpected create request: %#v", postCreator.request)
	}
	if len(postCreator.request.Posts) != 1 || postCreator.request.Posts[0].Integration.ID != "integration_1" {
		t.Fatalf("unexpected integration posts: %#v", postCreator.request.Posts)
	}
	if got := postCreator.request.Posts[0].Value[0].Content; got != "Static intro\n\nhttps://example.com/new" {
		t.Fatalf("unexpected autopost content %q", got)
	}
}

func TestServiceRunAutopostGeneratesContentAndImage(t *testing.T) {
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<rss><channel><item><link>https://example.com/new</link><pubDate>Wed, 17 Jun 2026 10:00:00 +0000</pubDate><description><![CDATA[<p>Original feed description</p>]]></description></item></channel></rss>`))
	}))
	defer feed.Close()

	store := &memoryStore{row: AutoPost{
		ID:              "autopost_1",
		OrganizationID:  "org_1",
		Title:           "RSS",
		URL:             feed.URL,
		LastURL:         "https://example.com/old",
		Active:          true,
		AddPicture:      true,
		GenerateContent: true,
		Integrations:    `[{"id":"integration_1"}]`,
	}}
	postCreator := &memoryPostCreator{slot: "2026-06-17T11:00:00"}
	contentGenerator := &memoryContentGenerator{content: "Generated copy"}
	imageCreator := &memoryImageCreator{image: posts.MediaInput{ID: "media_1", Path: "/uploads/generated.png"}}
	service := NewService(store)
	service.SetPostCreator(postCreator)
	service.SetContentGenerator(contentGenerator)
	service.SetImageCreator(imageCreator)
	service.idGen = func() string { return "order_1" }

	if err := service.RunAutopost(context.Background(), "autopost_1"); err != nil {
		t.Fatalf("run autopost: %v", err)
	}

	if contentGenerator.description != "Original feed description" {
		t.Fatalf("unexpected generator description %q", contentGenerator.description)
	}
	if !strings.Contains(imageCreator.prompt, "Original feed description") {
		t.Fatalf("expected image prompt to use feed description, got %q", imageCreator.prompt)
	}
	if got := postCreator.request.Posts[0].Value[0].Content; got != "Generated copy\n\nhttps://example.com/new" {
		t.Fatalf("unexpected generated content %q", got)
	}
	images := postCreator.request.Posts[0].Value[0].Image
	if len(images) != 1 || images[0].ID != "media_1" || images[0].Path != "/uploads/generated.png" {
		t.Fatalf("unexpected generated images: %#v", images)
	}
	if store.updatedLastURL != "https://example.com/new" {
		t.Fatalf("expected last URL update, got %q", store.updatedLastURL)
	}
}

func TestServiceRejectsInvalidAutopost(t *testing.T) {
	service := NewService(&memoryStore{})
	if _, err := service.Create(context.Background(), "org_1", Request{Title: "RSS", URL: "file:///etc/passwd"}); err == nil {
		t.Fatal("expected invalid URL to be rejected")
	}
}

type memoryStore struct {
	row            AutoPost
	saved          SaveRequest
	active         bool
	deleted        string
	updatedLastURL string
	integrations   []posts.Integration
}

func (s *memoryStore) List(_ context.Context, _ string) ([]AutoPost, error) {
	return []AutoPost{s.row}, nil
}

func (s *memoryStore) Get(_ context.Context, _ string) (*AutoPost, error) {
	return &s.row, nil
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

func (s *memoryStore) UpdateLastURL(_ context.Context, _ string, lastURL string) error {
	s.updatedLastURL = lastURL
	s.row.LastURL = lastURL
	return nil
}

func (s *memoryStore) ActiveIntegrations(_ context.Context, _ string) ([]posts.Integration, error) {
	return s.integrations, nil
}

type memoryPostCreator struct {
	orgID          string
	request        posts.CreatePostRequest
	creationMethod string
	slot           string
}

func (p *memoryPostCreator) CreatePost(_ context.Context, orgID string, req posts.CreatePostRequest, creationMethod string) ([]posts.CreatePostResult, error) {
	p.orgID = orgID
	p.request = req
	p.creationMethod = creationMethod
	return []posts.CreatePostResult{{PostID: "post_1", Integration: "integration_1"}}, nil
}

func (p *memoryPostCreator) FindSlot(_ context.Context, _ string, _ string) string {
	return p.slot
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

type memoryContentGenerator struct {
	description string
	content     string
}

func (g *memoryContentGenerator) GenerateAutopostContent(_ context.Context, description string) (string, error) {
	g.description = description
	return g.content, nil
}

type memoryImageCreator struct {
	orgID  string
	prompt string
	image  posts.MediaInput
}

func (c *memoryImageCreator) CreateAutopostImage(_ context.Context, orgID string, prompt string) (posts.MediaInput, error) {
	c.orgID = orgID
	c.prompt = prompt
	return c.image, nil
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
