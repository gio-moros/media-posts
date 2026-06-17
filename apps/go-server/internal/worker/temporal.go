package worker

import (
	"context"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

const (
	MainTaskQueue        = "main"
	GetFirstPostActivity = "GetFirstPostActivity"
	PublishPostActivity  = "PublishPostActivity"
)

type TemporalExecutor interface {
	ExecuteWorkflow(ctx context.Context, options client.StartWorkflowOptions, workflow any, args ...any) (client.WorkflowRun, error)
	TerminateWorkflow(ctx context.Context, workflowID string, runID string, reason string, details ...interface{}) error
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

type Activities struct {
	publisher *Publisher
}

func NewTemporalStarter(client TemporalExecutor) *TemporalStarter {
	return &TemporalStarter{client: client}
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

func NewActivities(publisher *Publisher) *Activities {
	return &Activities{publisher: publisher}
}

func (a *Activities) PublishPostActivity(ctx context.Context, input PostWorkflowInput) error {
	return a.publisher.PublishPost(ctx, PublishRequest{
		OrganizationID: input.OrganizationID,
		PostID:         input.PostID,
		PostNow:        input.PostNow,
	})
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

func PostWorkflow(ctx workflow.Context, input PostWorkflowInput) error {
	activityOptions := workflow.ActivityOptions{
		TaskQueue:           input.TaskQueue,
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2,
			MaximumInterval:    time.Minute,
			MaximumAttempts:    3,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, activityOptions)

	var first WorkflowPost
	if err := workflow.ExecuteActivity(ctx, GetFirstPostActivity, input).Get(ctx, &first); err != nil {
		return err
	}
	if !input.PostNow && !first.PublishDate.IsZero() {
		if delay := first.PublishDate.Sub(workflow.Now(ctx)); delay > 0 {
			if err := workflow.Sleep(ctx, delay); err != nil {
				return err
			}
		}
	}

	return workflow.ExecuteActivity(ctx, PublishPostActivity, input).Get(ctx, nil)
}
