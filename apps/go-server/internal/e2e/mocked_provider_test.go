package e2e

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/testsuite"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/integration"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
	postizworker "github.com/gitroomhq/postiz-app/apps/go-server/internal/worker"
)

func TestMockedProviderPostCreateWorkflowPublishAndList(t *testing.T) {
	store := newMemoryStore()
	store.integration = posts.Integration{
		ID:                 "integration_1",
		OrganizationID:     "org_1",
		ProviderIdentifier: integration.ProviderMock,
		Name:               "Mock Channel",
	}
	store.webhooks = []postizworker.WorkflowWebhook{{ID: "webhook_1", URL: "https://hooks.example.test/postiz"}}

	starter := newTemporalTestStarter(t, store)
	postService := posts.NewServiceWithWorkflowStarter(store, starter)

	created, err := postService.CreatePost(context.Background(), "org_1", posts.CreatePostRequest{
		Type:      "schedule",
		Date:      "2026-06-17T10:00:00",
		ShortLink: false,
		Tags:      []posts.TagInput{},
		Posts: []posts.PostInput{
			{
				Integration: posts.IntegrationRef{ID: "integration_1"},
				Settings:    map[string]any{},
				Value:       []posts.PostContent{{Content: "Hello from local E2E", Image: []posts.MediaInput{}}},
			},
		},
	}, posts.CreationMethodWeb)
	if err != nil {
		t.Fatalf("create post: %v", err)
	}
	if len(created) != 1 || created[0].PostID == "" {
		t.Fatalf("unexpected create response: %#v", created)
	}

	list, err := postService.List(context.Background(), "org_1", posts.ListQuery{Page: 0, Limit: 100, State: "all"})
	if err != nil {
		t.Fatalf("list posts: %v", err)
	}
	if list.Total != 1 || len(list.Posts) != 1 {
		t.Fatalf("expected one listed post, got %#v", list)
	}
	post := list.Posts[0]
	if post.ID != created[0].PostID {
		t.Fatalf("expected listed post %q, got %#v", created[0].PostID, post)
	}
	if post.State != posts.StatePublished {
		t.Fatalf("expected workflow to publish post, got state %q", post.State)
	}
	if post.ReleaseID == nil || *post.ReleaseID != "mock-"+created[0].PostID {
		t.Fatalf("expected mock release id, got %#v", post.ReleaseID)
	}
	if post.ReleaseURL == nil || *post.ReleaseURL != "https://mock.postiz.local/posts/"+created[0].PostID {
		t.Fatalf("expected mock release URL, got %#v", post.ReleaseURL)
	}
	if len(store.notifications) != 1 {
		t.Fatalf("expected one publish notification, got %#v", store.notifications)
	}
	if store.notifications[0] != "Your post has been published on Mock at https://mock.postiz.local/posts/"+created[0].PostID {
		t.Fatalf("unexpected publish notification: %q", store.notifications[0])
	}
	if len(store.webhookRequests) != 1 {
		t.Fatalf("expected one webhook request, got %#v", store.webhookRequests)
	}
	if store.webhookRequests[0].url != "https://hooks.example.test/postiz" {
		t.Fatalf("unexpected webhook URL: %q", store.webhookRequests[0].url)
	}
	if store.webhookRequests[0].contentType != "application/json" {
		t.Fatalf("unexpected webhook content type: %q", store.webhookRequests[0].contentType)
	}
	if !strings.Contains(store.webhookRequests[0].body, created[0].PostID) || !strings.Contains(store.webhookRequests[0].body, "Mock Channel") {
		t.Fatalf("unexpected webhook body: %s", store.webhookRequests[0].body)
	}

	detailByID, err := postService.GetByID(context.Background(), "org_1", created[0].PostID)
	if err != nil {
		t.Fatalf("detail by id: %v", err)
	}
	if detailByID.Integration != "integration_1" || len(detailByID.Posts) != 1 {
		t.Fatalf("unexpected detail by id: %#v", detailByID)
	}
	if detailByID.Posts[0].State != posts.StatePublished {
		t.Fatalf("expected published detail post, got %#v", detailByID.Posts[0])
	}

	detailByGroup, err := postService.GetByGroup(context.Background(), "org_1", post.Group)
	if err != nil {
		t.Fatalf("detail by group: %v", err)
	}
	if detailByGroup.Group != post.Group || len(detailByGroup.Posts) != 1 {
		t.Fatalf("unexpected detail by group: %#v", detailByGroup)
	}
}

type temporalTestStarter struct {
	t     *testing.T
	store *memoryStore
}

func newTemporalTestStarter(t *testing.T, store *memoryStore) *temporalTestStarter {
	t.Helper()
	return &temporalTestStarter{t: t, store: store}
}

func (s *temporalTestStarter) StartPostWorkflow(_ context.Context, req posts.StartPostWorkflowRequest) error {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetStartTime(time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC))
	env.RegisterWorkflow(postizworker.PostWorkflow)
	env.RegisterActivity(postizworker.NewActivities(postizworker.NewPublisherWithHTTPClient(s.store, s.store)))

	env.ExecuteWorkflow(postizworker.PostWorkflow, postizworker.PostWorkflowInput{
		TaskQueue:      req.TaskQueue,
		PostID:         req.PostID,
		OrganizationID: req.OrganizationID,
	})
	if !env.IsWorkflowCompleted() {
		s.t.Fatal("expected workflow to complete")
	}
	if err := env.GetWorkflowError(); err != nil {
		s.t.Fatalf("workflow error: %v", err)
	}
	return nil
}

type memoryStore struct {
	integration     posts.Integration
	rows            []posts.PostRow
	tags            []posts.Tag
	notifications   []string
	webhooks        []postizworker.WorkflowWebhook
	webhookRequests []recordedWebhookRequest
	workflowToken   string
	workflowRefresh string
}

func newMemoryStore() *memoryStore {
	return &memoryStore{}
}

func (s *memoryStore) IntegrationByID(_ context.Context, orgID string, integrationID string) (*posts.Integration, error) {
	if s.integration.ID != integrationID || s.integration.OrganizationID != orgID {
		return nil, nil
	}
	integration := s.integration
	return &integration, nil
}

func (s *memoryStore) ActiveIntegrations(_ context.Context, orgID string) ([]posts.Integration, error) {
	if s.integration.OrganizationID != orgID || s.integration.ID == "" {
		return []posts.Integration{}, nil
	}
	return []posts.Integration{s.integration}, nil
}

func (s *memoryStore) UpsertPost(_ context.Context, req posts.UpsertPost) (posts.PostRow, error) {
	row := posts.PostRow{
		ID:             req.ID,
		Content:        req.Content,
		PublishDate:    req.PublishDate,
		State:          req.State,
		Group:          req.Group,
		Delay:          req.Delay,
		CreationMethod: req.CreationMethod,
		IntegrationID:  req.IntegrationID,
		ParentPostID:   req.ParentPostID,
		Image:          req.Image,
		Settings:       req.Settings,
		Integration:    s.integration,
		Tags:           []any{},
	}
	s.rows = append(s.rows, row)
	return row, nil
}

func (s *memoryStore) CalendarPosts(_ context.Context, _ string, _ posts.CalendarQuery) ([]posts.PostRow, error) {
	return s.rows, nil
}

func (s *memoryStore) ListPosts(_ context.Context, _ string, query posts.ListQuery) (posts.ListResult, error) {
	limit := query.Limit
	if limit == 0 {
		limit = 20
	}
	return posts.ListResult{
		Posts:   s.rows,
		Total:   len(s.rows),
		Page:    query.Page,
		Limit:   limit,
		HasMore: false,
	}, nil
}

func (s *memoryStore) OldPosts(_ context.Context, orgID string, _ string) ([]posts.PostRow, error) {
	var rows []posts.PostRow
	for _, row := range s.rows {
		if s.integration.OrganizationID == orgID && row.ParentPostID == "" {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *memoryStore) PostsByGroup(_ context.Context, orgID string, group string) ([]posts.PostRow, error) {
	var rows []posts.PostRow
	for _, row := range s.rows {
		if row.Group == group && s.integration.OrganizationID == orgID {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *memoryStore) PostThreadByID(_ context.Context, orgID string, postID string) ([]posts.PostRow, error) {
	byParent := map[string][]posts.PostRow{}
	for _, row := range s.rows {
		if s.integration.OrganizationID != orgID {
			continue
		}
		byParent[row.ParentPostID] = append(byParent[row.ParentPostID], row)
	}
	var thread []posts.PostRow
	var walk func(string)
	walk = func(id string) {
		for _, row := range s.rows {
			if row.ID == id && s.integration.OrganizationID == orgID {
				thread = append(thread, row)
				break
			}
		}
		for _, child := range byParent[id] {
			walk(child.ID)
		}
	}
	walk(postID)
	return thread, nil
}

func (s *memoryStore) PublicPostThreadByID(_ context.Context, postID string) ([]posts.PostRow, error) {
	var thread []posts.PostRow
	var walk func(string)
	walk = func(id string) {
		for _, row := range s.rows {
			if row.ID == id {
				thread = append(thread, row)
				break
			}
		}
		for _, row := range s.rows {
			if row.ParentPostID == id {
				walk(row.ID)
			}
		}
	}
	walk(postID)
	return thread, nil
}

func (s *memoryStore) ErrorsByPostIDs(_ context.Context, _ []string) ([]posts.PostError, error) {
	return []posts.PostError{}, nil
}

func (s *memoryStore) DeletePostGroup(_ context.Context, orgID string, group string) (*posts.DeletedPost, error) {
	var deleted *posts.DeletedPost
	remaining := s.rows[:0]
	for _, row := range s.rows {
		if row.Group == group && s.integration.OrganizationID == orgID {
			if row.ParentPostID == "" && deleted == nil {
				deleted = &posts.DeletedPost{ID: row.ID}
			}
			continue
		}
		remaining = append(remaining, row)
	}
	s.rows = remaining
	return deleted, nil
}

func (s *memoryStore) ChangePostDate(_ context.Context, orgID string, postID string, date time.Time, action string) (posts.PostRow, error) {
	for index := range s.rows {
		if s.rows[index].ID != postID || s.integration.OrganizationID != orgID {
			continue
		}
		s.rows[index].PublishDate = date
		if action == "schedule" {
			if s.rows[index].State != posts.StateDraft {
				s.rows[index].State = posts.StateQueue
			}
			s.rows[index].ReleaseID = nil
			s.rows[index].ReleaseURL = nil
		}
		return s.rows[index], nil
	}
	return posts.PostRow{}, nil
}

func (s *memoryStore) UpdateReleaseID(_ context.Context, orgID string, postID string, releaseID string) (posts.PostRow, error) {
	for index := range s.rows {
		if s.rows[index].ID != postID || s.integration.OrganizationID != orgID {
			continue
		}
		s.rows[index].ReleaseID = &releaseID
		return s.rows[index], nil
	}
	return posts.PostRow{}, nil
}

func (s *memoryStore) ChangePostStatus(_ context.Context, orgID string, postID string, state string) (posts.PostRow, error) {
	for index := range s.rows {
		if s.rows[index].ID != postID || s.integration.OrganizationID != orgID {
			continue
		}
		s.rows[index].State = state
		return s.rows[index], nil
	}
	return posts.PostRow{}, nil
}

func (s *memoryStore) Tags(_ context.Context, orgID string) ([]posts.Tag, error) {
	var rows []posts.Tag
	for _, tag := range s.tags {
		if tag.OrgID == orgID && tag.DeletedAt == nil {
			rows = append(rows, tag)
		}
	}
	return rows, nil
}

func (s *memoryStore) CreateTag(_ context.Context, orgID string, req posts.TagRequest) (posts.Tag, error) {
	tag := posts.Tag{
		ID:        "tag_1",
		Name:      req.Name,
		Color:     req.Color,
		OrgID:     orgID,
		CreatedAt: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
	}
	s.tags = append(s.tags, tag)
	return tag, nil
}

func (s *memoryStore) EditTag(_ context.Context, orgID string, id string, req posts.TagRequest) (posts.Tag, error) {
	for index := range s.tags {
		if s.tags[index].ID == id && s.tags[index].OrgID == orgID {
			s.tags[index].Name = req.Name
			s.tags[index].Color = req.Color
			s.tags[index].UpdatedAt = time.Date(2026, 6, 17, 10, 1, 0, 0, time.UTC)
			return s.tags[index], nil
		}
	}
	return posts.Tag{}, nil
}

func (s *memoryStore) DeleteTag(_ context.Context, orgID string, id string) (posts.Tag, error) {
	deletedAt := time.Date(2026, 6, 17, 10, 2, 0, 0, time.UTC)
	for index := range s.tags {
		if s.tags[index].ID == id && s.tags[index].OrgID == orgID {
			s.tags[index].DeletedAt = &deletedAt
			s.tags[index].UpdatedAt = deletedAt
			return s.tags[index], nil
		}
	}
	return posts.Tag{}, nil
}

func (s *memoryStore) FirstPost(_ context.Context, orgID string, postID string) (*postizworker.WorkflowPost, error) {
	for _, row := range s.rows {
		if row.ID == postID && s.integration.OrganizationID == orgID {
			return &postizworker.WorkflowPost{
				ID:             row.ID,
				OrganizationID: orgID,
				Content:        row.Content,
				State:          row.State,
				PublishDate:    row.PublishDate,
				Integration:    s.workflowIntegration(),
			}, nil
		}
	}
	return nil, nil
}

func (s *memoryStore) PostThread(_ context.Context, orgID string, postID string) ([]postizworker.WorkflowPost, error) {
	first, err := s.FirstPost(context.Background(), orgID, postID)
	if err != nil || first == nil {
		return nil, err
	}
	return []postizworker.WorkflowPost{*first}, nil
}

func (s *memoryStore) UpdateIntegrationToken(_ context.Context, orgID string, integrationID string, token postizworker.WorkflowIntegrationToken) error {
	if s.integration.ID == integrationID && s.integration.OrganizationID == orgID {
		s.workflowToken = token.AccessToken
		if token.RefreshToken != "" {
			s.workflowRefresh = token.RefreshToken
		}
	}
	return nil
}

func (s *memoryStore) MarkPostPublished(_ context.Context, postID string, releaseID string, releaseURL string) error {
	for index := range s.rows {
		if s.rows[index].ID == postID {
			s.rows[index].State = posts.StatePublished
			s.rows[index].ReleaseID = &releaseID
			s.rows[index].ReleaseURL = &releaseURL
			return nil
		}
	}
	return nil
}

func (s *memoryStore) ChangePostState(_ context.Context, postID string, state string, _ string) error {
	for index := range s.rows {
		if s.rows[index].ID == postID {
			s.rows[index].State = state
			return nil
		}
	}
	return nil
}

func (s *memoryStore) CreateNotification(_ context.Context, _ string, content string) error {
	s.notifications = append(s.notifications, content)
	return nil
}

func (s *memoryStore) NotificationEmailRecipients(_ context.Context, _ string, _ postizworker.WorkflowNotificationType) ([]postizworker.WorkflowEmailRecipient, error) {
	return []postizworker.WorkflowEmailRecipient{}, nil
}

func (s *memoryStore) ApprovedForPublish(_ context.Context, _ string, _ string) (bool, error) {
	return true, nil
}

func (s *memoryStore) SetOrganizationStreak(_ context.Context, _ string, _ postizworker.WorkflowStreakAction) error {
	return nil
}

func (s *memoryStore) WebhooksForIntegration(_ context.Context, _ string, _ string) ([]postizworker.WorkflowWebhook, error) {
	return s.webhooks, nil
}

func (s *memoryStore) WebhookPayloadByPostID(_ context.Context, orgID string, postID string) ([]postizworker.WorkflowWebhookPost, error) {
	for _, row := range s.rows {
		if row.ID != postID || s.integration.OrganizationID != orgID || row.ParentPostID != "" {
			continue
		}
		payload := postizworker.WorkflowWebhookPost{
			ID:          row.ID,
			Content:     row.Content,
			PublishDate: row.PublishDate,
			ReleaseURL:  row.ReleaseURL,
			State:       row.State,
			Integration: postizworker.WorkflowWebhookIntegration{
				ID:                 s.integration.ID,
				Name:               s.integration.Name,
				ProviderIdentifier: s.integration.ProviderIdentifier,
				Type:               s.integration.Type,
			},
		}
		return []postizworker.WorkflowWebhookPost{payload}, nil
	}
	return []postizworker.WorkflowWebhookPost{}, nil
}

type recordedWebhookRequest struct {
	url         string
	contentType string
	body        string
}

func (s *memoryStore) Do(req *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(req.Body)
	_ = req.Body.Close()
	s.webhookRequests = append(s.webhookRequests, recordedWebhookRequest{
		url:         req.URL.String(),
		contentType: req.Header.Get("Content-Type"),
		body:        string(body),
	})
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader("")),
	}, nil
}

func (s *memoryStore) workflowIntegration() postizworker.WorkflowIntegration {
	return postizworker.WorkflowIntegration{
		ID:                 s.integration.ID,
		OrganizationID:     s.integration.OrganizationID,
		ProviderIdentifier: s.integration.ProviderIdentifier,
		Name:               s.integration.Name,
		Token:              s.workflowToken,
		RefreshToken:       s.workflowRefresh,
	}
}
