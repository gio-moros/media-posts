package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/email"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/integration"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

var (
	ErrPostNotFound        = errors.New("post not found")
	ErrPostNotQueued       = errors.New("post is not queued")
	ErrUnsupportedProvider = errors.New("unsupported provider")
	ErrRefreshNeeded       = errors.New("refresh channel needed")
	ErrIntegrationDisabled = errors.New("channel disabled")
	ErrPostNotApproved     = errors.New("post is not approved")
)

type PublishRequest struct {
	OrganizationID string
	PostID         string
	PostNow        bool
}

type WorkflowStore interface {
	FirstPost(ctx context.Context, orgID string, postID string) (*WorkflowPost, error)
	PostThread(ctx context.Context, orgID string, postID string) ([]WorkflowPost, error)
	UpdateIntegrationToken(ctx context.Context, orgID string, integrationID string, token WorkflowIntegrationToken) error
	MarkPostPublished(ctx context.Context, postID string, releaseID string, releaseURL string) error
	ChangePostState(ctx context.Context, postID string, state string, message string) error
	CreateNotification(ctx context.Context, orgID string, content string) error
	NotificationEmailRecipients(ctx context.Context, orgID string, notificationType WorkflowNotificationType) ([]WorkflowEmailRecipient, error)
	ApprovedForPublish(ctx context.Context, orgID string, postID string) (bool, error)
	SetOrganizationStreak(ctx context.Context, orgID string, action WorkflowStreakAction) error
	WebhooksForIntegration(ctx context.Context, orgID string, integrationID string) ([]WorkflowWebhook, error)
	WebhookPayloadByPostID(ctx context.Context, orgID string, postID string) ([]WorkflowWebhookPost, error)
}

type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

type ProviderPublisher interface {
	Publish(ctx context.Context, post WorkflowPost, thread []WorkflowPost) (PublishResult, error)
}

type ProviderTokenRefresher interface {
	Refresh(ctx context.Context, integration WorkflowIntegration, cause string) (WorkflowIntegrationToken, error)
}

type EmailSender interface {
	SendEmail(ctx context.Context, message email.Message) error
	HasProvider() bool
}

type DigestEmailNotifier interface {
	QueueDigestEmail(ctx context.Context, orgID string, digest WorkflowDigestEmail) error
}

type StreakNotifier interface {
	StartStreakWorkflow(ctx context.Context, orgID string) error
}

type PublishResult struct {
	ReleaseID  string
	ReleaseURL string
}

type WorkflowIntegrationToken struct {
	AccessToken      string
	RefreshToken     string
	ExpiresInSeconds *int
}

type Publisher struct {
	store      WorkflowStore
	httpClient HTTPClient
	providers  map[string]ProviderPublisher
	refreshers map[string]ProviderTokenRefresher
	email      EmailSender
	digest     DigestEmailNotifier
	streak     StreakNotifier
}

type WorkflowIntegration struct {
	ID                 string
	InternalID         string
	OrganizationID     string
	ProviderIdentifier string
	Name               string
	Token              string
	RefreshToken       string
	Disabled           bool
	RefreshNeeded      bool
}

type WorkflowPost struct {
	ID             string
	OrganizationID string
	Content        string
	State          string
	PublishDate    time.Time
	IntervalInDays *int
	Integration    WorkflowIntegration
}

type WorkflowWebhook struct {
	ID  string
	URL string
}

type WorkflowWebhookPost struct {
	ID          string                     `json:"id"`
	Content     string                     `json:"content"`
	PublishDate time.Time                  `json:"publishDate"`
	ReleaseURL  *string                    `json:"releaseURL"`
	State       string                     `json:"state"`
	Integration WorkflowWebhookIntegration `json:"integration"`
}

type WorkflowWebhookIntegration struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	ProviderIdentifier string  `json:"providerIdentifier"`
	Picture            *string `json:"picture"`
	Type               string  `json:"type"`
}

type WorkflowNotificationType string

const (
	WorkflowNotificationSuccess WorkflowNotificationType = "success"
	WorkflowNotificationFail    WorkflowNotificationType = "fail"
	WorkflowNotificationInfo    WorkflowNotificationType = "info"
	WorkflowNotificationStreak  WorkflowNotificationType = "streak"
)

type WorkflowEmailRecipient struct {
	Email string
}

type WorkflowDigestEmail struct {
	Title   string                   `json:"title"`
	Message string                   `json:"message"`
	Type    WorkflowNotificationType `json:"type"`
}

type WorkflowStreakAction string

const (
	WorkflowStreakStart WorkflowStreakAction = "start"
	WorkflowStreakEnd   WorkflowStreakAction = "end"
)

func NewPublisher(store WorkflowStore) *Publisher {
	return &Publisher{
		store:      store,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		providers: map[string]ProviderPublisher{
			integration.ProviderMock: mockProviderPublisher{},
		},
	}
}

func NewPublisherWithHTTPClient(store WorkflowStore, client HTTPClient) *Publisher {
	publisher := NewPublisher(store)
	if client != nil {
		publisher.httpClient = client
	}
	return publisher
}

func NewPublisherWithEmailSender(store WorkflowStore, sender EmailSender) *Publisher {
	publisher := NewPublisher(store)
	publisher.email = sender
	return publisher
}

func (p *Publisher) SetEmailSender(sender EmailSender) {
	p.email = sender
}

func (p *Publisher) SetDigestEmailNotifier(notifier DigestEmailNotifier) {
	p.digest = notifier
}

func (p *Publisher) SetStreakNotifier(notifier StreakNotifier) {
	p.streak = notifier
}

func (p *Publisher) RegisterProvider(provider string, publisher ProviderPublisher) {
	normalized := strings.ToLower(strings.TrimSpace(provider))
	if normalized == "" {
		return
	}
	if p.providers == nil {
		p.providers = make(map[string]ProviderPublisher)
	}
	if publisher == nil {
		delete(p.providers, normalized)
		return
	}
	p.providers[normalized] = publisher
}

func (p *Publisher) RegisterTokenRefresher(provider string, refresher ProviderTokenRefresher) {
	normalized := strings.ToLower(strings.TrimSpace(provider))
	if normalized == "" {
		return
	}
	if p.refreshers == nil {
		p.refreshers = make(map[string]ProviderTokenRefresher)
	}
	if refresher == nil {
		delete(p.refreshers, normalized)
		return
	}
	p.refreshers[normalized] = refresher
}

func (p *Publisher) PublishPost(ctx context.Context, req PublishRequest) error {
	first, err := p.store.FirstPost(ctx, req.OrganizationID, req.PostID)
	if err != nil {
		return err
	}
	if first == nil {
		if err := p.store.ChangePostState(ctx, req.PostID, posts.StateError, "No Post"); err != nil {
			return err
		}
		return ErrPostNotFound
	}

	if !req.PostNow && first.State != posts.StateQueue {
		if err := p.store.ChangePostState(ctx, first.ID, posts.StateError, "Already posted"); err != nil {
			return err
		}
		return ErrPostNotQueued
	}

	thread, err := p.store.PostThread(ctx, req.OrganizationID, req.PostID)
	if err != nil {
		return err
	}
	if len(thread) == 0 {
		if err := p.store.ChangePostState(ctx, req.PostID, posts.StateError, "No Post"); err != nil {
			return err
		}
		return ErrPostNotFound
	}

	post := thread[0]
	approved, err := p.store.ApprovedForPublish(ctx, req.OrganizationID, post.ID)
	if err != nil {
		return err
	}
	if !approved {
		p.approvalRequiredNotification(ctx, post)
		if err := p.store.ChangePostState(ctx, post.ID, posts.StateDraft, "Compliance approval required"); err != nil {
			return err
		}
		return ErrPostNotApproved
	}
	if post.Integration.RefreshNeeded {
		p.failureNotification(ctx, post, "because you need to reconnect it. Please enable it and try again.")
		if err := p.store.ChangePostState(ctx, post.ID, posts.StateError, "Refresh channel needed"); err != nil {
			return err
		}
		return ErrRefreshNeeded
	}
	if post.Integration.Disabled {
		p.failureNotification(ctx, post, "because it's disabled. Please enable it and try again.")
		if err := p.store.ChangePostState(ctx, post.ID, posts.StateError, "Channel disabled"); err != nil {
			return err
		}
		return ErrIntegrationDisabled
	}
	provider := p.providerFor(post.Integration.ProviderIdentifier)
	if provider == nil {
		p.publishFailureNotification(ctx, post, false, "Unsupported provider")
		if err := p.store.ChangePostState(ctx, post.ID, posts.StateError, "Unsupported provider"); err != nil {
			return err
		}
		return ErrUnsupportedProvider
	}

	result, err := p.publishProvider(ctx, provider, post, thread)
	if err != nil {
		return err
	}
	if strings.TrimSpace(result.ReleaseID) == "" {
		return p.handleProviderPublishError(ctx, post, false, errors.New("provider returned empty release id"))
	}
	if strings.TrimSpace(result.ReleaseURL) == "" {
		return p.handleProviderPublishError(ctx, post, false, errors.New("provider returned empty release URL"))
	}

	if err := p.store.MarkPostPublished(ctx, post.ID, result.ReleaseID, result.ReleaseURL); err != nil {
		return err
	}

	p.publishSideEffects(ctx, post, result.ReleaseURL)
	return nil
}

func (p *Publisher) publishProvider(ctx context.Context, provider ProviderPublisher, post WorkflowPost, thread []WorkflowPost) (PublishResult, error) {
	for attempt := 0; attempt < 2; attempt++ {
		result, err := provider.Publish(ctx, post, thread)
		if err == nil {
			return result, nil
		}

		publishErr := providerPublishError(err, post.Integration.ProviderIdentifier)
		if publishErr.Kind != ProviderErrorRefreshToken || attempt > 0 {
			return PublishResult{}, p.handleProviderPublishError(ctx, post, false, publishErr)
		}

		token, err := p.refreshIntegrationToken(ctx, post.Integration, publishErr.Message)
		if err != nil {
			if errors.Is(err, ErrRefreshNeeded) {
				return PublishResult{}, p.handleProviderPublishError(ctx, post, false, publishErr)
			}
			return PublishResult{}, err
		}

		post, thread = applyIntegrationToken(post, thread, token)
	}

	return PublishResult{}, p.handleProviderPublishError(ctx, post, false, ErrRefreshNeeded)
}

func (p *Publisher) providerFor(provider string) ProviderPublisher {
	normalized := strings.ToLower(strings.TrimSpace(provider))
	if normalized == "" || p.providers == nil {
		return nil
	}
	return p.providers[normalized]
}

func (p *Publisher) refresherFor(provider string) ProviderTokenRefresher {
	normalized := strings.ToLower(strings.TrimSpace(provider))
	if normalized == "" || p.refreshers == nil {
		return nil
	}
	return p.refreshers[normalized]
}

func (p *Publisher) refreshIntegrationToken(ctx context.Context, integration WorkflowIntegration, cause string) (WorkflowIntegrationToken, error) {
	refresher := p.refresherFor(integration.ProviderIdentifier)
	if refresher == nil {
		return WorkflowIntegrationToken{}, ErrRefreshNeeded
	}
	token, err := refresher.Refresh(ctx, integration, cause)
	if err != nil {
		return WorkflowIntegrationToken{}, err
	}
	token.AccessToken = strings.TrimSpace(token.AccessToken)
	if token.AccessToken == "" {
		return WorkflowIntegrationToken{}, ErrRefreshNeeded
	}
	if err := p.store.UpdateIntegrationToken(ctx, integration.OrganizationID, integration.ID, token); err != nil {
		return WorkflowIntegrationToken{}, err
	}
	return token, nil
}

func applyIntegrationToken(post WorkflowPost, thread []WorkflowPost, token WorkflowIntegrationToken) (WorkflowPost, []WorkflowPost) {
	integration := post.Integration
	integration.Token = token.AccessToken
	if strings.TrimSpace(token.RefreshToken) != "" {
		integration.RefreshToken = strings.TrimSpace(token.RefreshToken)
	}
	integration.RefreshNeeded = false
	post.Integration = integration
	for index := range thread {
		if thread[index].Integration.ID == integration.ID {
			thread[index].Integration = integration
		}
	}
	return post, thread
}

func (p *Publisher) handleProviderPublishError(ctx context.Context, post WorkflowPost, comments bool, err error) error {
	publishErr := providerPublishError(err, post.Integration.ProviderIdentifier)
	switch publishErr.Kind {
	case ProviderErrorRetry:
		return publishErr
	case ProviderErrorRefreshToken:
		p.failureNotification(ctx, post, "because you need to reconnect it. Please enable it and try again.")
		if err := p.store.ChangePostState(ctx, post.ID, posts.StateError, "Refresh channel needed"); err != nil {
			return err
		}
		return ErrRefreshNeeded
	case ProviderErrorBadBody:
		message := strings.TrimSpace(publishErr.Message)
		if message == "" {
			message = providerErrorMessage(publishErr.Body, publishErr.Err)
		}
		p.publishFailureNotificationWithEmail(ctx, post, comments, message)
		if err := p.store.ChangePostState(ctx, post.ID, posts.StateError, message); err != nil {
			return err
		}
		return publishErr
	default:
		message := providerErrorMessage(publishErr.Body, publishErr.Err)
		p.publishFailureNotification(ctx, post, comments, message)
		if err := p.store.ChangePostState(ctx, post.ID, posts.StateError, message); err != nil {
			return err
		}
		return publishErr
	}
}

type mockProviderPublisher struct{}

func (mockProviderPublisher) Publish(_ context.Context, post WorkflowPost, _ []WorkflowPost) (PublishResult, error) {
	return PublishResult{
		ReleaseID:  fmt.Sprintf("mock-%s", post.ID),
		ReleaseURL: fmt.Sprintf("https://mock.postiz.local/posts/%s", post.ID),
	}, nil
}

func (p *Publisher) failureNotification(ctx context.Context, post WorkflowPost, reason string) {
	subject := fmt.Sprintf(
		"We couldn't post to %s for %s",
		post.Integration.ProviderIdentifier,
		post.Integration.Name,
	)
	content := fmt.Sprintf(
		"We couldn't post to %s for %s %s",
		post.Integration.ProviderIdentifier,
		post.Integration.Name,
		reason,
	)
	p.notify(ctx, post.OrganizationID, subject, content, true, WorkflowNotificationInfo)
}

func (p *Publisher) publishFailureNotification(ctx context.Context, post WorkflowPost, comments bool, message string) {
	p.notify(ctx, post.OrganizationID, publishFailureSubject(post, comments), publishFailureContent(post, comments, message), false, WorkflowNotificationFail)
}

func (p *Publisher) publishFailureNotificationWithEmail(ctx context.Context, post WorkflowPost, comments bool, message string) {
	p.notify(ctx, post.OrganizationID, publishFailureSubject(post, comments), publishFailureContent(post, comments, message), true, WorkflowNotificationFail)
}

func (p *Publisher) approvalRequiredNotification(ctx context.Context, post WorkflowPost) {
	subject := fmt.Sprintf(
		"Post approval is required before publishing on %s for %s",
		post.Integration.ProviderIdentifier,
		post.Integration.Name,
	)
	content := fmt.Sprintf(
		"Post approval is required before publishing on %s for %s",
		post.Integration.ProviderIdentifier,
		post.Integration.Name,
	)
	p.notify(ctx, post.OrganizationID, subject, content, false, WorkflowNotificationInfo)
}

func publishFailureSubject(post WorkflowPost, comments bool) string {
	scope := ""
	if comments {
		scope = " comments"
	}
	return fmt.Sprintf(
		"Error posting%s on %s for %s",
		scope,
		post.Integration.ProviderIdentifier,
		post.Integration.Name,
	)
}

func publishFailureContent(post WorkflowPost, comments bool, message string) string {
	scope := ""
	if comments {
		scope = " comments"
	}
	content := fmt.Sprintf(
		"An error occurred while posting%s on %s",
		scope,
		post.Integration.ProviderIdentifier,
	)
	if message = strings.TrimSpace(message); message != "" {
		content += ": " + message
	}
	return content
}

func (p *Publisher) notify(ctx context.Context, orgID string, subject string, content string, sendEmail bool, notificationType WorkflowNotificationType) {
	_ = p.store.CreateNotification(ctx, orgID, content)
	if !sendEmail || p.email == nil || !p.email.HasProvider() {
		return
	}
	recipients, err := p.store.NotificationEmailRecipients(ctx, orgID, notificationType)
	if err != nil {
		return
	}
	for _, recipient := range recipients {
		if strings.TrimSpace(recipient.Email) == "" {
			continue
		}
		_ = p.email.SendEmail(ctx, email.Message{
			To:      recipient.Email,
			Subject: subject,
			HTML:    content,
		})
	}
}

func (p *Publisher) publishSideEffects(ctx context.Context, post WorkflowPost, releaseURL string) {
	subject := fmt.Sprintf(
		"Your post has been published on %s",
		capitalizeProvider(post.Integration.ProviderIdentifier),
	)
	content := fmt.Sprintf(
		"Your post has been published on %s at %s",
		capitalizeProvider(post.Integration.ProviderIdentifier),
		releaseURL,
	)
	_ = p.store.CreateNotification(ctx, post.OrganizationID, content)
	p.queueDigestEmail(ctx, post.OrganizationID, WorkflowDigestEmail{
		Title:   subject,
		Message: content,
		Type:    WorkflowNotificationSuccess,
	})
	p.startStreakWorkflow(ctx, post.OrganizationID)

	webhooks, err := p.store.WebhooksForIntegration(ctx, post.OrganizationID, post.Integration.ID)
	if err != nil || len(webhooks) == 0 {
		return
	}
	payload, err := p.store.WebhookPayloadByPostID(ctx, post.OrganizationID, post.ID)
	if err != nil {
		return
	}
	for _, webhook := range webhooks {
		p.sendWebhook(ctx, webhook.URL, payload)
	}
}

func (p *Publisher) queueDigestEmail(ctx context.Context, orgID string, digest WorkflowDigestEmail) {
	if p.digest == nil {
		return
	}
	if strings.TrimSpace(digest.Type.String()) == "" {
		digest.Type = WorkflowNotificationSuccess
	}
	_ = p.digest.QueueDigestEmail(ctx, orgID, digest)
}

func (p *Publisher) startStreakWorkflow(ctx context.Context, orgID string) {
	if p.streak == nil {
		return
	}
	_ = p.streak.StartStreakWorkflow(ctx, orgID)
}

func (p *Publisher) sendWebhook(ctx context.Context, target string, payload any) {
	if !validWebhookTarget(target) || p.httpClient == nil {
		return
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.httpClient.Do(req)
	if err == nil && resp != nil && resp.Body != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
}

func validWebhookTarget(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	return err == nil && parsed.Scheme == "https" && parsed.Host != ""
}

func capitalizeProvider(provider string) string {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return ""
	}
	return strings.ToUpper(provider[:1]) + provider[1:]
}

func (t WorkflowNotificationType) String() string {
	return string(t)
}
