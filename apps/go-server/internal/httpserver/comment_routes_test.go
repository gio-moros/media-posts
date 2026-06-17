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
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/comments"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

func TestPublicPostCommentsReturnsWrappedComments(t *testing.T) {
	store := &commentRouteStore{
		comments: []comments.Comment{
			{
				ID:             "comment_1",
				Content:        "Looks good",
				OrganizationID: "org_1",
				PostID:         "post_1",
				UserID:         "user_1",
				CreatedAt:      time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
				UpdatedAt:      time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
			},
		},
	}
	handler := commentRoutesTestHandler(config.Config{JWTSecret: "postiz-secret"}, nil, comments.NewService(store))

	request := httptest.NewRequest(http.MethodGet, "/public/posts/post_1/comments", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.listPostID != "post_1" {
		t.Fatalf("unexpected list post id %q", store.listPostID)
	}
	var body comments.ListResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body.Comments) != 1 || body.Comments[0].ID != "comment_1" {
		t.Fatalf("unexpected comments body: %#v", body)
	}
}

func TestCreatePostCommentUsesAuthContext(t *testing.T) {
	const secret = "postiz-secret"
	store := &commentRouteStore{
		created: comments.Comment{
			ID:             "comment_1",
			Content:        "Looks good",
			OrganizationID: "org_1",
			PostID:         "post_1",
			UserID:         "user_1",
			CreatedAt:      time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
			UpdatedAt:      time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
		},
	}
	handler := commentRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), comments.NewService(store))
	body := bytes.NewBufferString(`{"comment":"Looks good"}`)

	request := httptest.NewRequest(http.MethodPost, "/posts/post_1/comments", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.createdReq.OrganizationID != "org_1" || store.createdReq.UserID != "user_1" || store.createdReq.PostID != "post_1" {
		t.Fatalf("unexpected create request: %#v", store.createdReq)
	}
	var bodyComment comments.Comment
	if err := json.NewDecoder(response.Body).Decode(&bodyComment); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if bodyComment.ID != "comment_1" || bodyComment.Content != "Looks good" {
		t.Fatalf("unexpected comment body: %#v", bodyComment)
	}
}

func commentRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *comments.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterCommentRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type commentRouteStore struct {
	listPostID string
	comments   []comments.Comment
	createdReq comments.CreateComment
	created    comments.Comment
}

func (s *commentRouteStore) CommentsByPost(_ context.Context, postID string) ([]comments.Comment, error) {
	s.listPostID = postID
	return s.comments, nil
}

func (s *commentRouteStore) CreateComment(_ context.Context, req comments.CreateComment) (comments.Comment, error) {
	s.createdReq = req
	return s.created, nil
}
