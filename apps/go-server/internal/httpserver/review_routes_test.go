package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/reviews"
)

func TestReviewRoutesAllowComplianceApproval(t *testing.T) {
	const secret = "postiz-secret"
	store := &reviewRouteStore{
		review: &reviews.Review{
			ID:                   "review_1",
			OrganizationID:       "org_1",
			Status:               reviews.StatusPending,
			RequestedPublishDate: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
			Posts:                []reviews.ReviewPost{{PostID: "post_1", ProviderIdentifier: "mock"}},
		},
	}
	service := reviews.NewService(reviews.Config{FrontendURL: "https://frontend.local"}, store)
	handler := reviewRoutesTestHandler(config.Config{JWTSecret: secret}, oauthAppRouteResolver(secret, reviews.RoleCompliance), service)

	request := httptest.NewRequest(http.MethodPost, "/reviews/review_1/approve", bytes.NewBufferString(`{"reason":"approved"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.decision.Status != reviews.StatusApproved || store.decision.ActorUserID != "user_1" {
		t.Fatalf("unexpected decision: %#v", store.decision)
	}
	var body reviews.Review
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode review: %v", err)
	}
	if body.ID != "review_1" || body.Status != reviews.StatusApproved {
		t.Fatalf("unexpected response: %#v", body)
	}
}

func TestReviewRoutesRejectUserApproval(t *testing.T) {
	const secret = "postiz-secret"
	service := reviews.NewService(reviews.Config{}, &reviewRouteStore{
		review: &reviews.Review{ID: "review_1", OrganizationID: "org_1", Status: reviews.StatusPending},
	})
	handler := reviewRoutesTestHandler(config.Config{JWTSecret: secret}, oauthAppRouteResolver(secret, reviews.RoleUser), service)

	request := httptest.NewRequest(http.MethodPost, "/reviews/review_1/approve", bytes.NewBufferString(`{"reason":"approved"}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusForbidden, response.Code, response.Body.String())
	}
}

func reviewRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *reviews.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterReviewRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type reviewRouteStore struct {
	review      *reviews.Review
	decision    reviews.Decision
	releasedIDs []string
	releaseDate time.Time
}

func (s *reviewRouteStore) CreateReview(_ context.Context, req reviews.CreateReviewRequest) (reviews.Review, error) {
	return reviews.Review{ID: "review_1", OrganizationID: req.OrganizationID, Status: reviews.StatusPending}, nil
}

func (s *reviewRouteStore) ReviewerRecipients(_ context.Context, _ string) ([]reviews.EmailRecipient, error) {
	return nil, nil
}

func (s *reviewRouteStore) ListReviews(_ context.Context, _ string, _ reviews.ListQuery) (reviews.ListResult, error) {
	return reviews.ListResult{Object: "list", URL: "/reviews", Data: []reviews.Review{}}, nil
}

func (s *reviewRouteStore) ReviewByID(_ context.Context, _ string, _ string) (*reviews.Review, error) {
	return s.review, nil
}

func (s *reviewRouteStore) ReviewEvents(_ context.Context, _ string, _ string) ([]reviews.ReviewEvent, error) {
	return nil, nil
}

func (s *reviewRouteStore) RecordDecision(_ context.Context, decision reviews.Decision) (reviews.Review, error) {
	s.decision = decision
	if s.review != nil {
		s.review.Status = decision.Status
		s.review.DecisionReason = decision.Reason
		s.review.DecidedByUserID = decision.ActorUserID
		return *s.review, nil
	}
	return reviews.Review{}, nil
}

func (s *reviewRouteStore) ReleasePosts(_ context.Context, _ string, postIDs []string, publishDate time.Time) error {
	s.releasedIDs = append([]string(nil), postIDs...)
	s.releaseDate = publishDate
	return nil
}
