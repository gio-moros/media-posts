package worker

import (
	"context"
	"testing"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/testsuite"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

func TestTemporalStarterStartsPostWorkflowOnMainQueue(t *testing.T) {
	executor := &recordingTemporalExecutor{}
	starter := NewTemporalStarter(executor)

	err := starter.StartPostWorkflow(context.Background(), posts.StartPostWorkflowRequest{
		OrganizationID: "org_1",
		PostID:         "post_1",
		TaskQueue:      "mock",
		State:          posts.StateQueue,
	})
	if err != nil {
		t.Fatalf("start workflow: %v", err)
	}

	if executor.options.ID != "post_post_1" {
		t.Fatalf("expected workflow id post_post_1, got %q", executor.options.ID)
	}
	if executor.options.TaskQueue != MainTaskQueue {
		t.Fatalf("expected main task queue, got %q", executor.options.TaskQueue)
	}
	if executor.options.WorkflowIDConflictPolicy != enumspb.WORKFLOW_ID_CONFLICT_POLICY_TERMINATE_EXISTING {
		t.Fatalf("expected terminate existing conflict policy, got %v", executor.options.WorkflowIDConflictPolicy)
	}
	if executor.workflow == nil {
		t.Fatal("expected workflow function to be provided")
	}
	if len(executor.args) != 1 {
		t.Fatalf("expected one workflow arg, got %#v", executor.args)
	}
	input, ok := executor.args[0].(PostWorkflowInput)
	if !ok {
		t.Fatalf("expected PostWorkflowInput arg, got %#v", executor.args[0])
	}
	if input != (PostWorkflowInput{TaskQueue: "mock", PostID: "post_1", OrganizationID: "org_1"}) {
		t.Fatalf("unexpected workflow input: %#v", input)
	}
}

func TestTemporalStarterTerminatesPostWorkflowByDeterministicID(t *testing.T) {
	executor := &recordingTemporalExecutor{}
	starter := NewTemporalStarter(executor)

	if err := starter.TerminatePostWorkflow(context.Background(), "post_1"); err != nil {
		t.Fatalf("terminate workflow: %v", err)
	}

	if executor.terminatedWorkflowID != "post_post_1" {
		t.Fatalf("expected workflow id post_post_1, got %q", executor.terminatedWorkflowID)
	}
	if executor.terminatedRunID != "" {
		t.Fatalf("expected empty run id, got %q", executor.terminatedRunID)
	}
	if executor.terminatedReason != "post deleted" {
		t.Fatalf("unexpected termination reason %q", executor.terminatedReason)
	}
}

func TestPostWorkflowExecutesPublishActivity(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	store := &publisherStore{
		first: &WorkflowPost{
			ID:             "post_1",
			OrganizationID: "org_1",
			State:          posts.StateQueue,
			PublishDate:    time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC),
			Integration: WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		thread: []WorkflowPost{
			{
				ID:             "post_1",
				OrganizationID: "org_1",
				Content:        "Hello",
				State:          posts.StateQueue,
				Integration: WorkflowIntegration{
					ID:                 "integration_1",
					OrganizationID:     "org_1",
					ProviderIdentifier: "mock",
					Name:               "Mock Channel",
				},
			},
		},
	}
	env.RegisterWorkflow(PostWorkflow)
	env.RegisterActivity(NewActivities(NewPublisher(store)))

	env.ExecuteWorkflow(PostWorkflow, PostWorkflowInput{
		TaskQueue:      "mock",
		PostID:         "post_1",
		OrganizationID: "org_1",
	})

	if !env.IsWorkflowCompleted() {
		t.Fatal("expected workflow to complete")
	}
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow error: %v", err)
	}
	if store.published.postID != "post_1" {
		t.Fatalf("expected post published by activity, got %#v", store.published)
	}
}

func TestPostWorkflowWaitsUntilPublishDate(t *testing.T) {
	start := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	publishDate := start.Add(2 * time.Hour)
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetStartTime(start)
	store := &publisherStore{
		first: &WorkflowPost{
			ID:             "post_1",
			OrganizationID: "org_1",
			State:          posts.StateQueue,
			PublishDate:    publishDate,
			Integration: WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "mock",
				Name:               "Mock Channel",
			},
		},
		thread: []WorkflowPost{
			{
				ID:             "post_1",
				OrganizationID: "org_1",
				Content:        "Hello",
				State:          posts.StateQueue,
				PublishDate:    publishDate,
				Integration: WorkflowIntegration{
					ID:                 "integration_1",
					OrganizationID:     "org_1",
					ProviderIdentifier: "mock",
					Name:               "Mock Channel",
				},
			},
		},
	}
	env.RegisterWorkflow(PostWorkflow)
	env.RegisterActivity(NewActivities(NewPublisher(store)))

	env.ExecuteWorkflow(PostWorkflow, PostWorkflowInput{
		TaskQueue:      "mock",
		PostID:         "post_1",
		OrganizationID: "org_1",
	})

	if !env.IsWorkflowCompleted() {
		t.Fatal("expected workflow to complete")
	}
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow error: %v", err)
	}
	if env.Now().Before(publishDate) {
		t.Fatalf("expected workflow clock to advance to publish date %s, got %s", publishDate, env.Now())
	}
	if store.published.postID != "post_1" {
		t.Fatalf("expected post published after delay, got %#v", store.published)
	}
}

type recordingTemporalExecutor struct {
	options              client.StartWorkflowOptions
	workflow             any
	args                 []any
	terminatedWorkflowID string
	terminatedRunID      string
	terminatedReason     string
}

func (e *recordingTemporalExecutor) ExecuteWorkflow(_ context.Context, options client.StartWorkflowOptions, workflow any, args ...any) (client.WorkflowRun, error) {
	e.options = options
	e.workflow = workflow
	e.args = args
	return nil, nil
}

func (e *recordingTemporalExecutor) TerminateWorkflow(_ context.Context, workflowID string, runID string, reason string, details ...any) error {
	e.terminatedWorkflowID = workflowID
	e.terminatedRunID = runID
	e.terminatedReason = reason
	return nil
}
