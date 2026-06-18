package reviews

import (
	"context"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

func TestServiceApproveReleasesQueuedPostsAndStartsWorkflows(t *testing.T) {
	requested := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	now := time.Date(2026, 6, 17, 9, 30, 0, 0, time.UTC)
	store := &recordingStore{
		review: &Review{
			ID:                   "review_1",
			OrganizationID:       "org_1",
			Status:               StatusPending,
			RequestedPublishDate: requested,
			Posts: []ReviewPost{
				{PostID: "post_1", ProviderIdentifier: "mock", Group: "group_1"},
				{PostID: "post_2", ProviderIdentifier: "telegram", Group: "group_2"},
			},
		},
	}
	starter := &recordingWorkflowStarter{}
	service := NewService(Config{FrontendURL: "https://app.example.test"}, store)
	service.SetWorkflowStarter(starter)
	service.now = func() time.Time { return now }

	got, err := service.Approve(context.Background(), "org_1", Actor{UserID: "reviewer_1", Role: RoleCompliance}, "review_1", "approved")
	if err != nil {
		t.Fatalf("approve: %v", err)
	}

	if got.Status != StatusApproved || got.DecisionReason != "approved" || got.DecidedByUserID != "reviewer_1" {
		t.Fatalf("unexpected approved review: %#v", got)
	}
	if store.decision.ReviewID != "review_1" || store.decision.Status != StatusApproved || store.decision.ActorUserID != "reviewer_1" {
		t.Fatalf("unexpected decision record: %#v", store.decision)
	}
	if len(store.releasePostIDs) != 2 || store.releasePostIDs[0] != "post_1" || store.releasePostIDs[1] != "post_2" {
		t.Fatalf("unexpected released posts: %#v", store.releasePostIDs)
	}
	if !store.releasePublishDate.Equal(requested) {
		t.Fatalf("expected requested publish date, got %s", store.releasePublishDate)
	}
	if len(starter.started) != 2 {
		t.Fatalf("expected two workflows, got %#v", starter.started)
	}
	if starter.started[0] != (posts.StartPostWorkflowRequest{OrganizationID: "org_1", PostID: "post_1", TaskQueue: "mock", State: posts.StateQueue}) {
		t.Fatalf("unexpected first workflow: %#v", starter.started[0])
	}
	if starter.started[1] != (posts.StartPostWorkflowRequest{OrganizationID: "org_1", PostID: "post_2", TaskQueue: "telegram", State: posts.StateQueue}) {
		t.Fatalf("unexpected second workflow: %#v", starter.started[1])
	}
}

type recordingStore struct {
	review             *Review
	decision           Decision
	releasePostIDs     []string
	releasePublishDate time.Time
}

func (s *recordingStore) CreateReview(_ context.Context, req CreateReviewRequest) (Review, error) {
	return Review{ID: "review_1", OrganizationID: req.OrganizationID, Status: StatusPending, Posts: req.Posts}, nil
}

func (s *recordingStore) ReviewerRecipients(_ context.Context, _ string) ([]EmailRecipient, error) {
	return nil, nil
}

func (s *recordingStore) ListReviews(_ context.Context, _ string, _ ListQuery) (ListResult, error) {
	return ListResult{}, nil
}

func (s *recordingStore) ReviewByID(_ context.Context, _ string, _ string) (*Review, error) {
	return s.review, nil
}

func (s *recordingStore) ReviewEvents(_ context.Context, _ string, _ string) ([]ReviewEvent, error) {
	return nil, nil
}

func (s *recordingStore) RecordDecision(_ context.Context, decision Decision) (Review, error) {
	s.decision = decision
	if s.review != nil {
		s.review.Status = decision.Status
		s.review.DecisionReason = decision.Reason
		s.review.DecidedByUserID = decision.ActorUserID
		return *s.review, nil
	}
	return Review{}, nil
}

func (s *recordingStore) ReleasePosts(_ context.Context, orgID string, postIDs []string, publishDate time.Time) error {
	s.releasePostIDs = append([]string(nil), postIDs...)
	s.releasePublishDate = publishDate
	return nil
}

type recordingWorkflowStarter struct {
	started []posts.StartPostWorkflowRequest
}

func (s *recordingWorkflowStarter) StartPostWorkflow(_ context.Context, req posts.StartPostWorkflowRequest) error {
	s.started = append(s.started, req)
	return nil
}
