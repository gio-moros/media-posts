package app

import (
	"context"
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
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/email"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/httpserver"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/integration"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/media"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/notifications"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/oauthapps"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/publicagent"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/reviews"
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
	return NewAPIServerWithWorkflowControllers(cfg, logger, db, starter, nil)
}

func NewAPIServerWithWorkflowControllers(cfg config.Config, logger *slog.Logger, db *sql.DB, starter posts.WorkflowStarter, autopostWorkflows autopost.WorkflowController) *httpserver.Server {
	if db == nil || cfg.JWTSecret == "" {
		return httpserver.New(cfg, logger)
	}

	store := account.NewPostgresStore(db, cfg.JWTSecret)
	emailService := email.NewService(email.Config{
		Provider:     cfg.EmailProvider,
		FromName:     cfg.EmailFromName,
		FromAddress:  cfg.EmailFromAddress,
		ResendAPIKey: cfg.ResendAPIKey,
		SMTPHost:     cfg.EmailHost,
		SMTPPort:     cfg.EmailPort,
		SMTPSecure:   cfg.EmailSecure,
		SMTPUser:     cfg.EmailUser,
		SMTPPassword: cfg.EmailPass,
	})
	walletChallengeStore := account.NewInMemoryWalletChallengeStore()
	if cfg.RedisURL != "" {
		if redisWalletChallengeStore, err := account.NewRedisWalletChallengeStore(cfg.RedisURL); err == nil {
			walletChallengeStore = redisWalletChallengeStore
		} else if logger != nil {
			logger.Warn("failed to configure Redis wallet challenge store", "error", err)
		}
	}
	service := account.NewService(account.Config{
		JWTSecret:            cfg.JWTSecret,
		DisableRegistration:  cfg.DisableRegistration,
		DisallowPlus:         cfg.DisallowPlus,
		HasEmailProvider:     emailService.HasProvider(),
		FrontendURL:          cfg.FrontendURL,
		GitHubClientID:       cfg.GitHubClientID,
		GitHubClientSecret:   cfg.GitHubClientSecret,
		YouTubeClientID:      cfg.YouTubeClientID,
		YouTubeClientSecret:  cfg.YouTubeClientSecret,
		PostizOAuthClientID:  cfg.PostizOAuthClientID,
		PostizOAuthSecret:    cfg.PostizOAuthSecret,
		PostizOAuthTokenURL:  cfg.PostizOAuthTokenURL,
		PostizOAuthUserURL:   cfg.PostizOAuthUserURL,
		NeynarSecretKey:      cfg.NeynarSecretKey,
		WalletChallengeStore: walletChallengeStore,
		EmailSender:          emailService,
	}, store)
	resolver := account.NewContextResolver(account.ContextConfig{
		JWTSecret: cfg.JWTSecret,
	}, store)
	adminService := admin.NewService(admin.NewPostgresStore(db))
	analyticsService := analytics.NewService(analytics.NewPostgresStore(db))
	announcementService := announcements.NewService(announcements.NewPostgresStore(db))
	approvedAppsService := approvedapps.NewService(approvedapps.NewPostgresStore(db))
	subscriptionStore := subscriptions.NewPostgresStore(db)
	billingService := billing.NewServiceWithConfig(subscriptionStore, billing.Config{
		FrontendURL:     cfg.FrontendURL,
		StripeSecretKey: cfg.StripeSecretKey,
	})
	oauthAppService := oauthapps.NewService(oauthapps.NewPostgresStore(db), cfg.JWTSecret)
	integrationService := integration.NewServiceWithProviderConfig(integration.NewPostgresStore(db), integration.ProviderConfig{
		TelegramToken:      cfg.TelegramToken,
		TelegramAPIBaseURL: cfg.TelegramAPIBaseURL,
		MoltbookAPIBaseURL: cfg.MoltbookAPIBaseURL,
	})
	if cfg.RedisURL != "" {
		if stateStore, err := integration.NewRedisProviderPageStateStore(cfg.RedisURL); err == nil {
			integrationService.SetProviderPageStateStore(stateStore)
		} else if logger != nil {
			logger.Warn("failed to configure Redis provider page state store", "error", err)
		}
	}
	reviewService := reviews.NewService(reviews.Config{FrontendURL: cfg.FrontendURL}, reviews.NewPostgresStore(db))
	reviewService.SetWorkflowStarter(starter)
	reviewService.SetEmailSender(emailService)
	postService := posts.NewServiceWithWorkflowStarter(posts.NewPostgresStore(db), starter)
	postService.SetReviewSubmitter(reviewService)
	autopostService := autopost.NewServiceWithWorkflowController(autopost.NewPostgresStore(db), autopostWorkflows)
	autopostService.SetPostCreator(postService)
	if cfg.OpenAIAPIKey != "" {
		autopostService.SetContentGenerator(autopost.NewOpenAIContentGenerator(cfg.OpenAIAPIKey, cfg.OpenAIChatModel))
	}
	commentService := comments.NewService(comments.NewPostgresStore(db))
	copilotService := copilot.NewServiceWithStore(copilot.NewPostgresStore(db))
	if cfg.OpenAIAPIKey != "" {
		copilotService.SetRuntimeCompleter(copilot.NewOpenAIChatCompleter(cfg.OpenAIAPIKey, cfg.OpenAIChatModel))
	}
	mediaService := media.NewService(media.NewPostgresStore(db), cfg.UploadDirectory, cfg.FrontendURL, cfg.CloudflareBucketURL)
	if cfg.OpenAIAPIKey != "" {
		mediaService.SetImageGenerator(media.NewOpenAIImageGenerator(cfg.OpenAIAPIKey, cfg.OpenAIImageModel))
	}
	autopostService.SetImageCreator(autopost.ImageCreatorFunc(func(ctx context.Context, orgID string, prompt string) (posts.MediaInput, error) {
		row, err := mediaService.GenerateImageWithPrompt(ctx, orgID, prompt)
		if err != nil {
			return posts.MediaInput{}, err
		}
		return posts.MediaInput{
			ID:                 row.ID,
			Path:               row.Path,
			Alt:                derefString(row.Alt),
			Thumbnail:          derefString(row.Thumbnail),
			ThumbnailTimestamp: row.ThumbnailTimestamp,
		}, nil
	}))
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
	publicAgentService := publicagent.NewService(publicagent.NewPostgresStore(db))
	setService := sets.NewService(sets.NewPostgresStore(db))
	settingsService := settings.NewService(settings.NewPostgresStore(db))
	signatureService := signatures.NewService(signatures.NewPostgresStore(db))
	subscriptionService := subscriptions.NewService(subscriptionStore)
	teamService := teams.NewServiceWithEmailSender(teams.NewPostgresStore(db), cfg.FrontendURL, cfg.JWTSecret, emailService)
	thirdPartyService := thirdparty.NewService(thirdparty.NewPostgresStore(db), cfg.JWTSecret)
	thirdPartyService.RegisterProviderClient("heygen", thirdparty.NewHeyGenClient(cfg.HeyGenAPIBaseURL))
	thirdPartyService.RegisterProviderClient("reelfarm", thirdparty.NewReelFarmClient(cfg.ReelFarmAPIBaseURL))
	thirdPartyService.SetMediaImporter(thirdparty.MediaImportFunc(func(ctx context.Context, orgID string, rawURL string, _ string) (any, error) {
		return mediaService.UploadFromURL(ctx, orgID, rawURL)
	}))
	userSettingsService := users.NewService(users.NewPostgresStore(db, cfg.JWTSecret))
	webhookService := webhooks.NewService(webhooks.NewPostgresStore(db))

	return httpserver.NewWithPostizServices(cfg, logger, service, resolver, adminService, analyticsService, announcementService, approvedAppsService, autopostService, billingService, oauthAppService, integrationService, postService, commentService, copilotService, mediaService, notificationService, publicAgentService, reviewService, setService, settingsService, signatureService, subscriptionService, teamService, thirdPartyService, userSettingsService, webhookService)
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
