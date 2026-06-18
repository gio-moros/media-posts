package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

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

func TestTemporalStarterStartsAutopostWorkflow(t *testing.T) {
	executor := &recordingTemporalExecutor{}
	starter := NewTemporalStarter(executor)

	err := starter.StartAutopost(context.Background(), "org_1", "autopost_1")
	if err != nil {
		t.Fatalf("start autopost workflow: %v", err)
	}

	if executor.options.ID != "autopost-autopost_1" {
		t.Fatalf("expected workflow id autopost-autopost_1, got %q", executor.options.ID)
	}
	if executor.options.TaskQueue != MainTaskQueue {
		t.Fatalf("expected main task queue, got %q", executor.options.TaskQueue)
	}
	if executor.workflow == nil {
		t.Fatal("expected workflow function to be provided")
	}
	if len(executor.args) != 1 {
		t.Fatalf("expected one workflow arg, got %#v", executor.args)
	}
	input, ok := executor.args[0].(AutoPostWorkflowInput)
	if !ok {
		t.Fatalf("expected AutoPostWorkflowInput arg, got %#v", executor.args[0])
	}
	if input != (AutoPostWorkflowInput{ID: "autopost_1", Immediately: true}) {
		t.Fatalf("unexpected workflow input: %#v", input)
	}
}

func TestTemporalStarterStopsAutopostWorkflow(t *testing.T) {
	executor := &recordingTemporalExecutor{}
	starter := NewTemporalStarter(executor)

	if err := starter.StopAutopost(context.Background(), "autopost_1"); err != nil {
		t.Fatalf("stop autopost workflow: %v", err)
	}

	if executor.terminatedWorkflowID != "autopost-autopost_1" {
		t.Fatalf("expected workflow id autopost-autopost_1, got %q", executor.terminatedWorkflowID)
	}
	if executor.terminatedRunID != "" {
		t.Fatalf("expected empty run id, got %q", executor.terminatedRunID)
	}
	if executor.terminatedReason != "autopost disabled" {
		t.Fatalf("unexpected termination reason %q", executor.terminatedReason)
	}
}

func TestTemporalDigestEmailNotifierSignalsWithStart(t *testing.T) {
	client := &recordingSignalWithStartClient{}
	notifier := NewTemporalDigestEmailNotifier(client)

	err := notifier.QueueDigestEmail(context.Background(), "org_1", WorkflowDigestEmail{
		Title:   "Published",
		Message: "Published at https://example.test/post",
		Type:    WorkflowNotificationSuccess,
	})
	if err != nil {
		t.Fatalf("queue digest email: %v", err)
	}

	if client.workflowID != "digest_email_workflow_org_1" {
		t.Fatalf("unexpected workflow id: %q", client.workflowID)
	}
	if client.signalName != DigestEmailSignal {
		t.Fatalf("unexpected signal name: %q", client.signalName)
	}
	signaled, ok := client.signalArg.([]WorkflowDigestEmail)
	if !ok || len(signaled) != 1 || signaled[0].Title != "Published" {
		t.Fatalf("unexpected signal arg: %#v", client.signalArg)
	}
	if client.options.TaskQueue != MainTaskQueue {
		t.Fatalf("expected main task queue, got %q", client.options.TaskQueue)
	}
	if client.options.WorkflowIDConflictPolicy != enumspb.WORKFLOW_ID_CONFLICT_POLICY_USE_EXISTING {
		t.Fatalf("expected use-existing conflict policy, got %v", client.options.WorkflowIDConflictPolicy)
	}
	input, ok := client.workflowArgs[0].(DigestEmailWorkflowInput)
	if !ok || input.OrganizationID != "org_1" {
		t.Fatalf("unexpected workflow args: %#v", client.workflowArgs)
	}
}

func TestTemporalStreakNotifierStartsWorkflowWithTerminateExisting(t *testing.T) {
	executor := &recordingTemporalExecutor{}
	notifier := NewTemporalStreakNotifier(executor)

	err := notifier.StartStreakWorkflow(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("start streak workflow: %v", err)
	}

	if executor.options.ID != "streak_org_1" {
		t.Fatalf("expected workflow id streak_org_1, got %q", executor.options.ID)
	}
	if executor.options.TaskQueue != MainTaskQueue {
		t.Fatalf("expected main task queue, got %q", executor.options.TaskQueue)
	}
	if executor.options.WorkflowIDConflictPolicy != enumspb.WORKFLOW_ID_CONFLICT_POLICY_TERMINATE_EXISTING {
		t.Fatalf("expected terminate-existing conflict policy, got %v", executor.options.WorkflowIDConflictPolicy)
	}
	input, ok := executor.args[0].(StreakWorkflowInput)
	if !ok || input.OrganizationID != "org_1" {
		t.Fatalf("unexpected workflow args: %#v", executor.args)
	}
}

func TestPostWorkflowActivityOptionsUseRequestedTaskQueue(t *testing.T) {
	mainOptions := postWorkflowActivityOptions(MainTaskQueue)
	if mainOptions.TaskQueue != MainTaskQueue {
		t.Fatalf("expected main task queue, got %q", mainOptions.TaskQueue)
	}

	providerOptions := postWorkflowActivityOptions("mock")
	if providerOptions.TaskQueue != "mock" {
		t.Fatalf("expected provider task queue mock, got %q", providerOptions.TaskQueue)
	}
	if providerOptions.StartToCloseTimeout != 10*time.Minute {
		t.Fatalf("expected 10 minute activity timeout, got %s", providerOptions.StartToCloseTimeout)
	}
	if providerOptions.RetryPolicy == nil {
		t.Fatal("expected retry policy")
	}
	if providerOptions.RetryPolicy.MaximumAttempts != 3 {
		t.Fatalf("expected 3 retry attempts, got %d", providerOptions.RetryPolicy.MaximumAttempts)
	}
	if providerOptions.RetryPolicy.InitialInterval != time.Second {
		t.Fatalf("expected 1 second initial retry interval, got %s", providerOptions.RetryPolicy.InitialInterval)
	}
	if providerOptions.RetryPolicy.MaximumInterval != time.Minute {
		t.Fatalf("expected 1 minute maximum retry interval, got %s", providerOptions.RetryPolicy.MaximumInterval)
	}
}

func TestAutoPostWorkflowActivityOptionsMatchTypeScriptWorkflow(t *testing.T) {
	options := autoPostWorkflowActivityOptions()
	if options.TaskQueue != MainTaskQueue {
		t.Fatalf("expected main task queue, got %q", options.TaskQueue)
	}
	if options.StartToCloseTimeout != 10*time.Minute {
		t.Fatalf("expected 10 minute activity timeout, got %s", options.StartToCloseTimeout)
	}
	if options.RetryPolicy == nil {
		t.Fatal("expected retry policy")
	}
	if options.RetryPolicy.MaximumAttempts != 3 {
		t.Fatalf("expected 3 retry attempts, got %d", options.RetryPolicy.MaximumAttempts)
	}
	if options.RetryPolicy.InitialInterval != 2*time.Minute {
		t.Fatalf("expected 2 minute initial interval, got %s", options.RetryPolicy.InitialInterval)
	}
	if options.RetryPolicy.BackoffCoefficient != 1 {
		t.Fatalf("expected no retry backoff, got %f", options.RetryPolicy.BackoffCoefficient)
	}
}

func TestDigestEmailWorkflowActivityOptionsMatchTypeScriptWorkflow(t *testing.T) {
	options := digestEmailWorkflowActivityOptions()
	if options.TaskQueue != MainTaskQueue {
		t.Fatalf("expected main task queue, got %q", options.TaskQueue)
	}
	if options.StartToCloseTimeout != 10*time.Minute {
		t.Fatalf("expected 10 minute activity timeout, got %s", options.StartToCloseTimeout)
	}
	if options.RetryPolicy == nil {
		t.Fatal("expected retry policy")
	}
	if options.RetryPolicy.MaximumAttempts != 3 {
		t.Fatalf("expected 3 retry attempts, got %d", options.RetryPolicy.MaximumAttempts)
	}
	if options.RetryPolicy.InitialInterval != 2*time.Minute {
		t.Fatalf("expected 2 minute initial interval, got %s", options.RetryPolicy.InitialInterval)
	}
	if options.RetryPolicy.BackoffCoefficient != 1 {
		t.Fatalf("expected no retry backoff, got %f", options.RetryPolicy.BackoffCoefficient)
	}
}

func TestStreakWorkflowActivityOptionsMatchTypeScriptWorkflow(t *testing.T) {
	options := streakWorkflowActivityOptions()
	if options.TaskQueue != MainTaskQueue {
		t.Fatalf("expected main task queue, got %q", options.TaskQueue)
	}
	if options.StartToCloseTimeout != 10*time.Minute {
		t.Fatalf("expected 10 minute activity timeout, got %s", options.StartToCloseTimeout)
	}
	if options.RetryPolicy == nil {
		t.Fatal("expected retry policy")
	}
	if options.RetryPolicy.MaximumAttempts != 3 {
		t.Fatalf("expected 3 retry attempts, got %d", options.RetryPolicy.MaximumAttempts)
	}
	if options.RetryPolicy.InitialInterval != 2*time.Minute {
		t.Fatalf("expected 2 minute initial interval, got %s", options.RetryPolicy.InitialInterval)
	}
	if options.RetryPolicy.BackoffCoefficient != 1 {
		t.Fatalf("expected no retry backoff, got %f", options.RetryPolicy.BackoffCoefficient)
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

func TestDigestEmailActivitySendsBatchedPreferenceFilteredEmails(t *testing.T) {
	store := &publisherStore{
		emailRecipientsByType: map[WorkflowNotificationType][]WorkflowEmailRecipient{
			WorkflowNotificationSuccess: {
				{Email: "success@example.com"},
				{Email: "both@example.com"},
			},
			WorkflowNotificationFail: {
				{Email: "both@example.com"},
			},
			WorkflowNotificationInfo: {
				{Email: "info@example.com"},
			},
		},
	}
	sender := &recordingEmailSender{hasProvider: true}
	activities := NewActivities(NewPublisherWithEmailSender(store, sender))

	err := activities.DigestEmailActivity(context.Background(), DigestEmailActivityInput{
		OrganizationID: "org_1",
		Emails: []WorkflowDigestEmail{
			{Title: "Published", Message: "Published message", Type: WorkflowNotificationSuccess},
			{Title: "Failed", Message: "Failed message", Type: WorkflowNotificationFail},
			{Title: "Info", Message: "Info message", Type: WorkflowNotificationInfo},
		},
	})
	if err != nil {
		t.Fatalf("digest email activity: %v", err)
	}
	gotByRecipient := map[string]emailMessage{}
	for _, message := range sender.messages {
		gotByRecipient[message.To] = emailMessage{subject: message.Subject, html: message.HTML}
	}
	if gotByRecipient["success@example.com"] != (emailMessage{subject: "Published", html: "Published message"}) {
		t.Fatalf("unexpected success recipient email: %#v", gotByRecipient["success@example.com"])
	}
	if gotByRecipient["both@example.com"] != (emailMessage{subject: "[Gomposter] Your latest notifications", html: "Published message<br/>Failed message"}) {
		t.Fatalf("unexpected combined recipient email: %#v", gotByRecipient["both@example.com"])
	}
	if gotByRecipient["info@example.com"] != (emailMessage{subject: "Info", html: "Info message"}) {
		t.Fatalf("unexpected info recipient email: %#v", gotByRecipient["info@example.com"])
	}
}

func TestDigestEmailWorkflowSleepsAndSendsDigest(t *testing.T) {
	start := time.Date(2026, 6, 17, 12, 0, 0, 0, time.UTC)
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetStartTime(start)
	store := &publisherStore{
		emailRecipientsByType: map[WorkflowNotificationType][]WorkflowEmailRecipient{
			WorkflowNotificationSuccess: {{Email: "owner@example.com"}},
		},
	}
	sender := &recordingEmailSender{hasProvider: true}
	env.RegisterWorkflow(DigestEmailWorkflow)
	env.RegisterActivity(NewActivities(NewPublisherWithEmailSender(store, sender)))

	env.ExecuteWorkflow(DigestEmailWorkflow, DigestEmailWorkflowInput{
		OrganizationID: "org_1",
		Queue: []WorkflowDigestEmail{{
			Title:   "Published",
			Message: "Published message",
			Type:    WorkflowNotificationSuccess,
		}},
	})

	if !env.IsWorkflowCompleted() {
		t.Fatal("expected workflow to complete")
	}
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow error: %v", err)
	}
	if env.Now().Before(start.Add(time.Hour)) {
		t.Fatalf("expected workflow clock to advance by one hour, got %s", env.Now())
	}
	if len(sender.messages) != 1 || sender.messages[0].To != "owner@example.com" || sender.messages[0].Subject != "Published" {
		t.Fatalf("unexpected digest emails: %#v", sender.messages)
	}
}

func TestStreakEmailActivitySendsOptedInReminderEmails(t *testing.T) {
	store := &publisherStore{
		emailRecipientsByType: map[WorkflowNotificationType][]WorkflowEmailRecipient{
			WorkflowNotificationStreak: {
				{Email: "owner@example.com"},
				{Email: "admin@example.com"},
			},
		},
	}
	sender := &recordingEmailSender{hasProvider: true}
	activities := NewActivities(NewPublisherWithEmailSender(store, sender))

	err := activities.StreakEmailActivity(context.Background(), StreakWorkflowInput{OrganizationID: "org_1"})
	if err != nil {
		t.Fatalf("streak email activity: %v", err)
	}
	if store.emailRecipientLookup != (notificationRecipientLookup{orgID: "org_1", notificationType: WorkflowNotificationStreak}) {
		t.Fatalf("unexpected recipient lookup: %#v", store.emailRecipientLookup)
	}
	if len(sender.messages) != 2 {
		t.Fatalf("expected two streak emails, got %#v", sender.messages)
	}
	if sender.messages[0].Subject != "Streak Reminder" ||
		sender.messages[0].HTML != "<p>You are about to lose your streak in two hours! schedule a post now to keep it!</p>" {
		t.Fatalf("unexpected streak email: %#v", sender.messages[0])
	}
}

func TestStreakWorkflowUpdatesStreakAndSendsReminder(t *testing.T) {
	start := time.Date(2026, 6, 17, 12, 0, 0, 0, time.UTC)
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetStartTime(start)
	store := &publisherStore{
		emailRecipientsByType: map[WorkflowNotificationType][]WorkflowEmailRecipient{
			WorkflowNotificationStreak: {{Email: "owner@example.com"}},
		},
	}
	sender := &recordingEmailSender{hasProvider: true}
	env.RegisterWorkflow(StreakWorkflow)
	env.RegisterActivity(NewActivities(NewPublisherWithEmailSender(store, sender)))

	env.ExecuteWorkflow(StreakWorkflow, StreakWorkflowInput{OrganizationID: "org_1"})

	if !env.IsWorkflowCompleted() {
		t.Fatal("expected workflow to complete")
	}
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow error: %v", err)
	}
	if env.Now().Before(start.Add(24 * time.Hour)) {
		t.Fatalf("expected workflow clock to advance by one day, got %s", env.Now())
	}
	if len(store.streakActions) != 2 ||
		store.streakActions[0] != (streakActionRecord{orgID: "org_1", action: WorkflowStreakStart}) ||
		store.streakActions[1] != (streakActionRecord{orgID: "org_1", action: WorkflowStreakEnd}) {
		t.Fatalf("unexpected streak actions: %#v", store.streakActions)
	}
	if len(sender.messages) != 1 || sender.messages[0].To != "owner@example.com" {
		t.Fatalf("unexpected streak emails: %#v", sender.messages)
	}
}

func TestPublishPostActivityMarksTerminalProviderErrorsNonRetryable(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "discord",
			Name:               "Discord Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "discord",
				Name:               "Discord Channel",
			}),
		},
	}
	publisher := NewPublisher(store)
	publisher.RegisterProvider("discord", &staticProviderPublisher{
		err: NewProviderPublishError("discord", 403, `{"code":50013}`, nil),
	})
	activities := NewActivities(publisher)

	err := activities.PublishPostActivity(context.Background(), PostWorkflowInput{
		TaskQueue:      "discord",
		PostID:         "post_1",
		OrganizationID: "org_1",
	})
	var appErr *temporal.ApplicationError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected Temporal application error, got %v", err)
	}
	if !appErr.NonRetryable() {
		t.Fatalf("expected non-retryable application error, got %v", appErr)
	}
	if appErr.Type() != "provider_bad_body" {
		t.Fatalf("expected provider_bad_body error type, got %q", appErr.Type())
	}
}

func TestPublishPostActivityLeavesRetryProviderErrorsRetryable(t *testing.T) {
	store := &publisherStore{
		first: queuedWorkflowPost("post_1", WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "instagram",
			Name:               "Instagram Channel",
		}),
		thread: []WorkflowPost{
			*queuedWorkflowPost("post_1", WorkflowIntegration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "instagram",
				Name:               "Instagram Channel",
			}),
		},
	}
	publisher := NewPublisher(store)
	publisher.RegisterProvider("instagram", &staticProviderPublisher{
		err: NewProviderPublishError("instagram", 500, `{"message":"An unknown error occurred"}`, nil),
	})
	activities := NewActivities(publisher)

	err := activities.PublishPostActivity(context.Background(), PostWorkflowInput{
		TaskQueue:      "instagram",
		PostID:         "post_1",
		OrganizationID: "org_1",
	})
	var publishErr *ProviderPublishError
	if !errors.As(err, &publishErr) {
		t.Fatalf("expected ProviderPublishError, got %v", err)
	}
	if publishErr.Kind != ProviderErrorRetry {
		t.Fatalf("expected retry provider error, got %q", publishErr.Kind)
	}
	var appErr *temporal.ApplicationError
	if errors.As(err, &appErr) {
		t.Fatalf("expected retryable provider error, got Temporal application error %v", appErr)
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

func TestPostWorkflowSchedulesRepeatChildWorkflow(t *testing.T) {
	start := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	intervalDays := 1
	repeatingFirst := WorkflowPost{
		ID:             "post_1",
		OrganizationID: "org_1",
		State:          posts.StateQueue,
		PublishDate:    start,
		IntervalInDays: &intervalDays,
		Integration: WorkflowIntegration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "mock",
			Name:               "Mock Channel",
		},
	}
	nonRepeatingFirst := repeatingFirst
	nonRepeatingFirst.IntervalInDays = nil
	threadPost := repeatingFirst
	threadPost.Content = "Hello"
	threadPost.IntervalInDays = nil

	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetStartTime(start)
	store := &publisherStore{
		firsts: []*WorkflowPost{
			&repeatingFirst,
			&nonRepeatingFirst,
		},
		thread: []WorkflowPost{threadPost},
	}

	var childStarted int
	var childWorkflowID string
	var childWorkflowType string
	var childInput PostWorkflowInput
	var decodeErr error
	env.SetOnChildWorkflowStartedListener(func(info *workflow.Info, _ workflow.Context, args converter.EncodedValues) {
		childStarted++
		childWorkflowID = info.WorkflowExecution.ID
		childWorkflowType = info.WorkflowType.Name
		decodeErr = args.Get(&childInput)
	})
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
	if decodeErr != nil {
		t.Fatalf("decode child workflow input: %v", decodeErr)
	}
	if childStarted != 1 {
		t.Fatalf("expected one repeat child workflow, got %d", childStarted)
	}
	if childWorkflowType != "PostWorkflow" {
		t.Fatalf("expected PostWorkflow child, got %q", childWorkflowType)
	}
	expectedID := repeatPostWorkflowID("post_1", start.Add(24*time.Hour))
	if childWorkflowID != expectedID {
		t.Fatalf("expected repeat child workflow id %q, got %q", expectedID, childWorkflowID)
	}
	if childInput != (PostWorkflowInput{TaskQueue: "mock", PostID: "post_1", OrganizationID: "org_1", PostNow: true}) {
		t.Fatalf("unexpected child workflow input: %#v", childInput)
	}
	if env.Now().Before(start.Add(24 * time.Hour)) {
		t.Fatalf("expected workflow clock to advance to repeat interval, got %s", env.Now())
	}
}

func TestRepeatPostDelaySubtractsElapsedTime(t *testing.T) {
	start := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)

	got := repeatPostDelay(7, start, start.Add(2*time.Hour))
	want := 7*24*time.Hour - 2*time.Hour
	if got != want {
		t.Fatalf("expected %s, got %s", want, got)
	}
}

func TestRepeatPostDelayClampsPastIntervals(t *testing.T) {
	start := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)

	if got := repeatPostDelay(1, start, start.Add(25*time.Hour)); got != 0 {
		t.Fatalf("expected zero delay, got %s", got)
	}
	if got := repeatPostDelay(0, start, start); got != 0 {
		t.Fatalf("expected zero delay for disabled interval, got %s", got)
	}
}

func TestRepeatPostWorkflowIDIsDeterministic(t *testing.T) {
	at := time.Date(2026, 6, 17, 12, 0, 0, 123, time.UTC)

	got := repeatPostWorkflowID("post_1", at)
	want := "post_post_1_repeat_1781697600000000123"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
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

type recordingSignalWithStartClient struct {
	workflowID   string
	signalName   string
	signalArg    any
	options      client.StartWorkflowOptions
	workflow     any
	workflowArgs []any
}

func (c *recordingSignalWithStartClient) SignalWithStartWorkflow(_ context.Context, workflowID string, signalName string, signalArg interface{}, options client.StartWorkflowOptions, workflow interface{}, workflowArgs ...interface{}) (client.WorkflowRun, error) {
	c.workflowID = workflowID
	c.signalName = signalName
	c.signalArg = signalArg
	c.options = options
	c.workflow = workflow
	c.workflowArgs = workflowArgs
	return nil, nil
}

type emailMessage struct {
	subject string
	html    string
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
