package analytics

import (
	"context"
	"errors"
	"testing"
)

func TestServiceIntegrationAnalyticsReturnsEmptyForSocialProviderFallback(t *testing.T) {
	store := &serviceStore{integration: &Integration{ID: "integration_1", Type: "social"}}
	service := NewService(store)

	got, err := service.IntegrationAnalytics(context.Background(), "org_1", "integration_1", "7")
	if err != nil {
		t.Fatalf("integration analytics: %v", err)
	}
	if len(got) != 0 || store.integrationOrgID != "org_1" || store.integrationID != "integration_1" {
		t.Fatalf("unexpected analytics result/store state: %#v store=%#v", got, store)
	}
}

func TestServiceIntegrationAnalyticsRejectsMissingIntegration(t *testing.T) {
	service := NewService(&serviceStore{})

	_, err := service.IntegrationAnalytics(context.Background(), "org_1", "missing", "7")
	if !errors.Is(err, ErrInvalidIntegration) {
		t.Fatalf("expected ErrInvalidIntegration, got %v", err)
	}
}

func TestServicePostAnalyticsMissingAndFallbackResponses(t *testing.T) {
	missing := "missing"
	store := &serviceStore{post: &Post{ID: "post_1", ReleaseID: &missing}}
	service := NewService(store)

	got, err := service.PostAnalytics(context.Background(), "org_1", "post_1", 7)
	if err != nil {
		t.Fatalf("post analytics: %v", err)
	}
	if response, ok := got.(MissingResponse); !ok || !response.Missing {
		t.Fatalf("expected missing response, got %#v", got)
	}

	releaseID := "provider-post-1"
	store.post.ReleaseID = &releaseID
	got, err = service.PostAnalytics(context.Background(), "org_1", "post_1", 7)
	if err != nil {
		t.Fatalf("post analytics fallback: %v", err)
	}
	if rows, ok := got.([]DataSet); !ok || len(rows) != 0 {
		t.Fatalf("expected empty analytics fallback, got %#v", got)
	}
}

type serviceStore struct {
	integration      *Integration
	integrationOrgID string
	integrationID    string
	post             *Post
	postOrgID        string
	postID           string
}

func (s *serviceStore) Integration(_ context.Context, orgID string, integrationID string) (*Integration, error) {
	s.integrationOrgID = orgID
	s.integrationID = integrationID
	return s.integration, nil
}

func (s *serviceStore) Post(_ context.Context, orgID string, postID string) (*Post, error) {
	s.postOrgID = orgID
	s.postID = postID
	return s.post, nil
}
