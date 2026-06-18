package posts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	StateDraft        = "DRAFT"
	StateQueue        = "QUEUE"
	StatePublished    = "PUBLISHED"
	StateError        = "ERROR"
	CreationMethodWeb = "WEB"
)

var (
	ErrIntegrationNotFound = errors.New("integration not found")
	ErrInvalidPost         = errors.New("invalid post")
	shortlinkURLPattern    = regexp.MustCompile(`https?://(?:www\.)?[-a-zA-Z0-9@:%._+~#=]{1,256}\.[a-zA-Z0-9()]{1,6}\b(?:[-a-zA-Z0-9()@:%_+.~#?&//=]*)`)
)

type Store interface {
	IntegrationByID(ctx context.Context, orgID string, integrationID string) (*Integration, error)
	ActiveIntegrations(ctx context.Context, orgID string) ([]Integration, error)
	UpsertPost(ctx context.Context, req UpsertPost) (PostRow, error)
	CalendarPosts(ctx context.Context, orgID string, query CalendarQuery) ([]PostRow, error)
	ListPosts(ctx context.Context, orgID string, query ListQuery) (ListResult, error)
	OldPosts(ctx context.Context, orgID string, date string) ([]PostRow, error)
	PostsByGroup(ctx context.Context, orgID string, group string) ([]PostRow, error)
	PostThreadByID(ctx context.Context, orgID string, postID string) ([]PostRow, error)
	PublicPostThreadByID(ctx context.Context, postID string) ([]PostRow, error)
	ErrorsByPostIDs(ctx context.Context, postIDs []string) ([]PostError, error)
	DeletePostGroup(ctx context.Context, orgID string, group string) (*DeletedPost, error)
	ChangePostDate(ctx context.Context, orgID string, postID string, date time.Time, action string) (PostRow, error)
	ChangePostStatus(ctx context.Context, orgID string, postID string, state string) (PostRow, error)
	UpdateReleaseID(ctx context.Context, orgID string, postID string, releaseID string) (PostRow, error)
	Tags(ctx context.Context, orgID string) ([]Tag, error)
	CreateTag(ctx context.Context, orgID string, req TagRequest) (Tag, error)
	EditTag(ctx context.Context, orgID string, id string, req TagRequest) (Tag, error)
	DeleteTag(ctx context.Context, orgID string, id string) (Tag, error)
}

type Service struct {
	store           Store
	workflowStarter WorkflowStarter
	reviewSubmitter ReviewSubmitter
	idGenerator     func() string
	groupGenerator  func() string
	now             func() time.Time
}

type ReviewSubmitter interface {
	SubmitPostReview(ctx context.Context, req ReviewSubmission) (ReviewSubmissionResult, error)
}

type WorkflowStarter interface {
	StartPostWorkflow(ctx context.Context, req StartPostWorkflowRequest) error
}

type WorkflowTerminator interface {
	TerminatePostWorkflow(ctx context.Context, postID string) error
}

type StartPostWorkflowRequest struct {
	OrganizationID string
	PostID         string
	TaskQueue      string
	State          string
}

type ReviewSubmission struct {
	OrganizationID       string
	SubmittedByUserID    string
	Type                 string
	CreationMethod       string
	RequestedPublishDate time.Time
	RootPosts            []ReviewSubmissionPost
	Snapshot             string
}

type ReviewSubmissionPost struct {
	PostID             string `json:"postId"`
	IntegrationID      string `json:"integrationId"`
	IntegrationName    string `json:"integrationName"`
	ProviderIdentifier string `json:"providerIdentifier"`
	Group              string `json:"group"`
	Content            string `json:"content"`
}

type ReviewSubmissionResult struct {
	ReviewID string
	Status   string
}

type Integration struct {
	ID                 string `json:"id"`
	OrganizationID     string `json:"organizationId,omitempty"`
	ProviderIdentifier string `json:"providerIdentifier"`
	Name               string `json:"name"`
	Picture            string `json:"picture"`
	Profile            string `json:"profile,omitempty"`
	Type               string `json:"type,omitempty"`
}

type IntegrationRef struct {
	ID string `json:"id"`
}

type MediaInput struct {
	ID                 string `json:"id,omitempty"`
	Path               string `json:"path,omitempty"`
	Alt                string `json:"alt,omitempty"`
	Thumbnail          string `json:"thumbnail,omitempty"`
	ThumbnailTimestamp *int   `json:"thumbnailTimestamp,omitempty"`
}

type PostContent struct {
	ID      string       `json:"id,omitempty"`
	Content string       `json:"content"`
	Delay   int          `json:"delay"`
	Image   []MediaInput `json:"image"`
}

type PostInput struct {
	Group       string         `json:"group,omitempty"`
	Integration IntegrationRef `json:"integration"`
	Settings    map[string]any `json:"settings"`
	Value       []PostContent  `json:"value"`
}

type TagInput struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type TagRequest struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type Tag struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Color     string     `json:"color"`
	OrgID     string     `json:"orgId"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
	DeletedAt *time.Time `json:"deletedAt"`
}

type TagsResponse struct {
	Tags []Tag `json:"tags"`
}

type CreatePostRequest struct {
	Type              string      `json:"type"`
	Order             string      `json:"order,omitempty"`
	ShortLink         bool        `json:"shortLink"`
	Inter             int         `json:"inter,omitempty"`
	Date              string      `json:"date"`
	Tags              []TagInput  `json:"tags"`
	Posts             []PostInput `json:"posts"`
	SubmittedByUserID string      `json:"-"`
}

type ChangeDateRequest struct {
	Date   string `json:"date"`
	Action string `json:"action"`
}

type ShouldShortlinkRequest struct {
	Messages []string `json:"messages"`
}

type ShouldShortlinkResponse struct {
	Ask bool `json:"ask"`
}

type SeparatePostsRequest struct {
	Content string `json:"content"`
	Len     int    `json:"len"`
}

type SeparatePostsResponse struct {
	Posts []string `json:"posts"`
}

type GeneratorRequest struct {
	Research  string `json:"research"`
	IsPicture bool   `json:"isPicture"`
	Format    string `json:"format"`
	Tone      string `json:"tone"`
}

type GeneratorEvent struct {
	Name string             `json:"name"`
	Data GeneratorEventData `json:"data"`
}

type GeneratorEventData struct {
	Output any `json:"output"`
}

type GeneratorOutput struct {
	Hook    string                   `json:"hook"`
	Content []GeneratorOutputContent `json:"content"`
	Date    string                   `json:"date"`
}

type GeneratorOutputContent struct {
	Content string      `json:"content"`
	Website string      `json:"website,omitempty"`
	Prompt  string      `json:"prompt,omitempty"`
	Image   *MediaInput `json:"image,omitempty"`
}

type GeneratedDraftRequest struct {
	Posts  []GeneratedPostGroup `json:"posts"`
	Week   int                  `json:"week"`
	Year   int                  `json:"year"`
	URL    string               `json:"url"`
	PostID string               `json:"postId"`
}

type GeneratedPostGroup struct {
	List []GeneratedPostContent `json:"list"`
}

type GeneratedPostContent struct {
	Post string `json:"post"`
}

type ValidationItem struct {
	ID                string `json:"id"`
	Identifier        string `json:"identifier"`
	Name              string `json:"name"`
	Valid             bool   `json:"valid"`
	SettingsError     string `json:"settingsError"`
	Errors            any    `json:"errors"`
	EmptyContent      bool   `json:"emptyContent"`
	TooLong           bool   `json:"tooLong"`
	MaximumCharacters int    `json:"maximumCharacters,omitempty"`
}

type CreatePostResult struct {
	PostID       string `json:"postId"`
	Integration  string `json:"integration"`
	ReviewID     string `json:"reviewId,omitempty"`
	ReviewStatus string `json:"reviewStatus,omitempty"`
}

type DeletedPost struct {
	ID string `json:"id"`
}

type DeletePostResponse struct {
	Error bool `json:"error"`
}

type PostStatusRequest struct {
	Status string `json:"status"`
}

type PostStatusResponse struct {
	ID           string `json:"id"`
	State        string `json:"state"`
	ReviewID     string `json:"reviewId,omitempty"`
	ReviewStatus string `json:"reviewStatus,omitempty"`
}

type StatisticsResponse struct {
	Clicks []any `json:"clicks"`
}

type MissingContent struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

type DebugExport struct {
	Type      string            `json:"type"`
	ShortLink bool              `json:"shortLink"`
	Date      string            `json:"date"`
	Tags      []TagInput        `json:"tags"`
	Posts     []DebugExportPost `json:"posts"`
	Debug     DebugMetadata     `json:"_debug"`
}

type DebugExportPost struct {
	Integration IntegrationRef       `json:"integration"`
	Group       string               `json:"group"`
	Settings    map[string]any       `json:"settings"`
	Value       []DebugExportPostVal `json:"value"`
}

type DebugExportPostVal struct {
	Content string           `json:"content"`
	Image   []map[string]any `json:"image"`
	Delay   int              `json:"delay"`
}

type DebugMetadata struct {
	ProviderIdentifier  string             `json:"providerIdentifier,omitempty"`
	ProviderName        string             `json:"providerName,omitempty"`
	State               string             `json:"state,omitempty"`
	Error               string             `json:"error,omitempty"`
	Errors              []DebugExportError `json:"errors"`
	OriginalGroup       string             `json:"originalGroup"`
	OriginalPublishDate time.Time          `json:"originalPublishDate"`
	ExportedAt          string             `json:"exportedAt"`
}

type DebugExportError struct {
	Message   string    `json:"message"`
	Platform  string    `json:"platform"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

type PostError struct {
	Message   string
	Platform  string
	Body      string
	CreatedAt time.Time
}

type DetailResponse struct {
	Group              string         `json:"group"`
	Posts              []DetailPost   `json:"posts"`
	IntegrationPicture string         `json:"integrationPicture"`
	Integration        string         `json:"integration"`
	Settings           map[string]any `json:"settings"`
}

type DetailPost struct {
	ID                 string           `json:"id"`
	Content            string           `json:"content"`
	PublishDate        time.Time        `json:"publishDate"`
	ReleaseURL         *string          `json:"releaseURL"`
	ReleaseID          *string          `json:"releaseId"`
	State              string           `json:"state"`
	IntervalInDays     *int             `json:"intervalInDays"`
	Group              string           `json:"group"`
	Delay              int              `json:"delay"`
	CreationMethod     string           `json:"creationMethod"`
	IntegrationID      string           `json:"integrationId,omitempty"`
	ParentPostID       string           `json:"parentPostId,omitempty"`
	Image              []map[string]any `json:"image"`
	Settings           string           `json:"settings,omitempty"`
	Integration        Integration      `json:"integration,omitempty"`
	Tags               []any            `json:"tags"`
	ApprovedSubmitMode string           `json:"approvedSubmitForOrder,omitempty"`
}

type UpsertPost struct {
	ID             string
	OrganizationID string
	IntegrationID  string
	PublishDate    time.Time
	Content        string
	Delay          int
	Group          string
	ParentPostID   string
	State          string
	Image          string
	Settings       string
	CreationMethod string
	IntervalInDays *int
}

type PostRow struct {
	ID                 string      `json:"id"`
	Content            string      `json:"content"`
	PublishDate        time.Time   `json:"publishDate"`
	ReleaseURL         *string     `json:"releaseURL"`
	ReleaseID          *string     `json:"releaseId"`
	State              string      `json:"state"`
	IntervalInDays     *int        `json:"intervalInDays"`
	Group              string      `json:"group"`
	Delay              int         `json:"delay"`
	CreationMethod     string      `json:"creationMethod"`
	IntegrationID      string      `json:"integrationId,omitempty"`
	ParentPostID       string      `json:"parentPostId,omitempty"`
	Image              string      `json:"image,omitempty"`
	Settings           string      `json:"settings,omitempty"`
	Integration        Integration `json:"integration"`
	Tags               []any       `json:"tags"`
	ApprovedSubmitMode string      `json:"approvedSubmitForOrder,omitempty"`
	Error              string      `json:"error,omitempty"`
}

type CalendarQuery struct {
	StartDate string
	EndDate   string
	Customer  string
}

type ListQuery struct {
	Page     int
	Limit    int
	State    string
	Customer string
}

type ListResult struct {
	Posts   []PostRow
	Total   int
	Page    int
	Limit   int
	HasMore bool
}

type MinifiedCalendarResponse struct {
	Posts []MinifiedPost `json:"p"`
}

type MinifiedListResponse struct {
	Posts   []MinifiedPost `json:"p"`
	Total   int            `json:"t"`
	Page    int            `json:"pg"`
	Limit   int            `json:"l"`
	HasMore bool           `json:"hm"`
}

type MinifiedPost struct {
	ID             string              `json:"i"`
	Content        string              `json:"c"`
	PublishDate    time.Time           `json:"d"`
	ReleaseURL     *string             `json:"u,omitempty"`
	ReleaseID      *string             `json:"ri,omitempty"`
	State          string              `json:"s"`
	Group          string              `json:"g"`
	Tags           []any               `json:"tg"`
	Integration    MinifiedIntegration `json:"n"`
	IntervalInDays *int                `json:"iv,omitempty"`
	CreationMethod string              `json:"cm,omitempty"`
}

type MinifiedIntegration struct {
	ID                 string `json:"i"`
	ProviderIdentifier string `json:"pi"`
	Name               string `json:"n"`
	Picture            string `json:"p"`
}

func NewService(store Store) *Service {
	return &Service{
		store:          store,
		idGenerator:    newID,
		groupGenerator: newID,
		now:            time.Now,
	}
}

func NewServiceWithWorkflowStarter(store Store, starter WorkflowStarter) *Service {
	service := NewService(store)
	service.workflowStarter = starter
	return service
}

func (s *Service) SetReviewSubmitter(submitter ReviewSubmitter) {
	s.reviewSubmitter = submitter
}

func (s *Service) ValidatePosts(ctx context.Context, orgID string, inputs []PostInput) ([]ValidationItem, error) {
	items := make([]ValidationItem, 0, len(inputs))
	for _, input := range inputs {
		integration, err := s.store.IntegrationByID(ctx, orgID, input.Integration.ID)
		if err != nil {
			return nil, err
		}
		if integration == nil {
			return nil, ErrIntegrationNotFound
		}

		emptyContent := postInputEmpty(input)
		items = append(items, ValidationItem{
			ID:            integration.ID,
			Identifier:    integration.ProviderIdentifier,
			Name:          integration.Name,
			Valid:         !emptyContent,
			SettingsError: "",
			Errors:        true,
			EmptyContent:  emptyContent,
			TooLong:       false,
		})
	}

	return items, nil
}

func (s *Service) CreatePost(ctx context.Context, orgID string, req CreatePostRequest, creationMethod string) ([]CreatePostResult, error) {
	integrationsByID, err := s.integrationsForPosts(ctx, orgID, req.Posts)
	if err != nil {
		return nil, err
	}

	validation, err := s.validatePostsWithIntegrations(req.Posts, integrationsByID)
	if err != nil {
		return nil, err
	}
	for _, item := range validation {
		if item.EmptyContent || !item.Valid || item.Errors != true || item.TooLong {
			return nil, ErrInvalidPost
		}
	}

	publishDate, err := parsePostizDate(req.Date)
	if err != nil {
		return nil, err
	}
	if req.Type == "now" {
		publishDate = s.now().UTC().Truncate(time.Minute)
	}

	reviewRequired := s.reviewSubmitter != nil && reviewRequiredForType(req.Type)
	postState := stateForType(req.Type)
	if reviewRequired {
		postState = StateDraft
	}

	results := make([]CreatePostResult, 0, len(req.Posts))
	reviewPosts := make([]ReviewSubmissionPost, 0, len(req.Posts))
	for _, input := range req.Posts {
		integration := integrationsByID[input.Integration.ID]
		group := s.groupGenerator()
		if input.Group != "" {
			group = input.Group
		}

		settingsMap := map[string]any{}
		for key, value := range input.Settings {
			settingsMap[key] = value
		}
		settingsMap["__type"] = integration.ProviderIdentifier

		settings, err := marshalString(settingsMap)
		if err != nil {
			return nil, err
		}

		var firstPostID string
		var parentPostID string
		for _, value := range input.Value {
			images, err := marshalString(value.Image)
			if err != nil {
				return nil, err
			}
			postID := value.ID
			if postID == "" {
				postID = s.idGenerator()
			}

			row, err := s.store.UpsertPost(ctx, UpsertPost{
				ID:             postID,
				OrganizationID: orgID,
				IntegrationID:  input.Integration.ID,
				PublishDate:    publishDate,
				Content:        value.Content,
				Delay:          value.Delay,
				Group:          group,
				ParentPostID:   parentPostID,
				State:          postState,
				Image:          images,
				Settings:       settings,
				CreationMethod: creationMethod,
				IntervalInDays: intervalPointer(req.Inter),
			})
			if err != nil {
				return nil, err
			}

			if firstPostID == "" {
				firstPostID = row.ID
			}
			parentPostID = row.ID
		}

		if firstPostID != "" {
			results = append(results, CreatePostResult{
				PostID:      firstPostID,
				Integration: input.Integration.ID,
			})
			reviewPosts = append(reviewPosts, ReviewSubmissionPost{
				PostID:             firstPostID,
				IntegrationID:      input.Integration.ID,
				IntegrationName:    integration.Name,
				ProviderIdentifier: integration.ProviderIdentifier,
				Group:              group,
				Content:            firstContent(input.Value),
			})
			if s.workflowStarter != nil && !reviewRequired && stateForType(req.Type) != StateDraft && req.Type != "update" {
				_ = s.workflowStarter.StartPostWorkflow(ctx, StartPostWorkflowRequest{
					OrganizationID: orgID,
					PostID:         firstPostID,
					TaskQueue:      taskQueueForProvider(integration.ProviderIdentifier),
					State:          stateForType(req.Type),
				})
			}
		}
	}

	if reviewRequired && len(reviewPosts) > 0 {
		snapshot, err := reviewSnapshot(req, creationMethod, reviewPosts)
		if err != nil {
			return nil, err
		}
		review, err := s.reviewSubmitter.SubmitPostReview(ctx, ReviewSubmission{
			OrganizationID:       orgID,
			SubmittedByUserID:    req.SubmittedByUserID,
			Type:                 req.Type,
			CreationMethod:       creationMethod,
			RequestedPublishDate: publishDate,
			RootPosts:            reviewPosts,
			Snapshot:             snapshot,
		})
		if err != nil {
			return nil, err
		}
		for index := range results {
			results[index].ReviewID = review.ReviewID
			results[index].ReviewStatus = review.Status
		}
	}

	return results, nil
}

func (s *Service) GeneratePostsDraft(ctx context.Context, orgID string, req GeneratedDraftRequest) error {
	if len(req.Posts) == 0 || req.Week <= 0 || req.Year <= 0 {
		return ErrInvalidPost
	}

	integrations, err := s.store.ActiveIntegrations(ctx, orgID)
	if err != nil {
		return err
	}

	source := strings.TrimSpace(req.PostID)
	if source == "" {
		source = strings.TrimSpace(req.URL)
	}

	for integrationIndex, integration := range integrations {
		if integration.ProviderIdentifier == "reddit" {
			continue
		}
		for postIndex, generated := range req.Posts {
			if len(generated.List) == 0 {
				return ErrInvalidPost
			}

			values := make([]PostContent, 0, len(generated.List)+1)
			for _, item := range generated.List {
				values = append(values, PostContent{
					Content: item.Post,
					Delay:   0,
					Image:   []MediaInput{},
				})
			}
			values = append(values, PostContent{
				Content: "Check out the full story here:\n" + source,
				Delay:   0,
				Image:   []MediaInput{},
			})

			date := s.generatedDraftDate(req.Year, req.Week, integrationIndex, postIndex)
			_, err := s.CreatePost(ctx, orgID, CreatePostRequest{
				Type:      "draft",
				Date:      date.Format("2006-01-02T15:04:05"),
				Order:     "",
				ShortLink: false,
				Tags:      []TagInput{},
				Posts: []PostInput{
					{
						Group:       s.groupGenerator(),
						Integration: IntegrationRef{ID: integration.ID},
						Settings: map[string]any{
							"__type":    integration.ProviderIdentifier,
							"title":     "",
							"tags":      []any{},
							"subreddit": []any{},
						},
						Value: values,
					},
				},
			}, CreationMethodWeb)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *Service) integrationsForPosts(ctx context.Context, orgID string, inputs []PostInput) (map[string]Integration, error) {
	integrations := make(map[string]Integration, len(inputs))
	for _, input := range inputs {
		if _, ok := integrations[input.Integration.ID]; ok {
			continue
		}
		integration, err := s.store.IntegrationByID(ctx, orgID, input.Integration.ID)
		if err != nil {
			return nil, err
		}
		if integration == nil {
			return nil, ErrIntegrationNotFound
		}
		integrations[input.Integration.ID] = *integration
	}
	return integrations, nil
}

func (s *Service) validatePostsWithIntegrations(inputs []PostInput, integrations map[string]Integration) ([]ValidationItem, error) {
	items := make([]ValidationItem, 0, len(inputs))
	for _, input := range inputs {
		integration, ok := integrations[input.Integration.ID]
		if !ok {
			return nil, ErrIntegrationNotFound
		}

		emptyContent := postInputEmpty(input)
		items = append(items, ValidationItem{
			ID:            integration.ID,
			Identifier:    integration.ProviderIdentifier,
			Name:          integration.Name,
			Valid:         !emptyContent,
			SettingsError: "",
			Errors:        true,
			EmptyContent:  emptyContent,
			TooLong:       false,
		})
	}

	return items, nil
}

func (s *Service) Calendar(ctx context.Context, orgID string, query CalendarQuery) (MinifiedCalendarResponse, error) {
	rows, err := s.store.CalendarPosts(ctx, orgID, query)
	if err != nil {
		return MinifiedCalendarResponse{}, err
	}

	return MinifiedCalendarResponse{Posts: minifyPosts(rows)}, nil
}

func (s *Service) List(ctx context.Context, orgID string, query ListQuery) (MinifiedListResponse, error) {
	result, err := s.store.ListPosts(ctx, orgID, query)
	if err != nil {
		return MinifiedListResponse{}, err
	}

	return MinifiedListResponse{
		Posts:   minifyPosts(result.Posts),
		Total:   result.Total,
		Page:    result.Page,
		Limit:   result.Limit,
		HasMore: result.HasMore,
	}, nil
}

func (s *Service) OldPosts(ctx context.Context, orgID string, date string) ([]PostRow, error) {
	return s.store.OldPosts(ctx, orgID, date)
}

func (s *Service) FindSlot(_ context.Context, _ string, _ string) string {
	return s.now().UTC().Truncate(time.Hour).Add(time.Hour).Format("2006-01-02T15:04:00")
}

func (s *Service) GenerateStream(ctx context.Context, orgID string, req GeneratorRequest) ([]GeneratorEvent, error) {
	output := s.localGeneratorOutput(ctx, orgID, req)
	steps := []string{
		"agent",
		"research",
		"find-category",
		"find-topic",
		"find-popular-posts",
		"generate-hook",
		"generate-content",
	}
	if req.IsPicture {
		steps = append(steps, "generate-picture", "upload-pictures")
	}
	steps = append(steps, "post-time")

	events := make([]GeneratorEvent, 0, len(steps))
	for _, step := range steps {
		event := GeneratorEvent{
			Name: step,
			Data: GeneratorEventData{
				Output: map[string]any{},
			},
		}
		if step == "post-time" {
			event.Data.Output = output
		}
		events = append(events, event)
	}
	return events, nil
}

func (s *Service) localGeneratorOutput(ctx context.Context, orgID string, req GeneratorRequest) GeneratorOutput {
	research := normalizeWhitespace(req.Research)
	if research == "" {
		research = "Plan a clear social media update"
	}

	hookSubject := trimToWords(research, 12)
	if hookSubject == "" {
		hookSubject = "this update"
	}
	hook := "A practical update on " + strings.TrimSuffix(hookSubject, ".") + "."
	if req.Tone == "personal" {
		hook = "Here is what stands out about " + strings.TrimSuffix(hookSubject, ".") + "."
	}

	content := generatorContent(research, req)
	if len(content) == 0 {
		content = []GeneratorOutputContent{{Content: research}}
	}

	return GeneratorOutput{
		Hook:    hook,
		Content: content,
		Date:    s.FindSlot(ctx, orgID, ""),
	}
}

func generatorContent(research string, req GeneratorRequest) []GeneratorOutputContent {
	switch req.Format {
	case "thread_short", "thread_long":
		parts := splitGeneratorThread(research, req.Format == "thread_long")
		output := make([]GeneratorOutputContent, 0, len(parts))
		for _, part := range parts {
			output = append(output, generatorContentItem(part, req.IsPicture))
		}
		return output
	case "one_long":
		return []GeneratorOutputContent{generatorContentItem(longGeneratorContent(research, req.Tone), req.IsPicture)}
	default:
		return []GeneratorOutputContent{generatorContentItem(shortGeneratorContent(research, req.Tone), req.IsPicture)}
	}
}

func generatorContentItem(content string, isPicture bool) GeneratorOutputContent {
	item := GeneratorOutputContent{Content: strings.TrimSpace(content)}
	if isPicture {
		item.Prompt = "Clean editorial social media image about " + trimToWords(content, 12)
	}
	return item
}

func shortGeneratorContent(research string, tone string) string {
	prefix := "Use this to make the next step concrete: "
	if tone == "company" {
		prefix = "Use this update to make the next step concrete: "
	}
	return trimToRunes(prefix+strings.TrimSuffix(research, "."), 220)
}

func longGeneratorContent(research string, tone string) string {
	lead := "The main point is straightforward: "
	if tone == "company" {
		lead = "The main point for the team is straightforward: "
	}
	return lead + strings.TrimSuffix(research, ".") + ".\n\nTurn it into one clear action, one useful lesson, and one reason to keep following the work."
}

func splitGeneratorThread(research string, long bool) []string {
	sentences := splitSentences(research)
	if len(sentences) < 2 {
		chunkSize := 160
		if long {
			chunkSize = 260
		}
		sentences = splitByWords(research, chunkSize)
	}
	if len(sentences) < 2 {
		sentences = []string{
			research,
			"What matters now is turning that idea into a clear next step.",
		}
	}
	if len(sentences) > 5 {
		sentences = sentences[:5]
	}

	output := make([]string, 0, len(sentences))
	for index, sentence := range sentences {
		text := strings.TrimSpace(sentence)
		if text == "" {
			continue
		}
		if long {
			text = fmt.Sprintf("%d. %s", index+1, strings.TrimSuffix(text, ".")+".")
		}
		output = append(output, text)
	}
	return output
}

func splitSentences(value string) []string {
	var result []string
	start := 0
	for index, char := range value {
		if char != '.' && char != '!' && char != '?' {
			continue
		}
		part := strings.TrimSpace(value[start : index+1])
		if part != "" {
			result = append(result, part)
		}
		start = index + 1
	}
	if tail := strings.TrimSpace(value[start:]); tail != "" {
		result = append(result, tail)
	}
	return result
}

func splitByWords(value string, maxRunes int) []string {
	words := strings.Fields(value)
	var result []string
	var current []string
	currentLen := 0
	for _, word := range words {
		wordLen := len([]rune(word))
		if len(current) > 0 && currentLen+wordLen+1 > maxRunes {
			result = append(result, strings.Join(current, " "))
			current = nil
			currentLen = 0
		}
		current = append(current, word)
		currentLen += wordLen + 1
	}
	if len(current) > 0 {
		result = append(result, strings.Join(current, " "))
	}
	return result
}

func trimToWords(value string, maxWords int) string {
	words := strings.Fields(normalizeWhitespace(value))
	if len(words) > maxWords {
		words = words[:maxWords]
	}
	return strings.Join(words, " ")
}

func trimToRunes(value string, maxRunes int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= maxRunes {
		return string(runes)
	}
	return strings.TrimSpace(string(runes[:maxRunes-1])) + "."
}

func normalizeWhitespace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func (s *Service) GetByGroup(ctx context.Context, orgID string, group string) (DetailResponse, error) {
	rows, err := s.store.PostsByGroup(ctx, orgID, group)
	if err != nil {
		return DetailResponse{}, err
	}
	return detailResponseFromRows(rows)
}

func (s *Service) DebugExport(ctx context.Context, orgID string, group string) (DebugExport, error) {
	rows, err := s.store.PostsByGroup(ctx, orgID, group)
	if err != nil {
		return DebugExport{}, err
	}
	if len(rows) == 0 {
		return DebugExport{
			Type:      "draft",
			ShortLink: false,
			Tags:      []TagInput{},
			Posts:     []DebugExportPost{},
			Debug: DebugMetadata{
				Errors:        []DebugExportError{},
				OriginalGroup: group,
				ExportedAt:    s.now().UTC().Format(time.RFC3339Nano),
			},
		}, nil
	}

	arrangedRows := arrangeRowsByParent(rows, "")
	if len(arrangedRows) == 0 {
		arrangedRows = rows
	}

	postIDs := make([]string, 0, len(arrangedRows))
	values := make([]DebugExportPostVal, 0, len(arrangedRows))
	for _, row := range arrangedRows {
		postIDs = append(postIDs, row.ID)
		image, err := parseImage(row.Image)
		if err != nil {
			return DebugExport{}, err
		}
		values = append(values, DebugExportPostVal{
			Content: row.Content,
			Image:   image,
			Delay:   row.Delay,
		})
	}

	errors, err := s.store.ErrorsByPostIDs(ctx, postIDs)
	if err != nil {
		return DebugExport{}, err
	}
	debugErrors := make([]DebugExportError, 0, len(errors))
	for _, row := range errors {
		debugErrors = append(debugErrors, DebugExportError{
			Message:   row.Message,
			Platform:  row.Platform,
			Body:      row.Body,
			CreatedAt: row.CreatedAt,
		})
	}

	root := arrangedRows[0]
	settings, err := parseSettings(root.Settings)
	if err != nil {
		return DebugExport{}, err
	}

	return DebugExport{
		Type:      "draft",
		ShortLink: false,
		Date:      root.PublishDate.UTC().Format(time.RFC3339Nano),
		Tags:      debugTags(root.Tags),
		Posts: []DebugExportPost{
			{
				Integration: IntegrationRef{ID: "REPLACE_WITH_LOCAL_INTEGRATION_ID"},
				Group:       root.Group,
				Settings:    settings,
				Value:       values,
			},
		},
		Debug: DebugMetadata{
			ProviderIdentifier:  root.Integration.ProviderIdentifier,
			ProviderName:        root.Integration.Name,
			State:               root.State,
			Error:               root.Error,
			Errors:              debugErrors,
			OriginalGroup:       group,
			OriginalPublishDate: root.PublishDate,
			ExportedAt:          s.now().UTC().Format(time.RFC3339Nano),
		},
	}, nil
}

func (s *Service) GetByID(ctx context.Context, orgID string, postID string) (DetailResponse, error) {
	rows, err := s.store.PostThreadByID(ctx, orgID, postID)
	if err != nil {
		return DetailResponse{}, err
	}
	return detailResponseFromRows(rows)
}

func (s *Service) Preview(ctx context.Context, postID string) ([]PostRow, error) {
	rows, err := s.store.PublicPostThreadByID(ctx, postID)
	if err != nil {
		return nil, err
	}
	arrangedRows := arrangeRowsByParent(rows, "")
	if len(arrangedRows) == 0 {
		return rows, nil
	}
	return arrangedRows, nil
}

func (s *Service) DeletePost(ctx context.Context, orgID string, group string) (DeletePostResponse, error) {
	deleted, err := s.store.DeletePostGroup(ctx, orgID, group)
	if err != nil {
		return DeletePostResponse{}, err
	}
	if deleted != nil && deleted.ID != "" {
		if terminator, ok := s.workflowStarter.(WorkflowTerminator); ok {
			_ = terminator.TerminatePostWorkflow(ctx, deleted.ID)
		}
	}
	return DeletePostResponse{Error: true}, nil
}

func (s *Service) ChangeDate(ctx context.Context, orgID string, postID string, req ChangeDateRequest) (PostRow, error) {
	publishDate, err := parsePostizDate(req.Date)
	if err != nil {
		return PostRow{}, err
	}
	action := req.Action
	if action == "" {
		action = "schedule"
	}

	row, err := s.store.ChangePostDate(ctx, orgID, postID, publishDate, action)
	if err != nil {
		return PostRow{}, err
	}
	if s.workflowStarter != nil && action == "schedule" && row.State == StateQueue {
		_ = s.workflowStarter.StartPostWorkflow(ctx, StartPostWorkflowRequest{
			OrganizationID: orgID,
			PostID:         row.ID,
			TaskQueue:      taskQueueForProvider(row.Integration.ProviderIdentifier),
			State:          row.State,
		})
	}
	return row, nil
}

func (s *Service) Statistics(_ context.Context, _ string, _ string) StatisticsResponse {
	return StatisticsResponse{Clicks: []any{}}
}

func (s *Service) MissingContent(_ context.Context, _ string, _ string) []MissingContent {
	return []MissingContent{}
}

func (s *Service) ChangePostStatus(ctx context.Context, orgID string, postID string, req PostStatusRequest) (PostStatusResponse, error) {
	var state string
	switch req.Status {
	case "draft":
		state = StateDraft
	case "schedule":
		if s.reviewSubmitter != nil {
			return s.submitExistingPostForReview(ctx, orgID, postID)
		}
		state = StateQueue
	default:
		return PostStatusResponse{}, ErrInvalidPost
	}

	row, err := s.store.ChangePostStatus(ctx, orgID, postID, state)
	if err != nil {
		return PostStatusResponse{}, err
	}
	if s.workflowStarter != nil && row.State == StateQueue {
		_ = s.workflowStarter.StartPostWorkflow(ctx, StartPostWorkflowRequest{
			OrganizationID: orgID,
			PostID:         row.ID,
			TaskQueue:      taskQueueForProvider(row.Integration.ProviderIdentifier),
			State:          row.State,
		})
	}
	return PostStatusResponse{ID: row.ID, State: row.State}, nil
}

func (s *Service) submitExistingPostForReview(ctx context.Context, orgID string, postID string) (PostStatusResponse, error) {
	rows, err := s.store.PostThreadByID(ctx, orgID, postID)
	if err != nil {
		return PostStatusResponse{}, err
	}
	rows = arrangeRowsByParent(rows, "")
	if len(rows) == 0 {
		return PostStatusResponse{}, ErrInvalidPost
	}
	root := rows[0]
	row, err := s.store.ChangePostStatus(ctx, orgID, root.ID, StateDraft)
	if err != nil {
		return PostStatusResponse{}, err
	}
	snapshot, err := marshalString(map[string]any{
		"postId": root.ID,
		"thread": rows,
		"action": "schedule",
	})
	if err != nil {
		return PostStatusResponse{}, err
	}
	review, err := s.reviewSubmitter.SubmitPostReview(ctx, ReviewSubmission{
		OrganizationID:       orgID,
		Type:                 "schedule",
		CreationMethod:       root.CreationMethod,
		RequestedPublishDate: root.PublishDate,
		RootPosts: []ReviewSubmissionPost{
			{
				PostID:             root.ID,
				IntegrationID:      root.Integration.ID,
				IntegrationName:    root.Integration.Name,
				ProviderIdentifier: root.Integration.ProviderIdentifier,
				Group:              root.Group,
				Content:            root.Content,
			},
		},
		Snapshot: snapshot,
	})
	if err != nil {
		return PostStatusResponse{}, err
	}
	return PostStatusResponse{ID: row.ID, State: StateDraft, ReviewID: review.ReviewID, ReviewStatus: review.Status}, nil
}

func (s *Service) UpdateReleaseID(ctx context.Context, orgID string, postID string, releaseID string) (PostRow, error) {
	return s.store.UpdateReleaseID(ctx, orgID, postID, releaseID)
}

func (s *Service) Tags(ctx context.Context, orgID string) (TagsResponse, error) {
	tags, err := s.store.Tags(ctx, orgID)
	if err != nil {
		return TagsResponse{}, err
	}
	return TagsResponse{Tags: tags}, nil
}

func (s *Service) CreateTag(ctx context.Context, orgID string, req TagRequest) (Tag, error) {
	return s.store.CreateTag(ctx, orgID, req)
}

func (s *Service) EditTag(ctx context.Context, orgID string, id string, req TagRequest) (Tag, error) {
	return s.store.EditTag(ctx, orgID, id, req)
}

func (s *Service) DeleteTag(ctx context.Context, orgID string, id string) (Tag, error) {
	return s.store.DeleteTag(ctx, orgID, id)
}

func (s *Service) ShouldShortlink(messages []string) ShouldShortlinkResponse {
	domain := shortlinkDomain()
	if domain == "" {
		return ShouldShortlinkResponse{Ask: false}
	}

	urls := shortlinkURLPattern.FindAllString(strings.Join(messages, " "), -1)
	for _, url := range urls {
		if !strings.Contains(url, domain) {
			return ShouldShortlinkResponse{Ask: true}
		}
	}
	return ShouldShortlinkResponse{Ask: false}
}

func (s *Service) SeparatePosts(content string, maxLen int) SeparatePostsResponse {
	content = strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n"))
	if content == "" {
		return SeparatePostsResponse{Posts: []string{}}
	}
	if maxLen <= 0 || len(content) <= maxLen {
		return SeparatePostsResponse{Posts: []string{content}}
	}

	var posts []string
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		posts = append(posts, splitTextByLimit(line, maxLen)...)
	}
	return SeparatePostsResponse{Posts: posts}
}

func (s *Service) generatedDraftDate(year int, week int, integrationIndex int, postIndex int) time.Time {
	start := isoWeekStart(year, week)
	date := start.AddDate(0, 0, postIndex%7).
		Add(time.Duration(10+((integrationIndex+postIndex)%10)) * time.Hour)
	if !date.Before(s.now().UTC()) {
		return date
	}
	return s.now().UTC().Truncate(time.Hour).Add(time.Duration(1+postIndex+integrationIndex) * time.Hour)
}

func isoWeekStart(year int, week int) time.Time {
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, time.UTC)
	weekday := int(jan4.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	return jan4.AddDate(0, 0, -weekday+1).AddDate(0, 0, (week-1)*7)
}

func postInputEmpty(input PostInput) bool {
	for _, value := range input.Value {
		if strings.TrimSpace(value.Content) != "" || len(value.Image) > 0 {
			return false
		}
	}
	return true
}

func detailResponseFromRows(rows []PostRow) (DetailResponse, error) {
	if len(rows) == 0 {
		return DetailResponse{
			Posts:    []DetailPost{},
			Settings: map[string]any{},
		}, nil
	}

	arrangedRows := arrangeRowsByParent(rows, "")
	if len(arrangedRows) == 0 {
		arrangedRows = rows
	}

	posts := make([]DetailPost, 0, len(arrangedRows))
	for index, row := range arrangedRows {
		image, err := parseImage(row.Image)
		if err != nil {
			return DetailResponse{}, err
		}
		detail := DetailPost{
			ID:                 row.ID,
			Content:            row.Content,
			PublishDate:        row.PublishDate,
			ReleaseURL:         row.ReleaseURL,
			ReleaseID:          row.ReleaseID,
			State:              row.State,
			IntervalInDays:     row.IntervalInDays,
			Group:              row.Group,
			Delay:              row.Delay,
			CreationMethod:     row.CreationMethod,
			IntegrationID:      row.IntegrationID,
			ParentPostID:       row.ParentPostID,
			Image:              image,
			Settings:           row.Settings,
			Tags:               row.Tags,
			ApprovedSubmitMode: row.ApprovedSubmitMode,
		}
		if index == 0 {
			detail.Integration = row.Integration
		}
		posts = append(posts, detail)
	}

	settings, err := parseSettings(arrangedRows[0].Settings)
	if err != nil {
		return DetailResponse{}, err
	}

	return DetailResponse{
		Group:              arrangedRows[0].Group,
		Posts:              posts,
		IntegrationPicture: arrangedRows[0].Integration.Picture,
		Integration:        arrangedRows[0].IntegrationID,
		Settings:           settings,
	}, nil
}

func arrangeRowsByParent(rows []PostRow, parentID string) []PostRow {
	var arranged []PostRow
	for _, row := range rows {
		if row.ParentPostID != parentID {
			continue
		}
		arranged = append(arranged, row)
		arranged = append(arranged, arrangeRowsByParent(rows, row.ID)...)
	}
	return arranged
}

func parseImage(raw string) ([]map[string]any, error) {
	if strings.TrimSpace(raw) == "" {
		return []map[string]any{}, nil
	}
	var image []map[string]any
	if err := json.Unmarshal([]byte(raw), &image); err != nil {
		return nil, err
	}
	if image == nil {
		return []map[string]any{}, nil
	}
	return image, nil
}

func parseSettings(raw string) (map[string]any, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}, nil
	}
	var settings map[string]any
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return nil, err
	}
	if settings == nil {
		return map[string]any{}, nil
	}
	return settings, nil
}

func debugTags(tags []any) []TagInput {
	result := make([]TagInput, 0, len(tags))
	for _, item := range tags {
		outer, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tag, ok := outer["tag"].(map[string]any)
		if !ok {
			continue
		}
		id, _ := tag["id"].(string)
		name, _ := tag["name"].(string)
		if id == "" && name == "" {
			continue
		}
		result = append(result, TagInput{Value: id, Label: name})
	}
	return result
}

func shortlinkDomain() string {
	switch {
	case os.Getenv("DUB_TOKEN") != "":
		if domain := os.Getenv("DUB_SHORT_LINK_DOMAIN"); domain != "" {
			return domain
		}
		return "dub.sh"
	case os.Getenv("SHORT_IO_SECRET_KEY") != "":
		return "short.io"
	case os.Getenv("KUTT_API_KEY") != "":
		if domain := os.Getenv("KUTT_SHORT_LINK_DOMAIN"); domain != "" {
			return domain
		}
		return "kutt.it"
	case os.Getenv("LINK_DRIP_API_KEY") != "":
		if domain := os.Getenv("LINK_DRIP_SHORT_LINK_DOMAIN"); domain != "" {
			return domain
		}
		return "dripl.ink"
	default:
		return ""
	}
}

func splitTextByLimit(text string, maxLen int) []string {
	text = strings.TrimSpace(text)
	var chunks []string
	for len(text) > maxLen {
		boundary := strings.LastIndexAny(text[:maxLen+1], " \t")
		if boundary <= 0 {
			boundary = maxLen
		}
		chunk := strings.TrimSpace(text[:boundary])
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
		text = strings.TrimSpace(text[boundary:])
	}
	if text != "" {
		chunks = append(chunks, text)
	}
	return chunks
}

func minifyPosts(rows []PostRow) []MinifiedPost {
	posts := make([]MinifiedPost, 0, len(rows))
	for _, row := range rows {
		posts = append(posts, MinifiedPost{
			ID:          row.ID,
			Content:     row.Content,
			PublishDate: row.PublishDate,
			ReleaseURL:  row.ReleaseURL,
			ReleaseID:   row.ReleaseID,
			State:       row.State,
			Group:       row.Group,
			Tags:        row.Tags,
			Integration: MinifiedIntegration{
				ID:                 row.Integration.ID,
				ProviderIdentifier: row.Integration.ProviderIdentifier,
				Name:               row.Integration.Name,
				Picture:            row.Integration.Picture,
			},
			IntervalInDays: row.IntervalInDays,
			CreationMethod: row.CreationMethod,
		})
	}
	return posts
}

func stateForType(postType string) string {
	if postType == "draft" {
		return StateDraft
	}
	return StateQueue
}

func reviewRequiredForType(postType string) bool {
	return postType != "draft" && postType != "update"
}

func taskQueueForProvider(providerIdentifier string) string {
	return strings.ToLower(strings.Split(providerIdentifier, "-")[0])
}

func firstContent(values []PostContent) string {
	if len(values) == 0 {
		return ""
	}
	return values[0].Content
}

func reviewSnapshot(req CreatePostRequest, creationMethod string, roots []ReviewSubmissionPost) (string, error) {
	payload := struct {
		Request        CreatePostRequest      `json:"request"`
		CreationMethod string                 `json:"creationMethod"`
		RootPosts      []ReviewSubmissionPost `json:"rootPosts"`
	}{
		Request:        req,
		CreationMethod: creationMethod,
		RootPosts:      roots,
	}
	return marshalString(payload)
}

func intervalPointer(value int) *int {
	if value == 0 {
		return nil
	}
	return &value
}

func marshalString(value any) (string, error) {
	if value == nil {
		return "null", nil
	}
	bytes, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func parsePostizDate(value string) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.UTC(), nil
	}
	return time.ParseInLocation("2006-01-02T15:04:05", value, time.UTC)
}

func newID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(fmt.Sprintf("generate post id: %v", err))
	}

	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80

	encoded := hex.EncodeToString(value[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}
