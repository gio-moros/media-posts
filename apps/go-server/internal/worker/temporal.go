package worker

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/autopost"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/email"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

const (
	MainTaskQueue        = "main"
	GetFirstPostActivity = "GetFirstPostActivity"
	PublishPostActivity  = "PublishPostActivity"
	AutoPostActivity     = "AutoPostActivity"
	DigestEmailActivity  = "DigestEmailActivity"
	SetStreakActivity    = "SetStreakActivity"
	StreakEmailActivity  = "StreakEmailActivity"
	DigestEmailSignal    = "email"
)

type TemporalExecutor interface {
	ExecuteWorkflow(ctx context.Context, options client.StartWorkflowOptions, workflow any, args ...any) (client.WorkflowRun, error)
	TerminateWorkflow(ctx context.Context, workflowID string, runID string, reason string, details ...interface{}) error
}

type SignalWithStartWorkflowClient interface {
	SignalWithStartWorkflow(ctx context.Context, workflowID string, signalName string, signalArg interface{}, options client.StartWorkflowOptions, workflow interface{}, workflowArgs ...interface{}) (client.WorkflowRun, error)
}

type WorkflowStartClient interface {
	ExecuteWorkflow(ctx context.Context, options client.StartWorkflowOptions, workflow any, args ...any) (client.WorkflowRun, error)
}

type TemporalStarter struct {
	client TemporalExecutor
}

type PostWorkflowInput struct {
	TaskQueue      string
	PostID         string
	OrganizationID string
	PostNow        bool
}

type AutoPostWorkflowInput struct {
	ID          string
	Immediately bool
}

type DigestEmailWorkflowInput struct {
	OrganizationID string
	Queue          []WorkflowDigestEmail
}

type DigestEmailActivityInput struct {
	OrganizationID string
	Emails         []WorkflowDigestEmail
}

type StreakWorkflowInput struct {
	OrganizationID string
}

type StreakActivityInput struct {
	OrganizationID string
	Action         WorkflowStreakAction
}

type Activities struct {
	publisher *Publisher
	autopost  *autopost.Service
}

type TemporalDigestEmailNotifier struct {
	client SignalWithStartWorkflowClient
}

type TemporalStreakNotifier struct {
	client WorkflowStartClient
}

func NewTemporalStarter(client TemporalExecutor) *TemporalStarter {
	return &TemporalStarter{client: client}
}

func NewTemporalDigestEmailNotifier(client SignalWithStartWorkflowClient) *TemporalDigestEmailNotifier {
	return &TemporalDigestEmailNotifier{client: client}
}

func NewTemporalStreakNotifier(client WorkflowStartClient) *TemporalStreakNotifier {
	return &TemporalStreakNotifier{client: client}
}

func (n *TemporalDigestEmailNotifier) QueueDigestEmail(ctx context.Context, orgID string, digest WorkflowDigestEmail) error {
	if n == nil || n.client == nil || strings.TrimSpace(orgID) == "" {
		return nil
	}
	if digest.Type == "" {
		digest.Type = WorkflowNotificationSuccess
	}
	workflowID := digestEmailWorkflowID(orgID)
	_, err := n.client.SignalWithStartWorkflow(
		ctx,
		workflowID,
		DigestEmailSignal,
		[]WorkflowDigestEmail{digest},
		client.StartWorkflowOptions{
			ID:                       workflowID,
			TaskQueue:                MainTaskQueue,
			WorkflowIDConflictPolicy: enumspb.WORKFLOW_ID_CONFLICT_POLICY_USE_EXISTING,
		},
		DigestEmailWorkflow,
		DigestEmailWorkflowInput{OrganizationID: orgID},
	)
	return err
}

func (n *TemporalStreakNotifier) StartStreakWorkflow(ctx context.Context, orgID string) error {
	if n == nil || n.client == nil || strings.TrimSpace(orgID) == "" {
		return nil
	}
	_, err := n.client.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:                       streakWorkflowID(orgID),
		TaskQueue:                MainTaskQueue,
		WorkflowIDConflictPolicy: enumspb.WORKFLOW_ID_CONFLICT_POLICY_TERMINATE_EXISTING,
	}, StreakWorkflow, StreakWorkflowInput{OrganizationID: orgID})
	return err
}

func (s *TemporalStarter) StartPostWorkflow(ctx context.Context, req posts.StartPostWorkflowRequest) error {
	_, err := s.client.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:                       "post_" + req.PostID,
		TaskQueue:                MainTaskQueue,
		WorkflowIDConflictPolicy: enumspb.WORKFLOW_ID_CONFLICT_POLICY_TERMINATE_EXISTING,
	}, PostWorkflow, PostWorkflowInput{
		TaskQueue:      req.TaskQueue,
		PostID:         req.PostID,
		OrganizationID: req.OrganizationID,
	})
	return err
}

func (s *TemporalStarter) TerminatePostWorkflow(ctx context.Context, postID string) error {
	return s.client.TerminateWorkflow(ctx, "post_"+postID, "", "post deleted")
}

func (s *TemporalStarter) StartAutopost(ctx context.Context, orgID string, id string) error {
	_, err := s.client.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:        "autopost-" + id,
		TaskQueue: MainTaskQueue,
	}, AutoPostWorkflow, AutoPostWorkflowInput{
		ID:          id,
		Immediately: true,
	})
	return err
}

func (s *TemporalStarter) StopAutopost(ctx context.Context, id string) error {
	return s.client.TerminateWorkflow(ctx, "autopost-"+id, "", "autopost disabled")
}

func NewActivities(publisher *Publisher) *Activities {
	return &Activities{publisher: publisher}
}

func NewActivitiesWithAutopost(publisher *Publisher, autopostService *autopost.Service) *Activities {
	activities := NewActivities(publisher)
	activities.autopost = autopostService
	return activities
}

func (a *Activities) PublishPostActivity(ctx context.Context, input PostWorkflowInput) error {
	err := a.publisher.PublishPost(ctx, PublishRequest{
		OrganizationID: input.OrganizationID,
		PostID:         input.PostID,
		PostNow:        input.PostNow,
	})
	if err == nil {
		return nil
	}
	if terminalPublishError(err) {
		return temporal.NewNonRetryableApplicationError(err.Error(), publishActivityErrorType(err), err)
	}
	return err
}

func (a *Activities) GetFirstPostActivity(ctx context.Context, input PostWorkflowInput) (WorkflowPost, error) {
	first, err := a.publisher.store.FirstPost(ctx, input.OrganizationID, input.PostID)
	if err != nil {
		return WorkflowPost{}, err
	}
	if first == nil {
		_ = a.publisher.store.ChangePostState(ctx, input.PostID, posts.StateError, "No Post")
		return WorkflowPost{}, temporal.NewNonRetryableApplicationError("post not found", "post_not_found", ErrPostNotFound)
	}
	if !input.PostNow && first.State != posts.StateQueue {
		_ = a.publisher.store.ChangePostState(ctx, first.ID, posts.StateError, "Already posted")
		return WorkflowPost{}, temporal.NewNonRetryableApplicationError("post is not queued", "post_not_queued", ErrPostNotQueued)
	}
	return *first, nil
}

func (a *Activities) AutoPostActivity(ctx context.Context, input AutoPostWorkflowInput) error {
	if a.autopost == nil {
		return nil
	}
	return a.autopost.RunAutopost(ctx, input.ID)
}

func (a *Activities) DigestEmailActivity(ctx context.Context, input DigestEmailActivityInput) error {
	if a.publisher == nil || a.publisher.store == nil || a.publisher.email == nil || !a.publisher.email.HasProvider() {
		return nil
	}
	queuedByRecipient := map[string][]WorkflowDigestEmail{}
	for _, digest := range input.Emails {
		if digest.Type == "" {
			digest.Type = WorkflowNotificationSuccess
		}
		recipients, err := a.publisher.store.NotificationEmailRecipients(ctx, input.OrganizationID, digest.Type)
		if err != nil {
			return err
		}
		for _, recipient := range recipients {
			address := strings.TrimSpace(recipient.Email)
			if address == "" {
				continue
			}
			queuedByRecipient[address] = append(queuedByRecipient[address], digest)
		}
	}
	for recipient, digests := range queuedByRecipient {
		if len(digests) == 0 {
			continue
		}
		subject := "[Gomposter] Your latest notifications"
		if len(digests) == 1 {
			subject = digests[0].Title
		}
		messages := make([]string, 0, len(digests))
		for _, digest := range digests {
			messages = append(messages, digest.Message)
		}
		if err := a.publisher.email.SendEmail(ctx, email.Message{
			To:      recipient,
			Subject: subject,
			HTML:    strings.Join(messages, "<br/>"),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (a *Activities) SetStreakActivity(ctx context.Context, input StreakActivityInput) error {
	if a.publisher == nil || a.publisher.store == nil {
		return nil
	}
	return a.publisher.store.SetOrganizationStreak(ctx, input.OrganizationID, input.Action)
}

func (a *Activities) StreakEmailActivity(ctx context.Context, input StreakWorkflowInput) error {
	if a.publisher == nil || a.publisher.store == nil || a.publisher.email == nil || !a.publisher.email.HasProvider() {
		return nil
	}
	recipients, err := a.publisher.store.NotificationEmailRecipients(ctx, input.OrganizationID, WorkflowNotificationStreak)
	if err != nil {
		return err
	}
	for _, recipient := range recipients {
		address := strings.TrimSpace(recipient.Email)
		if address == "" {
			continue
		}
		if err := a.publisher.email.SendEmail(ctx, email.Message{
			To:      address,
			Subject: "Streak Reminder",
			HTML:    "<p>You are about to lose your streak in two hours! schedule a post now to keep it!</p>",
		}); err != nil {
			return err
		}
	}
	return nil
}

func PostWorkflow(ctx workflow.Context, input PostWorkflowInput) error {
	startTime := workflow.Now(ctx)
	var first WorkflowPost
	mainCtx := workflow.WithActivityOptions(ctx, postWorkflowActivityOptions(MainTaskQueue))
	if err := workflow.ExecuteActivity(mainCtx, GetFirstPostActivity, input).Get(ctx, &first); err != nil {
		return err
	}
	if !input.PostNow && !first.PublishDate.IsZero() {
		if delay := first.PublishDate.Sub(workflow.Now(ctx)); delay > 0 {
			if err := workflow.Sleep(ctx, delay); err != nil {
				return err
			}
		}
	}

	providerCtx := workflow.WithActivityOptions(ctx, postWorkflowActivityOptions(input.TaskQueue))
	if err := workflow.ExecuteActivity(providerCtx, PublishPostActivity, input).Get(ctx, nil); err != nil {
		return err
	}

	if first.IntervalInDays == nil || *first.IntervalInDays <= 0 {
		return nil
	}

	if delay := repeatPostDelay(*first.IntervalInDays, startTime, workflow.Now(ctx)); delay > 0 {
		if err := workflow.Sleep(ctx, delay); err != nil {
			return err
		}
	}

	childInput := input
	childInput.PostNow = true
	childCtx := workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{
		WorkflowID:        repeatPostWorkflowID(first.ID, workflow.Now(ctx)),
		TaskQueue:         MainTaskQueue,
		ParentClosePolicy: enumspb.PARENT_CLOSE_POLICY_ABANDON,
	})
	return workflow.ExecuteChildWorkflow(childCtx, PostWorkflow, childInput).GetChildWorkflowExecution().Get(ctx, nil)
}

func DigestEmailWorkflow(ctx workflow.Context, input DigestEmailWorkflowInput) error {
	queue := append([]WorkflowDigestEmail(nil), input.Queue...)
	signalChannel := workflow.GetSignalChannel(ctx, DigestEmailSignal)
	for len(queue) == 0 {
		var signaled []WorkflowDigestEmail
		signalChannel.Receive(ctx, &signaled)
		queue = append(queue, signaled...)
	}

	if err := workflow.Sleep(ctx, time.Hour); err != nil {
		return err
	}
	for {
		var signaled []WorkflowDigestEmail
		if !signalChannel.ReceiveAsync(&signaled) {
			break
		}
		queue = append(queue, signaled...)
	}

	activityCtx := workflow.WithActivityOptions(ctx, digestEmailWorkflowActivityOptions())
	if err := workflow.ExecuteActivity(activityCtx, DigestEmailActivity, DigestEmailActivityInput{
		OrganizationID: input.OrganizationID,
		Emails:         queue,
	}).Get(ctx, nil); err != nil {
		return err
	}
	var nextQueue []WorkflowDigestEmail
	for {
		var signaled []WorkflowDigestEmail
		if !signalChannel.ReceiveAsync(&signaled) {
			break
		}
		nextQueue = append(nextQueue, signaled...)
	}
	if len(nextQueue) > 0 {
		return workflow.NewContinueAsNewError(ctx, DigestEmailWorkflow, DigestEmailWorkflowInput{
			OrganizationID: input.OrganizationID,
			Queue:          nextQueue,
		})
	}
	return nil
}

func StreakWorkflow(ctx workflow.Context, input StreakWorkflowInput) error {
	activityCtx := workflow.WithActivityOptions(ctx, streakWorkflowActivityOptions())
	if err := workflow.ExecuteActivity(activityCtx, SetStreakActivity, StreakActivityInput{
		OrganizationID: input.OrganizationID,
		Action:         WorkflowStreakStart,
	}).Get(ctx, nil); err != nil {
		return err
	}
	if err := workflow.Sleep(ctx, 22*time.Hour); err != nil {
		return err
	}
	if err := workflow.ExecuteActivity(activityCtx, StreakEmailActivity, input).Get(ctx, nil); err != nil {
		return err
	}
	if err := workflow.Sleep(ctx, 2*time.Hour); err != nil {
		return err
	}
	return workflow.ExecuteActivity(activityCtx, SetStreakActivity, StreakActivityInput{
		OrganizationID: input.OrganizationID,
		Action:         WorkflowStreakEnd,
	}).Get(ctx, nil)
}

func postWorkflowActivityOptions(taskQueue string) workflow.ActivityOptions {
	return workflow.ActivityOptions{
		TaskQueue:           taskQueue,
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2,
			MaximumInterval:    time.Minute,
			MaximumAttempts:    3,
		},
	}
}

func terminalPublishError(err error) bool {
	if errors.Is(err, ErrPostNotFound) ||
		errors.Is(err, ErrPostNotQueued) ||
		errors.Is(err, ErrUnsupportedProvider) ||
		errors.Is(err, ErrRefreshNeeded) ||
		errors.Is(err, ErrIntegrationDisabled) ||
		errors.Is(err, ErrPostNotApproved) {
		return true
	}
	var providerErr *ProviderPublishError
	if errors.As(err, &providerErr) {
		return providerErr.Kind != ProviderErrorRetry
	}
	return false
}

func publishActivityErrorType(err error) string {
	switch {
	case errors.Is(err, ErrPostNotFound):
		return "post_not_found"
	case errors.Is(err, ErrPostNotQueued):
		return "post_not_queued"
	case errors.Is(err, ErrUnsupportedProvider):
		return "unsupported_provider"
	case errors.Is(err, ErrRefreshNeeded):
		return "refresh_needed"
	case errors.Is(err, ErrIntegrationDisabled):
		return "integration_disabled"
	case errors.Is(err, ErrPostNotApproved):
		return "post_not_approved"
	}
	var providerErr *ProviderPublishError
	if errors.As(err, &providerErr) {
		switch providerErr.Kind {
		case ProviderErrorBadBody:
			return "provider_bad_body"
		case ProviderErrorRefreshToken:
			return "provider_refresh_token"
		case ProviderErrorRetry:
			return "provider_retry"
		}
	}
	return "publish_failed"
}

func AutoPostWorkflow(ctx workflow.Context, input AutoPostWorkflowInput) error {
	activityCtx := workflow.WithActivityOptions(ctx, autoPostWorkflowActivityOptions())
	for {
		if input.Immediately {
			_ = workflow.ExecuteActivity(activityCtx, AutoPostActivity, input).Get(ctx, nil)
		}
		input.Immediately = true
		if err := workflow.Sleep(ctx, time.Hour); err != nil {
			return err
		}
	}
}

func autoPostWorkflowActivityOptions() workflow.ActivityOptions {
	return workflow.ActivityOptions{
		TaskQueue:           MainTaskQueue,
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    2 * time.Minute,
			BackoffCoefficient: 1,
			MaximumAttempts:    3,
		},
	}
}

func digestEmailWorkflowActivityOptions() workflow.ActivityOptions {
	return workflow.ActivityOptions{
		TaskQueue:           MainTaskQueue,
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    2 * time.Minute,
			BackoffCoefficient: 1,
			MaximumAttempts:    3,
		},
	}
}

func streakWorkflowActivityOptions() workflow.ActivityOptions {
	return workflow.ActivityOptions{
		TaskQueue:           MainTaskQueue,
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    2 * time.Minute,
			BackoffCoefficient: 1,
			MaximumAttempts:    3,
		},
	}
}

func repeatPostDelay(intervalDays int, start time.Time, now time.Time) time.Duration {
	if intervalDays <= 0 {
		return 0
	}
	delay := time.Duration(intervalDays)*24*time.Hour - now.Sub(start)
	if delay < 0 {
		return 0
	}
	return delay
}

func digestEmailWorkflowID(orgID string) string {
	return "digest_email_workflow_" + orgID
}

func streakWorkflowID(orgID string) string {
	return "streak_" + orgID
}

func repeatPostWorkflowID(postID string, at time.Time) string {
	return "post_" + postID + "_repeat_" + strconv.FormatInt(at.UnixNano(), 10)
}
