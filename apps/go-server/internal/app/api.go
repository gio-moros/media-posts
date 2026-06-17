package app

import (
	"database/sql"
	"log/slog"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/admin"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/analytics"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/announcements"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/approvedapps"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/autopost"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/billing"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/comments"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/copilot"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/httpserver"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/integration"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/media"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/notifications"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/oauthapps"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/sets"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/settings"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/signatures"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/teams"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/thirdparty"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/users"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/webhooks"
)

func NewAPIHandler(cfg config.Config, logger *slog.Logger, db *sql.DB) http.Handler {
	return NewAPIServer(cfg, logger, db).Handler()
}

func NewAPIHandlerWithWorkflowStarter(cfg config.Config, logger *slog.Logger, db *sql.DB, starter posts.WorkflowStarter) http.Handler {
	return NewAPIServerWithWorkflowStarter(cfg, logger, db, starter).Handler()
}

func NewAPIServer(cfg config.Config, logger *slog.Logger, db *sql.DB) *httpserver.Server {
	return NewAPIServerWithWorkflowStarter(cfg, logger, db, nil)
}

func NewAPIServerWithWorkflowStarter(cfg config.Config, logger *slog.Logger, db *sql.DB, starter posts.WorkflowStarter) *httpserver.Server {
	if db == nil || cfg.JWTSecret == "" {
		return httpserver.New(cfg, logger)
	}

	store := account.NewPostgresStore(db, cfg.JWTSecret)
	service := account.NewService(account.Config{
		JWTSecret:           cfg.JWTSecret,
		DisableRegistration: cfg.DisableRegistration,
		DisallowPlus:        cfg.DisallowPlus,
	}, store)
	resolver := account.NewContextResolver(account.ContextConfig{
		JWTSecret: cfg.JWTSecret,
	}, store)
	adminService := admin.NewService(admin.NewPostgresStore(db))
	analyticsService := analytics.NewService(analytics.NewPostgresStore(db))
	announcementService := announcements.NewService(announcements.NewPostgresStore(db))
	approvedAppsService := approvedapps.NewService(approvedapps.NewPostgresStore(db))
	autopostService := autopost.NewService(autopost.NewPostgresStore(db))
	subscriptionStore := subscriptions.NewPostgresStore(db)
	billingService := billing.NewService(subscriptionStore)
	oauthAppService := oauthapps.NewService(oauthapps.NewPostgresStore(db), cfg.JWTSecret)
	integrationService := integration.NewService(integration.NewPostgresStore(db))
	postService := posts.NewServiceWithWorkflowStarter(posts.NewPostgresStore(db), starter)
	commentService := comments.NewService(comments.NewPostgresStore(db))
	copilotService := copilot.NewService()
	mediaService := media.NewService(media.NewPostgresStore(db), cfg.UploadDirectory, cfg.FrontendURL, cfg.CloudflareBucketURL)
	if r2Client, err := media.NewR2MultipartClient(media.R2Config{
		AccountID:  cfg.CloudflareAccountID,
		AccessKey:  cfg.CloudflareAccessKey,
		SecretKey:  cfg.CloudflareSecretKey,
		BucketName: cfg.CloudflareBucketName,
		BucketURL:  cfg.CloudflareBucketURL,
	}); err == nil {
		mediaService.SetMultipartClient(r2Client)
	}
	notificationService := notifications.NewService(notifications.NewPostgresStore(db))
	setService := sets.NewService(sets.NewPostgresStore(db))
	settingsService := settings.NewService(settings.NewPostgresStore(db))
	signatureService := signatures.NewService(signatures.NewPostgresStore(db))
	subscriptionService := subscriptions.NewService(subscriptionStore)
	teamService := teams.NewService(teams.NewPostgresStore(db), cfg.FrontendURL, cfg.JWTSecret)
	thirdPartyService := thirdparty.NewService(thirdparty.NewPostgresStore(db), cfg.JWTSecret)
	userSettingsService := users.NewService(users.NewPostgresStore(db, cfg.JWTSecret))
	webhookService := webhooks.NewService(webhooks.NewPostgresStore(db))

	return httpserver.NewWithPostizServices(cfg, logger, service, resolver, adminService, analyticsService, announcementService, approvedAppsService, autopostService, billingService, oauthAppService, integrationService, postService, commentService, copilotService, mediaService, notificationService, setService, settingsService, signatureService, subscriptionService, teamService, thirdPartyService, userSettingsService, webhookService)
}
