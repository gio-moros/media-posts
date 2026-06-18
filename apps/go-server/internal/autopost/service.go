package autopost

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

var ErrInvalidAutopost = errors.New("invalid autopost")

type Store interface {
	List(ctx context.Context, orgID string) ([]AutoPost, error)
	Get(ctx context.Context, id string) (*AutoPost, error)
	Create(ctx context.Context, orgID string, req SaveRequest) (MutationResult, error)
	Delete(ctx context.Context, orgID string, id string) (AutoPost, error)
	ChangeActive(ctx context.Context, orgID string, id string, active bool) (AutoPost, error)
	UpdateLastURL(ctx context.Context, id string, lastURL string) error
	ActiveIntegrations(ctx context.Context, orgID string) ([]posts.Integration, error)
}

type WorkflowController interface {
	StartAutopost(ctx context.Context, orgID string, id string) error
	StopAutopost(ctx context.Context, id string) error
}

type PostCreator interface {
	CreatePost(ctx context.Context, orgID string, req posts.CreatePostRequest, creationMethod string) ([]posts.CreatePostResult, error)
	FindSlot(ctx context.Context, orgID string, startDate string) string
}

type ContentGenerator interface {
	GenerateAutopostContent(ctx context.Context, description string) (string, error)
}

type ImageCreator interface {
	CreateAutopostImage(ctx context.Context, orgID string, prompt string) (posts.MediaInput, error)
}

type ImageCreatorFunc func(ctx context.Context, orgID string, prompt string) (posts.MediaInput, error)

func (f ImageCreatorFunc) CreateAutopostImage(ctx context.Context, orgID string, prompt string) (posts.MediaInput, error) {
	return f(ctx, orgID, prompt)
}

type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

type Service struct {
	store     Store
	workflows WorkflowController
	posts     PostCreator
	client    HTTPClient
	generator ContentGenerator
	images    ImageCreator
	idGen     func() string
}

type AutoPost struct {
	ID              string     `json:"id"`
	OrganizationID  string     `json:"organizationId"`
	Title           string     `json:"title"`
	Content         *string    `json:"content"`
	OnSlot          bool       `json:"onSlot"`
	SyncLast        bool       `json:"syncLast"`
	URL             string     `json:"url"`
	LastURL         string     `json:"lastUrl"`
	Active          bool       `json:"active"`
	AddPicture      bool       `json:"addPicture"`
	GenerateContent bool       `json:"generateContent"`
	Integrations    string     `json:"integrations"`
	DeletedAt       *time.Time `json:"deletedAt"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

type IntegrationRef struct {
	ID string `json:"id"`
}

type Request struct {
	ID              string           `json:"id"`
	Title           string           `json:"title"`
	Content         string           `json:"content"`
	OnSlot          bool             `json:"onSlot"`
	SyncLast        bool             `json:"syncLast"`
	URL             string           `json:"url"`
	LastURL         string           `json:"lastUrl"`
	Active          bool             `json:"active"`
	AddPicture      bool             `json:"addPicture"`
	GenerateContent bool             `json:"generateContent"`
	Integrations    []IntegrationRef `json:"integrations"`
}

type SaveRequest struct {
	ID              string
	CreateID        string
	Title           string
	Content         string
	OnSlot          bool
	SyncLast        bool
	URL             string
	LastURL         string
	Active          bool
	AddPicture      bool
	GenerateContent bool
	Integrations    string
}

type MutationResult struct {
	ID     string `json:"id"`
	Active bool   `json:"active"`
}

type SendResponse struct {
	Success     bool   `json:"success"`
	Date        string `json:"date,omitempty"`
	URL         string `json:"url,omitempty"`
	Description string `json:"description,omitempty"`
}

func NewService(store Store) *Service {
	return &Service{
		store:  store,
		client: http.DefaultClient,
		idGen:  randomUUID,
	}
}

func NewServiceWithWorkflowController(store Store, workflows WorkflowController) *Service {
	service := NewService(store)
	service.workflows = workflows
	return service
}

func (s *Service) SetPostCreator(postCreator PostCreator) {
	s.posts = postCreator
}

func (s *Service) SetContentGenerator(generator ContentGenerator) {
	s.generator = generator
}

func (s *Service) SetImageCreator(images ImageCreator) {
	s.images = images
}

func (s *Service) List(ctx context.Context, orgID string) ([]AutoPost, error) {
	if orgID == "" {
		return nil, ErrInvalidAutopost
	}
	rows, err := s.store.List(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return []AutoPost{}, nil
	}
	return rows, nil
}

func (s *Service) Create(ctx context.Context, orgID string, req Request) (MutationResult, error) {
	if orgID == "" || strings.TrimSpace(req.Title) == "" || !validFeedURL(req.URL) {
		return MutationResult{}, ErrInvalidAutopost
	}
	createID := req.ID
	if createID == "" {
		createID = s.idGen()
	}
	integrations, err := marshalIntegrations(req.Integrations)
	if err != nil {
		return MutationResult{}, ErrInvalidAutopost
	}
	result, err := s.store.Create(ctx, orgID, SaveRequest{
		ID:              req.ID,
		CreateID:        createID,
		Title:           req.Title,
		Content:         req.Content,
		OnSlot:          req.OnSlot,
		SyncLast:        req.SyncLast,
		URL:             req.URL,
		LastURL:         req.LastURL,
		Active:          req.Active,
		AddPicture:      req.AddPicture,
		GenerateContent: req.GenerateContent,
		Integrations:    integrations,
	})
	if err != nil {
		return MutationResult{}, err
	}
	s.processCron(ctx, req.Active, orgID, result.ID)
	return result, nil
}

func (s *Service) Delete(ctx context.Context, orgID string, id string) (AutoPost, error) {
	if orgID == "" || strings.TrimSpace(id) == "" {
		return AutoPost{}, ErrInvalidAutopost
	}
	result, err := s.store.Delete(ctx, orgID, id)
	if err != nil {
		return AutoPost{}, err
	}
	s.processCron(ctx, false, orgID, id)
	return result, nil
}

func (s *Service) ChangeActive(ctx context.Context, orgID string, id string, active bool) (AutoPost, error) {
	if orgID == "" || strings.TrimSpace(id) == "" {
		return AutoPost{}, ErrInvalidAutopost
	}
	result, err := s.store.ChangeActive(ctx, orgID, id, active)
	if err != nil {
		return AutoPost{}, err
	}
	s.processCron(ctx, active, orgID, id)
	return result, nil
}

func (s *Service) LoadXML(ctx context.Context, target string) SendResponse {
	if !validFeedURL(target) {
		return SendResponse{Success: false}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return SendResponse{Success: false}
	}
	resp, err := s.client.Do(req)
	if err != nil || resp == nil {
		return SendResponse{Success: false}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return SendResponse{Success: false}
	}
	item, ok := latestRSSItem(resp.Body)
	if !ok {
		return SendResponse{Success: false}
	}
	return SendResponse{
		Success:     true,
		Date:        item.PubDate,
		URL:         item.Link,
		Description: stripTags(item.Description),
	}
}

func (s *Service) RunAutopost(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return ErrInvalidAutopost
	}
	if s.posts == nil {
		return nil
	}

	row, err := s.store.Get(ctx, id)
	if err != nil {
		return err
	}
	if row == nil || !row.Active {
		return nil
	}

	feed := s.LoadXML(ctx, row.URL)
	if !feed.Success || strings.TrimSpace(feed.URL) == "" || feed.URL == row.LastURL {
		return nil
	}

	integrationIDs, err := s.autopostIntegrationIDs(ctx, *row)
	if err != nil {
		return err
	}
	if len(integrationIDs) == 0 {
		return nil
	}

	content := s.autopostContent(ctx, *row, feed)
	if content == "" {
		return nil
	}

	images, err := s.autopostImages(ctx, *row, feed, content)
	if err != nil {
		return err
	}

	inputs := make([]posts.PostInput, 0, len(integrationIDs))
	for _, integrationID := range integrationIDs {
		inputs = append(inputs, posts.PostInput{
			Integration: posts.IntegrationRef{ID: integrationID},
			Settings: map[string]any{
				"title":     "",
				"tags":      []any{},
				"subreddit": []any{},
			},
			Value: []posts.PostContent{{
				Content: content,
				Delay:   0,
				Image:   images,
			}},
		})
	}

	_, err = s.posts.CreatePost(ctx, row.OrganizationID, posts.CreatePostRequest{
		Type:      "draft",
		Order:     s.idGen(),
		ShortLink: false,
		Date:      s.posts.FindSlot(ctx, row.OrganizationID, ""),
		Tags:      []posts.TagInput{},
		Posts:     inputs,
	}, "AUTOPOST")
	if err != nil {
		return err
	}

	return s.store.UpdateLastURL(ctx, row.ID, feed.URL)
}

func (s *Service) processCron(ctx context.Context, active bool, orgID string, id string) {
	if s.workflows == nil {
		return
	}
	if active {
		_ = s.workflows.StartAutopost(ctx, orgID, id)
		return
	}
	_ = s.workflows.StopAutopost(ctx, id)
}

func (s *Service) autopostIntegrationIDs(ctx context.Context, row AutoPost) ([]string, error) {
	var refs []IntegrationRef
	if strings.TrimSpace(row.Integrations) != "" {
		if err := json.Unmarshal([]byte(row.Integrations), &refs); err != nil {
			return nil, ErrInvalidAutopost
		}
	}

	ids := make([]string, 0, len(refs))
	seen := map[string]struct{}{}
	for _, ref := range refs {
		id := strings.TrimSpace(ref.ID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) > 0 {
		return ids, nil
	}

	integrations, err := s.store.ActiveIntegrations(ctx, row.OrganizationID)
	if err != nil {
		return nil, err
	}
	for _, integration := range integrations {
		id := strings.TrimSpace(integration.ID)
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (s *Service) autopostContent(ctx context.Context, row AutoPost, feed SendResponse) string {
	var description string
	if row.GenerateContent {
		description = feed.Description
		if s.generator != nil && strings.TrimSpace(description) != "" {
			if generated, err := s.generator.GenerateAutopostContent(ctx, description); err == nil && strings.TrimSpace(generated) != "" {
				description = generated
			}
		}
	} else if row.Content != nil {
		description = *row.Content
	}
	if strings.TrimSpace(description) == "" {
		description = feed.Description
	}
	description = strings.TrimSpace(description)
	if description == "" {
		return ""
	}
	return strings.ReplaceAll(description, "\n", "\n\n") + "\n\n" + feed.URL
}

func (s *Service) autopostImages(ctx context.Context, row AutoPost, feed SendResponse, content string) ([]posts.MediaInput, error) {
	if !row.AddPicture || s.images == nil {
		return []posts.MediaInput{}, nil
	}
	prompt := autopostImagePrompt(feed, content)
	if prompt == "" {
		return []posts.MediaInput{}, nil
	}
	image, err := s.images.CreateAutopostImage(ctx, row.OrganizationID, prompt)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(image.ID) == "" && strings.TrimSpace(image.Path) == "" {
		return []posts.MediaInput{}, nil
	}
	return []posts.MediaInput{image}, nil
}

func autopostImagePrompt(feed SendResponse, content string) string {
	source := strings.TrimSpace(feed.Description)
	if source == "" {
		source = strings.TrimSpace(strings.TrimSuffix(content, "\n\n"+feed.URL))
	}
	if source == "" {
		return ""
	}
	return "Create a square social media image for this post. Avoid readable text overlays unless essential.\n\nContent:\n" + source
}

func marshalIntegrations(rows []IntegrationRef) (string, error) {
	clean := make([]IntegrationRef, 0, len(rows))
	for _, row := range rows {
		if strings.TrimSpace(row.ID) == "" {
			continue
		}
		clean = append(clean, IntegrationRef{ID: row.ID})
	}
	body, err := json.Marshal(clean)
	return string(body), err
}

type rssItem struct {
	Title       string
	Link        string
	PubDate     string
	Description string
}

func latestRSSItem(reader io.Reader) (rssItem, bool) {
	decoder := xml.NewDecoder(reader)
	var latest rssItem
	var latestTime time.Time
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return rssItem{}, false
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "item" {
			continue
		}
		var item rssItem
		if err := decoder.DecodeElement(&item, &start); err != nil {
			return rssItem{}, false
		}
		parsed, parseErr := parseFeedTime(item.PubDate)
		if latest.PubDate == "" || (parseErr == nil && parsed.After(latestTime)) {
			latest = item
			if parseErr == nil {
				latestTime = parsed
			}
		}
	}
	return latest, latest.PubDate != "" || latest.Link != "" || latest.Description != ""
}

func (i *rssItem) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		switch value := token.(type) {
		case xml.StartElement:
			var text string
			if err := decoder.DecodeElement(&text, &value); err != nil {
				return err
			}
			switch value.Name.Local {
			case "title":
				i.Title = text
			case "link":
				i.Link = strings.TrimSpace(text)
			case "pubDate", "published", "updated":
				i.PubDate = strings.TrimSpace(text)
			case "description", "encoded", "content", "summary":
				if i.Description == "" {
					i.Description = text
				}
			}
		case xml.EndElement:
			if value.Name.Local == start.Name.Local {
				return nil
			}
		}
	}
}

func parseFeedTime(value string) (time.Time, error) {
	formats := []string{
		time.RFC1123Z,
		time.RFC1123,
		time.RFC3339,
		"Mon, 02 Jan 2006 15:04:05 -0700",
		"Mon, 02 Jan 2006 15:04:05 MST",
	}
	for _, format := range formats {
		parsed, err := time.Parse(format, strings.TrimSpace(value))
		if err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, errors.New("invalid feed time")
}

var htmlTagPattern = regexp.MustCompile(`<[^>]*>`)

func stripTags(value string) string {
	withoutTags := htmlTagPattern.ReplaceAllString(value, " ")
	return strings.Join(strings.Fields(html.UnescapeString(withoutTags)), " ")
}

func validFeedURL(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != ""
}

func randomUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
