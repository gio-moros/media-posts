package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/teams"
)

func TestTeamListInviteAndDeleteUseAuthOrganization(t *testing.T) {
	const secret = "postiz-secret"
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	store := &teamRouteStore{
		response: teams.TeamResponse{Users: []teams.Member{
			{Role: "ADMIN", User: teams.TeamUser{ID: "user_1", Email: "owner@example.com", SendSuccessEmails: true, SendFailureEmails: true, SendStreakEmails: true}},
			{Role: "USER", User: teams.TeamUser{ID: "user_2", Email: "member@example.com"}},
		}},
		membership: &teams.UserOrganization{ID: "membership_2", UserID: "user_2", OrganizationID: "org_1", Role: "USER", CreatedAt: now, UpdatedAt: now},
	}
	handler := teamRoutesTestHandler(config.Config{JWTSecret: secret, FrontendURL: "https://frontend.local"}, oauthAppRouteResolver(secret, "ADMIN"), teams.NewService(store, "https://frontend.local", secret))

	list := httptest.NewRequest(http.MethodGet, "/settings/team", nil)
	list.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list: expected status %d, got %d with body %q", http.StatusOK, listResponse.Code, listResponse.Body.String())
	}
	if store.listOrgID != "org_1" {
		t.Fatalf("unexpected list org id %q", store.listOrgID)
	}
	var listBody teams.TeamResponse
	if err := json.NewDecoder(listResponse.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listBody.Users) != 2 || listBody.Users[1].User.Email != "member@example.com" {
		t.Fatalf("unexpected list body: %#v", listBody)
	}

	invite := httptest.NewRequest(http.MethodPost, "/settings/team", bytes.NewBufferString(`{"email":"member@example.com","role":"USER","sendEmail":true}`))
	invite.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	inviteResponse := httptest.NewRecorder()
	handler.ServeHTTP(inviteResponse, invite)
	if inviteResponse.Code != http.StatusOK {
		t.Fatalf("invite: expected status %d, got %d with body %q", http.StatusOK, inviteResponse.Code, inviteResponse.Body.String())
	}
	var inviteBody teams.InviteResponse
	if err := json.NewDecoder(inviteResponse.Body).Decode(&inviteBody); err != nil {
		t.Fatalf("decode invite: %v", err)
	}
	if !strings.HasPrefix(inviteBody.URL, "https://frontend.local/?org=") {
		t.Fatalf("unexpected invite url: %#v", inviteBody)
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/settings/team/user_2", nil)
	deleteRequest.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleteRequest)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete: expected status %d, got %d with body %q", http.StatusOK, deleteResponse.Code, deleteResponse.Body.String())
	}
	if store.membershipOrgID != "org_1" || store.membershipUserID != "user_2" || store.deletedOrgID != "org_1" || store.deletedUserID != "user_2" {
		t.Fatalf("unexpected delete store state: %#v", store)
	}
}

func TestTeamRoutesRequireAdminRole(t *testing.T) {
	const secret = "postiz-secret"
	handler := teamRoutesTestHandler(config.Config{JWTSecret: secret}, oauthAppRouteResolver(secret, "USER"), teams.NewService(&teamRouteStore{}, "https://frontend.local", secret))

	request := httptest.NewRequest(http.MethodGet, "/settings/team", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusForbidden, response.Code, response.Body.String())
	}
}

func teamRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *teams.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterTeamRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

type teamRouteStore struct {
	response         teams.TeamResponse
	listOrgID        string
	membership       *teams.UserOrganization
	membershipOrgID  string
	membershipUserID string
	deletedOrgID     string
	deletedUserID    string
}

func (s *teamRouteStore) List(_ context.Context, orgID string) (teams.TeamResponse, error) {
	s.listOrgID = orgID
	return s.response, nil
}

func (s *teamRouteStore) Membership(_ context.Context, orgID string, userID string) (*teams.UserOrganization, error) {
	s.membershipOrgID = orgID
	s.membershipUserID = userID
	return s.membership, nil
}

func (s *teamRouteStore) DeleteMember(_ context.Context, orgID string, userID string) (teams.UserOrganization, error) {
	s.deletedOrgID = orgID
	s.deletedUserID = userID
	if s.membership != nil {
		return *s.membership, nil
	}
	return teams.UserOrganization{}, nil
}
