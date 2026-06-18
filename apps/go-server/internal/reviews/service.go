package reviews

import (
	"context"
	"errors"
	"html"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/email"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

const (
	StatusPending          = "PENDING"
	StatusApproved         = "APPROVED"
	StatusRejected         = "REJECTED"
	StatusChangesRequested = "CHANGES_REQUESTED"
	StatusCanceled         = "CANCELED"

	RoleSuperAdmin = "SUPERADMIN"
	RoleAdmin      = "ADMIN"
	RoleCompliance = "COMPLIANCE"
	RoleUser       = "USER"

	reviewIDPlaceholder = "__POSTIZ_REVIEW_ID__"
)

var (
	ErrForbidden        = errors.New("Forbidden")
	ErrReviewNotFound   = errors.New("review not found")
	ErrReviewNotPending = errors.New("review is not pending")
	ErrInvalidReview    = errors.New("invalid review")
)

type Config struct {
	FrontendURL string
}

type Store interface {
	CreateReview(ctx context.Context, req CreateReviewRequest) (Review, error)
	ReviewerRecipients(ctx context.Context, orgID string) ([]EmailRecipient, error)
	ListReviews(ctx context.Context, orgID string, query ListQuery) (ListResult, error)
	ReviewByID(ctx context.Context, orgID string, reviewID string) (*Review, error)
	ReviewEvents(ctx context.Context, orgID string, reviewID string) ([]ReviewEvent, error)
	RecordDecision(ctx context.Context, decision Decision) (Review, error)
	ReleasePosts(ctx context.Context, orgID string, postIDs []string, publishDate time.Time) error
}

type EmailOutboxStore interface {
	PendingEmails(ctx context.Context, limit int) ([]EmailJob, error)
	MarkEmailSent(ctx context.Context, emailID string) error
	MarkEmailFailed(ctx context.Context, emailID string, message string) error
}

type WorkflowStarter interface {
	StartPostWorkflow(ctx context.Context, req posts.StartPostWorkflowRequest) error
}

type Service struct {
	cfg             Config
	store           Store
	workflowStarter WorkflowStarter
	emailSender     email.Sender
	now             func() time.Time
}

type Actor struct {
	UserID string
	Role   string
}

type Review struct {
	ID                   string       `json:"id"`
	Object               string       `json:"object"`
	OrganizationID       string       `json:"organizationId"`
	SubmitterUserID      string       `json:"submitterUserId,omitempty"`
	Status               string       `json:"status"`
	RequestedPublishDate time.Time    `json:"requestedPublishDate"`
	Snapshot             string       `json:"snapshot,omitempty"`
	PolicySnapshot       string       `json:"policySnapshot,omitempty"`
	DecisionReason       string       `json:"decisionReason,omitempty"`
	DecidedByUserID      string       `json:"decidedByUserId,omitempty"`
	DecidedAt            *time.Time   `json:"decidedAt,omitempty"`
	CreatedAt            time.Time    `json:"createdAt"`
	UpdatedAt            time.Time    `json:"updatedAt"`
	Posts                []ReviewPost `json:"posts"`
}

type ReviewPost struct {
	PostID             string `json:"postId"`
	IntegrationID      string `json:"integrationId,omitempty"`
	IntegrationName    string `json:"integrationName,omitempty"`
	ProviderIdentifier string `json:"providerIdentifier"`
	Group              string `json:"group,omitempty"`
	Content            string `json:"content,omitempty"`
}

type ReviewEvent struct {
	ID        string    `json:"id"`
	Object    string    `json:"object"`
	ReviewID  string    `json:"reviewId"`
	Type      string    `json:"type"`
	ActorID   string    `json:"actorId,omitempty"`
	Payload   string    `json:"payload,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type EmailRecipient struct {
	UserID string
	Email  string
	Role   string
}

type EmailJob struct {
	ID      string
	To      string
	Subject string
	HTML    string
}

type CreateReviewRequest struct {
	OrganizationID       string
	SubmitterUserID      string
	Status               string
	RequestedPublishDate time.Time
	Snapshot             string
	PolicySnapshot       string
	Posts                []ReviewPost
	Recipients           []EmailRecipient
	EmailSubject         string
	EmailHTML            string
}

type Decision struct {
	OrganizationID string
	ReviewID       string
	Status         string
	ActorUserID    string
	Reason         string
	DecidedAt      time.Time
}

type ListQuery struct {
	Status string
	Limit  int
	Page   int
}

type ListResult struct {
	Object  string   `json:"object"`
	URL     string   `json:"url"`
	HasMore bool     `json:"has_more"`
	Data    []Review `json:"data"`
}

func NewService(cfg Config, store Store) *Service {
	return &Service{
		cfg:   Config{FrontendURL: strings.TrimRight(cfg.FrontendURL, "/")},
		store: store,
		now:   time.Now,
	}
}

func (s *Service) SetWorkflowStarter(starter WorkflowStarter) {
	s.workflowStarter = starter
}

func (s *Service) SetEmailSender(sender email.Sender) {
	s.emailSender = sender
}

func (s *Service) SubmitPostReview(ctx context.Context, req posts.ReviewSubmission) (posts.ReviewSubmissionResult, error) {
	if s == nil || s.store == nil || strings.TrimSpace(req.OrganizationID) == "" || len(req.RootPosts) == 0 {
		return posts.ReviewSubmissionResult{}, ErrInvalidReview
	}

	recipients, err := s.store.ReviewerRecipients(ctx, req.OrganizationID)
	if err != nil {
		return posts.ReviewSubmissionResult{}, err
	}
	reviewPosts := make([]ReviewPost, 0, len(req.RootPosts))
	for _, root := range req.RootPosts {
		reviewPosts = append(reviewPosts, ReviewPost{
			PostID:             root.PostID,
			IntegrationID:      root.IntegrationID,
			IntegrationName:    root.IntegrationName,
			ProviderIdentifier: root.ProviderIdentifier,
			Group:              root.Group,
			Content:            root.Content,
		})
	}

	review, err := s.store.CreateReview(ctx, CreateReviewRequest{
		OrganizationID:       req.OrganizationID,
		SubmitterUserID:      req.SubmittedByUserID,
		Status:               StatusPending,
		RequestedPublishDate: req.RequestedPublishDate,
		Snapshot:             req.Snapshot,
		PolicySnapshot:       `{"status":"manual_review_required"}`,
		Posts:                reviewPosts,
		Recipients:           recipients,
		EmailSubject:         "Gomposter compliance review required",
		EmailHTML:            s.reviewEmailHTML(req, reviewPosts),
	})
	if err != nil {
		return posts.ReviewSubmissionResult{}, err
	}
	return posts.ReviewSubmissionResult{ReviewID: review.ID, Status: review.Status}, nil
}

func (s *Service) List(ctx context.Context, orgID string, query ListQuery) (ListResult, error) {
	return s.store.ListReviews(ctx, orgID, query)
}

func (s *Service) Get(ctx context.Context, orgID string, reviewID string) (*Review, error) {
	return s.store.ReviewByID(ctx, orgID, reviewID)
}

func (s *Service) Events(ctx context.Context, orgID string, reviewID string) ([]ReviewEvent, error) {
	return s.store.ReviewEvents(ctx, orgID, reviewID)
}

func (s *Service) Approve(ctx context.Context, orgID string, actor Actor, reviewID string, reason string) (Review, error) {
	if !canReview(actor.Role) {
		return Review{}, ErrForbidden
	}
	review, err := s.store.ReviewByID(ctx, orgID, reviewID)
	if err != nil {
		return Review{}, err
	}
	if review == nil {
		return Review{}, ErrReviewNotFound
	}
	if review.Status != StatusPending {
		return Review{}, ErrReviewNotPending
	}

	decidedAt := s.now().UTC()
	publishDate := review.RequestedPublishDate
	if publishDate.Before(decidedAt) {
		publishDate = decidedAt
	}
	postIDs := reviewPostIDs(review.Posts)
	if len(postIDs) == 0 {
		return Review{}, ErrInvalidReview
	}
	if err := s.store.ReleasePosts(ctx, orgID, postIDs, publishDate); err != nil {
		return Review{}, err
	}
	approved, err := s.store.RecordDecision(ctx, Decision{
		OrganizationID: orgID,
		ReviewID:       reviewID,
		Status:         StatusApproved,
		ActorUserID:    actor.UserID,
		Reason:         reason,
		DecidedAt:      decidedAt,
	})
	if err != nil {
		return Review{}, err
	}
	for _, post := range review.Posts {
		if s.workflowStarter == nil {
			continue
		}
		_ = s.workflowStarter.StartPostWorkflow(ctx, posts.StartPostWorkflowRequest{
			OrganizationID: orgID,
			PostID:         post.PostID,
			TaskQueue:      taskQueueForProvider(post.ProviderIdentifier),
			State:          posts.StateQueue,
		})
	}
	return approved, nil
}

func (s *Service) Reject(ctx context.Context, orgID string, actor Actor, reviewID string, reason string) (Review, error) {
	return s.decision(ctx, orgID, actor, reviewID, reason, StatusRejected)
}

func (s *Service) ChangesRequested(ctx context.Context, orgID string, actor Actor, reviewID string, reason string) (Review, error) {
	return s.decision(ctx, orgID, actor, reviewID, reason, StatusChangesRequested)
}

func (s *Service) SendPendingEmails(ctx context.Context, limit int) error {
	if s == nil || s.emailSender == nil || !s.emailSender.HasProvider() {
		return nil
	}
	outbox, ok := s.store.(EmailOutboxStore)
	if !ok {
		return nil
	}
	if limit <= 0 {
		limit = 25
	}
	jobs, err := outbox.PendingEmails(ctx, limit)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		err := s.emailSender.SendEmail(ctx, email.Message{
			To:      job.To,
			Subject: job.Subject,
			HTML:    job.HTML,
		})
		if err != nil {
			_ = outbox.MarkEmailFailed(ctx, job.ID, err.Error())
			continue
		}
		if err := outbox.MarkEmailSent(ctx, job.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) decision(ctx context.Context, orgID string, actor Actor, reviewID string, reason string, status string) (Review, error) {
	if !canReview(actor.Role) {
		return Review{}, ErrForbidden
	}
	review, err := s.store.ReviewByID(ctx, orgID, reviewID)
	if err != nil {
		return Review{}, err
	}
	if review == nil {
		return Review{}, ErrReviewNotFound
	}
	if review.Status != StatusPending {
		return Review{}, ErrReviewNotPending
	}
	return s.store.RecordDecision(ctx, Decision{
		OrganizationID: orgID,
		ReviewID:       reviewID,
		Status:         status,
		ActorUserID:    actor.UserID,
		Reason:         reason,
		DecidedAt:      s.now().UTC(),
	})
}

func canReview(role string) bool {
	switch role {
	case RoleCompliance, RoleAdmin, RoleSuperAdmin:
		return true
	default:
		return false
	}
}

func reviewPostIDs(posts []ReviewPost) []string {
	ids := make([]string, 0, len(posts))
	for _, post := range posts {
		if strings.TrimSpace(post.PostID) != "" {
			ids = append(ids, post.PostID)
		}
	}
	return ids
}

func taskQueueForProvider(providerIdentifier string) string {
	providerIdentifier = strings.TrimSpace(strings.ToLower(providerIdentifier))
	if providerIdentifier == "" {
		return "mock"
	}
	return strings.Split(providerIdentifier, "-")[0]
}

func (s *Service) reviewEmailHTML(req posts.ReviewSubmission, reviewPosts []ReviewPost) string {
	link := s.cfg.FrontendURL + "/pre-review/" + reviewIDPlaceholder
	rows := make([]string, 0, len(reviewPosts))
	for _, post := range reviewPosts {
		rows = append(rows, "<li><strong>"+html.EscapeString(post.ProviderIdentifier)+"</strong> - "+html.EscapeString(post.Content)+"</li>")
	}
	return "A post submission is waiting for compliance review.<br/><br/>" +
		"Requested publish time: " + html.EscapeString(req.RequestedPublishDate.Format(time.RFC3339)) +
		"<br/><br/><ul>" + strings.Join(rows, "") + "</ul>" +
		`<br/><a href="` + html.EscapeString(link) + `">Open review queue</a>`
}
