package posts

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestServiceValidatePostsReturnsFrontendValidationShape(t *testing.T) {
	store := &recordingStore{
		integrations: map[string]Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
	}
	service := NewService(store)

	got, err := service.ValidatePosts(context.Background(), "org_1", []PostInput{
		{
			Integration: IntegrationRef{ID: "integration_1"},
			Settings:    map[string]any{"__type": "mock"},
			Value:       []PostContent{{Content: "Hello from Go", Image: []MediaInput{}}},
		},
	})
	if err != nil {
		t.Fatalf("validate posts: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected one validation item, got %#v", got)
	}
	item := got[0]
	if item.ID != "integration_1" || item.Identifier != "mock" || item.Name != "Mock Channel" {
		t.Fatalf("unexpected identity fields: %#v", item)
	}
	if !item.Valid || item.Errors != true || item.EmptyContent || item.TooLong {
		t.Fatalf("expected valid mock post, got %#v", item)
	}
}

func TestServiceValidatePostsMarksEmptyContent(t *testing.T) {
	store := &recordingStore{
		integrations: map[string]Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
	}
	service := NewService(store)

	got, err := service.ValidatePosts(context.Background(), "org_1", []PostInput{
		{
			Integration: IntegrationRef{ID: "integration_1"},
			Settings:    map[string]any{"__type": "mock"},
			Value:       []PostContent{{Content: "   ", Image: []MediaInput{}}},
		},
	})
	if err != nil {
		t.Fatalf("validate posts: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected one validation item, got %#v", got)
	}
	if !got[0].EmptyContent || got[0].Valid {
		t.Fatalf("expected empty invalid content, got %#v", got[0])
	}
}

func TestServiceCreatePostCreatesQueueRowsAndReturnsFirstPostMapping(t *testing.T) {
	store := &recordingStore{
		integrations: map[string]Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		upsertResults: []PostRow{
			{ID: "post_1"},
			{ID: "post_2"},
		},
	}
	service := NewService(store)
	service.groupGenerator = func() string { return "group_1" }

	got, err := service.CreatePost(context.Background(), "org_1", CreatePostRequest{
		Type:      "schedule",
		Date:      "2026-06-17T10:00:00",
		ShortLink: false,
		Tags:      []TagInput{},
		Posts: []PostInput{
			{
				Integration: IntegrationRef{ID: "integration_1"},
				Settings:    map[string]any{"__type": "mock"},
				Value: []PostContent{
					{Content: "First", Image: []MediaInput{}},
					{Content: "Second", Delay: 5, Image: []MediaInput{{ID: "media_1", Path: "/uploads/media.png"}}},
				},
			},
		},
	}, CreationMethodWeb)
	if err != nil {
		t.Fatalf("create post: %v", err)
	}

	if len(store.upserts) != 2 {
		t.Fatalf("expected two post rows, got %#v", store.upserts)
	}
	first := store.upserts[0]
	if first.OrganizationID != "org_1" || first.IntegrationID != "integration_1" {
		t.Fatalf("unexpected first row ownership: %#v", first)
	}
	if first.Group != "group_1" || first.State != StateQueue || first.Content != "First" {
		t.Fatalf("unexpected first row scheduling data: %#v", first)
	}
	if first.ParentPostID != "" {
		t.Fatalf("expected first row without parent, got %#v", first)
	}
	if first.Image != "[]" {
		t.Fatalf("expected empty image JSON, got %q", first.Image)
	}
	if first.Settings != `{"__type":"mock"}` {
		t.Fatalf("expected settings JSON, got %q", first.Settings)
	}
	second := store.upserts[1]
	if second.ParentPostID != "post_1" || second.Delay != 5 {
		t.Fatalf("unexpected child row: %#v", second)
	}
	if second.Image != `[{"id":"media_1","path":"/uploads/media.png"}]` {
		t.Fatalf("expected media JSON, got %q", second.Image)
	}
	if len(got) != 1 || got[0].PostID != "post_1" || got[0].Integration != "integration_1" {
		t.Fatalf("unexpected create response: %#v", got)
	}
}

func TestServiceCreatePostInjectsProviderTypeIntoSettings(t *testing.T) {
	store := &recordingStore{
		integrations: map[string]Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		upsertResults: []PostRow{{ID: "post_1"}},
	}
	service := NewService(store)
	service.groupGenerator = func() string { return "group_1" }

	_, err := service.CreatePost(context.Background(), "org_1", CreatePostRequest{
		Type:      "schedule",
		Date:      "2026-06-17T10:00:00",
		ShortLink: false,
		Tags:      []TagInput{},
		Posts: []PostInput{
			{
				Integration: IntegrationRef{ID: "integration_1"},
				Settings:    map[string]any{},
				Value:       []PostContent{{Content: "First", Image: []MediaInput{}}},
			},
		},
	}, CreationMethodWeb)
	if err != nil {
		t.Fatalf("create post: %v", err)
	}

	if len(store.upserts) != 1 {
		t.Fatalf("expected one post row, got %#v", store.upserts)
	}
	if store.upserts[0].Settings != `{"__type":"mock"}` {
		t.Fatalf("expected provider __type in settings, got %q", store.upserts[0].Settings)
	}
}

func TestServiceCreatePostStartsWorkflowForScheduledPost(t *testing.T) {
	store := &recordingStore{
		integrations: map[string]Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		upsertResults: []PostRow{{ID: "post_1"}},
	}
	starter := &recordingWorkflowStarter{}
	service := NewService(store)
	service.workflowStarter = starter
	service.groupGenerator = func() string { return "group_1" }

	_, err := service.CreatePost(context.Background(), "org_1", CreatePostRequest{
		Type:      "schedule",
		Date:      "2026-06-17T10:00:00",
		ShortLink: false,
		Tags:      []TagInput{},
		Posts: []PostInput{
			{
				Integration: IntegrationRef{ID: "integration_1"},
				Settings:    map[string]any{},
				Value:       []PostContent{{Content: "First", Image: []MediaInput{}}},
			},
		},
	}, CreationMethodWeb)
	if err != nil {
		t.Fatalf("create post: %v", err)
	}

	if len(starter.started) != 1 {
		t.Fatalf("expected one workflow start, got %#v", starter.started)
	}
	if starter.started[0] != (StartPostWorkflowRequest{OrganizationID: "org_1", PostID: "post_1", TaskQueue: "mock", State: StateQueue}) {
		t.Fatalf("unexpected workflow start: %#v", starter.started[0])
	}
}

func TestServiceCreatePostSubmitsNonDraftForReviewInsteadOfStartingWorkflow(t *testing.T) {
	store := &recordingStore{
		integrations: map[string]Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		upsertResults: []PostRow{{ID: "post_1"}},
	}
	starter := &recordingWorkflowStarter{}
	reviewer := &recordingReviewSubmitter{
		result: ReviewSubmissionResult{ReviewID: "review_1", Status: "PENDING"},
	}
	service := NewServiceWithWorkflowStarter(store, starter)
	service.SetReviewSubmitter(reviewer)
	service.groupGenerator = func() string { return "group_1" }

	got, err := service.CreatePost(context.Background(), "org_1", CreatePostRequest{
		Type:      "schedule",
		Date:      "2026-06-17T10:00:00",
		ShortLink: false,
		Tags:      []TagInput{},
		Posts: []PostInput{
			{
				Integration: IntegrationRef{ID: "integration_1"},
				Settings:    map[string]any{},
				Value:       []PostContent{{Content: "Needs approval", Image: []MediaInput{}}},
			},
		},
	}, CreationMethodWeb)
	if err != nil {
		t.Fatalf("create post: %v", err)
	}

	if len(store.upserts) != 1 {
		t.Fatalf("expected one post row, got %#v", store.upserts)
	}
	if store.upserts[0].State != StateDraft {
		t.Fatalf("expected pending review post stored as draft, got %#v", store.upserts[0])
	}
	if len(starter.started) != 0 {
		t.Fatalf("expected no workflow start before review approval, got %#v", starter.started)
	}
	if reviewer.submission.OrganizationID != "org_1" || reviewer.submission.Type != "schedule" || reviewer.submission.CreationMethod != CreationMethodWeb {
		t.Fatalf("unexpected review submission metadata: %#v", reviewer.submission)
	}
	if len(reviewer.submission.RootPosts) != 1 || reviewer.submission.RootPosts[0].PostID != "post_1" || reviewer.submission.RootPosts[0].ProviderIdentifier != "mock" {
		t.Fatalf("unexpected review root posts: %#v", reviewer.submission.RootPosts)
	}
	if reviewer.submission.Snapshot == "" {
		t.Fatalf("expected submitted snapshot for audit")
	}
	if len(got) != 1 || got[0].ReviewID != "review_1" || got[0].ReviewStatus != "PENDING" {
		t.Fatalf("expected review metadata in create response, got %#v", got)
	}
}

func TestNewServiceWithWorkflowStarterConfiguresStarter(t *testing.T) {
	store := &recordingStore{
		integrations: map[string]Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		upsertResults: []PostRow{{ID: "post_1"}},
	}
	starter := &recordingWorkflowStarter{}
	service := NewServiceWithWorkflowStarter(store, starter)

	_, err := service.CreatePost(context.Background(), "org_1", CreatePostRequest{
		Type:      "schedule",
		Date:      "2026-06-17T10:00:00",
		ShortLink: false,
		Tags:      []TagInput{},
		Posts: []PostInput{
			{
				Integration: IntegrationRef{ID: "integration_1"},
				Settings:    map[string]any{},
				Value:       []PostContent{{Content: "First", Image: []MediaInput{}}},
			},
		},
	}, CreationMethodWeb)
	if err != nil {
		t.Fatalf("create post: %v", err)
	}
	if len(starter.started) != 1 {
		t.Fatalf("expected workflow start through constructor, got %#v", starter.started)
	}
}

func TestServiceCreatePostDoesNotStartWorkflowForDraft(t *testing.T) {
	store := &recordingStore{
		integrations: map[string]Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		upsertResults: []PostRow{{ID: "post_1"}},
	}
	starter := &recordingWorkflowStarter{}
	service := NewService(store)
	service.workflowStarter = starter

	_, err := service.CreatePost(context.Background(), "org_1", CreatePostRequest{
		Type:      "draft",
		Date:      "2026-06-17T10:00:00",
		ShortLink: false,
		Tags:      []TagInput{},
		Posts: []PostInput{
			{
				Integration: IntegrationRef{ID: "integration_1"},
				Settings:    map[string]any{},
				Value:       []PostContent{{Content: "First", Image: []MediaInput{}}},
			},
		},
	}, CreationMethodWeb)
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}

	if len(starter.started) != 0 {
		t.Fatalf("expected no workflow start for draft, got %#v", starter.started)
	}
}

func TestServiceCreatePostDoesNotFailWhenWorkflowStartFails(t *testing.T) {
	store := &recordingStore{
		integrations: map[string]Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		upsertResults: []PostRow{{ID: "post_1"}},
	}
	starter := &recordingWorkflowStarter{err: errors.New("temporal unavailable")}
	service := NewServiceWithWorkflowStarter(store, starter)

	got, err := service.CreatePost(context.Background(), "org_1", CreatePostRequest{
		Type:      "schedule",
		Date:      "2026-06-17T10:00:00",
		ShortLink: false,
		Tags:      []TagInput{},
		Posts: []PostInput{
			{
				Integration: IntegrationRef{ID: "integration_1"},
				Settings:    map[string]any{},
				Value:       []PostContent{{Content: "First", Image: []MediaInput{}}},
			},
		},
	}, CreationMethodWeb)
	if err != nil {
		t.Fatalf("expected create post to ignore workflow starter errors, got %v", err)
	}
	if len(got) != 1 || got[0].PostID != "post_1" {
		t.Fatalf("expected created post mapping despite workflow error, got %#v", got)
	}
	if len(starter.started) != 1 {
		t.Fatalf("expected one attempted workflow start, got %#v", starter.started)
	}
}

func TestServiceCalendarReturnsMinifiedPostsContract(t *testing.T) {
	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &recordingStore{
		calendarResult: []PostRow{
			{
				ID:             "post_1",
				Content:        "Scheduled content",
				PublishDate:    publishDate,
				State:          StateQueue,
				Group:          "group_1",
				CreationMethod: CreationMethodWeb,
				Integration: Integration{
					ID:                 "integration_1",
					ProviderIdentifier: "mock",
					Name:               "Mock Channel",
					Picture:            "/no-picture.jpg",
				},
				Tags: []any{},
			},
		},
	}
	service := NewService(store)

	got, err := service.Calendar(context.Background(), "org_1", CalendarQuery{
		StartDate: "2026-06-17T00:00:00Z",
		EndDate:   "2026-06-18T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("calendar: %v", err)
	}

	if store.calendarOrgID != "org_1" {
		t.Fatalf("expected calendar org_1, got %q", store.calendarOrgID)
	}
	if len(got.Posts) != 1 {
		t.Fatalf("expected one minified post, got %#v", got)
	}
	post := got.Posts[0]
	if post.ID != "post_1" || post.Content != "Scheduled content" || !post.PublishDate.Equal(publishDate) {
		t.Fatalf("unexpected minified post fields: %#v", post)
	}
	if post.Integration.ID != "integration_1" || post.Integration.ProviderIdentifier != "mock" {
		t.Fatalf("unexpected minified integration: %#v", post.Integration)
	}
}

func TestServiceListReturnsMinifiedPaginatedContract(t *testing.T) {
	store := &recordingStore{
		listResult: ListResult{
			Posts: []PostRow{
				{
					ID:          "post_1",
					Content:     "Scheduled content",
					PublishDate: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
					State:       StateQueue,
					Group:       "group_1",
					Integration: Integration{
						ID:                 "integration_1",
						ProviderIdentifier: "mock",
						Name:               "Mock Channel",
					},
					Tags: []any{},
				},
			},
			Total:   1,
			Page:    0,
			Limit:   100,
			HasMore: false,
		},
	}
	service := NewService(store)

	got, err := service.List(context.Background(), "org_1", ListQuery{Page: 0, Limit: 100, State: "all"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	if store.listOrgID != "org_1" {
		t.Fatalf("expected list org_1, got %q", store.listOrgID)
	}
	if got.Total != 1 || got.Page != 0 || got.Limit != 100 || got.HasMore {
		t.Fatalf("unexpected pagination: %#v", got)
	}
	if len(got.Posts) != 1 || got.Posts[0].ID != "post_1" || got.Posts[0].Integration.Name != "Mock Channel" {
		t.Fatalf("unexpected minified list posts: %#v", got.Posts)
	}
}

func TestServiceOldPostsReturnsStoreRows(t *testing.T) {
	store := &recordingStore{
		oldPostsResult: []PostRow{
			{
				ID:          "post_1",
				Content:     "Previous post",
				PublishDate: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
				State:       StatePublished,
				Integration: Integration{
					ID:                 "integration_1",
					Name:               "Mock Channel",
					ProviderIdentifier: "mock",
					Picture:            "/picture.png",
					Type:               "social",
				},
			},
		},
	}
	service := NewService(store)

	got, err := service.OldPosts(context.Background(), "org_1", "2026-06-18T00:00:00")
	if err != nil {
		t.Fatalf("old posts: %v", err)
	}

	if store.oldPostsOrgID != "org_1" || store.oldPostsDate != "2026-06-18T00:00:00" {
		t.Fatalf("unexpected old posts lookup org=%q date=%q", store.oldPostsOrgID, store.oldPostsDate)
	}
	if len(got) != 1 || got[0].Integration.Type != "social" {
		t.Fatalf("unexpected old posts: %#v", got)
	}
}

func TestServiceFindSlotReturnsNextUtcHourInPostizFormat(t *testing.T) {
	service := NewService(&recordingStore{})
	service.now = func() time.Time {
		return time.Date(2026, 6, 16, 12, 34, 56, 0, time.UTC)
	}

	got := service.FindSlot(context.Background(), "org_1", "")

	if got != "2026-06-16T13:00:00" {
		t.Fatalf("expected next-hour Postiz date, got %q", got)
	}
}

func TestServiceGenerateStreamReturnsFrontendEventContract(t *testing.T) {
	service := NewService(&recordingStore{})
	service.now = func() time.Time {
		return time.Date(2026, 6, 16, 12, 34, 56, 0, time.UTC)
	}

	got, err := service.GenerateStream(context.Background(), "org_1", GeneratorRequest{
		Research:  "Launch notes need a useful social summary. Include one clear lesson.",
		Format:    "thread_short",
		Tone:      "personal",
		IsPicture: true,
	})
	if err != nil {
		t.Fatalf("generate stream: %v", err)
	}
	if len(got) == 0 || got[0].Name != "agent" || got[len(got)-1].Name != "post-time" {
		t.Fatalf("unexpected event ordering: %#v", got)
	}
	if !generatorEventsContain(got, "generate-picture") || !generatorEventsContain(got, "upload-pictures") {
		t.Fatalf("expected picture progress events, got %#v", got)
	}
	output, ok := got[len(got)-1].Data.Output.(GeneratorOutput)
	if !ok {
		t.Fatalf("expected final GeneratorOutput, got %#v", got[len(got)-1].Data.Output)
	}
	if output.Hook == "" || output.Date != "2026-06-16T13:00:00" || len(output.Content) < 2 {
		t.Fatalf("unexpected final output: %#v", output)
	}
	if output.Content[0].Prompt == "" {
		t.Fatalf("expected picture prompt on generated content: %#v", output.Content[0])
	}
}

func generatorEventsContain(events []GeneratorEvent, name string) bool {
	for _, event := range events {
		if event.Name == name {
			return true
		}
	}
	return false
}

func TestServiceGetByGroupReturnsEditorDetailShape(t *testing.T) {
	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &recordingStore{
		detailByGroup: map[string][]PostRow{
			"group_1": {
				{
					ID:             "post_1",
					Content:        "First",
					PublishDate:    publishDate,
					State:          StateQueue,
					Group:          "group_1",
					IntegrationID:  "integration_1",
					Image:          `[{"id":"media_1","path":"/uploads/media.png"}]`,
					Settings:       `{"__type":"mock","title":"Launch"}`,
					CreationMethod: CreationMethodWeb,
					Integration: Integration{
						ID:                 "integration_1",
						ProviderIdentifier: "mock",
						Name:               "Mock Channel",
						Picture:            "/no-picture.jpg",
					},
					Tags: []any{},
				},
				{
					ID:            "post_2",
					Content:       "Thread",
					PublishDate:   publishDate,
					State:         StateQueue,
					Group:         "group_1",
					IntegrationID: "integration_1",
					ParentPostID:  "post_1",
					Image:         `[]`,
					Settings:      `{"__type":"mock","title":"Launch"}`,
					Tags:          []any{},
				},
			},
		},
	}
	service := NewService(store)

	got, err := service.GetByGroup(context.Background(), "org_1", "group_1")
	if err != nil {
		t.Fatalf("get by group: %v", err)
	}

	if store.detailGroupOrgID != "org_1" || store.detailGroup != "group_1" {
		t.Fatalf("unexpected detail lookup org=%q group=%q", store.detailGroupOrgID, store.detailGroup)
	}
	if got.Group != "group_1" || got.Integration != "integration_1" || got.IntegrationPicture != "/no-picture.jpg" {
		t.Fatalf("unexpected wrapper fields: %#v", got)
	}
	if got.Settings["__type"] != "mock" || got.Settings["title"] != "Launch" {
		t.Fatalf("unexpected parsed settings: %#v", got.Settings)
	}
	if len(got.Posts) != 2 {
		t.Fatalf("expected two posts, got %#v", got.Posts)
	}
	if got.Posts[0].Image == nil || len(got.Posts[0].Image) != 1 || got.Posts[0].Image[0]["path"] != "/uploads/media.png" {
		t.Fatalf("expected parsed image list, got %#v", got.Posts[0].Image)
	}
	if got.Posts[1].ParentPostID != "post_1" {
		t.Fatalf("expected child post parent id, got %#v", got.Posts[1])
	}
}

func TestServiceGetByIDReturnsEditorDetailShape(t *testing.T) {
	store := &recordingStore{
		detailByID: map[string][]PostRow{
			"post_1": {
				{
					ID:            "post_1",
					Content:       "First",
					State:         StateQueue,
					Group:         "group_1",
					IntegrationID: "integration_1",
					Image:         `[]`,
					Settings:      `{"__type":"mock"}`,
					Integration: Integration{
						ID:                 "integration_1",
						ProviderIdentifier: "mock",
						Name:               "Mock Channel",
					},
					Tags: []any{},
				},
			},
		},
	}
	service := NewService(store)

	got, err := service.GetByID(context.Background(), "org_1", "post_1")
	if err != nil {
		t.Fatalf("get by id: %v", err)
	}

	if store.detailIDOrgID != "org_1" || store.detailID != "post_1" {
		t.Fatalf("unexpected detail lookup org=%q id=%q", store.detailIDOrgID, store.detailID)
	}
	if got.Group != "group_1" || got.Integration != "integration_1" || len(got.Posts) != 1 {
		t.Fatalf("unexpected detail body: %#v", got)
	}
}

func TestServicePreviewReturnsPublicThreadRows(t *testing.T) {
	store := &recordingStore{
		publicByID: map[string][]PostRow{
			"post_1": {
				{
					ID:      "post_1",
					Content: "Preview",
					State:   StatePublished,
					Group:   "group_1",
					Image:   `[{"path":"/uploads/media.png"}]`,
					Integration: Integration{
						ID:                 "integration_1",
						ProviderIdentifier: "mock",
						Name:               "Mock Channel",
						Picture:            "/picture.png",
						Profile:            "mock.profile",
					},
				},
			},
		},
	}
	service := NewService(store)

	got, err := service.Preview(context.Background(), "post_1")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}

	if store.publicPostID != "post_1" {
		t.Fatalf("unexpected preview lookup id=%q", store.publicPostID)
	}
	if len(got) != 1 || got[0].ID != "post_1" || got[0].Image != `[{"path":"/uploads/media.png"}]` {
		t.Fatalf("unexpected preview rows: %#v", got)
	}
	if got[0].Integration.Profile != "mock.profile" {
		t.Fatalf("expected integration profile, got %#v", got[0].Integration)
	}
}

func TestServiceDebugExportReturnsDraftPayloadWithErrors(t *testing.T) {
	publishDate := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	errorDate := time.Date(2026, 6, 17, 10, 1, 0, 0, time.UTC)
	store := &recordingStore{
		detailByGroup: map[string][]PostRow{
			"group_1": {
				{
					ID:          "post_1",
					Content:     "Root",
					PublishDate: publishDate,
					State:       StateError,
					Group:       "group_1",
					Settings:    `{"__type":"mock"}`,
					Image:       `[{"path":"/uploads/root.png"}]`,
					Error:       "provider failed",
					Integration: Integration{
						ID:                 "integration_1",
						ProviderIdentifier: "mock",
						Name:               "Mock Channel",
					},
					Tags: []any{
						map[string]any{"tag": map[string]any{"id": "tag_1", "name": "Launch"}},
					},
				},
				{
					ID:           "post_2",
					Content:      "Reply",
					PublishDate:  publishDate,
					State:        StateQueue,
					Group:        "group_1",
					ParentPostID: "post_1",
					Delay:        3,
					Settings:     `{"__type":"mock"}`,
					Image:        `[]`,
					Integration: Integration{
						ID:                 "integration_1",
						ProviderIdentifier: "mock",
						Name:               "Mock Channel",
					},
				},
			},
		},
		errorsResult: []PostError{{Message: "failed", Platform: "mock", Body: "{}", CreatedAt: errorDate}},
	}
	service := NewService(store)
	service.now = func() time.Time { return time.Date(2026, 6, 17, 11, 0, 0, 0, time.UTC) }

	got, err := service.DebugExport(context.Background(), "org_1", "group_1")
	if err != nil {
		t.Fatalf("debug export: %v", err)
	}

	if store.detailGroupOrgID != "org_1" || store.detailGroup != "group_1" {
		t.Fatalf("unexpected group lookup: org=%q group=%q", store.detailGroupOrgID, store.detailGroup)
	}
	if len(store.errorPostIDs) != 2 || store.errorPostIDs[0] != "post_1" || store.errorPostIDs[1] != "post_2" {
		t.Fatalf("unexpected error post IDs: %#v", store.errorPostIDs)
	}
	if got.Type != "draft" || got.ShortLink || got.Date == "" || len(got.Posts) != 1 {
		t.Fatalf("unexpected debug export envelope: %#v", got)
	}
	if got.Posts[0].Integration.ID != "REPLACE_WITH_LOCAL_INTEGRATION_ID" || got.Posts[0].Settings["__type"] != "mock" {
		t.Fatalf("unexpected debug export post: %#v", got.Posts[0])
	}
	if len(got.Posts[0].Value) != 2 || got.Posts[0].Value[1].Delay != 3 || len(got.Posts[0].Value[0].Image) != 1 {
		t.Fatalf("unexpected debug export values: %#v", got.Posts[0].Value)
	}
	if len(got.Tags) != 1 || got.Tags[0].Value != "tag_1" || got.Tags[0].Label != "Launch" {
		t.Fatalf("unexpected debug tags: %#v", got.Tags)
	}
	if got.Debug.ProviderIdentifier != "mock" || got.Debug.ProviderName != "Mock Channel" || got.Debug.Error != "provider failed" || len(got.Debug.Errors) != 1 {
		t.Fatalf("unexpected debug metadata: %#v", got.Debug)
	}
}

func TestServiceDeletePostSoftDeletesGroupAndTerminatesWorkflow(t *testing.T) {
	store := &recordingStore{
		deletedPostByGroup: map[string]*DeletedPost{
			"group_1": {ID: "post_1"},
		},
	}
	starter := &recordingWorkflowStarter{}
	service := NewServiceWithWorkflowStarter(store, starter)

	got, err := service.DeletePost(context.Background(), "org_1", "group_1")
	if err != nil {
		t.Fatalf("delete post: %v", err)
	}

	if !got.Error {
		t.Fatalf("expected legacy error=true response, got %#v", got)
	}
	if store.deleteOrgID != "org_1" || store.deleteGroup != "group_1" {
		t.Fatalf("unexpected delete lookup org=%q group=%q", store.deleteOrgID, store.deleteGroup)
	}
	if len(starter.terminated) != 1 || starter.terminated[0] != "post_1" {
		t.Fatalf("expected workflow termination for root post, got %#v", starter.terminated)
	}
}

func TestServiceChangeDateSchedulesPostAndStartsWorkflow(t *testing.T) {
	publishDate := time.Date(2026, 6, 18, 9, 30, 0, 0, time.UTC)
	store := &recordingStore{
		changeDateResult: PostRow{
			ID:            "post_1",
			State:         StateQueue,
			PublishDate:   publishDate,
			IntegrationID: "integration_1",
			Integration: Integration{
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
	}
	starter := &recordingWorkflowStarter{}
	service := NewServiceWithWorkflowStarter(store, starter)

	got, err := service.ChangeDate(context.Background(), "org_1", "post_1", ChangeDateRequest{
		Date:   "2026-06-18T09:30:00",
		Action: "schedule",
	})
	if err != nil {
		t.Fatalf("change date: %v", err)
	}

	if store.changeDateOrgID != "org_1" || store.changeDatePostID != "post_1" || !store.changeDateValue.Equal(publishDate) || store.changeDateAction != "schedule" {
		t.Fatalf("unexpected change date args: org=%q post=%q date=%s action=%q", store.changeDateOrgID, store.changeDatePostID, store.changeDateValue, store.changeDateAction)
	}
	if got.ID != "post_1" || got.State != StateQueue {
		t.Fatalf("unexpected changed post: %#v", got)
	}
	if len(starter.started) != 1 || starter.started[0] != (StartPostWorkflowRequest{OrganizationID: "org_1", PostID: "post_1", TaskQueue: "mock", State: StateQueue}) {
		t.Fatalf("expected restarted workflow, got %#v", starter.started)
	}
}

func TestServiceUpdateReleaseIDDelegatesToStore(t *testing.T) {
	releaseID := "provider-post-1"
	store := &recordingStore{
		updateReleaseResult: PostRow{
			ID:        "post_1",
			ReleaseID: &releaseID,
		},
	}
	service := NewService(store)

	got, err := service.UpdateReleaseID(context.Background(), "org_1", "post_1", releaseID)
	if err != nil {
		t.Fatalf("update release id: %v", err)
	}

	if store.updateReleaseOrgID != "org_1" || store.updateReleasePostID != "post_1" || store.updateReleaseID != releaseID {
		t.Fatalf("unexpected update release args: org=%q post=%q release=%q", store.updateReleaseOrgID, store.updateReleasePostID, store.updateReleaseID)
	}
	if got.ReleaseID == nil || *got.ReleaseID != releaseID {
		t.Fatalf("unexpected updated post: %#v", got)
	}
}

func TestServiceChangePostStatusSchedulesAndStartsWorkflow(t *testing.T) {
	store := &recordingStore{
		changeStatusResult: PostRow{
			ID:    "post_1",
			State: StateQueue,
			Integration: Integration{
				ProviderIdentifier: "mock",
			},
		},
	}
	starter := &recordingWorkflowStarter{}
	service := NewServiceWithWorkflowStarter(store, starter)

	got, err := service.ChangePostStatus(context.Background(), "org_1", "post_1", PostStatusRequest{Status: "schedule"})
	if err != nil {
		t.Fatalf("change post status: %v", err)
	}
	if got.ID != "post_1" || got.State != StateQueue {
		t.Fatalf("unexpected status response: %#v", got)
	}
	if store.changeStatusOrgID != "org_1" || store.changeStatusPostID != "post_1" || store.changeStatusState != StateQueue {
		t.Fatalf("unexpected change status args: %#v", store)
	}
	if len(starter.started) != 1 || starter.started[0] != (StartPostWorkflowRequest{OrganizationID: "org_1", PostID: "post_1", TaskQueue: "mock", State: StateQueue}) {
		t.Fatalf("expected workflow start, got %#v", starter.started)
	}
}

func TestServiceChangePostStatusRejectsInvalidStatus(t *testing.T) {
	store := &recordingStore{}
	service := NewService(store)

	_, err := service.ChangePostStatus(context.Background(), "org_1", "post_1", PostStatusRequest{Status: "publish"})
	if !errors.Is(err, ErrInvalidPost) {
		t.Fatalf("expected ErrInvalidPost, got %v", err)
	}
	if store.changeStatusPostID != "" {
		t.Fatalf("did not expect store call: %#v", store)
	}
}

func TestServiceTagCRUDDelegatesToStore(t *testing.T) {
	store := &recordingStore{
		tags: []Tag{{ID: "tag_1", Name: "Launch", Color: "#ff0000", OrgID: "org_1"}},
		createTagResult: Tag{
			ID:    "tag_2",
			Name:  "Roadmap",
			Color: "#00ff00",
			OrgID: "org_1",
		},
		editTagResult: Tag{
			ID:    "tag_1",
			Name:  "Updated",
			Color: "#0000ff",
			OrgID: "org_1",
		},
		deleteTagResult: Tag{
			ID:        "tag_1",
			Name:      "Updated",
			Color:     "#0000ff",
			OrgID:     "org_1",
			DeletedAt: timePointer(time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)),
		},
	}
	service := NewService(store)

	tags, err := service.Tags(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("list tags: %v", err)
	}
	if store.tagsOrgID != "org_1" || len(tags.Tags) != 1 || tags.Tags[0].Name != "Launch" {
		t.Fatalf("unexpected tags: org=%q tags=%#v", store.tagsOrgID, tags)
	}

	created, err := service.CreateTag(context.Background(), "org_1", TagRequest{Name: "Roadmap", Color: "#00ff00"})
	if err != nil {
		t.Fatalf("create tag: %v", err)
	}
	if store.createTagOrgID != "org_1" || store.createTagRequest.Name != "Roadmap" || created.ID != "tag_2" {
		t.Fatalf("unexpected create tag: org=%q req=%#v tag=%#v", store.createTagOrgID, store.createTagRequest, created)
	}

	updated, err := service.EditTag(context.Background(), "org_1", "tag_1", TagRequest{Name: "Updated", Color: "#0000ff"})
	if err != nil {
		t.Fatalf("edit tag: %v", err)
	}
	if store.editTagOrgID != "org_1" || store.editTagID != "tag_1" || updated.Name != "Updated" {
		t.Fatalf("unexpected edit tag: org=%q id=%q tag=%#v", store.editTagOrgID, store.editTagID, updated)
	}

	deleted, err := service.DeleteTag(context.Background(), "org_1", "tag_1")
	if err != nil {
		t.Fatalf("delete tag: %v", err)
	}
	if store.deleteTagOrgID != "org_1" || store.deleteTagID != "tag_1" || deleted.DeletedAt == nil {
		t.Fatalf("unexpected delete tag: org=%q id=%q tag=%#v", store.deleteTagOrgID, store.deleteTagID, deleted)
	}
}

func TestServiceShouldShortlinkMatchesProviderConfiguration(t *testing.T) {
	clearShortlinkEnv(t)
	service := NewService(&recordingStore{})

	if got := service.ShouldShortlink([]string{"Visit https://example.com"}); got.Ask {
		t.Fatalf("expected no prompt without provider env, got %#v", got)
	}

	t.Setenv("DUB_TOKEN", "token")
	t.Setenv("DUB_SHORT_LINK_DOMAIN", "dub.sh")
	if got := service.ShouldShortlink([]string{"Visit https://example.com"}); !got.Ask {
		t.Fatalf("expected prompt for unshortened URL with provider env, got %#v", got)
	}
	if got := service.ShouldShortlink([]string{"Already https://dub.sh/abc"}); got.Ask {
		t.Fatalf("expected no prompt for provider URL, got %#v", got)
	}
}

func TestServiceGeneratePostsDraftCreatesDraftsForActiveIntegrations(t *testing.T) {
	store := &recordingStore{
		integrations: map[string]Integration{
			"integration_1": {
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		activeIntegrations: []Integration{
			{
				ID:                 "integration_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		upsertResults: []PostRow{
			{ID: "post_1"},
			{ID: "post_2"},
		},
	}
	service := NewService(store)
	service.now = func() time.Time { return time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC) }
	service.groupGenerator = func() string { return "generated_group_1" }

	err := service.GeneratePostsDraft(context.Background(), "org_1", GeneratedDraftRequest{
		Week:   25,
		Year:   2026,
		PostID: "source_post_1",
		Posts: []GeneratedPostGroup{
			{
				List: []GeneratedPostContent{
					{Post: "Generated hook"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("generate posts draft: %v", err)
	}

	if store.activeIntegrationsOrgID != "org_1" {
		t.Fatalf("expected active integration lookup for org_1, got %q", store.activeIntegrationsOrgID)
	}
	if len(store.upserts) != 2 {
		t.Fatalf("expected generated thread plus source link, got %#v", store.upserts)
	}
	first := store.upserts[0]
	if first.State != StateDraft || first.Group != "generated_group_1" || first.Content != "Generated hook" || first.ParentPostID != "" {
		t.Fatalf("unexpected generated first post: %#v", first)
	}
	if !first.PublishDate.Equal(time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected generated publish date: %s", first.PublishDate)
	}
	if first.Settings != `{"__type":"mock","subreddit":[],"tags":[],"title":""}` {
		t.Fatalf("unexpected generated settings: %q", first.Settings)
	}
	second := store.upserts[1]
	if second.ParentPostID != "post_1" || second.Content != "Check out the full story here:\nsource_post_1" {
		t.Fatalf("unexpected generated source post: %#v", second)
	}
}

func TestServiceSeparatePostsSplitsContentUnderLimit(t *testing.T) {
	service := NewService(&recordingStore{})

	got := service.SeparatePosts("Alpha beta gamma delta", 12)

	if len(got.Posts) < 2 {
		t.Fatalf("expected multiple posts, got %#v", got)
	}
	for _, post := range got.Posts {
		if len(post) > 12 {
			t.Fatalf("expected post under limit, got %q (%d)", post, len(post))
		}
	}
}

type recordingStore struct {
	integrations            map[string]Integration
	activeIntegrations      []Integration
	activeIntegrationsOrgID string
	upserts                 []UpsertPost
	upsertResults           []PostRow
	calendarOrgID           string
	calendarResult          []PostRow
	listOrgID               string
	listResult              ListResult
	oldPostsOrgID           string
	oldPostsDate            string
	oldPostsResult          []PostRow
	detailGroupOrgID        string
	detailGroup             string
	detailByGroup           map[string][]PostRow
	detailIDOrgID           string
	detailID                string
	detailByID              map[string][]PostRow
	publicPostID            string
	publicByID              map[string][]PostRow
	errorPostIDs            []string
	errorsResult            []PostError
	deleteOrgID             string
	deleteGroup             string
	deletedPostByGroup      map[string]*DeletedPost
	changeDateOrgID         string
	changeDatePostID        string
	changeDateValue         time.Time
	changeDateAction        string
	changeDateResult        PostRow
	updateReleaseOrgID      string
	updateReleasePostID     string
	updateReleaseID         string
	updateReleaseResult     PostRow
	changeStatusOrgID       string
	changeStatusPostID      string
	changeStatusState       string
	changeStatusResult      PostRow
	tags                    []Tag
	tagsOrgID               string
	createTagOrgID          string
	createTagRequest        TagRequest
	createTagResult         Tag
	editTagOrgID            string
	editTagID               string
	editTagRequest          TagRequest
	editTagResult           Tag
	deleteTagOrgID          string
	deleteTagID             string
	deleteTagResult         Tag
}

type recordingWorkflowStarter struct {
	started    []StartPostWorkflowRequest
	terminated []string
	err        error
}

type recordingReviewSubmitter struct {
	submission ReviewSubmission
	result     ReviewSubmissionResult
	err        error
}

func (s *recordingReviewSubmitter) SubmitPostReview(_ context.Context, req ReviewSubmission) (ReviewSubmissionResult, error) {
	s.submission = req
	return s.result, s.err
}

func (s *recordingWorkflowStarter) StartPostWorkflow(_ context.Context, req StartPostWorkflowRequest) error {
	s.started = append(s.started, req)
	return s.err
}

func (s *recordingWorkflowStarter) TerminatePostWorkflow(_ context.Context, postID string) error {
	s.terminated = append(s.terminated, postID)
	return s.err
}

func (s *recordingStore) IntegrationByID(_ context.Context, orgID string, integrationID string) (*Integration, error) {
	integration, ok := s.integrations[integrationID]
	if !ok {
		return nil, nil
	}
	integration.OrganizationID = orgID
	return &integration, nil
}

func (s *recordingStore) ActiveIntegrations(_ context.Context, orgID string) ([]Integration, error) {
	s.activeIntegrationsOrgID = orgID
	if s.activeIntegrations != nil {
		return s.activeIntegrations, nil
	}
	rows := make([]Integration, 0, len(s.integrations))
	for _, integration := range s.integrations {
		integration.OrganizationID = orgID
		rows = append(rows, integration)
	}
	return rows, nil
}

func (s *recordingStore) UpsertPost(_ context.Context, req UpsertPost) (PostRow, error) {
	s.upserts = append(s.upserts, req)
	if len(s.upsertResults) == 0 {
		return PostRow{ID: req.ID}, nil
	}
	result := s.upsertResults[0]
	s.upsertResults = s.upsertResults[1:]
	return result, nil
}

func (s *recordingStore) CalendarPosts(_ context.Context, orgID string, query CalendarQuery) ([]PostRow, error) {
	s.calendarOrgID = orgID
	return s.calendarResult, nil
}

func (s *recordingStore) ListPosts(_ context.Context, orgID string, query ListQuery) (ListResult, error) {
	s.listOrgID = orgID
	return s.listResult, nil
}

func (s *recordingStore) OldPosts(_ context.Context, orgID string, date string) ([]PostRow, error) {
	s.oldPostsOrgID = orgID
	s.oldPostsDate = date
	return s.oldPostsResult, nil
}

func (s *recordingStore) PostsByGroup(_ context.Context, orgID string, group string) ([]PostRow, error) {
	s.detailGroupOrgID = orgID
	s.detailGroup = group
	return s.detailByGroup[group], nil
}

func (s *recordingStore) PostThreadByID(_ context.Context, orgID string, postID string) ([]PostRow, error) {
	s.detailIDOrgID = orgID
	s.detailID = postID
	return s.detailByID[postID], nil
}

func (s *recordingStore) PublicPostThreadByID(_ context.Context, postID string) ([]PostRow, error) {
	s.publicPostID = postID
	return s.publicByID[postID], nil
}

func (s *recordingStore) ErrorsByPostIDs(_ context.Context, postIDs []string) ([]PostError, error) {
	s.errorPostIDs = append([]string{}, postIDs...)
	return s.errorsResult, nil
}

func (s *recordingStore) DeletePostGroup(_ context.Context, orgID string, group string) (*DeletedPost, error) {
	s.deleteOrgID = orgID
	s.deleteGroup = group
	return s.deletedPostByGroup[group], nil
}

func (s *recordingStore) ChangePostDate(_ context.Context, orgID string, postID string, date time.Time, action string) (PostRow, error) {
	s.changeDateOrgID = orgID
	s.changeDatePostID = postID
	s.changeDateValue = date
	s.changeDateAction = action
	return s.changeDateResult, nil
}

func (s *recordingStore) UpdateReleaseID(_ context.Context, orgID string, postID string, releaseID string) (PostRow, error) {
	s.updateReleaseOrgID = orgID
	s.updateReleasePostID = postID
	s.updateReleaseID = releaseID
	return s.updateReleaseResult, nil
}

func (s *recordingStore) ChangePostStatus(_ context.Context, orgID string, postID string, state string) (PostRow, error) {
	s.changeStatusOrgID = orgID
	s.changeStatusPostID = postID
	s.changeStatusState = state
	return s.changeStatusResult, nil
}

func (s *recordingStore) Tags(_ context.Context, orgID string) ([]Tag, error) {
	s.tagsOrgID = orgID
	return s.tags, nil
}

func (s *recordingStore) CreateTag(_ context.Context, orgID string, req TagRequest) (Tag, error) {
	s.createTagOrgID = orgID
	s.createTagRequest = req
	return s.createTagResult, nil
}

func (s *recordingStore) EditTag(_ context.Context, orgID string, id string, req TagRequest) (Tag, error) {
	s.editTagOrgID = orgID
	s.editTagID = id
	s.editTagRequest = req
	return s.editTagResult, nil
}

func (s *recordingStore) DeleteTag(_ context.Context, orgID string, id string) (Tag, error) {
	s.deleteTagOrgID = orgID
	s.deleteTagID = id
	return s.deleteTagResult, nil
}

func timePointer(value time.Time) *time.Time {
	return &value
}

func clearShortlinkEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"DUB_TOKEN",
		"DUB_SHORT_LINK_DOMAIN",
		"SHORT_IO_SECRET_KEY",
		"KUTT_API_KEY",
		"KUTT_SHORT_LINK_DOMAIN",
		"LINK_DRIP_API_KEY",
		"LINK_DRIP_SHORT_LINK_DOMAIN",
	} {
		t.Setenv(key, "")
	}
}
