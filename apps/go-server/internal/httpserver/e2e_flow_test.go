package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/admin"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/analytics"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/announcements"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/approvedapps"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/autopost"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/billing"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/comments"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/copilot"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/enterprise"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/integration"
	postizmedia "github.com/gitroomhq/postiz-app/apps/go-server/internal/media"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/notifications"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/oauthapps"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/publicagent"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/sets"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/settings"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/signatures"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/stripehook"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/teams"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/thirdparty"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/users"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/webhooks"
)

func TestMockProviderScheduleFlowOverHTTP(t *testing.T) {
	const secret = "postiz-secret"
	cfg := config.Config{JWTSecret: secret, AgentAPIKey: "agent-secret", FrontendURL: "http://frontend.local"}
	accountStore := &flowAccountStore{}
	resolver := account.NewContextResolver(account.ContextConfig{JWTSecret: secret}, accountStore)
	adminStore := &flowAdminStore{}
	approvedAppsStore := &flowApprovedAppsStore{
		rows: []approvedapps.Authorization{flowApprovedApp()},
	}
	autopostStore := &flowAutopostStore{}
	autopostFeed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<rss><channel><item><link>https://example.com/autopost-new</link><pubDate>Wed, 17 Jun 2026 10:00:00 +0000</pubDate><description><![CDATA[<p>Autopost item</p>]]></description></item></channel></rss>`))
	}))
	defer autopostFeed.Close()
	oauthAppStore := &flowOAuthAppStore{}
	userSettingsStore := &flowUserSettingsStore{
		personal: users.Personal{
			ID: "user_1",
		},
		email: users.EmailNotifications{
			SendSuccessEmails: true,
			SendFailureEmails: true,
			SendStreakEmails:  true,
		},
	}
	integrationStore := &flowIntegrationStore{}
	postStore := &flowPostStore{integrations: integrationStore}
	analyticsStore := &flowAnalyticsStore{integrations: integrationStore, posts: postStore}
	announcementStore := &flowAnnouncementStore{}
	commentStore := &flowCommentStore{}
	mediaStore := &flowMediaStore{}
	notificationStore := &flowNotificationStore{
		lastRead: time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC),
		notifications: []notifications.Notification{{
			CreatedAt: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
			Content:   "Mock post published",
		}},
	}
	setStore := &flowSetStore{}
	publicAgentStore := &flowPublicAgentStore{}
	settingsStore := &flowSettingsStore{shortlink: settings.ShortlinkAsk}
	signatureStore := &flowSignatureStore{}
	subscriptionIdentifier := "checkout_1"
	subscriptionStore := &flowSubscriptionStore{row: &subscriptions.Subscription{
		ID:               "sub_1",
		OrganizationID:   "org_1",
		SubscriptionTier: "PRO",
		Identifier:       &subscriptionIdentifier,
		Period:           "MONTHLY",
		TotalChannels:    30,
		CreatedAt:        time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
		UpdatedAt:        time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
	}}
	teamStore := &flowTeamStore{members: []teams.Member{
		{Role: "ADMIN", User: teams.TeamUser{ID: "user_1", Email: "user@example.com", SendSuccessEmails: true, SendFailureEmails: true, SendStreakEmails: true}},
		{Role: "USER", User: teams.TeamUser{ID: "user_2", Email: "member@example.com"}},
	}}
	thirdPartyStore := &flowThirdPartyStore{}
	webhookStore := &flowWebhookStore{}
	analyticsService := analytics.NewService(analyticsStore)
	copilotService := copilot.NewService()
	integrationService := integration.NewService(integrationStore)
	postService := posts.NewService(postStore)
	mediaService := postizmedia.NewService(mediaStore, t.TempDir(), "http://frontend.local", "")
	mediaService.SetMultipartClient(&flowMultipartClient{})

	mux := http.NewServeMux()
	RegisterAuthRoutes(mux, cfg, account.NewService(account.Config{JWTSecret: secret}, accountStore))
	RegisterStripeRoutes(mux, stripehook.NewServiceWithSubscriptions(subscriptions.NewService(subscriptionStore)))
	RegisterEnterpriseRoutes(mux, cfg)
	RegisterPublicRoutes(mux, cfg, subscriptions.NewService(subscriptionStore), publicagent.NewService(publicAgentStore))
	RegisterUserRoutes(mux, cfg, resolver)
	RegisterAdminRoutes(mux, cfg, resolver, admin.NewService(adminStore))
	RegisterUserSettingsRoutes(mux, cfg, resolver, users.NewService(userSettingsStore))
	RegisterApprovedAppsRoutes(mux, cfg, resolver, approvedapps.NewService(approvedAppsStore))
	RegisterAutopostRoutes(mux, cfg, resolver, autopost.NewService(autopostStore))
	RegisterBillingRoutes(mux, cfg, resolver, billing.NewService(subscriptionStore))
	oauthService := oauthapps.NewService(oauthAppStore, secret)
	RegisterOAuthAppRoutes(mux, cfg, resolver, oauthService)
	RegisterOAuthRoutes(mux, cfg, resolver, oauthService)
	RegisterAnalyticsRoutes(mux, cfg, resolver, analyticsService)
	RegisterAnnouncementRoutes(mux, cfg, resolver, announcements.NewService(announcementStore))
	RegisterIntegrationRoutes(mux, cfg, resolver, integrationService)
	RegisterPostRoutes(mux, cfg, resolver, postService)
	RegisterCommentRoutes(mux, cfg, resolver, comments.NewService(commentStore))
	RegisterCopilotRoutes(mux, cfg, resolver, copilotService)
	RegisterMediaRoutes(mux, cfg, resolver, mediaService)
	RegisterNotificationRoutes(mux, cfg, resolver, notifications.NewService(notificationStore))
	RegisterSetRoutes(mux, cfg, resolver, sets.NewService(setStore))
	RegisterSettingsRoutes(mux, cfg, resolver, settings.NewService(settingsStore))
	RegisterSignatureRoutes(mux, cfg, resolver, signatures.NewService(signatureStore))
	RegisterSubscriptionRoutes(mux, cfg, resolver, subscriptions.NewService(subscriptionStore))
	RegisterTeamRoutes(mux, cfg, resolver, teams.NewService(teamStore, "http://frontend.local", secret))
	RegisterThirdPartyRoutes(mux, cfg, resolver, thirdparty.NewService(thirdPartyStore, secret))
	RegisterWebhookRoutes(mux, cfg, resolver, webhooks.NewService(webhookStore))
	RegisterPublicAPIRoutes(mux, cfg, resolver, integrationService, postService, mediaService, analyticsService, notifications.NewService(notificationStore))
	handler := withCommonHeaders(WithPostizCORS(cfg, mux))
	token := mustRouteJWT(t, secret, "user_1")

	activationCode, err := authcompat.SignJWT(map[string]any{
		"id":        "user_inactive",
		"email":     "inactive@example.com",
		"activated": false,
	}, secret)
	if err != nil {
		t.Fatalf("activation sign: %v", err)
	}
	activate := doJSONRequest(t, handler, http.MethodPost, "/auth/activate", "", `{"code":"`+activationCode+`"}`)
	if activate.Code != http.StatusOK {
		t.Fatalf("activate: expected 200, got %d with body %q", activate.Code, activate.Body.String())
	}
	var activateBody map[string]bool
	if err := json.NewDecoder(activate.Body).Decode(&activateBody); err != nil {
		t.Fatalf("activate decode: %v", err)
	}
	if !activateBody["can"] || accountStore.activatedUserID != "user_inactive" {
		t.Fatalf("unexpected activation body/state: body=%#v activated=%q", activateBody, accountStore.activatedUserID)
	}
	resetToken, err := authcompat.SignJWT(map[string]any{
		"id":      "user_1",
		"expires": time.Now().Add(20 * time.Minute).Format("2006-01-02 15:04:05"),
	}, secret)
	if err != nil {
		t.Fatalf("reset sign: %v", err)
	}
	reset := doJSONRequest(t, handler, http.MethodPost, "/auth/forgot-return", "", `{"token":"`+resetToken+`","password":"new-password","repeatPassword":"new-password"}`)
	if reset.Code != http.StatusOK {
		t.Fatalf("reset: expected 200, got %d with body %q", reset.Code, reset.Body.String())
	}
	var resetBody map[string]bool
	if err := json.NewDecoder(reset.Body).Decode(&resetBody); err != nil {
		t.Fatalf("reset decode: %v", err)
	}
	if !resetBody["reset"] || accountStore.updatedPasswordUserID != "user_1" {
		t.Fatalf("unexpected reset body/state: body=%#v user=%q", resetBody, accountStore.updatedPasswordUserID)
	}

	stripeIgnored := doJSONRequest(t, handler, http.MethodPost, "/stripe", "", `{"type":"customer.created","data":{"object":{"metadata":{"service":"other"}}}}`)
	if stripeIgnored.Code != http.StatusOK {
		t.Fatalf("stripe ignored: expected 200, got %d with body %q", stripeIgnored.Code, stripeIgnored.Body.String())
	}
	var stripeIgnoredBody map[string]bool
	if err := json.NewDecoder(stripeIgnored.Body).Decode(&stripeIgnoredBody); err != nil {
		t.Fatalf("stripe ignored decode: %v", err)
	}
	if !stripeIgnoredBody["ok"] {
		t.Fatalf("unexpected stripe ignored body: %#v", stripeIgnoredBody)
	}
	stripeSubscription := doJSONRequest(t, handler, http.MethodPost, "/stripe", "", `{"type":"customer.subscription.updated","data":{"object":{"customer":"cus_1","status":"active","metadata":{"service":"gitroom","uniqueId":"checkout_updated","billing":"PRO","period":"MONTHLY"}}}}`)
	if stripeSubscription.Code != http.StatusOK {
		t.Fatalf("stripe subscription: expected 200, got %d with body %q", stripeSubscription.Code, stripeSubscription.Body.String())
	}
	var stripeSubscriptionBody map[string]bool
	if err := json.NewDecoder(stripeSubscription.Body).Decode(&stripeSubscriptionBody); err != nil {
		t.Fatalf("stripe subscription decode: %v", err)
	}
	if !stripeSubscriptionBody["ok"] || subscriptionStore.upsert.Identifier != "checkout_updated" {
		t.Fatalf("unexpected stripe subscription state body=%#v upsert=%#v", stripeSubscriptionBody, subscriptionStore.upsert)
	}
	enterpriseCreateInvalid := doJSONRequest(t, handler, http.MethodPost, "/enterprise/create-user", "", `{"params":"bad-token"}`)
	if enterpriseCreateInvalid.Code != http.StatusOK {
		t.Fatalf("enterprise create invalid: expected 200, got %d with body %q", enterpriseCreateInvalid.Code, enterpriseCreateInvalid.Body.String())
	}
	var enterpriseCreateInvalidBody enterprise.CreateUserResponse
	if err := json.NewDecoder(enterpriseCreateInvalid.Body).Decode(&enterpriseCreateInvalidBody); err != nil {
		t.Fatalf("enterprise create invalid decode: %v", err)
	}
	if enterpriseCreateInvalidBody.Success == nil || *enterpriseCreateInvalidBody.Success {
		t.Fatalf("unexpected enterprise create invalid body: %#v", enterpriseCreateInvalidBody)
	}
	extensionRefreshInvalid := doJSONRequest(t, handler, http.MethodPost, "/integrations/extension-refresh", "", `{"jwt":"bad-token","cookies":"e30="}`)
	if extensionRefreshInvalid.Code != http.StatusUnauthorized {
		t.Fatalf("extension refresh invalid: expected 401, got %d with body %q", extensionRefreshInvalid.Code, extensionRefreshInvalid.Body.String())
	}
	publicTrack := doJSONRequest(t, handler, http.MethodPost, "/public/t", "", `{"tt":"page","fbclid":"fb_1","additional":{"path":"/"}}`)
	if publicTrack.Code != http.StatusOK {
		t.Fatalf("public track: expected 200, got %d with body %q", publicTrack.Code, publicTrack.Body.String())
	}
	var publicTrackBody map[string]string
	if err := json.NewDecoder(publicTrack.Body).Decode(&publicTrackBody); err != nil {
		t.Fatalf("public track decode: %v", err)
	}
	if publicTrackBody["track"] == "" {
		t.Fatalf("unexpected public track body: %#v", publicTrackBody)
	}
	publicAgent := doJSONRequest(t, handler, http.MethodPost, "/public/agent", "", `{"text":"Public agent training post.","apiKey":"agent-secret"}`)
	if publicAgent.Code != http.StatusOK {
		t.Fatalf("public agent: expected 200, got %d with body %q", publicAgent.Code, publicAgent.Body.String())
	}
	var publicAgentBody publicagent.Response
	if err := json.NewDecoder(publicAgent.Body).Decode(&publicAgentBody); err != nil {
		t.Fatalf("public agent decode: %v", err)
	}
	if publicAgentBody.Hook != "Public agent training post." || len(publicAgentStore.rows) != 1 || publicAgentStore.rows[0].Content != "Public agent training post." {
		t.Fatalf("unexpected public agent body/store: body=%#v rows=%#v", publicAgentBody, publicAgentStore.rows)
	}
	restorePublicStreamClient(t, &http.Client{Transport: &fakePublicStreamRoundTripper{
		responses: []*http.Response{{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"video/mp4"}},
			Body:       io.NopCloser(strings.NewReader("mp4-data")),
		}},
	}})
	publicStream := httptest.NewRecorder()
	publicStreamRequest := httptest.NewRequest(http.MethodGet, "/public/stream?url=https://93.184.216.34/video.mp4", nil)
	handler.ServeHTTP(publicStream, publicStreamRequest)
	if publicStream.Code != http.StatusOK {
		t.Fatalf("public stream: expected 200, got %d with body %q", publicStream.Code, publicStream.Body.String())
	}
	if publicStream.Body.String() != "mp4-data" || publicStream.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("unexpected public stream response body=%q content-type=%q", publicStream.Body.String(), publicStream.Header().Get("Content-Type"))
	}
	modifySubscriptionParams, err := authcompat.SignJWT(map[string]any{"orgId": "org_1", "billing": "STANDARD"}, secret)
	if err != nil {
		t.Fatalf("modify subscription sign: %v", err)
	}
	modifySubscription := doJSONRequest(t, handler, http.MethodPost, "/public/modify-subscription", "", `{"params":"`+modifySubscriptionParams+`"}`)
	if modifySubscription.Code != http.StatusOK {
		t.Fatalf("modify subscription: expected 200, got %d with body %q", modifySubscription.Code, modifySubscription.Body.String())
	}
	var modifySubscriptionBody map[string]bool
	if err := json.NewDecoder(modifySubscription.Body).Decode(&modifySubscriptionBody); err != nil {
		t.Fatalf("modify subscription decode: %v", err)
	}
	if !modifySubscriptionBody["success"] || subscriptionStore.disabledIntegrationCount != 25 || subscriptionStore.teamDisabled == nil || !*subscriptionStore.teamDisabled {
		t.Fatalf("unexpected modify subscription result: body=%#v store=%#v", modifySubscriptionBody, subscriptionStore)
	}
	userTrack := doJSONRequest(t, handler, http.MethodPost, "/user/t", token, `{"tt":"post_created","additional":{"source":"e2e"}}`)
	if userTrack.Code != http.StatusOK {
		t.Fatalf("user track: expected 200, got %d with body %q", userTrack.Code, userTrack.Body.String())
	}
	var userTrackBody map[string]string
	if err := json.NewDecoder(userTrack.Body).Decode(&userTrackBody); err != nil {
		t.Fatalf("user track decode: %v", err)
	}
	if userTrackBody["track"] == "" {
		t.Fatalf("unexpected user track body: %#v", userTrackBody)
	}
	chatbaseMissing := doJSONRequest(t, handler, http.MethodGet, "/user/chatbase-token", token, "")
	if chatbaseMissing.Code != http.StatusBadRequest {
		t.Fatalf("chatbase missing: expected 400, got %d with body %q", chatbaseMissing.Code, chatbaseMissing.Body.String())
	}
	joinInvite, err := authcompat.SignJWT(map[string]any{
		"id":        "invite_1",
		"orgId":     "org_2",
		"role":      "USER",
		"timeLimit": time.Now().Add(time.Hour).Format("2006-01-02 15:04:05"),
	}, secret)
	if err != nil {
		t.Fatalf("join invite sign: %v", err)
	}
	joinOrg := doJSONRequest(t, handler, http.MethodPost, "/user/join-org", token, `{"org":"`+joinInvite+`"}`)
	if joinOrg.Code != http.StatusOK {
		t.Fatalf("join org: expected 200, got %d with body %q", joinOrg.Code, joinOrg.Body.String())
	}
	var joinOrgBody users.JoinOrganizationResponse
	if err := json.NewDecoder(joinOrg.Body).Decode(&joinOrgBody); err != nil {
		t.Fatalf("join org decode: %v", err)
	}
	if joinOrgBody.ID == nil || *joinOrgBody.ID != "org_2" || userSettingsStore.joinUserID != "user_1" || userSettingsStore.joinRequest.InviteID != "invite_1" {
		t.Fatalf("unexpected join org result: body=%#v store=%#v", joinOrgBody, userSettingsStore)
	}
	impersonateSearch := doJSONRequest(t, handler, http.MethodGet, "/user/impersonate?name=ada", token, "")
	if impersonateSearch.Code != http.StatusOK {
		t.Fatalf("impersonate search: expected 200, got %d with body %q", impersonateSearch.Code, impersonateSearch.Body.String())
	}
	var impersonateSearchBody []users.ImpersonateMembership
	if err := json.NewDecoder(impersonateSearch.Body).Decode(&impersonateSearchBody); err != nil {
		t.Fatalf("impersonate search decode: %v", err)
	}
	if len(impersonateSearchBody) != 1 || impersonateSearchBody[0].ID != "membership_1" || userSettingsStore.impersonateName != "ada" {
		t.Fatalf("unexpected impersonate search result: body=%#v store=%#v", impersonateSearchBody, userSettingsStore)
	}

	self := doJSONRequest(t, handler, http.MethodGet, "/user/self", token, "")
	if self.Code != http.StatusOK {
		t.Fatalf("self: expected 200, got %d with body %q", self.Code, self.Body.String())
	}
	adminPlatforms := doJSONRequest(t, handler, http.MethodGet, "/admin/errors/platforms", token, "")
	if adminPlatforms.Code != http.StatusOK {
		t.Fatalf("admin platforms: expected 200, got %d with body %q", adminPlatforms.Code, adminPlatforms.Body.String())
	}
	var adminPlatformsBody []string
	if err := json.NewDecoder(adminPlatforms.Body).Decode(&adminPlatformsBody); err != nil {
		t.Fatalf("admin platforms decode: %v", err)
	}
	if len(adminPlatformsBody) != 1 || adminPlatformsBody[0] != "mock" {
		t.Fatalf("unexpected admin platforms: %#v", adminPlatformsBody)
	}
	adminErrors := doJSONRequest(t, handler, http.MethodGet, "/admin/errors?unknownFirst=true", token, "")
	if adminErrors.Code != http.StatusOK {
		t.Fatalf("admin errors: expected 200, got %d with body %q", adminErrors.Code, adminErrors.Body.String())
	}
	var adminErrorsBody admin.ErrorsResponse
	if err := json.NewDecoder(adminErrors.Body).Decode(&adminErrorsBody); err != nil {
		t.Fatalf("admin errors decode: %v", err)
	}
	if adminErrorsBody.Total != 1 || len(adminErrorsBody.Items) != 1 || adminErrorsBody.Items[0].Platform != "mock" {
		t.Fatalf("unexpected admin errors: %#v", adminErrorsBody)
	}
	adminStats := doJSONRequest(t, handler, http.MethodGet, "/admin/stats?from=2026-06-01&to=2026-06-17", token, "")
	if adminStats.Code != http.StatusOK {
		t.Fatalf("admin stats: expected 200, got %d with body %q", adminStats.Code, adminStats.Body.String())
	}
	var adminStatsBody admin.StatsResponse
	if err := json.NewDecoder(adminStats.Body).Decode(&adminStatsBody); err != nil {
		t.Fatalf("admin stats decode: %v", err)
	}
	if adminStatsBody.Errors.Total != 1 || adminStatsBody.Posts.Total != 1 || adminStatsBody.Connected.Total != 1 {
		t.Fatalf("unexpected admin stats: %#v", adminStatsBody)
	}

	updatePersonal := doJSONRequest(t, handler, http.MethodPost, "/user/personal", token, `{"fullname":"Ada Lovelace","bio":"Computing pioneer"}`)
	if updatePersonal.Code != http.StatusOK {
		t.Fatalf("update personal: expected 200, got %d with body %q", updatePersonal.Code, updatePersonal.Body.String())
	}
	personal := doJSONRequest(t, handler, http.MethodGet, "/user/personal", token, "")
	if personal.Code != http.StatusOK {
		t.Fatalf("personal: expected 200, got %d with body %q", personal.Code, personal.Body.String())
	}
	var personalBody users.Personal
	if err := json.NewDecoder(personal.Body).Decode(&personalBody); err != nil {
		t.Fatalf("personal decode: %v", err)
	}
	if personalBody.Name == nil || *personalBody.Name != "Ada Lovelace" || personalBody.Bio == nil || *personalBody.Bio != "Computing pioneer" {
		t.Fatalf("unexpected personal body: %#v", personalBody)
	}

	emailNotifications := doJSONRequest(t, handler, http.MethodGet, "/user/email-notifications", token, "")
	if emailNotifications.Code != http.StatusOK {
		t.Fatalf("email notifications: expected 200, got %d with body %q", emailNotifications.Code, emailNotifications.Body.String())
	}
	var emailNotificationsBody users.EmailNotifications
	if err := json.NewDecoder(emailNotifications.Body).Decode(&emailNotificationsBody); err != nil {
		t.Fatalf("email notifications decode: %v", err)
	}
	if !emailNotificationsBody.SendSuccessEmails || !emailNotificationsBody.SendFailureEmails || !emailNotificationsBody.SendStreakEmails {
		t.Fatalf("unexpected email notifications: %#v", emailNotificationsBody)
	}
	updateEmailNotifications := doJSONRequest(t, handler, http.MethodPost, "/user/email-notifications", token, `{"sendSuccessEmails":false,"sendFailureEmails":true,"sendStreakEmails":false}`)
	if updateEmailNotifications.Code != http.StatusOK {
		t.Fatalf("update email notifications: expected 200, got %d with body %q", updateEmailNotifications.Code, updateEmailNotifications.Body.String())
	}
	organizations := doJSONRequest(t, handler, http.MethodGet, "/user/organizations", token, "")
	if organizations.Code != http.StatusOK {
		t.Fatalf("organizations: expected 200, got %d with body %q", organizations.Code, organizations.Body.String())
	}
	var organizationsBody []users.Organization
	if err := json.NewDecoder(organizations.Body).Decode(&organizationsBody); err != nil {
		t.Fatalf("organizations decode: %v", err)
	}
	if len(organizationsBody) != 1 || organizationsBody[0].ID != "org_1" {
		t.Fatalf("unexpected organizations: %#v", organizationsBody)
	}
	changeOrg := doJSONRequest(t, handler, http.MethodPost, "/user/change-org", token, `{"id":"org_1"}`)
	if changeOrg.Code != http.StatusOK {
		t.Fatalf("change org: expected 200, got %d with body %q", changeOrg.Code, changeOrg.Body.String())
	}
	rotateAPIKey := doJSONRequest(t, handler, http.MethodPost, "/user/api-key/rotate", token, "")
	if rotateAPIKey.Code != http.StatusOK {
		t.Fatalf("rotate api key: expected 200, got %d with body %q", rotateAPIKey.Code, rotateAPIKey.Body.String())
	}
	var rotateAPIKeyBody users.APIKeyResponse
	if err := json.NewDecoder(rotateAPIKey.Body).Decode(&rotateAPIKeyBody); err != nil {
		t.Fatalf("rotate api key decode: %v", err)
	}
	if rotateAPIKeyBody.APIKey == "" {
		t.Fatalf("expected rotated api key, got %#v", rotateAPIKeyBody)
	}
	currentSubscription := doJSONRequest(t, handler, http.MethodGet, "/user/subscription", token, "")
	if currentSubscription.Code != http.StatusOK {
		t.Fatalf("subscription: expected 200, got %d with body %q", currentSubscription.Code, currentSubscription.Body.String())
	}
	var currentSubscriptionBody subscriptions.Response
	if err := json.NewDecoder(currentSubscription.Body).Decode(&currentSubscriptionBody); err != nil {
		t.Fatalf("subscription decode: %v", err)
	}
	if currentSubscriptionBody.Subscription == nil || currentSubscriptionBody.Subscription.SubscriptionTier != "PRO" {
		t.Fatalf("unexpected subscription: %#v", currentSubscriptionBody)
	}
	subscriptionTiers := doJSONRequest(t, handler, http.MethodGet, "/user/subscription/tiers", token, "")
	if subscriptionTiers.Code != http.StatusOK {
		t.Fatalf("subscription tiers: expected 200, got %d with body %q", subscriptionTiers.Code, subscriptionTiers.Body.String())
	}
	var subscriptionTiersBody subscriptions.Tiers
	if err := json.NewDecoder(subscriptionTiers.Body).Decode(&subscriptionTiersBody); err != nil {
		t.Fatalf("subscription tiers decode: %v", err)
	}
	if len(subscriptionTiersBody.Month) != 2 || subscriptionTiersBody.Month[0].Recurring != "month" {
		t.Fatalf("unexpected subscription tiers: %#v", subscriptionTiersBody)
	}
	copilotCredits := doJSONRequest(t, handler, http.MethodGet, "/copilot/credits?type=ai_videos", token, "")
	if copilotCredits.Code != http.StatusOK {
		t.Fatalf("copilot credits: expected 200, got %d with body %q", copilotCredits.Code, copilotCredits.Body.String())
	}
	var copilotCreditsBody copilot.CreditsResponse
	if err := json.NewDecoder(copilotCredits.Body).Decode(&copilotCreditsBody); err != nil {
		t.Fatalf("copilot credits decode: %v", err)
	}
	if copilotCreditsBody.Credits != 30 {
		t.Fatalf("unexpected copilot credits: %#v", copilotCreditsBody)
	}
	copilotList := doJSONRequest(t, handler, http.MethodGet, "/copilot/list", token, "")
	if copilotList.Code != http.StatusOK {
		t.Fatalf("copilot list: expected 200, got %d with body %q", copilotList.Code, copilotList.Body.String())
	}
	var copilotListBody copilot.ThreadsResponse
	if err := json.NewDecoder(copilotList.Body).Decode(&copilotListBody); err != nil {
		t.Fatalf("copilot list decode: %v", err)
	}
	if len(copilotListBody.Threads) != 0 {
		t.Fatalf("unexpected copilot list: %#v", copilotListBody)
	}
	currentBilling := doJSONRequest(t, handler, http.MethodGet, "/billing", token, "")
	if currentBilling.Code != http.StatusOK {
		t.Fatalf("current billing: expected 200, got %d with body %q", currentBilling.Code, currentBilling.Body.String())
	}
	var currentBillingBody subscriptions.Subscription
	if err := json.NewDecoder(currentBilling.Body).Decode(&currentBillingBody); err != nil {
		t.Fatalf("current billing decode: %v", err)
	}
	if currentBillingBody.ID != "sub_1" || currentBillingBody.Identifier == nil || *currentBillingBody.Identifier != "checkout_1" {
		t.Fatalf("unexpected current billing: %#v", currentBillingBody)
	}
	checkBilling := doJSONRequest(t, handler, http.MethodGet, "/billing/check/checkout_1", token, "")
	if checkBilling.Code != http.StatusOK {
		t.Fatalf("check billing: expected 200, got %d with body %q", checkBilling.Code, checkBilling.Body.String())
	}
	var checkBillingBody billing.CheckResponse
	if err := json.NewDecoder(checkBilling.Body).Decode(&checkBillingBody); err != nil {
		t.Fatalf("check billing decode: %v", err)
	}
	if checkBillingBody.Status != 2 {
		t.Fatalf("unexpected billing check: %#v", checkBillingBody)
	}
	trialFinished := doJSONRequest(t, handler, http.MethodGet, "/billing/is-trial-finished", token, "")
	if trialFinished.Code != http.StatusOK {
		t.Fatalf("trial finished: expected 200, got %d with body %q", trialFinished.Code, trialFinished.Body.String())
	}
	var trialFinishedBody billing.TrialFinishedResponse
	if err := json.NewDecoder(trialFinished.Body).Decode(&trialFinishedBody); err != nil {
		t.Fatalf("trial finished decode: %v", err)
	}
	if !trialFinishedBody.Finished {
		t.Fatalf("unexpected trial finished body: %#v", trialFinishedBody)
	}
	finishTrial := doJSONRequest(t, handler, http.MethodPost, "/billing/finish-trial", token, "")
	if finishTrial.Code != http.StatusOK {
		t.Fatalf("finish trial: expected 200, got %d with body %q", finishTrial.Code, finishTrial.Body.String())
	}
	prorate := doJSONRequest(t, handler, http.MethodPost, "/billing/prorate", token, `{"billing":"PRO","period":"MONTHLY"}`)
	if prorate.Code != http.StatusOK {
		t.Fatalf("prorate: expected 200, got %d with body %q", prorate.Code, prorate.Body.String())
	}
	charges := doJSONRequest(t, handler, http.MethodGet, "/billing/charges", token, "")
	if charges.Code != http.StatusOK {
		t.Fatalf("charges: expected 200, got %d with body %q", charges.Code, charges.Body.String())
	}
	autopostCreate := doJSONRequest(t, handler, http.MethodPost, "/autopost", token, `{"title":"RSS","url":"`+autopostFeed.URL+`","active":true,"onSlot":true,"syncLast":false,"addPicture":false,"generateContent":true,"integrations":[{"id":"integration_1"}]}`)
	if autopostCreate.Code != http.StatusOK {
		t.Fatalf("autopost create: expected 200, got %d with body %q", autopostCreate.Code, autopostCreate.Body.String())
	}
	var autopostCreateBody autopost.MutationResult
	if err := json.NewDecoder(autopostCreate.Body).Decode(&autopostCreateBody); err != nil {
		t.Fatalf("autopost create decode: %v", err)
	}
	if autopostCreateBody.ID == "" || !autopostCreateBody.Active {
		t.Fatalf("unexpected autopost create: %#v", autopostCreateBody)
	}
	autopostList := doJSONRequest(t, handler, http.MethodGet, "/autopost", token, "")
	if autopostList.Code != http.StatusOK {
		t.Fatalf("autopost list: expected 200, got %d with body %q", autopostList.Code, autopostList.Body.String())
	}
	var autopostListBody []autopost.AutoPost
	if err := json.NewDecoder(autopostList.Body).Decode(&autopostListBody); err != nil {
		t.Fatalf("autopost list decode: %v", err)
	}
	if len(autopostListBody) != 1 || autopostListBody[0].Integrations != `[{"id":"integration_1"}]` {
		t.Fatalf("unexpected autopost list: %#v", autopostListBody)
	}
	autopostSend := doJSONRequest(t, handler, http.MethodPost, "/autopost/send?url="+url.QueryEscape(autopostFeed.URL), token, "")
	if autopostSend.Code != http.StatusOK {
		t.Fatalf("autopost send: expected 200, got %d with body %q", autopostSend.Code, autopostSend.Body.String())
	}
	var autopostSendBody autopost.SendResponse
	if err := json.NewDecoder(autopostSend.Body).Decode(&autopostSendBody); err != nil {
		t.Fatalf("autopost send decode: %v", err)
	}
	if !autopostSendBody.Success || autopostSendBody.URL != "https://example.com/autopost-new" {
		t.Fatalf("unexpected autopost send: %#v", autopostSendBody)
	}
	autopostActive := doJSONRequest(t, handler, http.MethodPost, "/autopost/"+autopostCreateBody.ID+"/active", token, `{"active":false}`)
	if autopostActive.Code != http.StatusOK {
		t.Fatalf("autopost active: expected 200, got %d with body %q", autopostActive.Code, autopostActive.Body.String())
	}
	autopostDelete := doJSONRequest(t, handler, http.MethodDelete, "/autopost/"+autopostCreateBody.ID, token, "")
	if autopostDelete.Code != http.StatusOK {
		t.Fatalf("autopost delete: expected 200, got %d with body %q", autopostDelete.Code, autopostDelete.Body.String())
	}
	thirdPartyProviders := doJSONRequest(t, handler, http.MethodGet, "/third-party/list", token, "")
	if thirdPartyProviders.Code != http.StatusOK {
		t.Fatalf("third-party providers: expected 200, got %d with body %q", thirdPartyProviders.Code, thirdPartyProviders.Body.String())
	}
	var thirdPartyProvidersBody []thirdparty.Provider
	if err := json.NewDecoder(thirdPartyProviders.Body).Decode(&thirdPartyProvidersBody); err != nil {
		t.Fatalf("third-party providers decode: %v", err)
	}
	if len(thirdPartyProvidersBody) != 2 || thirdPartyProvidersBody[1].Identifier != "reelfarm" {
		t.Fatalf("unexpected third-party providers: %#v", thirdPartyProvidersBody)
	}
	addThirdParty := doJSONRequest(t, handler, http.MethodPost, "/third-party/reelfarm", token, `{"api":"secret-api-key"}`)
	if addThirdParty.Code != http.StatusOK {
		t.Fatalf("add third-party: expected 200, got %d with body %q", addThirdParty.Code, addThirdParty.Body.String())
	}
	var addThirdPartyBody thirdparty.SaveResponse
	if err := json.NewDecoder(addThirdParty.Body).Decode(&addThirdPartyBody); err != nil {
		t.Fatalf("add third-party decode: %v", err)
	}
	if addThirdPartyBody.ID == "" {
		t.Fatalf("unexpected add third-party body: %#v", addThirdPartyBody)
	}
	thirdPartyList := doJSONRequest(t, handler, http.MethodGet, "/third-party", token, "")
	if thirdPartyList.Code != http.StatusOK {
		t.Fatalf("third-party list: expected 200, got %d with body %q", thirdPartyList.Code, thirdPartyList.Body.String())
	}
	var thirdPartyListBody []thirdparty.SavedIntegration
	if err := json.NewDecoder(thirdPartyList.Body).Decode(&thirdPartyListBody); err != nil {
		t.Fatalf("third-party list decode: %v", err)
	}
	if len(thirdPartyListBody) != 1 || thirdPartyListBody[0].Position != "media-library" {
		t.Fatalf("unexpected third-party list: %#v", thirdPartyListBody)
	}
	thirdPartyMedia := doJSONRequest(t, handler, http.MethodPost, "/third-party/function/"+addThirdPartyBody.ID+"/listMedia", token, `{"page":1}`)
	if thirdPartyMedia.Code != http.StatusOK {
		t.Fatalf("third-party media: expected 200, got %d with body %q", thirdPartyMedia.Code, thirdPartyMedia.Body.String())
	}
	var thirdPartyMediaBody thirdparty.FunctionResponse
	if err := json.NewDecoder(thirdPartyMedia.Body).Decode(&thirdPartyMediaBody); err != nil {
		t.Fatalf("third-party media decode: %v", err)
	}
	if thirdPartyMediaBody.Pages != 1 || len(thirdPartyMediaBody.Results) != 0 {
		t.Fatalf("unexpected third-party media: %#v", thirdPartyMediaBody)
	}
	thirdPartyImport := doJSONRequest(t, handler, http.MethodPost, "/third-party/"+addThirdPartyBody.ID+"/import", token, `{"items":[{"url":"https://example.com/video.mp4","name":"Video"}]}`)
	if thirdPartyImport.Code != http.StatusOK {
		t.Fatalf("third-party import: expected 200, got %d with body %q", thirdPartyImport.Code, thirdPartyImport.Body.String())
	}
	deleteThirdParty := doJSONRequest(t, handler, http.MethodDelete, "/third-party/"+addThirdPartyBody.ID, token, "")
	if deleteThirdParty.Code != http.StatusOK {
		t.Fatalf("delete third-party: expected 200, got %d with body %q", deleteThirdParty.Code, deleteThirdParty.Body.String())
	}
	approvedApps := doJSONRequest(t, handler, http.MethodGet, "/user/approved-apps", token, "")
	if approvedApps.Code != http.StatusOK {
		t.Fatalf("approved apps: expected 200, got %d with body %q", approvedApps.Code, approvedApps.Body.String())
	}
	var approvedAppsBody []approvedapps.Authorization
	if err := json.NewDecoder(approvedApps.Body).Decode(&approvedAppsBody); err != nil {
		t.Fatalf("approved apps decode: %v", err)
	}
	if len(approvedAppsBody) != 1 || approvedAppsBody[0].OAuthApp.Name != "Client App" {
		t.Fatalf("unexpected approved apps: %#v", approvedAppsBody)
	}
	revokeApprovedApp := doJSONRequest(t, handler, http.MethodDelete, "/user/approved-apps/"+approvedAppsBody[0].ID, token, "")
	if revokeApprovedApp.Code != http.StatusOK {
		t.Fatalf("revoke approved app: expected 200, got %d with body %q", revokeApprovedApp.Code, revokeApprovedApp.Body.String())
	}

	missingOAuthApp := doJSONRequest(t, handler, http.MethodGet, "/user/oauth-app", token, "")
	if missingOAuthApp.Code != http.StatusOK {
		t.Fatalf("missing oauth app: expected 200, got %d with body %q", missingOAuthApp.Code, missingOAuthApp.Body.String())
	}
	if bytes.TrimSpace(missingOAuthApp.Body.Bytes())[0] != 'f' {
		t.Fatalf("expected false missing oauth app body, got %q", missingOAuthApp.Body.String())
	}
	createOAuthApp := doJSONRequest(t, handler, http.MethodPost, "/user/oauth-app", token, `{"name":"Developer App","description":"Used by the HTTP E2E","redirectUrl":"https://client.local/callback"}`)
	if createOAuthApp.Code != http.StatusOK {
		t.Fatalf("create oauth app: expected 200, got %d with body %q", createOAuthApp.Code, createOAuthApp.Body.String())
	}
	var createdOAuthApp oauthapps.AppWithSecret
	if err := json.NewDecoder(createOAuthApp.Body).Decode(&createdOAuthApp); err != nil {
		t.Fatalf("create oauth app decode: %v", err)
	}
	if createdOAuthApp.ID == "" || createdOAuthApp.ClientID == "" || createdOAuthApp.ClientSecret == "" {
		t.Fatalf("unexpected created oauth app: %#v", createdOAuthApp)
	}
	readOAuthApp := doJSONRequest(t, handler, http.MethodGet, "/user/oauth-app", token, "")
	if readOAuthApp.Code != http.StatusOK {
		t.Fatalf("read oauth app: expected 200, got %d with body %q", readOAuthApp.Code, readOAuthApp.Body.String())
	}
	var readOAuthAppBody map[string]any
	if err := json.NewDecoder(readOAuthApp.Body).Decode(&readOAuthAppBody); err != nil {
		t.Fatalf("read oauth app decode: %v", err)
	}
	if readOAuthAppBody["id"] != createdOAuthApp.ID || readOAuthAppBody["clientId"] != createdOAuthApp.ClientID {
		t.Fatalf("unexpected read oauth app: %#v", readOAuthAppBody)
	}
	if _, ok := readOAuthAppBody["clientSecret"]; ok {
		t.Fatalf("oauth app read leaked clientSecret: %#v", readOAuthAppBody)
	}
	updateOAuthApp := doJSONRequest(t, handler, http.MethodPut, "/user/oauth-app", token, `{"description":"Updated","redirectUrl":"https://client.local/new-callback"}`)
	if updateOAuthApp.Code != http.StatusOK {
		t.Fatalf("update oauth app: expected 200, got %d with body %q", updateOAuthApp.Code, updateOAuthApp.Body.String())
	}
	var updatedOAuthApp oauthapps.App
	if err := json.NewDecoder(updateOAuthApp.Body).Decode(&updatedOAuthApp); err != nil {
		t.Fatalf("update oauth app decode: %v", err)
	}
	if updatedOAuthApp.RedirectURL != "https://client.local/new-callback" {
		t.Fatalf("unexpected updated oauth app: %#v", updatedOAuthApp)
	}
	rotateOAuthSecret := doJSONRequest(t, handler, http.MethodPost, "/user/oauth-app/rotate-secret", token, "")
	if rotateOAuthSecret.Code != http.StatusOK {
		t.Fatalf("rotate oauth secret: expected 200, got %d with body %q", rotateOAuthSecret.Code, rotateOAuthSecret.Body.String())
	}
	var rotatedOAuthSecret oauthapps.RotateSecretResponse
	if err := json.NewDecoder(rotateOAuthSecret.Body).Decode(&rotatedOAuthSecret); err != nil {
		t.Fatalf("rotate oauth secret decode: %v", err)
	}
	if rotatedOAuthSecret.ClientSecret == "" || rotatedOAuthSecret.ClientSecret == createdOAuthApp.ClientSecret {
		t.Fatalf("unexpected rotated oauth secret: %#v", rotatedOAuthSecret)
	}
	publicAuthorize := doJSONRequest(t, handler, http.MethodGet, "/oauth/authorize?client_id="+createdOAuthApp.ClientID+"&response_type=code&state=state_1", "", "")
	if publicAuthorize.Code != http.StatusOK {
		t.Fatalf("public oauth authorize: expected 200, got %d with body %q", publicAuthorize.Code, publicAuthorize.Body.String())
	}
	var publicAuthorizeBody oauthapps.AuthorizeResponse
	if err := json.NewDecoder(publicAuthorize.Body).Decode(&publicAuthorizeBody); err != nil {
		t.Fatalf("public oauth authorize decode: %v", err)
	}
	if publicAuthorizeBody.App.ClientID != createdOAuthApp.ClientID || publicAuthorizeBody.State != "state_1" {
		t.Fatalf("unexpected public oauth authorize body: %#v", publicAuthorizeBody)
	}
	approveOAuth := doJSONRequest(t, handler, http.MethodPost, "/oauth/authorize", token, `{"client_id":"`+createdOAuthApp.ClientID+`","state":"state_1","action":"approve"}`)
	if approveOAuth.Code != http.StatusOK {
		t.Fatalf("approve oauth: expected 200, got %d with body %q", approveOAuth.Code, approveOAuth.Body.String())
	}
	var approveOAuthBody oauthapps.RedirectResponse
	if err := json.NewDecoder(approveOAuth.Body).Decode(&approveOAuthBody); err != nil {
		t.Fatalf("approve oauth decode: %v", err)
	}
	approveRedirect, err := url.Parse(approveOAuthBody.Redirect)
	if err != nil {
		t.Fatalf("parse approve oauth redirect: %v", err)
	}
	oauthCode := approveRedirect.Query().Get("code")
	if oauthCode == "" || approveRedirect.Query().Get("state") != "state_1" {
		t.Fatalf("unexpected approve oauth redirect: %q", approveOAuthBody.Redirect)
	}
	exchangeOAuthToken := doJSONRequest(t, handler, http.MethodPost, "/oauth/token", "", `{"grant_type":"authorization_code","code":"`+oauthCode+`","client_id":"`+createdOAuthApp.ClientID+`","client_secret":"`+rotatedOAuthSecret.ClientSecret+`"}`)
	if exchangeOAuthToken.Code != http.StatusOK {
		t.Fatalf("exchange oauth token: expected 200, got %d with body %q", exchangeOAuthToken.Code, exchangeOAuthToken.Body.String())
	}
	var exchangeOAuthTokenBody oauthapps.TokenResponse
	if err := json.NewDecoder(exchangeOAuthToken.Body).Decode(&exchangeOAuthTokenBody); err != nil {
		t.Fatalf("exchange oauth token decode: %v", err)
	}
	if exchangeOAuthTokenBody.ID != "org_1" || exchangeOAuthTokenBody.AccessToken == "" || exchangeOAuthTokenBody.TokenType != "bearer" {
		t.Fatalf("unexpected oauth token body: %#v", exchangeOAuthTokenBody)
	}
	deleteOAuthApp := doJSONRequest(t, handler, http.MethodDelete, "/user/oauth-app", token, "")
	if deleteOAuthApp.Code != http.StatusOK {
		t.Fatalf("delete oauth app: expected 200, got %d with body %q", deleteOAuthApp.Code, deleteOAuthApp.Body.String())
	}
	var deletedOAuthApp oauthapps.DeleteResponse
	if err := json.NewDecoder(deleteOAuthApp.Body).Decode(&deletedOAuthApp); err != nil {
		t.Fatalf("delete oauth app decode: %v", err)
	}
	if !deletedOAuthApp.Success || !oauthAppStore.revoked {
		t.Fatalf("unexpected delete oauth app result: %#v store=%#v", deletedOAuthApp, oauthAppStore)
	}

	notificationCount := doJSONRequest(t, handler, http.MethodGet, "/notifications", token, "")
	if notificationCount.Code != http.StatusOK {
		t.Fatalf("notification count: expected 200, got %d with body %q", notificationCount.Code, notificationCount.Body.String())
	}
	var notificationCountBody notifications.CountResponse
	if err := json.NewDecoder(notificationCount.Body).Decode(&notificationCountBody); err != nil {
		t.Fatalf("notification count decode: %v", err)
	}
	if notificationCountBody.Total != 1 {
		t.Fatalf("unexpected notification count: %#v", notificationCountBody)
	}

	notificationList := doJSONRequest(t, handler, http.MethodGet, "/notifications/list", token, "")
	if notificationList.Code != http.StatusOK {
		t.Fatalf("notification list: expected 200, got %d with body %q", notificationList.Code, notificationList.Body.String())
	}
	var notificationListBody notifications.ListResponse
	if err := json.NewDecoder(notificationList.Body).Decode(&notificationListBody); err != nil {
		t.Fatalf("notification list decode: %v", err)
	}
	if len(notificationListBody.Notifications) != 1 || notificationListBody.Notifications[0].Content != "Mock post published" {
		t.Fatalf("unexpected notification list: %#v", notificationListBody)
	}

	notificationCountAfterRead := doJSONRequest(t, handler, http.MethodGet, "/notifications", token, "")
	if notificationCountAfterRead.Code != http.StatusOK {
		t.Fatalf("notification count after read: expected 200, got %d with body %q", notificationCountAfterRead.Code, notificationCountAfterRead.Body.String())
	}
	var notificationCountAfterReadBody notifications.CountResponse
	if err := json.NewDecoder(notificationCountAfterRead.Body).Decode(&notificationCountAfterReadBody); err != nil {
		t.Fatalf("notification count after read decode: %v", err)
	}
	if notificationCountAfterReadBody.Total != 0 {
		t.Fatalf("expected notifications to be marked read, got %#v", notificationCountAfterReadBody)
	}

	shortlinkPreference := doJSONRequest(t, handler, http.MethodGet, "/settings/shortlink", token, "")
	if shortlinkPreference.Code != http.StatusOK {
		t.Fatalf("shortlink preference: expected 200, got %d with body %q", shortlinkPreference.Code, shortlinkPreference.Body.String())
	}
	var shortlinkBody settings.ShortlinkResponse
	if err := json.NewDecoder(shortlinkPreference.Body).Decode(&shortlinkBody); err != nil {
		t.Fatalf("shortlink preference decode: %v", err)
	}
	if shortlinkBody.Shortlink != settings.ShortlinkAsk {
		t.Fatalf("unexpected shortlink preference: %#v", shortlinkBody)
	}
	updateShortlink := doJSONRequest(t, handler, http.MethodPost, "/settings/shortlink", token, `{"shortlink":"YES"}`)
	if updateShortlink.Code != http.StatusOK {
		t.Fatalf("update shortlink: expected 200, got %d with body %q", updateShortlink.Code, updateShortlink.Body.String())
	}
	var updatedShortlink settings.Organization
	if err := json.NewDecoder(updateShortlink.Body).Decode(&updatedShortlink); err != nil {
		t.Fatalf("update shortlink decode: %v", err)
	}
	if updatedShortlink.Shortlink != settings.ShortlinkYes {
		t.Fatalf("unexpected updated shortlink: %#v", updatedShortlink)
	}

	teamList := doJSONRequest(t, handler, http.MethodGet, "/settings/team", token, "")
	if teamList.Code != http.StatusOK {
		t.Fatalf("team list: expected 200, got %d with body %q", teamList.Code, teamList.Body.String())
	}
	var teamListBody teams.TeamResponse
	if err := json.NewDecoder(teamList.Body).Decode(&teamListBody); err != nil {
		t.Fatalf("team list decode: %v", err)
	}
	if len(teamListBody.Users) != 2 || teamListBody.Users[1].User.Email != "member@example.com" {
		t.Fatalf("unexpected team list: %#v", teamListBody)
	}
	inviteTeamMember := doJSONRequest(t, handler, http.MethodPost, "/settings/team", token, `{"role":"USER","sendEmail":false}`)
	if inviteTeamMember.Code != http.StatusOK {
		t.Fatalf("invite team member: expected 200, got %d with body %q", inviteTeamMember.Code, inviteTeamMember.Body.String())
	}
	var inviteTeamMemberBody teams.InviteResponse
	if err := json.NewDecoder(inviteTeamMember.Body).Decode(&inviteTeamMemberBody); err != nil {
		t.Fatalf("invite team member decode: %v", err)
	}
	if inviteTeamMemberBody.URL == "" {
		t.Fatalf("expected invite url, got %#v", inviteTeamMemberBody)
	}
	deleteTeamMember := doJSONRequest(t, handler, http.MethodDelete, "/settings/team/user_2", token, "")
	if deleteTeamMember.Code != http.StatusOK {
		t.Fatalf("delete team member: expected 200, got %d with body %q", deleteTeamMember.Code, deleteTeamMember.Body.String())
	}
	teamListAfterDelete := doJSONRequest(t, handler, http.MethodGet, "/settings/team", token, "")
	if teamListAfterDelete.Code != http.StatusOK {
		t.Fatalf("team list after delete: expected 200, got %d with body %q", teamListAfterDelete.Code, teamListAfterDelete.Body.String())
	}
	var teamListAfterDeleteBody teams.TeamResponse
	if err := json.NewDecoder(teamListAfterDelete.Body).Decode(&teamListAfterDeleteBody); err != nil {
		t.Fatalf("team list after delete decode: %v", err)
	}
	if len(teamListAfterDeleteBody.Users) != 1 || teamListAfterDeleteBody.Users[0].User.ID != "user_1" {
		t.Fatalf("unexpected team list after delete: %#v", teamListAfterDeleteBody)
	}

	createTag := doJSONRequest(t, handler, http.MethodPost, "/posts/tags", token, `{"name":"Launch","color":"#ff0000"}`)
	if createTag.Code != http.StatusOK {
		t.Fatalf("create tag: expected 200, got %d with body %q", createTag.Code, createTag.Body.String())
	}
	var createdTag posts.Tag
	if err := json.NewDecoder(createTag.Body).Decode(&createdTag); err != nil {
		t.Fatalf("create tag decode: %v", err)
	}
	if createdTag.ID == "" || createdTag.Name != "Launch" {
		t.Fatalf("unexpected created tag: %#v", createdTag)
	}

	tagList := doJSONRequest(t, handler, http.MethodGet, "/posts/tags", token, "")
	if tagList.Code != http.StatusOK {
		t.Fatalf("tag list: expected 200, got %d with body %q", tagList.Code, tagList.Body.String())
	}
	var listedTags posts.TagsResponse
	if err := json.NewDecoder(tagList.Body).Decode(&listedTags); err != nil {
		t.Fatalf("tag list decode: %v", err)
	}
	if len(listedTags.Tags) != 1 || listedTags.Tags[0].ID != createdTag.ID {
		t.Fatalf("unexpected tag list: %#v", listedTags)
	}

	createSet := doJSONRequest(t, handler, http.MethodPost, "/sets", token, `{"name":"Launch set","content":"[{\"value\":[{\"content\":\"Hello\"}]}]"}`)
	if createSet.Code != http.StatusOK {
		t.Fatalf("create set: expected 200, got %d with body %q", createSet.Code, createSet.Body.String())
	}
	var createdSet sets.MutationResult
	if err := json.NewDecoder(createSet.Body).Decode(&createdSet); err != nil {
		t.Fatalf("create set decode: %v", err)
	}
	if createdSet.ID == "" {
		t.Fatalf("expected set id, got %#v", createdSet)
	}

	updateSet := doJSONRequest(t, handler, http.MethodPut, "/sets", token, `{"id":"`+createdSet.ID+`","name":"Updated set","content":"[]"}`)
	if updateSet.Code != http.StatusOK {
		t.Fatalf("update set: expected 200, got %d with body %q", updateSet.Code, updateSet.Body.String())
	}
	setList := doJSONRequest(t, handler, http.MethodGet, "/sets", token, "")
	if setList.Code != http.StatusOK {
		t.Fatalf("set list: expected 200, got %d with body %q", setList.Code, setList.Body.String())
	}
	var setRows []sets.Set
	if err := json.NewDecoder(setList.Body).Decode(&setRows); err != nil {
		t.Fatalf("set list decode: %v", err)
	}
	if len(setRows) != 1 || setRows[0].ID != createdSet.ID || setRows[0].Name != "Updated set" {
		t.Fatalf("unexpected sets: %#v", setRows)
	}

	missingDefaultSignature := doJSONRequest(t, handler, http.MethodGet, "/signatures/default", token, "")
	if missingDefaultSignature.Code != http.StatusOK {
		t.Fatalf("missing default signature: expected 200, got %d with body %q", missingDefaultSignature.Code, missingDefaultSignature.Body.String())
	}
	var missingDefaultBody map[string]any
	if err := json.NewDecoder(missingDefaultSignature.Body).Decode(&missingDefaultBody); err != nil {
		t.Fatalf("missing default signature decode: %v", err)
	}
	if len(missingDefaultBody) != 0 {
		t.Fatalf("expected empty default signature, got %#v", missingDefaultBody)
	}

	createSignature := doJSONRequest(t, handler, http.MethodPost, "/signatures", token, `{"content":"-- Ada","autoAdd":true}`)
	if createSignature.Code != http.StatusOK {
		t.Fatalf("create signature: expected 200, got %d with body %q", createSignature.Code, createSignature.Body.String())
	}
	var createdSignature signatures.MutationResult
	if err := json.NewDecoder(createSignature.Body).Decode(&createdSignature); err != nil {
		t.Fatalf("create signature decode: %v", err)
	}
	if createdSignature.ID == "" {
		t.Fatalf("expected signature id, got %#v", createdSignature)
	}

	defaultSignature := doJSONRequest(t, handler, http.MethodGet, "/signatures/default", token, "")
	if defaultSignature.Code != http.StatusOK {
		t.Fatalf("default signature: expected 200, got %d with body %q", defaultSignature.Code, defaultSignature.Body.String())
	}
	var defaultSignatureBody signatures.Signature
	if err := json.NewDecoder(defaultSignature.Body).Decode(&defaultSignatureBody); err != nil {
		t.Fatalf("default signature decode: %v", err)
	}
	if defaultSignatureBody.ID != createdSignature.ID || defaultSignatureBody.Content != "-- Ada" || !defaultSignatureBody.AutoAdd {
		t.Fatalf("unexpected default signature: %#v", defaultSignatureBody)
	}

	updateSignature := doJSONRequest(t, handler, http.MethodPut, "/signatures/"+createdSignature.ID, token, `{"content":"-- Ada Lovelace","autoAdd":true}`)
	if updateSignature.Code != http.StatusOK {
		t.Fatalf("update signature: expected 200, got %d with body %q", updateSignature.Code, updateSignature.Body.String())
	}
	signatureList := doJSONRequest(t, handler, http.MethodGet, "/signatures", token, "")
	if signatureList.Code != http.StatusOK {
		t.Fatalf("signature list: expected 200, got %d with body %q", signatureList.Code, signatureList.Body.String())
	}
	var signatureRows []signatures.Signature
	if err := json.NewDecoder(signatureList.Body).Decode(&signatureRows); err != nil {
		t.Fatalf("signature list decode: %v", err)
	}
	if len(signatureRows) != 1 || signatureRows[0].Content != "-- Ada Lovelace" {
		t.Fatalf("unexpected signatures: %#v", signatureRows)
	}

	editTag := doJSONRequest(t, handler, http.MethodPut, "/posts/tags/"+createdTag.ID, token, `{"name":"Updated","color":"#0000ff"}`)
	if editTag.Code != http.StatusOK {
		t.Fatalf("edit tag: expected 200, got %d with body %q", editTag.Code, editTag.Body.String())
	}
	var editedTag posts.Tag
	if err := json.NewDecoder(editTag.Body).Decode(&editedTag); err != nil {
		t.Fatalf("edit tag decode: %v", err)
	}
	if editedTag.Name != "Updated" || editedTag.Color != "#0000ff" {
		t.Fatalf("unexpected edited tag: %#v", editedTag)
	}

	connect := doJSONRequest(t, handler, http.MethodPost, "/integrations/social-connect/mock", token, `{"name":"Mock Channel","internalId":"mock-account","username":"mock.profile","timezone":60}`)
	if connect.Code != http.StatusOK {
		t.Fatalf("connect: expected 200, got %d with body %q", connect.Code, connect.Body.String())
	}
	var connected map[string]any
	if err := json.NewDecoder(connect.Body).Decode(&connected); err != nil {
		t.Fatalf("connect decode: %v", err)
	}
	integrationID, ok := connected["id"].(string)
	if !ok || integrationID == "" {
		t.Fatalf("expected integration id in connect body: %#v", connected)
	}
	extensionRefreshToken, err := authcompat.SignJWT(map[string]any{
		"integrationId":  integrationID,
		"organizationId": "org_1",
		"internalId":     "mock-account",
		"provider":       integration.ProviderMock,
	}, secret)
	if err != nil {
		t.Fatalf("extension refresh sign: %v", err)
	}
	extensionRefreshNonExtension := doJSONRequest(t, handler, http.MethodPost, "/integrations/extension-refresh", "", `{"jwt":"`+extensionRefreshToken+`","cookies":"e30="}`)
	if extensionRefreshNonExtension.Code != http.StatusBadRequest {
		t.Fatalf("extension refresh non-extension: expected 400, got %d with body %q", extensionRefreshNonExtension.Code, extensionRefreshNonExtension.Body.String())
	}

	integrationList := doJSONRequest(t, handler, http.MethodGet, "/integrations/list", token, "")
	if integrationList.Code != http.StatusOK {
		t.Fatalf("integration list: expected 200, got %d with body %q", integrationList.Code, integrationList.Body.String())
	}
	var integrations integration.ConnectedResponse
	if err := json.NewDecoder(integrationList.Body).Decode(&integrations); err != nil {
		t.Fatalf("integration list decode: %v", err)
	}
	if len(integrations.Integrations) != 1 || integrations.Integrations[0].ID != integrationID {
		t.Fatalf("unexpected integrations body: %#v", integrations)
	}
	singleIntegration := doJSONRequest(t, handler, http.MethodGet, "/integrations/"+integrationID+"?order=order_1", token, "")
	if singleIntegration.Code != http.StatusOK {
		t.Fatalf("single integration: expected 200, got %d with body %q", singleIntegration.Code, singleIntegration.Body.String())
	}
	var singleIntegrationBody integration.OrderIntegration
	if err := json.NewDecoder(singleIntegration.Body).Decode(&singleIntegrationBody); err != nil {
		t.Fatalf("single integration decode: %v", err)
	}
	if singleIntegrationBody.ID != integrationID || singleIntegrationBody.ProviderIdentifier != integration.ProviderMock {
		t.Fatalf("unexpected single integration body: %#v", singleIntegrationBody)
	}
	mentions := doJSONRequest(t, handler, http.MethodPost, "/integrations/mentions", token, `{"id":"`+integrationID+`","name":"mentions","data":{"query":"ada"}}`)
	if mentions.Code != http.StatusOK {
		t.Fatalf("mentions: expected 200, got %d with body %q", mentions.Code, mentions.Body.String())
	}
	var mentionRows []integration.MentionResult
	if err := json.NewDecoder(mentions.Body).Decode(&mentionRows); err != nil {
		t.Fatalf("mentions decode: %v", err)
	}
	if len(mentionRows) != 1 || mentionRows[0].ID != "ada" || mentionRows[0].Label != "Ada Lovelace" {
		t.Fatalf("unexpected mentions body: %#v", mentionRows)
	}
	plugList := doJSONRequest(t, handler, http.MethodGet, "/integrations/plug/list", "", "")
	if plugList.Code != http.StatusOK {
		t.Fatalf("plug list: expected 200, got %d with body %q", plugList.Code, plugList.Body.String())
	}
	upsertPlug := doJSONRequest(t, handler, http.MethodPost, "/integrations/"+integrationID+"/plugs", token, `{"func":"autoThread","fields":[{"name":"count","value":"2"}]}`)
	if upsertPlug.Code != http.StatusOK {
		t.Fatalf("upsert plug: expected 200, got %d with body %q", upsertPlug.Code, upsertPlug.Body.String())
	}
	var upsertPlugBody integration.PlugMutationResult
	if err := json.NewDecoder(upsertPlug.Body).Decode(&upsertPlugBody); err != nil {
		t.Fatalf("upsert plug decode: %v", err)
	}
	if !upsertPlugBody.Activated {
		t.Fatalf("unexpected upsert plug body: %#v", upsertPlugBody)
	}
	integrationPlugs := doJSONRequest(t, handler, http.MethodGet, "/integrations/"+integrationID+"/plugs", token, "")
	if integrationPlugs.Code != http.StatusOK {
		t.Fatalf("integration plugs: expected 200, got %d with body %q", integrationPlugs.Code, integrationPlugs.Body.String())
	}
	var integrationPlugRows []integration.Plug
	if err := json.NewDecoder(integrationPlugs.Body).Decode(&integrationPlugRows); err != nil {
		t.Fatalf("integration plugs decode: %v", err)
	}
	if len(integrationPlugRows) != 1 || integrationPlugRows[0].PlugFunction != "autoThread" || integrationPlugRows[0].Data == "" {
		t.Fatalf("unexpected integration plugs: %#v", integrationPlugRows)
	}
	activatePlug := doJSONRequest(t, handler, http.MethodPut, "/integrations/plugs/"+integrationPlugRows[0].ID+"/activate", token, `{"status":false}`)
	if activatePlug.Code != http.StatusOK {
		t.Fatalf("activate plug: expected 200, got %d with body %q", activatePlug.Code, activatePlug.Body.String())
	}
	var activatePlugBody integration.PlugActivationResult
	if err := json.NewDecoder(activatePlug.Body).Decode(&activatePlugBody); err != nil {
		t.Fatalf("activate plug decode: %v", err)
	}
	if activatePlugBody.ID != integrationPlugRows[0].ID {
		t.Fatalf("unexpected activate plug body: %#v", activatePlugBody)
	}
	integrationFunction := doJSONRequest(t, handler, http.MethodPost, "/integrations/function", token, `{"id":"`+integrationID+`","name":"missingTool","data":{}}`)
	if integrationFunction.Code != http.StatusNotFound {
		t.Fatalf("integration function: expected 404, got %d with body %q", integrationFunction.Code, integrationFunction.Body.String())
	}
	if integrationFunction.Body.String() != "Function not found\n" {
		t.Fatalf("unexpected integration function body: %q", integrationFunction.Body.String())
	}
	socialAuthURL := doJSONRequest(t, handler, http.MethodGet, "/integrations/social/mock", token, "")
	if socialAuthURL.Code != http.StatusOK {
		t.Fatalf("social auth URL: expected 200, got %d with body %q", socialAuthURL.Code, socialAuthURL.Body.String())
	}
	var socialAuthURLBody integration.SocialAuthURLResponse
	if err := json.NewDecoder(socialAuthURL.Body).Decode(&socialAuthURLBody); err != nil {
		t.Fatalf("social auth URL decode: %v", err)
	}
	parsedSocialAuthURL, err := url.Parse(socialAuthURLBody.URL)
	if err != nil {
		t.Fatalf("social auth URL parse: %v", err)
	}
	if parsedSocialAuthURL.Host != "frontend.local" || parsedSocialAuthURL.Path != "/integrations/social/mock" || parsedSocialAuthURL.Query().Get("state") == "" {
		t.Fatalf("unexpected social auth URL body: %#v", socialAuthURLBody)
	}
	socialAuthClaims, err := authcompat.VerifyJWT(parsedSocialAuthURL.Query().Get("state"), secret)
	if err != nil {
		t.Fatalf("social auth state verify: %v", err)
	}
	if routeStringClaim(socialAuthClaims, "organizationId") != "org_1" || routeStringClaim(socialAuthClaims, "provider") != integration.ProviderMock {
		t.Fatalf("unexpected social auth state claims: %#v", socialAuthClaims)
	}
	noAuthCallback := doJSONRequest(t, handler, http.MethodPost, "/integrations/social-connect/mock", "", `{"state":"`+parsedSocialAuthURL.Query().Get("state")+`","code":"`+parsedSocialAuthURL.Query().Get("code")+`","name":"Callback Channel","internalId":"mock-account","username":"mock.profile"}`)
	if noAuthCallback.Code != http.StatusOK {
		t.Fatalf("no-auth social callback: expected 200, got %d with body %q", noAuthCallback.Code, noAuthCallback.Body.String())
	}
	var noAuthCallbackBody map[string]any
	if err := json.NewDecoder(noAuthCallback.Body).Decode(&noAuthCallbackBody); err != nil {
		t.Fatalf("no-auth social callback decode: %v", err)
	}
	if noAuthCallbackBody["id"] != integrationID || noAuthCallbackBody["providerIdentifier"] != integration.ProviderMock {
		t.Fatalf("unexpected no-auth social callback body: %#v", noAuthCallbackBody)
	}
	publicConnected := doPublicJSONRequest(t, handler, http.MethodGet, "/public/v1/is-connected", "api-key", "")
	if publicConnected.Code != http.StatusOK {
		t.Fatalf("public is-connected: expected 200, got %d with body %q", publicConnected.Code, publicConnected.Body.String())
	}
	var publicConnectedBody map[string]bool
	if err := json.NewDecoder(publicConnected.Body).Decode(&publicConnectedBody); err != nil {
		t.Fatalf("public is-connected decode: %v", err)
	}
	if !publicConnectedBody["connected"] {
		t.Fatalf("unexpected public is-connected body: %#v", publicConnectedBody)
	}
	publicSocialAuthURL := doPublicJSONRequest(t, handler, http.MethodGet, "/public/v1/social/mock", "api-key", "")
	if publicSocialAuthURL.Code != http.StatusOK {
		t.Fatalf("public social auth URL: expected 200, got %d with body %q", publicSocialAuthURL.Code, publicSocialAuthURL.Body.String())
	}
	var publicSocialAuthURLBody integration.SocialAuthURLResponse
	if err := json.NewDecoder(publicSocialAuthURL.Body).Decode(&publicSocialAuthURLBody); err != nil {
		t.Fatalf("public social auth URL decode: %v", err)
	}
	parsedPublicSocialAuthURL, err := url.Parse(publicSocialAuthURLBody.URL)
	if err != nil {
		t.Fatalf("public social auth URL parse: %v", err)
	}
	if parsedPublicSocialAuthURL.Host != "frontend.local" || parsedPublicSocialAuthURL.Path != "/integrations/social/mock" || parsedPublicSocialAuthURL.Query().Get("code") == "" {
		t.Fatalf("unexpected public social auth URL body: %#v", publicSocialAuthURLBody)
	}
	publicSocialAuthClaims, err := authcompat.VerifyJWT(parsedPublicSocialAuthURL.Query().Get("state"), secret)
	if err != nil {
		t.Fatalf("public social auth state verify: %v", err)
	}
	if routeStringClaim(publicSocialAuthClaims, "organizationId") != "org_1" || routeStringClaim(publicSocialAuthClaims, "provider") != integration.ProviderMock {
		t.Fatalf("unexpected public social auth state claims: %#v", publicSocialAuthClaims)
	}
	publicFindSlot := doPublicJSONRequest(t, handler, http.MethodGet, "/public/v1/find-slot/"+integrationID, "api-key", "")
	if publicFindSlot.Code != http.StatusOK {
		t.Fatalf("public find-slot: expected 200, got %d with body %q", publicFindSlot.Code, publicFindSlot.Body.String())
	}
	var publicFindSlotBody map[string]string
	if err := json.NewDecoder(publicFindSlot.Body).Decode(&publicFindSlotBody); err != nil {
		t.Fatalf("public find-slot decode: %v", err)
	}
	if publicFindSlotBody["date"] == "" {
		t.Fatalf("expected date in public find-slot body: %#v", publicFindSlotBody)
	}
	integrationAnalytics := doJSONRequest(t, handler, http.MethodGet, "/analytics/"+integrationID+"?date=7", token, "")
	if integrationAnalytics.Code != http.StatusOK {
		t.Fatalf("integration analytics: expected 200, got %d with body %q", integrationAnalytics.Code, integrationAnalytics.Body.String())
	}
	var integrationAnalyticsBody []analytics.DataSet
	if err := json.NewDecoder(integrationAnalytics.Body).Decode(&integrationAnalyticsBody); err != nil {
		t.Fatalf("integration analytics decode: %v", err)
	}
	if len(integrationAnalyticsBody) != 0 {
		t.Fatalf("expected empty integration analytics fallback, got %#v", integrationAnalyticsBody)
	}

	createWebhook := doJSONRequest(t, handler, http.MethodPost, "/webhooks", token, `{"name":"Publish webhook","url":"https://hooks.example.com/postiz","integrations":[{"id":"`+integrationID+`"}]}`)
	if createWebhook.Code != http.StatusOK {
		t.Fatalf("create webhook: expected 200, got %d with body %q", createWebhook.Code, createWebhook.Body.String())
	}
	var createdWebhook webhooks.MutationResult
	if err := json.NewDecoder(createWebhook.Body).Decode(&createdWebhook); err != nil {
		t.Fatalf("create webhook decode: %v", err)
	}
	if createdWebhook.ID == "" {
		t.Fatalf("expected webhook id, got %#v", createdWebhook)
	}
	webhookList := doJSONRequest(t, handler, http.MethodGet, "/webhooks", token, "")
	if webhookList.Code != http.StatusOK {
		t.Fatalf("webhook list: expected 200, got %d with body %q", webhookList.Code, webhookList.Body.String())
	}
	var webhookRows []webhooks.Webhook
	if err := json.NewDecoder(webhookList.Body).Decode(&webhookRows); err != nil {
		t.Fatalf("webhook list decode: %v", err)
	}
	if len(webhookRows) != 1 || len(webhookRows[0].Integrations) != 1 || webhookRows[0].Integrations[0].Integration.ID != integrationID {
		t.Fatalf("unexpected webhooks: %#v", webhookRows)
	}
	updateWebhook := doJSONRequest(t, handler, http.MethodPut, "/webhooks", token, `{"id":"`+createdWebhook.ID+`","name":"Updated webhook","url":"https://hooks.example.com/updated","integrations":[]}`)
	if updateWebhook.Code != http.StatusOK {
		t.Fatalf("update webhook: expected 200, got %d with body %q", updateWebhook.Code, updateWebhook.Body.String())
	}
	sendWebhook := doJSONRequest(t, handler, http.MethodPost, "/webhooks/send?url=not-a-url", "", `{"ok":true}`)
	if sendWebhook.Code != http.StatusOK {
		t.Fatalf("send webhook: expected 200, got %d with body %q", sendWebhook.Code, sendWebhook.Body.String())
	}

	updateSettings := doJSONRequest(t, handler, http.MethodPost, "/integrations/"+integrationID+"/settings", token, `{"additionalSettings":"[{\"name\":\"tone\",\"value\":\"direct\"}]"}`)
	if updateSettings.Code != http.StatusOK {
		t.Fatalf("update integration settings: expected 200, got %d with body %q", updateSettings.Code, updateSettings.Body.String())
	}
	updateNickname := doJSONRequest(t, handler, http.MethodPost, "/integrations/"+integrationID+"/nickname", token, `{"name":"Renamed Mock","picture":"https://cdn.local/mock.png"}`)
	if updateNickname.Code != http.StatusOK {
		t.Fatalf("update integration nickname: expected 200, got %d with body %q", updateNickname.Code, updateNickname.Body.String())
	}
	var updatedNicknameBody integration.UpdateResult
	if err := json.NewDecoder(updateNickname.Body).Decode(&updatedNicknameBody); err != nil {
		t.Fatalf("update integration nickname decode: %v", err)
	}
	if updatedNicknameBody.ID != integrationID {
		t.Fatalf("unexpected nickname update body: %#v", updatedNicknameBody)
	}
	updateTime := doJSONRequest(t, handler, http.MethodPost, "/integrations/"+integrationID+"/time", token, `{"time":[{"time":120},{"time":400}]}`)
	if updateTime.Code != http.StatusOK {
		t.Fatalf("update integration time: expected 200, got %d with body %q", updateTime.Code, updateTime.Body.String())
	}
	disableIntegration := doJSONRequest(t, handler, http.MethodPost, "/integrations/disable", token, `{"id":"`+integrationID+`"}`)
	if disableIntegration.Code != http.StatusOK {
		t.Fatalf("disable integration: expected 200, got %d with body %q", disableIntegration.Code, disableIntegration.Body.String())
	}
	enableIntegration := doJSONRequest(t, handler, http.MethodPost, "/integrations/enable", token, `{"id":"`+integrationID+`"}`)
	if enableIntegration.Code != http.StatusOK {
		t.Fatalf("enable integration: expected 200, got %d with body %q", enableIntegration.Code, enableIntegration.Body.String())
	}
	customerName := doJSONRequest(t, handler, http.MethodPut, "/integrations/"+integrationID+"/customer-name", token, `{"name":"Acme Customer"}`)
	if customerName.Code != http.StatusOK {
		t.Fatalf("set customer name: expected 200, got %d with body %q", customerName.Code, customerName.Body.String())
	}
	customers := doJSONRequest(t, handler, http.MethodGet, "/integrations/customers", token, "")
	if customers.Code != http.StatusOK {
		t.Fatalf("customers: expected 200, got %d with body %q", customers.Code, customers.Body.String())
	}
	var customerRows []integration.Customer
	if err := json.NewDecoder(customers.Body).Decode(&customerRows); err != nil {
		t.Fatalf("customers decode: %v", err)
	}
	if len(customerRows) != 1 || customerRows[0].Name != "Acme Customer" {
		t.Fatalf("unexpected customers: %#v", customerRows)
	}
	groupCustomer := doJSONRequest(t, handler, http.MethodPut, "/integrations/"+integrationID+"/group", token, `{"group":"`+customerRows[0].ID+`"}`)
	if groupCustomer.Code != http.StatusOK {
		t.Fatalf("set customer group: expected 200, got %d with body %q", groupCustomer.Code, groupCustomer.Body.String())
	}
	publicGroups := doPublicJSONRequest(t, handler, http.MethodGet, "/public/v1/groups", "api-key", "")
	if publicGroups.Code != http.StatusOK {
		t.Fatalf("public groups: expected 200, got %d with body %q", publicGroups.Code, publicGroups.Body.String())
	}
	var publicGroupRows []map[string]string
	if err := json.NewDecoder(publicGroups.Body).Decode(&publicGroupRows); err != nil {
		t.Fatalf("public groups decode: %v", err)
	}
	if len(publicGroupRows) != 1 || publicGroupRows[0]["id"] != customerRows[0].ID {
		t.Fatalf("unexpected public groups: %#v", publicGroupRows)
	}
	publicIntegrations := doPublicJSONRequest(t, handler, http.MethodGet, "/public/v1/integrations?group="+url.QueryEscape(customerRows[0].ID), "api-key", "")
	if publicIntegrations.Code != http.StatusOK {
		t.Fatalf("public integrations: expected 200, got %d with body %q", publicIntegrations.Code, publicIntegrations.Body.String())
	}
	var publicIntegrationRows []publicIntegrationItem
	if err := json.NewDecoder(publicIntegrations.Body).Decode(&publicIntegrationRows); err != nil {
		t.Fatalf("public integrations decode: %v", err)
	}
	if len(publicIntegrationRows) != 1 || publicIntegrationRows[0].ID != integrationID || publicIntegrationRows[0].Identifier != integration.ProviderMock {
		t.Fatalf("unexpected public integrations: %#v", publicIntegrationRows)
	}
	publicSettings := doPublicJSONRequest(t, handler, http.MethodGet, "/public/v1/integration-settings/"+integrationID, "api-key", "")
	if publicSettings.Code != http.StatusOK {
		t.Fatalf("public integration settings: expected 200, got %d with body %q", publicSettings.Code, publicSettings.Body.String())
	}
	var publicSettingsBody integration.PublicSettingsResponse
	if err := json.NewDecoder(publicSettings.Body).Decode(&publicSettingsBody); err != nil {
		t.Fatalf("public integration settings decode: %v", err)
	}
	if publicSettingsBody.Output.MaxLength != integration.MockMaxLength || publicSettingsBody.Output.Settings != "No additional settings required" {
		t.Fatalf("unexpected public integration settings: %#v", publicSettingsBody)
	}
	publicTrigger := doPublicJSONRequest(t, handler, http.MethodPost, "/public/v1/integration-trigger/"+integrationID, "api-key", `{"methodName":"missingTool","data":{}}`)
	if publicTrigger.Code != http.StatusNotFound {
		t.Fatalf("public integration trigger: expected 404, got %d with body %q", publicTrigger.Code, publicTrigger.Body.String())
	}
	var publicTriggerBody map[string]string
	if err := json.NewDecoder(publicTrigger.Body).Decode(&publicTriggerBody); err != nil {
		t.Fatalf("public integration trigger decode: %v", err)
	}
	if publicTriggerBody["msg"] != "Tool not found" {
		t.Fatalf("unexpected public integration trigger: %#v", publicTriggerBody)
	}
	publicNotifications := doPublicJSONRequest(t, handler, http.MethodGet, "/public/v1/notifications?page=0", "api-key", "")
	if publicNotifications.Code != http.StatusOK {
		t.Fatalf("public notifications: expected 200, got %d with body %q", publicNotifications.Code, publicNotifications.Body.String())
	}
	var publicNotificationsBody notifications.PaginatedResponse
	if err := json.NewDecoder(publicNotifications.Body).Decode(&publicNotificationsBody); err != nil {
		t.Fatalf("public notifications decode: %v", err)
	}
	if publicNotificationsBody.Total != 1 || len(publicNotificationsBody.Notifications) != 1 || publicNotificationsBody.Notifications[0].Content != "Mock post published" {
		t.Fatalf("unexpected public notifications: %#v", publicNotificationsBody)
	}

	slot := doJSONRequest(t, handler, http.MethodGet, "/posts/find-slot", token, "")
	if slot.Code != http.StatusOK {
		t.Fatalf("find slot: expected 200, got %d with body %q", slot.Code, slot.Body.String())
	}
	var slotBody map[string]string
	if err := json.NewDecoder(slot.Body).Decode(&slotBody); err != nil {
		t.Fatalf("slot decode: %v", err)
	}
	if slotBody["date"] == "" {
		t.Fatalf("expected date in slot body: %#v", slotBody)
	}

	uploadBody, uploadContentType := flowMultipartBody(t, "file", "photo.png", tinyRoutePNG(), nil)
	upload := doRequest(t, handler, http.MethodPost, "/media/upload-server", token, uploadBody, uploadContentType)
	if upload.Code != http.StatusOK {
		t.Fatalf("upload media: expected 200, got %d with body %q", upload.Code, upload.Body.String())
	}
	var uploadedMedia postizmedia.Media
	if err := json.NewDecoder(upload.Body).Decode(&uploadedMedia); err != nil {
		t.Fatalf("upload media decode: %v", err)
	}
	if uploadedMedia.ID == "" || uploadedMedia.Path == "" {
		t.Fatalf("unexpected uploaded media: %#v", uploadedMedia)
	}
	multipartCreate := doJSONRequest(t, handler, http.MethodPost, "/media/create-multipart-upload", token, `{"file":{"name":"video.mp4"},"fileHash":"hash_1"}`)
	if multipartCreate.Code != http.StatusOK {
		t.Fatalf("create multipart: expected 200, got %d with body %q", multipartCreate.Code, multipartCreate.Body.String())
	}
	var multipartCreateBody postizmedia.CreateMultipartUploadResponse
	if err := json.NewDecoder(multipartCreate.Body).Decode(&multipartCreateBody); err != nil {
		t.Fatalf("create multipart decode: %v", err)
	}
	if multipartCreateBody.UploadID == "" || !strings.HasSuffix(multipartCreateBody.Key, ".mp4") {
		t.Fatalf("unexpected multipart create body: %#v", multipartCreateBody)
	}
	multipartComplete := doJSONRequest(t, handler, http.MethodPost, "/media/complete-multipart-upload", token, `{"key":"`+multipartCreateBody.Key+`","uploadId":"`+multipartCreateBody.UploadID+`","file":{"name":"video.mp4"},"parts":[{"ETag":"etag_1","PartNumber":1}]}`)
	if multipartComplete.Code != http.StatusOK {
		t.Fatalf("complete multipart: expected 200, got %d with body %q", multipartComplete.Code, multipartComplete.Body.String())
	}
	var multipartCompleteBody postizmedia.CompleteMultipartUploadResponse
	if err := json.NewDecoder(multipartComplete.Body).Decode(&multipartCompleteBody); err != nil {
		t.Fatalf("complete multipart decode: %v", err)
	}
	if multipartCompleteBody.Location == "" || multipartCompleteBody.Saved.ID == "" || multipartCompleteBody.Saved.Path == "" {
		t.Fatalf("unexpected multipart complete body: %#v", multipartCompleteBody)
	}
	publicUploadBody, publicUploadContentType := flowMultipartBody(t, "file", "public.png", tinyRoutePNG(), nil)
	publicUpload := doPublicRequest(t, handler, http.MethodPost, "/public/v1/upload", "api-key", publicUploadBody, publicUploadContentType)
	if publicUpload.Code != http.StatusOK {
		t.Fatalf("public upload: expected 200, got %d with body %q", publicUpload.Code, publicUpload.Body.String())
	}
	var publicUploadedMedia postizmedia.Media
	if err := json.NewDecoder(publicUpload.Body).Decode(&publicUploadedMedia); err != nil {
		t.Fatalf("public upload decode: %v", err)
	}
	if publicUploadedMedia.ID == "" || publicUploadedMedia.Path == "" {
		t.Fatalf("unexpected public uploaded media: %#v", publicUploadedMedia)
	}

	generatedImage := doJSONRequest(t, handler, http.MethodPost, "/media/generate-image", token, `{"prompt":"Launch image"}`)
	if generatedImage.Code != http.StatusOK {
		t.Fatalf("generate image: expected 200, got %d with body %q", generatedImage.Code, generatedImage.Body.String())
	}
	var generatedImageBody postizmedia.GenerateImageResponse
	if err := json.NewDecoder(generatedImage.Body).Decode(&generatedImageBody); err != nil {
		t.Fatalf("generate image decode: %v", err)
	}
	if !strings.HasPrefix(generatedImageBody.Output, "data:image/png;base64,") {
		t.Fatalf("unexpected generated image body: %#v", generatedImageBody)
	}

	generatedImageWithPrompt := doJSONRequest(t, handler, http.MethodPost, "/media/generate-image-with-prompt", token, `{"prompt":"Launch image"}`)
	if generatedImageWithPrompt.Code != http.StatusOK {
		t.Fatalf("generate image with prompt: expected 200, got %d with body %q", generatedImageWithPrompt.Code, generatedImageWithPrompt.Body.String())
	}
	var generatedImageMedia postizmedia.Media
	if err := json.NewDecoder(generatedImageWithPrompt.Body).Decode(&generatedImageMedia); err != nil {
		t.Fatalf("generate image with prompt decode: %v", err)
	}
	if generatedImageMedia.ID == "" || generatedImageMedia.Path == "" {
		t.Fatalf("unexpected generated image media: %#v", generatedImageMedia)
	}

	imageJSON := `{"id":"` + uploadedMedia.ID + `","path":"` + uploadedMedia.Path + `"}`
	postPayload := `{"type":"schedule","date":"2026-06-17T10:00:00","shortLink":false,"tags":[],"posts":[{"integration":{"id":"` + integrationID + `"},"settings":{"__type":"mock"},"value":[{"content":"Hello from the Go migration","image":[` + imageJSON + `]}]}]}`
	valid := doJSONRequest(t, handler, http.MethodPost, "/posts/valid", token, `{"posts":[{"integration":{"id":"`+integrationID+`"},"settings":{"__type":"mock"},"value":[{"content":"Hello from the Go migration","image":[`+imageJSON+`]}]}]}`)
	if valid.Code != http.StatusOK {
		t.Fatalf("valid: expected 200, got %d with body %q", valid.Code, valid.Body.String())
	}
	generator := doJSONRequest(t, handler, http.MethodPost, "/posts/generator", token, `{"research":"Launch notes need a useful social summary. Include one clear lesson.","format":"thread_short","tone":"personal","isPicture":false}`)
	if generator.Code != http.StatusOK {
		t.Fatalf("generator: expected 200, got %d with body %q", generator.Code, generator.Body.String())
	}
	generatorLines := strings.Split(strings.TrimSpace(generator.Body.String()), "\n")
	if len(generatorLines) < 2 {
		t.Fatalf("expected generator stream events, got %q", generator.Body.String())
	}
	var generatorFinal struct {
		Name string `json:"name"`
		Data struct {
			Output posts.GeneratorOutput `json:"output"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(generatorLines[len(generatorLines)-1]), &generatorFinal); err != nil {
		t.Fatalf("generator final decode: %v", err)
	}
	if generatorFinal.Name != "post-time" || generatorFinal.Data.Output.Hook == "" || len(generatorFinal.Data.Output.Content) < 2 {
		t.Fatalf("unexpected generator final event: %#v", generatorFinal)
	}

	create := doJSONRequest(t, handler, http.MethodPost, "/posts", token, postPayload)
	if create.Code != http.StatusOK {
		t.Fatalf("create: expected 200, got %d with body %q", create.Code, create.Body.String())
	}
	var created []posts.CreatePostResult
	if err := json.NewDecoder(create.Body).Decode(&created); err != nil {
		t.Fatalf("create decode: %v", err)
	}
	if len(created) != 1 || created[0].PostID == "" || created[0].Integration != integrationID {
		t.Fatalf("unexpected created body: %#v", created)
	}
	publicStatus := doPublicJSONRequest(t, handler, http.MethodPut, "/public/v1/posts/"+created[0].PostID+"/status", "api-key", `{"status":"schedule"}`)
	if publicStatus.Code != http.StatusOK {
		t.Fatalf("public status: expected 200, got %d with body %q", publicStatus.Code, publicStatus.Body.String())
	}
	var publicStatusBody posts.PostStatusResponse
	if err := json.NewDecoder(publicStatus.Body).Decode(&publicStatusBody); err != nil {
		t.Fatalf("public status decode: %v", err)
	}
	if publicStatusBody.ID != created[0].PostID || publicStatusBody.State != posts.StateQueue {
		t.Fatalf("unexpected public status body: %#v", publicStatusBody)
	}
	postAnalytics := doJSONRequest(t, handler, http.MethodGet, "/analytics/post/"+created[0].PostID+"?date=7", token, "")
	if postAnalytics.Code != http.StatusOK {
		t.Fatalf("post analytics: expected 200, got %d with body %q", postAnalytics.Code, postAnalytics.Body.String())
	}
	var postAnalyticsBody []analytics.DataSet
	if err := json.NewDecoder(postAnalytics.Body).Decode(&postAnalyticsBody); err != nil {
		t.Fatalf("post analytics decode: %v", err)
	}
	if len(postAnalyticsBody) != 0 {
		t.Fatalf("expected empty post analytics fallback, got %#v", postAnalyticsBody)
	}

	list := doJSONRequest(t, handler, http.MethodGet, "/posts/list?page=0&limit=100&state=all", token, "")
	if list.Code != http.StatusOK {
		t.Fatalf("post list: expected 200, got %d with body %q", list.Code, list.Body.String())
	}
	var postList posts.MinifiedListResponse
	if err := json.NewDecoder(list.Body).Decode(&postList); err != nil {
		t.Fatalf("post list decode: %v", err)
	}
	if postList.Total != 1 || len(postList.Posts) != 1 || postList.Posts[0].ID != created[0].PostID {
		t.Fatalf("unexpected post list: %#v", postList)
	}
	publicPostList := doPublicJSONRequest(t, handler, http.MethodGet, "/public/v1/posts?page=0&limit=100&state=all", "api-key", "")
	if publicPostList.Code != http.StatusOK {
		t.Fatalf("public post list: expected 200, got %d with body %q", publicPostList.Code, publicPostList.Body.String())
	}
	var publicPostListBody struct {
		Posts []posts.MinifiedPost `json:"posts"`
		Total int                  `json:"total"`
	}
	if err := json.NewDecoder(publicPostList.Body).Decode(&publicPostListBody); err != nil {
		t.Fatalf("public post list decode: %v", err)
	}
	if publicPostListBody.Total != 1 || len(publicPostListBody.Posts) != 1 || publicPostListBody.Posts[0].ID != created[0].PostID {
		t.Fatalf("unexpected public post list: %#v", publicPostListBody)
	}

	oldPosts := doJSONRequest(t, handler, http.MethodGet, "/posts/old?date=2026-06-18T00:00:00", token, "")
	if oldPosts.Code != http.StatusOK {
		t.Fatalf("old posts: expected 200, got %d with body %q", oldPosts.Code, oldPosts.Body.String())
	}
	var oldPostRows []posts.PostRow
	if err := json.NewDecoder(oldPosts.Body).Decode(&oldPostRows); err != nil {
		t.Fatalf("old posts decode: %v", err)
	}
	if len(oldPostRows) != 1 || oldPostRows[0].ID != created[0].PostID {
		t.Fatalf("unexpected old posts: %#v", oldPostRows)
	}

	reschedule := doJSONRequest(t, handler, http.MethodPut, "/posts/"+postList.Posts[0].ID+"/date", token, `{"date":"2026-06-18T09:30:00","action":"schedule"}`)
	if reschedule.Code != http.StatusOK {
		t.Fatalf("reschedule post: expected 200, got %d with body %q", reschedule.Code, reschedule.Body.String())
	}
	var rescheduled posts.PostRow
	if err := json.NewDecoder(reschedule.Body).Decode(&rescheduled); err != nil {
		t.Fatalf("reschedule decode: %v", err)
	}
	if rescheduled.ID != postList.Posts[0].ID || !rescheduled.PublishDate.Equal(time.Date(2026, 6, 18, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("unexpected rescheduled post: %#v", rescheduled)
	}

	detail := doJSONRequest(t, handler, http.MethodGet, "/posts/group/"+postList.Posts[0].Group, token, "")
	if detail.Code != http.StatusOK {
		t.Fatalf("post detail: expected 200, got %d with body %q", detail.Code, detail.Body.String())
	}
	var postDetail posts.DetailResponse
	if err := json.NewDecoder(detail.Body).Decode(&postDetail); err != nil {
		t.Fatalf("post detail decode: %v", err)
	}
	if postDetail.Group != postList.Posts[0].Group || postDetail.Integration != integrationID || len(postDetail.Posts) != 1 {
		t.Fatalf("unexpected post detail: %#v", postDetail)
	}

	debugExport := doJSONRequest(t, handler, http.MethodGet, "/posts/group/"+postList.Posts[0].Group+"/debug-export", token, "")
	if debugExport.Code != http.StatusOK {
		t.Fatalf("debug export: expected 200, got %d with body %q", debugExport.Code, debugExport.Body.String())
	}
	var debugBody posts.DebugExport
	if err := json.NewDecoder(debugExport.Body).Decode(&debugBody); err != nil {
		t.Fatalf("debug export decode: %v", err)
	}
	if debugBody.Type != "draft" || len(debugBody.Posts) != 1 || debugBody.Posts[0].Integration.ID != "REPLACE_WITH_LOCAL_INTEGRATION_ID" {
		t.Fatalf("unexpected debug export: %#v", debugBody)
	}

	publicPreview := doJSONRequest(t, handler, http.MethodGet, "/public/posts/"+postList.Posts[0].ID, "", "")
	if publicPreview.Code != http.StatusOK {
		t.Fatalf("public preview: expected 200, got %d with body %q", publicPreview.Code, publicPreview.Body.String())
	}
	var previewRows []posts.PostRow
	if err := json.NewDecoder(publicPreview.Body).Decode(&previewRows); err != nil {
		t.Fatalf("public preview decode: %v", err)
	}
	if len(previewRows) != 1 || previewRows[0].ID != postList.Posts[0].ID || previewRows[0].Integration.Profile != "mock.profile" {
		t.Fatalf("unexpected public preview: %#v", previewRows)
	}
	if previewRows[0].Image == "" || previewRows[0].Image == "[]" {
		t.Fatalf("expected preview image to remain raw JSON, got %q", previewRows[0].Image)
	}

	createComment := doJSONRequest(t, handler, http.MethodPost, "/posts/"+postList.Posts[0].ID+"/comments", token, `{"comment":"Looks good from HTTP E2E"}`)
	if createComment.Code != http.StatusOK {
		t.Fatalf("create comment: expected 200, got %d with body %q", createComment.Code, createComment.Body.String())
	}
	var createdComment comments.Comment
	if err := json.NewDecoder(createComment.Body).Decode(&createdComment); err != nil {
		t.Fatalf("create comment decode: %v", err)
	}
	if createdComment.PostID != postList.Posts[0].ID || createdComment.UserID != "user_1" {
		t.Fatalf("unexpected created comment: %#v", createdComment)
	}

	publicComments := doJSONRequest(t, handler, http.MethodGet, "/public/posts/"+postList.Posts[0].ID+"/comments", "", "")
	if publicComments.Code != http.StatusOK {
		t.Fatalf("public comments: expected 200, got %d with body %q", publicComments.Code, publicComments.Body.String())
	}
	var commentsBody comments.ListResponse
	if err := json.NewDecoder(publicComments.Body).Decode(&commentsBody); err != nil {
		t.Fatalf("public comments decode: %v", err)
	}
	if len(commentsBody.Comments) != 1 || commentsBody.Comments[0].ID != createdComment.ID {
		t.Fatalf("unexpected public comments: %#v", commentsBody)
	}

	deleted := doJSONRequest(t, handler, http.MethodDelete, "/posts/"+postList.Posts[0].Group, token, "")
	if deleted.Code != http.StatusOK {
		t.Fatalf("delete post: expected 200, got %d with body %q", deleted.Code, deleted.Body.String())
	}

	afterDelete := doJSONRequest(t, handler, http.MethodGet, "/posts/list?page=0&limit=100&state=all", token, "")
	if afterDelete.Code != http.StatusOK {
		t.Fatalf("post list after delete: expected 200, got %d with body %q", afterDelete.Code, afterDelete.Body.String())
	}
	var postListAfterDelete posts.MinifiedListResponse
	if err := json.NewDecoder(afterDelete.Body).Decode(&postListAfterDelete); err != nil {
		t.Fatalf("post list after delete decode: %v", err)
	}
	if postListAfterDelete.Total != 0 || len(postListAfterDelete.Posts) != 0 {
		t.Fatalf("expected deleted post to be absent, got %#v", postListAfterDelete)
	}

	generatedBefore := len(postStore.posts)
	generatedDraft := doJSONRequest(t, handler, http.MethodPost, "/posts/generator/draft", token, `{"week":25,"year":2026,"postId":"source_post_1","posts":[{"list":[{"post":"Generated draft from local agent fallback"}]}]}`)
	if generatedDraft.Code != http.StatusOK {
		t.Fatalf("generated draft: expected 200, got %d with body %q", generatedDraft.Code, generatedDraft.Body.String())
	}
	if len(postStore.posts) != generatedBefore+2 {
		t.Fatalf("expected generated draft thread to append two posts, before=%d after=%d", generatedBefore, len(postStore.posts))
	}
	generatedRoot := postStore.posts[generatedBefore]
	generatedTail := postStore.posts[generatedBefore+1]
	if generatedRoot.State != posts.StateDraft || generatedRoot.Content != "Generated draft from local agent fallback" || generatedTail.ParentPostID != generatedRoot.ID {
		t.Fatalf("unexpected generated draft rows: root=%#v tail=%#v", generatedRoot, generatedTail)
	}

	createAnnouncement := doJSONRequest(t, handler, http.MethodPost, "/announcements", token, `{"title":"Maintenance","description":"Scheduled maintenance","color":"WARNING"}`)
	if createAnnouncement.Code != http.StatusOK {
		t.Fatalf("create announcement: expected 200, got %d with body %q", createAnnouncement.Code, createAnnouncement.Body.String())
	}
	var createdAnnouncement announcements.Announcement
	if err := json.NewDecoder(createAnnouncement.Body).Decode(&createdAnnouncement); err != nil {
		t.Fatalf("create announcement decode: %v", err)
	}
	if createdAnnouncement.ID == "" || createdAnnouncement.Color != "WARNING" {
		t.Fatalf("unexpected created announcement: %#v", createdAnnouncement)
	}
	announcementList := doJSONRequest(t, handler, http.MethodGet, "/announcements", token, "")
	if announcementList.Code != http.StatusOK {
		t.Fatalf("announcement list: expected 200, got %d with body %q", announcementList.Code, announcementList.Body.String())
	}
	var announcementRows []announcements.Announcement
	if err := json.NewDecoder(announcementList.Body).Decode(&announcementRows); err != nil {
		t.Fatalf("announcement list decode: %v", err)
	}
	if len(announcementRows) != 1 || announcementRows[0].ID != createdAnnouncement.ID {
		t.Fatalf("unexpected announcements: %#v", announcementRows)
	}
	deleteAnnouncement := doJSONRequest(t, handler, http.MethodDelete, "/announcements/"+createdAnnouncement.ID, token, "")
	if deleteAnnouncement.Code != http.StatusOK {
		t.Fatalf("delete announcement: expected 200, got %d with body %q", deleteAnnouncement.Code, deleteAnnouncement.Body.String())
	}

	deleteTag := doJSONRequest(t, handler, http.MethodDelete, "/posts/tags/"+createdTag.ID, token, "")
	if deleteTag.Code != http.StatusOK {
		t.Fatalf("delete tag: expected 200, got %d with body %q", deleteTag.Code, deleteTag.Body.String())
	}

	tagListAfterDelete := doJSONRequest(t, handler, http.MethodGet, "/posts/tags", token, "")
	if tagListAfterDelete.Code != http.StatusOK {
		t.Fatalf("tag list after delete: expected 200, got %d with body %q", tagListAfterDelete.Code, tagListAfterDelete.Body.String())
	}
	var listedTagsAfterDelete posts.TagsResponse
	if err := json.NewDecoder(tagListAfterDelete.Body).Decode(&listedTagsAfterDelete); err != nil {
		t.Fatalf("tag list after delete decode: %v", err)
	}
	if len(listedTagsAfterDelete.Tags) != 0 {
		t.Fatalf("expected deleted tag to be absent, got %#v", listedTagsAfterDelete)
	}

	deleteSet := doJSONRequest(t, handler, http.MethodDelete, "/sets/"+createdSet.ID, token, "")
	if deleteSet.Code != http.StatusOK {
		t.Fatalf("delete set: expected 200, got %d with body %q", deleteSet.Code, deleteSet.Body.String())
	}
	setListAfterDelete := doJSONRequest(t, handler, http.MethodGet, "/sets", token, "")
	if setListAfterDelete.Code != http.StatusOK {
		t.Fatalf("set list after delete: expected 200, got %d with body %q", setListAfterDelete.Code, setListAfterDelete.Body.String())
	}
	var setRowsAfterDelete []sets.Set
	if err := json.NewDecoder(setListAfterDelete.Body).Decode(&setRowsAfterDelete); err != nil {
		t.Fatalf("set list after delete decode: %v", err)
	}
	if len(setRowsAfterDelete) != 0 {
		t.Fatalf("expected deleted set to be absent, got %#v", setRowsAfterDelete)
	}

	deleteWebhook := doJSONRequest(t, handler, http.MethodDelete, "/webhooks/"+createdWebhook.ID, token, "")
	if deleteWebhook.Code != http.StatusOK {
		t.Fatalf("delete webhook: expected 200, got %d with body %q", deleteWebhook.Code, deleteWebhook.Body.String())
	}

	deleteSignature := doJSONRequest(t, handler, http.MethodDelete, "/signatures/"+createdSignature.ID, token, "")
	if deleteSignature.Code != http.StatusOK {
		t.Fatalf("delete signature: expected 200, got %d with body %q", deleteSignature.Code, deleteSignature.Body.String())
	}
	defaultAfterSignatureDelete := doJSONRequest(t, handler, http.MethodGet, "/signatures/default", token, "")
	if defaultAfterSignatureDelete.Code != http.StatusOK {
		t.Fatalf("default after signature delete: expected 200, got %d with body %q", defaultAfterSignatureDelete.Code, defaultAfterSignatureDelete.Body.String())
	}
	var defaultAfterSignatureDeleteBody map[string]any
	if err := json.NewDecoder(defaultAfterSignatureDelete.Body).Decode(&defaultAfterSignatureDeleteBody); err != nil {
		t.Fatalf("default after signature delete decode: %v", err)
	}
	if len(defaultAfterSignatureDeleteBody) != 0 {
		t.Fatalf("expected deleted signature to stop being default, got %#v", defaultAfterSignatureDeleteBody)
	}

	deleteIntegration := doJSONRequest(t, handler, http.MethodDelete, "/integrations", token, `{"id":"`+integrationID+`"}`)
	if deleteIntegration.Code != http.StatusOK {
		t.Fatalf("delete integration: expected 200, got %d with body %q", deleteIntegration.Code, deleteIntegration.Body.String())
	}
	integrationListAfterDelete := doJSONRequest(t, handler, http.MethodGet, "/integrations/list", token, "")
	if integrationListAfterDelete.Code != http.StatusOK {
		t.Fatalf("integration list after delete: expected 200, got %d with body %q", integrationListAfterDelete.Code, integrationListAfterDelete.Body.String())
	}
	var integrationsAfterDelete integration.ConnectedResponse
	if err := json.NewDecoder(integrationListAfterDelete.Body).Decode(&integrationsAfterDelete); err != nil {
		t.Fatalf("integration list after delete decode: %v", err)
	}
	if len(integrationsAfterDelete.Integrations) != 0 {
		t.Fatalf("expected deleted integration to be absent, got %#v", integrationsAfterDelete)
	}
}

func doJSONRequest(t *testing.T, handler http.Handler, method string, path string, token string, body string) *httptest.ResponseRecorder {
	t.Helper()
	return doRequest(t, handler, method, path, token, bytes.NewBufferString(body), "application/json")
}

func doPublicJSONRequest(t *testing.T, handler http.Handler, method string, path string, apiKey string, body string) *httptest.ResponseRecorder {
	t.Helper()
	return doPublicRequest(t, handler, method, path, apiKey, bytes.NewBufferString(body), "application/json")
}

func doRequest(t *testing.T, handler http.Handler, method string, path string, token string, body *bytes.Buffer, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, body)
	request.Header.Set("auth", token)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func doPublicRequest(t *testing.T, handler http.Handler, method string, path string, apiKey string, body *bytes.Buffer, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, body)
	request.Header.Set("Authorization", apiKey)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func flowMultipartBody(t *testing.T, field string, name string, content []byte, fields map[string]string) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	part, err := writer.CreateFormFile(field, name)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	return body, writer.FormDataContentType()
}

type flowMediaStore struct {
	media []postizmedia.Media
}

func (s *flowMediaStore) SaveFile(_ context.Context, orgID string, name string, path string, originalName string) (postizmedia.Media, error) {
	original := originalName
	row := postizmedia.Media{
		ID:           "media_1",
		Name:         name,
		OriginalName: &original,
		Path:         path,
	}
	s.media = append(s.media, row)
	return row, nil
}

func (s *flowMediaStore) List(_ context.Context, orgID string, page int, search string) (postizmedia.ListResponse, error) {
	return postizmedia.ListResponse{Pages: 1, Results: s.media}, nil
}

func (s *flowMediaStore) SaveInformation(_ context.Context, orgID string, req postizmedia.SaveInformationRequest) (postizmedia.Media, error) {
	for index := range s.media {
		if s.media[index].ID == req.ID {
			alt := req.Alt
			s.media[index].Alt = &alt
			s.media[index].ThumbnailTimestamp = req.ThumbnailTimestamp
			return s.media[index], nil
		}
	}
	return postizmedia.Media{}, nil
}

func (s *flowMediaStore) Delete(_ context.Context, orgID string, id string) (postizmedia.Media, error) {
	for index, row := range s.media {
		if row.ID == id {
			s.media = append(s.media[:index], s.media[index+1:]...)
			return row, nil
		}
	}
	return postizmedia.Media{}, nil
}

type flowMultipartClient struct{}

func (m *flowMultipartClient) CreateMultipartUpload(_ context.Context, key string, _ string, _ string) (postizmedia.CreateMultipartUploadResponse, error) {
	return postizmedia.CreateMultipartUploadResponse{UploadID: "upload_1", Key: key}, nil
}

func (m *flowMultipartClient) PresignUploadPart(_ context.Context, key string, _ string, partNumber int) (string, error) {
	return "https://upload.local/" + key + "/" + strconv.Itoa(partNumber), nil
}

func (m *flowMultipartClient) ListParts(_ context.Context, _ string, _ string) ([]postizmedia.MultipartPart, error) {
	return []postizmedia.MultipartPart{{ETag: "etag_1", PartNumber: 1}}, nil
}

func (m *flowMultipartClient) CompleteMultipartUpload(_ context.Context, key string, _ string, _ []postizmedia.MultipartPart) (postizmedia.CompleteMultipartUploadResponse, error) {
	return postizmedia.CompleteMultipartUploadResponse{Location: "https://bucket.local/" + key, Key: key}, nil
}

func (m *flowMultipartClient) AbortMultipartUpload(_ context.Context, _ string, _ string) (map[string]any, error) {
	return map[string]any{}, nil
}

type flowNotificationStore struct {
	lastRead      time.Time
	notifications []notifications.Notification
}

func (s *flowNotificationStore) LastRead(_ context.Context, _ string) (time.Time, error) {
	return s.lastRead, nil
}

func (s *flowNotificationStore) CountSince(_ context.Context, _ string, since time.Time) (int, error) {
	total := 0
	for _, row := range s.notifications {
		if row.CreatedAt.After(since) {
			total++
		}
	}
	return total, nil
}

func (s *flowNotificationStore) ListRecent(_ context.Context, _ string, limit int) ([]notifications.Notification, error) {
	if len(s.notifications) <= limit {
		return s.notifications, nil
	}
	return s.notifications[:limit], nil
}

func (s *flowNotificationStore) ListPaginated(_ context.Context, _ string, page int, limit int) (notifications.PaginatedResponse, error) {
	start := page * limit
	if start >= len(s.notifications) {
		return notifications.PaginatedResponse{Notifications: []notifications.PublicNotification{}, Total: len(s.notifications), Page: page, Limit: limit}, nil
	}
	end := start + limit
	if end > len(s.notifications) {
		end = len(s.notifications)
	}
	rows := make([]notifications.PublicNotification, 0, end-start)
	for index, row := range s.notifications[start:end] {
		rows = append(rows, notifications.PublicNotification{
			ID:        "notification_" + strconv.Itoa(start+index+1),
			Content:   row.Content,
			CreatedAt: row.CreatedAt,
		})
	}
	return notifications.PaginatedResponse{
		Notifications: rows,
		Total:         len(s.notifications),
		Page:          page,
		Limit:         limit,
		HasMore:       end < len(s.notifications),
	}, nil
}

func (s *flowNotificationStore) UpdateLastRead(_ context.Context, _ string, _ time.Time) error {
	s.lastRead = time.Date(2026, 6, 18, 0, 0, 0, 0, time.UTC)
	return nil
}

type flowPublicAgentStore struct {
	rows []publicagent.PopularPost
}

func (s *flowPublicAgentStore) CreatePopularPost(_ context.Context, post publicagent.PopularPost) (publicagent.PopularPost, error) {
	post.ID = "popular_1"
	s.rows = append(s.rows, post)
	return post, nil
}

type flowUserSettingsStore struct {
	personal        users.Personal
	email           users.EmailNotifications
	impersonateName string
	joinUserID      string
	joinRequest     users.JoinOrganizationRequest
}

func (s *flowUserSettingsStore) Personal(_ context.Context, userID string) (users.Personal, error) {
	s.personal.ID = userID
	return s.personal, nil
}

func (s *flowUserSettingsStore) UpdatePersonal(_ context.Context, userID string, req users.PersonalRequest) error {
	name := req.Fullname
	bio := req.Bio
	s.personal = users.Personal{
		ID:   userID,
		Name: &name,
		Bio:  &bio,
	}
	if req.PictureID != "" {
		s.personal.Picture = &users.Picture{ID: req.PictureID, Path: "/uploads/avatar.png"}
	}
	return nil
}

func (s *flowUserSettingsStore) EmailNotifications(_ context.Context, _ string) (users.EmailNotifications, error) {
	return s.email, nil
}

func (s *flowUserSettingsStore) UpdateEmailNotifications(_ context.Context, _ string, req users.EmailNotifications) error {
	s.email = req
	return nil
}

func (s *flowUserSettingsStore) Organizations(_ context.Context, userID string) ([]users.Organization, error) {
	return []users.Organization{
		{
			ID:    "org_1",
			Name:  "Acme",
			Users: []users.OrganizationUser{{Role: "ADMIN", UserID: userID}},
		},
	}, nil
}

func (s *flowUserSettingsStore) ImpersonateUsers(_ context.Context, name string) ([]users.ImpersonateMembership, error) {
	s.impersonateName = name
	displayName := "Ada"
	return []users.ImpersonateMembership{
		{
			ID:           "membership_1",
			Organization: users.ImpersonateOrganization{ID: "org_1"},
			User:         users.ImpersonateUser{ID: "user_1", Name: &displayName, Email: "user@example.com"},
		},
	}, nil
}

func (s *flowUserSettingsStore) RotateAPIKey(_ context.Context, _ string) (users.APIKeyResponse, error) {
	return users.APIKeyResponse{APIKey: "rotated-api-key"}, nil
}

func (s *flowUserSettingsStore) AddUserToOrg(_ context.Context, userID string, req users.JoinOrganizationRequest) (*string, error) {
	s.joinUserID = userID
	s.joinRequest = req
	return &req.OrganizationID, nil
}

type flowSubscriptionStore struct {
	row                      *subscriptions.Subscription
	disabledIntegrationCount int
	teamDisabled             *bool
	upsert                   subscriptions.StripeSubscriptionMutation
	trialOrgID               string
	trialIsTrailing          bool
	deletedCustomerID        string
}

func (s *flowSubscriptionStore) SubscriptionByOrganization(_ context.Context, orgID string) (*subscriptions.Subscription, error) {
	if orgID != "org_1" {
		return nil, nil
	}
	return s.row, nil
}

func (s *flowSubscriptionStore) SubscriptionByCustomerID(_ context.Context, customerID string) (*subscriptions.Subscription, error) {
	if customerID != "cus_1" {
		return nil, nil
	}
	return s.row, nil
}

func (s *flowSubscriptionStore) OrganizationIDByCustomerID(_ context.Context, customerID string) (string, error) {
	if customerID != "cus_1" {
		return "", nil
	}
	return "org_1", nil
}

func (s *flowSubscriptionStore) ActiveIntegrationCount(_ context.Context, orgID string) (int, error) {
	if orgID != "org_1" {
		return 0, nil
	}
	return 30, nil
}

func (s *flowSubscriptionStore) DisableIntegrations(_ context.Context, _ string, count int) error {
	s.disabledIntegrationCount = count
	return nil
}

func (s *flowSubscriptionStore) SetNonSuperAdminUsersDisabled(_ context.Context, _ string, disabled bool) error {
	s.teamDisabled = &disabled
	return nil
}

func (s *flowSubscriptionStore) UpsertStripeSubscription(_ context.Context, req subscriptions.StripeSubscriptionMutation) error {
	s.upsert = req
	return nil
}

func (s *flowSubscriptionStore) UpdateOrganizationTrialState(_ context.Context, orgID string, isTrailing bool) error {
	s.trialOrgID = orgID
	s.trialIsTrailing = isTrailing
	return nil
}

func (s *flowSubscriptionStore) DeleteSubscriptionByCustomerID(_ context.Context, customerID string) error {
	s.deletedCustomerID = customerID
	s.row = nil
	return nil
}

type flowAutopostStore struct {
	rows []autopost.AutoPost
}

func (s *flowAutopostStore) List(_ context.Context, orgID string) ([]autopost.AutoPost, error) {
	var result []autopost.AutoPost
	for _, row := range s.rows {
		if row.OrganizationID == orgID && row.DeletedAt == nil {
			result = append(result, row)
		}
	}
	return result, nil
}

func (s *flowAutopostStore) Get(_ context.Context, id string) (*autopost.AutoPost, error) {
	for _, row := range s.rows {
		if row.ID == id && row.DeletedAt == nil {
			return &row, nil
		}
	}
	return nil, nil
}

func (s *flowAutopostStore) Create(_ context.Context, orgID string, req autopost.SaveRequest) (autopost.MutationResult, error) {
	id := req.ID
	if id == "" {
		id = req.CreateID
	}
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	var content *string
	if req.Content != "" {
		content = &req.Content
	}
	row := autopost.AutoPost{
		ID:              id,
		OrganizationID:  orgID,
		Title:           req.Title,
		Content:         content,
		OnSlot:          req.OnSlot,
		SyncLast:        req.SyncLast,
		URL:             req.URL,
		LastURL:         req.LastURL,
		Active:          req.Active,
		AddPicture:      req.AddPicture,
		GenerateContent: req.GenerateContent,
		Integrations:    req.Integrations,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	for index := range s.rows {
		if s.rows[index].ID == id && s.rows[index].OrganizationID == orgID {
			row.CreatedAt = s.rows[index].CreatedAt
			s.rows[index] = row
			return autopost.MutationResult{ID: id, Active: req.Active}, nil
		}
	}
	s.rows = append(s.rows, row)
	return autopost.MutationResult{ID: id, Active: req.Active}, nil
}

func (s *flowAutopostStore) Delete(_ context.Context, orgID string, id string) (autopost.AutoPost, error) {
	deletedAt := time.Date(2026, 6, 17, 11, 0, 0, 0, time.UTC)
	for index := range s.rows {
		if s.rows[index].ID == id && s.rows[index].OrganizationID == orgID {
			s.rows[index].DeletedAt = &deletedAt
			return s.rows[index], nil
		}
	}
	return autopost.AutoPost{}, nil
}

func (s *flowAutopostStore) ChangeActive(_ context.Context, orgID string, id string, active bool) (autopost.AutoPost, error) {
	for index := range s.rows {
		if s.rows[index].ID == id && s.rows[index].OrganizationID == orgID {
			s.rows[index].Active = active
			return s.rows[index], nil
		}
	}
	return autopost.AutoPost{}, nil
}

func (s *flowAutopostStore) UpdateLastURL(_ context.Context, id string, lastURL string) error {
	for index := range s.rows {
		if s.rows[index].ID == id {
			s.rows[index].LastURL = lastURL
			return nil
		}
	}
	return nil
}

func (s *flowAutopostStore) ActiveIntegrations(_ context.Context, orgID string) ([]posts.Integration, error) {
	if orgID == "org_1" {
		return []posts.Integration{{ID: "integration_1", OrganizationID: "org_1", ProviderIdentifier: "mock", Name: "Mock Channel"}}, nil
	}
	return nil, nil
}

type flowApprovedAppsStore struct {
	rows []approvedapps.Authorization
}

func (s *flowApprovedAppsStore) List(_ context.Context, userID string) ([]approvedapps.Authorization, error) {
	var rows []approvedapps.Authorization
	for _, row := range s.rows {
		if row.UserID == userID && row.RevokedAt == nil {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *flowApprovedAppsStore) Revoke(_ context.Context, userID string, id string) error {
	revokedAt := time.Date(2026, 6, 17, 11, 0, 0, 0, time.UTC)
	for index := range s.rows {
		if s.rows[index].UserID == userID && s.rows[index].ID == id {
			s.rows[index].RevokedAt = &revokedAt
		}
	}
	return nil
}

func flowApprovedApp() approvedapps.Authorization {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	token := "token"
	description := "Description"
	pictureID := "media_approved"
	return approvedapps.Authorization{
		ID:             "approved_1",
		OAuthAppID:     "oauth_app_1",
		UserID:         "user_1",
		OrganizationID: "org_1",
		AccessToken:    &token,
		CreatedAt:      now,
		UpdatedAt:      now,
		OAuthApp: approvedapps.OAuthApp{
			ID:             "oauth_app_1",
			OrganizationID: "org_1",
			Name:           "Client App",
			Description:    &description,
			PictureID:      &pictureID,
			RedirectURL:    "https://client.local/callback",
			ClientID:       "client-id",
			ClientSecret:   "client-secret",
			CreatedAt:      now,
			UpdatedAt:      now,
			Picture:        &approvedapps.Picture{ID: pictureID, Path: "https://cdn.local/client.png"},
		},
	}
}

type flowOAuthAppStore struct {
	app     *oauthapps.App
	auth    *oauthapps.Authorization
	revoked bool
}

func (s *flowOAuthAppStore) GetByOrgID(_ context.Context, orgID string) (*oauthapps.App, error) {
	if s.app == nil || s.app.OrganizationID != orgID || s.app.DeletedAt != nil {
		return nil, nil
	}
	copy := *s.app
	return &copy, nil
}

func (s *flowOAuthAppStore) GetByClientID(_ context.Context, clientID string) (*oauthapps.App, error) {
	if s.app == nil || s.app.ClientID != clientID || s.app.DeletedAt != nil {
		return nil, nil
	}
	copy := *s.app
	return &copy, nil
}

func (s *flowOAuthAppStore) Create(_ context.Context, orgID string, req oauthapps.CreateRecord) (oauthapps.App, error) {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	row := oauthapps.App{
		ID:                    req.ID,
		OrganizationID:        orgID,
		Name:                  req.Name,
		Description:           req.Description,
		PictureID:             req.PictureID,
		RedirectURL:           req.RedirectURL,
		ClientID:              req.ClientID,
		EncryptedClientSecret: req.EncryptedClientSecret,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	s.app = &row
	return row, nil
}

func (s *flowOAuthAppStore) Update(_ context.Context, orgID string, req oauthapps.UpdateRecord) (*oauthapps.App, error) {
	if s.app == nil || s.app.OrganizationID != orgID || s.app.DeletedAt != nil {
		return nil, nil
	}
	if req.Name != nil {
		s.app.Name = *req.Name
	}
	if req.HasDescription {
		s.app.Description = req.Description
	}
	if req.HasPictureID {
		s.app.PictureID = req.PictureID
	}
	if req.RedirectURL != nil {
		s.app.RedirectURL = *req.RedirectURL
	}
	s.app.UpdatedAt = time.Date(2026, 6, 17, 10, 1, 0, 0, time.UTC)
	copy := *s.app
	return &copy, nil
}

func (s *flowOAuthAppStore) Delete(_ context.Context, orgID string) error {
	if s.app != nil && s.app.OrganizationID == orgID {
		deletedAt := time.Date(2026, 6, 17, 10, 2, 0, 0, time.UTC)
		s.app.DeletedAt = &deletedAt
		s.app.UpdatedAt = deletedAt
	}
	return nil
}

func (s *flowOAuthAppStore) RotateSecret(_ context.Context, orgID string, encryptedSecret string) error {
	if s.app != nil && s.app.OrganizationID == orgID && s.app.DeletedAt == nil {
		s.app.EncryptedClientSecret = encryptedSecret
		s.app.UpdatedAt = time.Date(2026, 6, 17, 10, 1, 0, 0, time.UTC)
	}
	return nil
}

func (s *flowOAuthAppStore) RevokeAllForApp(_ context.Context, appID string) error {
	if s.app != nil && s.app.ID == appID {
		s.revoked = true
		if s.auth != nil && s.auth.OAuthAppID == appID {
			revokedAt := time.Date(2026, 6, 17, 10, 3, 0, 0, time.UTC)
			s.auth.RevokedAt = &revokedAt
		}
	}
	return nil
}

func (s *flowOAuthAppStore) CreateAuthorization(_ context.Context, req oauthapps.AuthorizationRecord) error {
	code := req.EncryptedCode
	s.auth = &oauthapps.Authorization{
		ID:                req.ID,
		OAuthAppID:        req.OAuthAppID,
		UserID:            req.UserID,
		OrganizationID:    req.OrganizationID,
		AuthorizationCode: &code,
		CodeExpiresAt:     &req.CodeExpiresAt,
		CreatedAt:         time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
		UpdatedAt:         time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
	}
	return nil
}

func (s *flowOAuthAppStore) FindByCode(_ context.Context, encryptedCode string) (*oauthapps.Authorization, error) {
	if s.auth == nil || s.auth.AuthorizationCode == nil || *s.auth.AuthorizationCode != encryptedCode || s.auth.RevokedAt != nil {
		return nil, nil
	}
	copy := *s.auth
	return &copy, nil
}

func (s *flowOAuthAppStore) ExchangeCodeForToken(_ context.Context, authorizationID string, encryptedToken string) (oauthapps.TokenExchangeRecord, error) {
	if s.auth != nil && s.auth.ID == authorizationID {
		s.auth.AccessToken = &encryptedToken
		s.auth.AuthorizationCode = nil
		s.auth.CodeExpiresAt = nil
		s.auth.UpdatedAt = time.Date(2026, 6, 17, 10, 4, 0, 0, time.UTC)
		return oauthapps.TokenExchangeRecord{OrganizationID: s.auth.OrganizationID}, nil
	}
	return oauthapps.TokenExchangeRecord{}, nil
}

type flowCommentStore struct {
	comments []comments.Comment
}

func (s *flowCommentStore) CommentsByPost(_ context.Context, postID string) ([]comments.Comment, error) {
	var rows []comments.Comment
	for _, comment := range s.comments {
		if comment.PostID == postID {
			rows = append(rows, comment)
		}
	}
	return rows, nil
}

func (s *flowCommentStore) CreateComment(_ context.Context, req comments.CreateComment) (comments.Comment, error) {
	comment := comments.Comment{
		ID:             "comment_1",
		Content:        req.Content,
		OrganizationID: req.OrganizationID,
		PostID:         req.PostID,
		UserID:         req.UserID,
		CreatedAt:      time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
		UpdatedAt:      time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
	}
	s.comments = append(s.comments, comment)
	return comment, nil
}

type flowSignatureStore struct {
	signatures []signatures.Signature
}

func (s *flowSignatureStore) List(_ context.Context, orgID string) ([]signatures.Signature, error) {
	var rows []signatures.Signature
	for _, row := range s.signatures {
		if row.OrganizationID == orgID && row.DeletedAt == nil {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *flowSignatureStore) Default(_ context.Context, orgID string) (*signatures.Signature, error) {
	for _, row := range s.signatures {
		if row.OrganizationID == orgID && row.AutoAdd && row.DeletedAt == nil {
			copy := row
			return &copy, nil
		}
	}
	return nil, nil
}

func (s *flowSignatureStore) CreateOrUpdate(_ context.Context, orgID string, req signatures.SaveRequest) (signatures.MutationResult, error) {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	for index := range s.signatures {
		if s.signatures[index].OrganizationID == orgID && s.signatures[index].ID == req.ID {
			s.signatures[index].Content = req.Content
			s.signatures[index].AutoAdd = req.AutoAdd
			s.signatures[index].UpdatedAt = now
			if req.AutoAdd {
				s.disableOtherAutoAdd(orgID, s.signatures[index].ID)
			}
			return signatures.MutationResult{ID: s.signatures[index].ID}, nil
		}
	}

	row := signatures.Signature{
		ID:             req.CreateID,
		OrganizationID: orgID,
		Content:        req.Content,
		AutoAdd:        req.AutoAdd,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	s.signatures = append(s.signatures, row)
	if req.AutoAdd {
		s.disableOtherAutoAdd(orgID, row.ID)
	}
	return signatures.MutationResult{ID: row.ID}, nil
}

func (s *flowSignatureStore) Delete(_ context.Context, orgID string, id string) (signatures.Signature, error) {
	deletedAt := time.Date(2026, 6, 17, 10, 2, 0, 0, time.UTC)
	for index := range s.signatures {
		if s.signatures[index].OrganizationID == orgID && s.signatures[index].ID == id {
			s.signatures[index].DeletedAt = &deletedAt
			s.signatures[index].UpdatedAt = deletedAt
			return s.signatures[index], nil
		}
	}
	return signatures.Signature{}, nil
}

func (s *flowSignatureStore) disableOtherAutoAdd(orgID string, id string) {
	for index := range s.signatures {
		if s.signatures[index].OrganizationID == orgID && s.signatures[index].ID != id {
			s.signatures[index].AutoAdd = false
		}
	}
}

type flowSetStore struct {
	sets []sets.Set
}

func (s *flowSetStore) List(_ context.Context, orgID string) ([]sets.Set, error) {
	var rows []sets.Set
	for _, row := range s.sets {
		if row.OrganizationID == orgID {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *flowSetStore) Create(_ context.Context, orgID string, req sets.SaveRequest) (sets.MutationResult, error) {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	for index := range s.sets {
		if s.sets[index].OrganizationID == orgID && s.sets[index].ID == req.ID {
			s.sets[index].Name = req.Name
			s.sets[index].Content = req.Content
			s.sets[index].UpdatedAt = now
			return sets.MutationResult{ID: s.sets[index].ID}, nil
		}
	}

	row := sets.Set{
		ID:             req.CreateID,
		OrganizationID: orgID,
		Name:           req.Name,
		Content:        req.Content,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	s.sets = append(s.sets, row)
	return sets.MutationResult{ID: row.ID}, nil
}

func (s *flowSetStore) Delete(_ context.Context, orgID string, id string) (sets.Set, error) {
	for index, row := range s.sets {
		if row.OrganizationID == orgID && row.ID == id {
			s.sets = append(s.sets[:index], s.sets[index+1:]...)
			return row, nil
		}
	}
	return sets.Set{}, nil
}

type flowWebhookStore struct {
	webhooks []webhooks.Webhook
}

func (s *flowWebhookStore) List(_ context.Context, orgID string) ([]webhooks.Webhook, error) {
	var rows []webhooks.Webhook
	for _, row := range s.webhooks {
		if row.OrganizationID == orgID && row.DeletedAt == nil {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *flowWebhookStore) Create(_ context.Context, orgID string, req webhooks.SaveRequest) (webhooks.MutationResult, error) {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	for index := range s.webhooks {
		if s.webhooks[index].OrganizationID == orgID && s.webhooks[index].ID == req.ID {
			s.webhooks[index].Name = req.Name
			s.webhooks[index].URL = req.URL
			s.webhooks[index].UpdatedAt = now
			s.webhooks[index].Integrations = flowWebhookIntegrations(req.Integrations)
			return webhooks.MutationResult{ID: s.webhooks[index].ID}, nil
		}
	}
	row := webhooks.Webhook{
		ID:             req.CreateID,
		Name:           req.Name,
		OrganizationID: orgID,
		URL:            req.URL,
		CreatedAt:      now,
		UpdatedAt:      now,
		Integrations:   flowWebhookIntegrations(req.Integrations),
	}
	s.webhooks = append(s.webhooks, row)
	return webhooks.MutationResult{ID: row.ID}, nil
}

func (s *flowWebhookStore) Delete(_ context.Context, orgID string, id string) (webhooks.Webhook, error) {
	deletedAt := time.Date(2026, 6, 17, 10, 2, 0, 0, time.UTC)
	for index := range s.webhooks {
		if s.webhooks[index].OrganizationID == orgID && s.webhooks[index].ID == id {
			s.webhooks[index].DeletedAt = &deletedAt
			s.webhooks[index].UpdatedAt = deletedAt
			return s.webhooks[index], nil
		}
	}
	return webhooks.Webhook{}, nil
}

func flowWebhookIntegrations(inputs []webhooks.IntegrationRequest) []webhooks.WebhookIntegration {
	rows := make([]webhooks.WebhookIntegration, 0, len(inputs))
	for _, input := range inputs {
		rows = append(rows, webhooks.WebhookIntegration{
			Integration: webhooks.Integration{
				ID:   input.ID,
				Name: "Mock Channel",
			},
		})
	}
	return rows
}

type flowSettingsStore struct {
	shortlink string
}

func (s *flowSettingsStore) Shortlink(_ context.Context, _ string) (settings.ShortlinkResponse, error) {
	return settings.ShortlinkResponse{Shortlink: s.shortlink}, nil
}

func (s *flowSettingsStore) UpdateShortlink(_ context.Context, orgID string, shortlink string) (settings.Organization, error) {
	s.shortlink = shortlink
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	return settings.Organization{
		ID:         orgID,
		Name:       "Acme",
		CreatedAt:  now,
		UpdatedAt:  now,
		AllowTrial: true,
		Shortlink:  shortlink,
	}, nil
}

type flowTeamStore struct {
	members []teams.Member
}

func (s *flowTeamStore) List(_ context.Context, _ string) (teams.TeamResponse, error) {
	return teams.TeamResponse{Users: append([]teams.Member{}, s.members...)}, nil
}

func (s *flowTeamStore) Membership(_ context.Context, orgID string, userID string) (*teams.UserOrganization, error) {
	for _, member := range s.members {
		if member.User.ID == userID {
			now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
			return &teams.UserOrganization{
				ID:             "membership_" + userID,
				UserID:         userID,
				OrganizationID: orgID,
				Role:           member.Role,
				CreatedAt:      now,
				UpdatedAt:      now,
			}, nil
		}
	}
	return nil, nil
}

func (s *flowTeamStore) DeleteMember(ctx context.Context, orgID string, userID string) (teams.UserOrganization, error) {
	membership, _ := s.Membership(ctx, orgID, userID)
	if membership == nil {
		return teams.UserOrganization{}, nil
	}
	for index, member := range s.members {
		if member.User.ID == userID {
			s.members = append(s.members[:index], s.members[index+1:]...)
			return *membership, nil
		}
	}
	return teams.UserOrganization{}, nil
}

type flowThirdPartyStore struct {
	rows []thirdparty.Integration
}

func (s *flowThirdPartyStore) ListSaved(_ context.Context, orgID string) ([]thirdparty.SavedIntegration, error) {
	var result []thirdparty.SavedIntegration
	for _, row := range s.rows {
		if row.OrganizationID == orgID && row.DeletedAt == nil {
			result = append(result, thirdparty.SavedIntegration{ID: row.ID, Name: row.Name, Identifier: row.Identifier})
		}
	}
	return result, nil
}

func (s *flowThirdPartyStore) GetByID(_ context.Context, orgID string, id string) (*thirdparty.Integration, error) {
	for index := range s.rows {
		if s.rows[index].OrganizationID == orgID && s.rows[index].ID == id && s.rows[index].DeletedAt == nil {
			return &s.rows[index], nil
		}
	}
	return nil, nil
}

func (s *flowThirdPartyStore) Save(_ context.Context, orgID string, req thirdparty.SaveRecord) (thirdparty.Integration, error) {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	id := "third_" + req.InternalID
	row := thirdparty.Integration{
		ID:             id,
		OrganizationID: orgID,
		Identifier:     req.Identifier,
		Name:           req.Name,
		InternalID:     req.InternalID,
		APIKey:         req.APIKey,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	for index := range s.rows {
		if s.rows[index].OrganizationID == orgID && s.rows[index].InternalID == req.InternalID {
			row.ID = s.rows[index].ID
			row.CreatedAt = s.rows[index].CreatedAt
			s.rows[index] = row
			return row, nil
		}
	}
	s.rows = append(s.rows, row)
	return row, nil
}

func (s *flowThirdPartyStore) Delete(_ context.Context, orgID string, id string) (thirdparty.Integration, error) {
	deletedAt := time.Date(2026, 6, 17, 11, 0, 0, 0, time.UTC)
	for index := range s.rows {
		if s.rows[index].OrganizationID == orgID && s.rows[index].ID == id {
			s.rows[index].DeletedAt = &deletedAt
			return s.rows[index], nil
		}
	}
	return thirdparty.Integration{}, nil
}

type flowAccountStore struct {
	activatedUserID       string
	updatedPasswordUserID string
	updatedPasswordHash   string
}

func (s *flowAccountStore) OrganizationCount(_ context.Context) (int, error) {
	return 1, nil
}

func (s *flowAccountStore) FindLocalUserByEmail(_ context.Context, email string) (*account.User, error) {
	if email != "inactive@example.com" {
		return nil, nil
	}
	return &account.User{
		ID:           "user_inactive",
		Email:        "inactive@example.com",
		ProviderName: account.ProviderLocal,
		Activated:    false,
	}, nil
}

func (s *flowAccountStore) FindProviderUserByProviderID(_ context.Context, _ string, _ string) (*account.User, error) {
	return nil, nil
}

func (s *flowAccountStore) ActivateUser(_ context.Context, id string) error {
	s.activatedUserID = id
	return nil
}

func (s *flowAccountStore) UpdateLocalUserPassword(_ context.Context, id string, password string) (bool, error) {
	hash, err := authcompat.HashPassword(password)
	if err != nil {
		return false, err
	}
	s.updatedPasswordUserID = id
	s.updatedPasswordHash = hash
	return true, nil
}

func (s *flowAccountStore) CreateLocalOrganizationAndUser(_ context.Context, create account.CreateLocalOrgUser) (account.CreatedOrgUser, error) {
	return account.CreatedOrgUser{
		OrganizationID: "org_created",
		User: account.User{
			ID:           "user_created",
			Email:        create.Email,
			ProviderName: account.ProviderLocal,
			Activated:    create.Activated,
		},
	}, nil
}

func (s *flowAccountStore) CreateProviderOrganizationAndUser(_ context.Context, create account.CreateProviderOrgUser) (account.CreatedOrgUser, error) {
	return account.CreatedOrgUser{
		OrganizationID: "org_created",
		User: account.User{
			ID:           "user_created",
			Email:        create.Email,
			ProviderName: create.Provider,
			ProviderID:   create.ProviderID,
			Activated:    true,
		},
	}, nil
}

func (s *flowAccountStore) UserByID(_ context.Context, id string) (*account.User, error) {
	if id != "user_1" {
		return nil, nil
	}
	return &account.User{
		ID:           "user_1",
		Email:        "user@example.com",
		ProviderName: account.ProviderLocal,
		Activated:    true,
		Name:         "Ada",
		IsSuperAdmin: true,
	}, nil
}

func (s *flowAccountStore) OrganizationsByUserID(_ context.Context, userID string) ([]account.Organization, error) {
	if userID != "user_1" {
		return nil, nil
	}
	return []account.Organization{
		{
			ID:         "org_1",
			Name:       "Acme",
			APIKey:     "api-key",
			AllowTrial: true,
			Users:      []account.OrganizationUser{{Role: "ADMIN", UserID: "user_1"}},
			Subscription: &account.Subscription{
				SubscriptionTier: "PRO",
				TotalChannels:    30,
			},
		},
	}, nil
}

func (s *flowAccountStore) UpdateOrganizationAPIKey(_ context.Context, _ string) (string, error) {
	return "api-key", nil
}

func (s *flowAccountStore) OrganizationByAPIKey(_ context.Context, apiKey string) (*account.Organization, error) {
	if apiKey != "api-key" {
		return nil, nil
	}
	return &account.Organization{
		ID:         "org_1",
		Name:       "Acme",
		APIKey:     "api-key",
		AllowTrial: true,
		Users:      []account.OrganizationUser{{Role: "SUPERADMIN"}},
		Subscription: &account.Subscription{
			SubscriptionTier: "PRO",
			TotalChannels:    30,
		},
	}, nil
}

func (s *flowAccountStore) OrganizationByOAuthToken(_ context.Context, token string) (*account.Organization, error) {
	if token != "pos-flow-token" {
		return nil, nil
	}
	return &account.Organization{
		ID:         "org_1",
		Name:       "Acme",
		APIKey:     "api-key",
		AllowTrial: true,
		Users:      []account.OrganizationUser{{Role: "SUPERADMIN"}},
		Subscription: &account.Subscription{
			SubscriptionTier: "PRO",
			TotalChannels:    30,
		},
	}, nil
}

type flowAdminStore struct{}

func (s *flowAdminStore) ListErrors(_ context.Context, params admin.ListErrorsParams) (admin.ErrorsResponse, error) {
	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	name := "Ada"
	row := admin.ErrorRow{
		ID:             "err_1",
		Message:        `{"message":"Unknown Error"}`,
		Platform:       "mock",
		OrganizationID: "org_1",
		PostID:         "post_1",
		Body:           `{"debug":true}`,
		CreatedAt:      now,
		UpdatedAt:      now,
		Organization: admin.ErrorOrganization{
			ID:   "org_1",
			Name: "Acme",
			Users: []admin.ErrorOrganizationUser{{
				User: admin.ErrorUser{ID: "user_1", Email: "user@example.com", Name: &name},
			}},
		},
		Post: admin.ErrorPost{ID: "post_1", Content: "Hello"},
	}
	return admin.ErrorsResponse{
		Items:   []admin.ErrorRow{row},
		Total:   1,
		Page:    params.Page,
		Limit:   params.Limit,
		HasMore: false,
	}, nil
}

func (s *flowAdminStore) ListPlatforms(_ context.Context) ([]string, error) {
	return []string{"mock"}, nil
}

func (s *flowAdminStore) Stats(_ context.Context, params admin.StatsParams) (admin.StatsResponse, error) {
	return admin.StatsResponse{
		From:      params.From.UTC().Format("2006-01-02T15:04:05.000Z"),
		To:        params.To.UTC().Format("2006-01-02T15:04:05.000Z"),
		Errors:    admin.StatsBlock{Total: 1, PerSocial: []admin.PerSocial{{Provider: "mock", Count: 1}}},
		Posts:     admin.StatsBlock{Total: 1, PerSocial: []admin.PerSocial{{Provider: "mock", Count: 1}}},
		Connected: admin.StatsBlock{Total: 1, PerSocial: []admin.PerSocial{{Provider: "mock", Count: 1}}},
	}, nil
}

type flowIntegrationStore struct {
	integrations []integration.Integration
	customers    []integration.Customer
	plugs        []integration.Plug
}

func (s *flowIntegrationStore) UpsertIntegration(_ context.Context, req integration.UpsertIntegration) (integration.Integration, error) {
	created := integration.Integration(req)
	if created.ID == "" {
		created.ID = "integration_1"
	}
	for index, existing := range s.integrations {
		if existing.OrganizationID == created.OrganizationID && existing.InternalID == created.InternalID {
			s.integrations[index] = created
			return created, nil
		}
	}
	s.integrations = append(s.integrations, created)
	return created, nil
}

func (s *flowIntegrationStore) ListByOrganization(_ context.Context, orgID string) ([]integration.Integration, error) {
	var rows []integration.Integration
	for _, row := range s.integrations {
		if row.OrganizationID == orgID {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *flowIntegrationStore) IntegrationByID(_ context.Context, orgID string, id string) (*integration.Integration, error) {
	for index := range s.integrations {
		if s.integrations[index].OrganizationID == orgID && s.integrations[index].ID == id {
			return &s.integrations[index], nil
		}
	}
	return nil, nil
}

func (s *flowIntegrationStore) IntegrationForOrder(_ context.Context, id string, _ string, _ string, orgID string) (*integration.OrderIntegration, error) {
	for _, row := range s.integrations {
		if row.OrganizationID == orgID && row.ID == id {
			return &integration.OrderIntegration{
				ID:                 row.ID,
				Name:               row.Name,
				Picture:            row.Picture,
				InBetweenSteps:     row.InBetweenSteps,
				ProviderIdentifier: row.ProviderIdentifier,
			}, nil
		}
	}
	return nil, nil
}

func (s *flowIntegrationStore) ProviderIdentifier(_ context.Context, orgID string, id string) (string, error) {
	for _, row := range s.integrations {
		if row.OrganizationID == orgID && row.ID == id {
			return row.ProviderIdentifier, nil
		}
	}
	return "", nil
}

func (s *flowIntegrationStore) Mentions(_ context.Context, platform string, query string) ([]integration.Mention, error) {
	if platform != integration.ProviderMock || query != "ada" {
		return []integration.Mention{}, nil
	}
	return []integration.Mention{{Name: "Ada Lovelace", Username: "ada", Image: "/ada.png"}}, nil
}

func (s *flowIntegrationStore) UpdateProviderSettings(_ context.Context, orgID string, id string, settings string) error {
	for index := range s.integrations {
		if s.integrations[index].OrganizationID == orgID && s.integrations[index].ID == id {
			s.integrations[index].AdditionalSettings = settings
			return nil
		}
	}
	return nil
}

func (s *flowIntegrationStore) UpdateNameAndURL(_ context.Context, orgID string, id string, req integration.NameAndURLRequest) (integration.UpdateResult, error) {
	for index := range s.integrations {
		if s.integrations[index].OrganizationID == orgID && s.integrations[index].ID == id {
			if req.Name != "" {
				s.integrations[index].Name = req.Name
			}
			if req.Picture != "" {
				s.integrations[index].Picture = req.Picture
			}
			return integration.UpdateResult{ID: id}, nil
		}
	}
	return integration.UpdateResult{}, nil
}

func (s *flowIntegrationStore) SetPostingTimes(_ context.Context, orgID string, id string, times []integration.PostingTime) (integration.UpdateResult, error) {
	payload, _ := json.Marshal(times)
	for index := range s.integrations {
		if s.integrations[index].OrganizationID == orgID && s.integrations[index].ID == id {
			s.integrations[index].PostingTimes = string(payload)
			return integration.UpdateResult{ID: id}, nil
		}
	}
	return integration.UpdateResult{}, nil
}

func (s *flowIntegrationStore) SetDisabled(_ context.Context, orgID string, id string, disabled bool) error {
	for index := range s.integrations {
		if s.integrations[index].OrganizationID == orgID && s.integrations[index].ID == id {
			s.integrations[index].Disabled = disabled
			return nil
		}
	}
	return nil
}

func (s *flowIntegrationStore) DeleteChannel(_ context.Context, orgID string, id string) error {
	remaining := s.integrations[:0]
	for _, row := range s.integrations {
		if row.OrganizationID == orgID && row.ID == id {
			continue
		}
		remaining = append(remaining, row)
	}
	s.integrations = remaining
	return nil
}

func (s *flowIntegrationStore) PlugsByIntegration(_ context.Context, orgID string, integrationID string) ([]integration.Plug, error) {
	var rows []integration.Plug
	for _, row := range s.plugs {
		if row.OrganizationID == orgID && row.IntegrationID == integrationID {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *flowIntegrationStore) CreateOrUpdatePlug(_ context.Context, orgID string, integrationID string, req integration.PlugRequest) (integration.PlugMutationResult, error) {
	payload, _ := json.Marshal(req.Fields)
	for index := range s.plugs {
		if s.plugs[index].IntegrationID == integrationID && s.plugs[index].PlugFunction == req.Function {
			s.plugs[index].Data = string(payload)
			return integration.PlugMutationResult{Activated: s.plugs[index].Activated}, nil
		}
	}
	row := integration.Plug{
		ID:             "plug_1",
		OrganizationID: orgID,
		PlugFunction:   req.Function,
		Data:           string(payload),
		IntegrationID:  integrationID,
		Activated:      true,
	}
	s.plugs = append(s.plugs, row)
	return integration.PlugMutationResult{Activated: row.Activated}, nil
}

func (s *flowIntegrationStore) SetPlugActivated(_ context.Context, orgID string, plugID string, active bool) (integration.PlugActivationResult, error) {
	for index := range s.plugs {
		if s.plugs[index].OrganizationID == orgID && s.plugs[index].ID == plugID {
			s.plugs[index].Activated = active
			return integration.PlugActivationResult{ID: plugID}, nil
		}
	}
	return integration.PlugActivationResult{}, nil
}

func (s *flowIntegrationStore) Customers(_ context.Context, orgID string) ([]integration.Customer, error) {
	var rows []integration.Customer
	for _, row := range s.customers {
		if row.OrgID == orgID {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *flowIntegrationStore) UpdateIntegrationGroup(_ context.Context, orgID string, id string, group string) (integration.UpdateResult, error) {
	for index := range s.integrations {
		if s.integrations[index].OrganizationID == orgID && s.integrations[index].ID == id {
			if group == "" {
				s.integrations[index].Customer = nil
				return integration.UpdateResult{ID: id}, nil
			}
			for _, customer := range s.customers {
				if customer.ID == group && customer.OrgID == orgID {
					s.integrations[index].Customer = &customer
					return integration.UpdateResult{ID: id}, nil
				}
			}
		}
	}
	return integration.UpdateResult{}, nil
}

func (s *flowIntegrationStore) UpdateCustomerName(_ context.Context, orgID string, id string, name string) (integration.UpdateResult, error) {
	if name == "" {
		return s.UpdateIntegrationGroup(context.Background(), orgID, id, "")
	}
	for _, customer := range s.customers {
		if customer.OrgID == orgID && customer.Name == name {
			return s.UpdateIntegrationGroup(context.Background(), orgID, id, customer.ID)
		}
	}
	customer := integration.Customer{ID: "customer_1", Name: name, OrgID: orgID}
	s.customers = append(s.customers, customer)
	return s.UpdateIntegrationGroup(context.Background(), orgID, id, customer.ID)
}

type flowAnalyticsStore struct {
	integrations *flowIntegrationStore
	posts        *flowPostStore
}

func (s *flowAnalyticsStore) Integration(_ context.Context, orgID string, integrationID string) (*analytics.Integration, error) {
	for _, row := range s.integrations.integrations {
		if row.OrganizationID == orgID && row.ID == integrationID {
			return &analytics.Integration{
				ID:                 row.ID,
				InternalID:         row.InternalID,
				OrganizationID:     row.OrganizationID,
				ProviderIdentifier: row.ProviderIdentifier,
				Type:               row.Type,
				Token:              row.Token,
			}, nil
		}
	}
	return nil, nil
}

func (s *flowAnalyticsStore) Post(_ context.Context, orgID string, postID string) (*analytics.Post, error) {
	for _, row := range s.posts.posts {
		if row.ID == postID && row.Integration.OrganizationID == orgID {
			return &analytics.Post{
				ID:        row.ID,
				ReleaseID: row.ReleaseID,
				Integration: analytics.Integration{
					ID:                 row.Integration.ID,
					OrganizationID:     row.Integration.OrganizationID,
					ProviderIdentifier: row.Integration.ProviderIdentifier,
					Type:               row.Integration.Type,
				},
			}, nil
		}
	}
	return nil, nil
}

type flowAnnouncementStore struct {
	rows []announcements.Announcement
}

func (s *flowAnnouncementStore) List(_ context.Context) ([]announcements.Announcement, error) {
	return append([]announcements.Announcement{}, s.rows...), nil
}

func (s *flowAnnouncementStore) Create(_ context.Context, req announcements.CreateRecord) (announcements.Announcement, error) {
	row := announcements.Announcement{
		ID:          req.ID,
		Title:       req.Title,
		Description: req.Description,
		Color:       req.Color,
		CreatedAt:   time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
	}
	s.rows = append([]announcements.Announcement{row}, s.rows...)
	return row, nil
}

func (s *flowAnnouncementStore) Delete(_ context.Context, id string) (announcements.Announcement, error) {
	for index, row := range s.rows {
		if row.ID == id {
			s.rows = append(s.rows[:index], s.rows[index+1:]...)
			return row, nil
		}
	}
	return announcements.Announcement{}, nil
}

type flowPostStore struct {
	integrations *flowIntegrationStore
	posts        []posts.PostRow
	tags         []posts.Tag
}

func (s *flowPostStore) IntegrationByID(_ context.Context, orgID string, integrationID string) (*posts.Integration, error) {
	for _, row := range s.integrations.integrations {
		if row.OrganizationID == orgID && row.ID == integrationID {
			return &posts.Integration{
				ID:                 row.ID,
				OrganizationID:     row.OrganizationID,
				ProviderIdentifier: row.ProviderIdentifier,
				Name:               row.Name,
				Picture:            row.Picture,
				Profile:            row.Profile,
			}, nil
		}
	}
	return nil, nil
}

func (s *flowPostStore) ActiveIntegrations(_ context.Context, orgID string) ([]posts.Integration, error) {
	var rows []posts.Integration
	for _, row := range s.integrations.integrations {
		if row.OrganizationID == orgID && !row.Disabled && row.ProviderIdentifier != "reddit" {
			rows = append(rows, posts.Integration{
				ID:                 row.ID,
				OrganizationID:     row.OrganizationID,
				ProviderIdentifier: row.ProviderIdentifier,
				Name:               row.Name,
				Picture:            row.Picture,
				Profile:            row.Profile,
				Type:               row.Type,
			})
		}
	}
	return rows, nil
}

func (s *flowPostStore) UpsertPost(_ context.Context, req posts.UpsertPost) (posts.PostRow, error) {
	integrationRow, _ := s.IntegrationByID(context.Background(), req.OrganizationID, req.IntegrationID)
	row := posts.PostRow{
		ID:             req.ID,
		Content:        req.Content,
		PublishDate:    req.PublishDate,
		State:          req.State,
		Group:          req.Group,
		Delay:          req.Delay,
		CreationMethod: req.CreationMethod,
		IntegrationID:  req.IntegrationID,
		ParentPostID:   req.ParentPostID,
		Image:          req.Image,
		Settings:       req.Settings,
		Integration:    *integrationRow,
		Tags:           []any{},
	}
	s.posts = append(s.posts, row)
	return row, nil
}

func (s *flowPostStore) CalendarPosts(_ context.Context, _ string, _ posts.CalendarQuery) ([]posts.PostRow, error) {
	return s.posts, nil
}

func (s *flowPostStore) ListPosts(_ context.Context, _ string, query posts.ListQuery) (posts.ListResult, error) {
	limit := query.Limit
	if limit == 0 {
		limit = 20
	}
	return posts.ListResult{
		Posts:   s.posts,
		Total:   len(s.posts),
		Page:    query.Page,
		Limit:   limit,
		HasMore: false,
	}, nil
}

func (s *flowPostStore) OldPosts(_ context.Context, orgID string, _ string) ([]posts.PostRow, error) {
	var rows []posts.PostRow
	for _, row := range s.posts {
		if row.Integration.OrganizationID == orgID && row.ParentPostID == "" {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *flowPostStore) PostsByGroup(_ context.Context, orgID string, group string) ([]posts.PostRow, error) {
	var rows []posts.PostRow
	for _, row := range s.posts {
		if row.Group == group && row.Integration.OrganizationID == orgID {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *flowPostStore) PostThreadByID(_ context.Context, orgID string, postID string) ([]posts.PostRow, error) {
	byParent := map[string][]posts.PostRow{}
	for _, row := range s.posts {
		if row.Integration.OrganizationID != orgID {
			continue
		}
		byParent[row.ParentPostID] = append(byParent[row.ParentPostID], row)
	}
	var thread []posts.PostRow
	var walk func(string)
	walk = func(id string) {
		for _, row := range s.posts {
			if row.ID == id && row.Integration.OrganizationID == orgID {
				thread = append(thread, row)
				break
			}
		}
		for _, child := range byParent[id] {
			walk(child.ID)
		}
	}
	walk(postID)
	return thread, nil
}

func (s *flowPostStore) PublicPostThreadByID(_ context.Context, postID string) ([]posts.PostRow, error) {
	var thread []posts.PostRow
	var walk func(string)
	walk = func(id string) {
		for _, row := range s.posts {
			if row.ID == id {
				thread = append(thread, row)
				break
			}
		}
		for _, row := range s.posts {
			if row.ParentPostID == id {
				walk(row.ID)
			}
		}
	}
	walk(postID)
	return thread, nil
}

func (s *flowPostStore) ErrorsByPostIDs(_ context.Context, _ []string) ([]posts.PostError, error) {
	return []posts.PostError{}, nil
}

func (s *flowPostStore) DeletePostGroup(_ context.Context, orgID string, group string) (*posts.DeletedPost, error) {
	var deleted *posts.DeletedPost
	remaining := s.posts[:0]
	for _, row := range s.posts {
		if row.Group == group && row.Integration.OrganizationID == orgID {
			if row.ParentPostID == "" && deleted == nil {
				deleted = &posts.DeletedPost{ID: row.ID}
			}
			continue
		}
		remaining = append(remaining, row)
	}
	s.posts = remaining
	return deleted, nil
}

func (s *flowPostStore) ChangePostDate(_ context.Context, orgID string, postID string, date time.Time, action string) (posts.PostRow, error) {
	for index := range s.posts {
		if s.posts[index].ID != postID || s.posts[index].Integration.OrganizationID != orgID {
			continue
		}
		s.posts[index].PublishDate = date
		if action == "schedule" {
			if s.posts[index].State != posts.StateDraft {
				s.posts[index].State = posts.StateQueue
			}
			s.posts[index].ReleaseID = nil
			s.posts[index].ReleaseURL = nil
		}
		return s.posts[index], nil
	}
	return posts.PostRow{}, nil
}

func (s *flowPostStore) UpdateReleaseID(_ context.Context, orgID string, postID string, releaseID string) (posts.PostRow, error) {
	for index := range s.posts {
		if s.posts[index].ID != postID || s.posts[index].Integration.OrganizationID != orgID {
			continue
		}
		s.posts[index].ReleaseID = &releaseID
		return s.posts[index], nil
	}
	return posts.PostRow{}, nil
}

func (s *flowPostStore) ChangePostStatus(_ context.Context, orgID string, postID string, state string) (posts.PostRow, error) {
	for index := range s.posts {
		if s.posts[index].ID != postID || s.posts[index].Integration.OrganizationID != orgID {
			continue
		}
		s.posts[index].State = state
		return s.posts[index], nil
	}
	return posts.PostRow{}, nil
}

func (s *flowPostStore) Tags(_ context.Context, orgID string) ([]posts.Tag, error) {
	var rows []posts.Tag
	for _, tag := range s.tags {
		if tag.OrgID == orgID && tag.DeletedAt == nil {
			rows = append(rows, tag)
		}
	}
	return rows, nil
}

func (s *flowPostStore) CreateTag(_ context.Context, orgID string, req posts.TagRequest) (posts.Tag, error) {
	tag := posts.Tag{
		ID:        "tag_1",
		Name:      req.Name,
		Color:     req.Color,
		OrgID:     orgID,
		CreatedAt: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC),
	}
	s.tags = append(s.tags, tag)
	return tag, nil
}

func (s *flowPostStore) EditTag(_ context.Context, orgID string, id string, req posts.TagRequest) (posts.Tag, error) {
	for index := range s.tags {
		if s.tags[index].ID == id && s.tags[index].OrgID == orgID {
			s.tags[index].Name = req.Name
			s.tags[index].Color = req.Color
			s.tags[index].UpdatedAt = time.Date(2026, 6, 17, 10, 1, 0, 0, time.UTC)
			return s.tags[index], nil
		}
	}
	return posts.Tag{}, nil
}

func (s *flowPostStore) DeleteTag(_ context.Context, orgID string, id string) (posts.Tag, error) {
	deletedAt := time.Date(2026, 6, 17, 10, 2, 0, 0, time.UTC)
	for index := range s.tags {
		if s.tags[index].ID == id && s.tags[index].OrgID == orgID {
			s.tags[index].DeletedAt = &deletedAt
			s.tags[index].UpdatedAt = deletedAt
			return s.tags[index], nil
		}
	}
	return posts.Tag{}, nil
}
