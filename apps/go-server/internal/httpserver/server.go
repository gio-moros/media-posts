package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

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
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/stripehook"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/subscriptions"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/teams"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/thirdparty"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/users"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/webhooks"
)

type Server struct {
	cfg             config.Config
	logger          *slog.Logger
	accountService  *account.Service
	contextResolver *account.ContextResolver
	adminSvc        *admin.Service
	analyticsSvc    *analytics.Service
	announcementSvc *announcements.Service
	approvedAppsSvc *approvedapps.Service
	autopostSvc     *autopost.Service
	billingSvc      *billing.Service
	oauthAppSvc     *oauthapps.Service
	integrationSvc  *integration.Service
	postSvc         *posts.Service
	commentSvc      *comments.Service
	copilotSvc      *copilot.Service
	mediaSvc        *media.Service
	notificationSvc *notifications.Service
	publicAgentSvc  *publicagent.Service
	reviewSvc       *reviews.Service
	setSvc          *sets.Service
	settingsSvc     *settings.Service
	signatureSvc    *signatures.Service
	subscriptionSvc *subscriptions.Service
	teamSvc         *teams.Service
	thirdPartySvc   *thirdparty.Service
	userSettingsSvc *users.Service
	webhookSvc      *webhooks.Service
}

func New(cfg config.Config, logger *slog.Logger) *Server {
	return &Server{
		cfg:    cfg,
		logger: logger,
	}
}

func NewWithAccountService(cfg config.Config, logger *slog.Logger, service *account.Service) *Server {
	return &Server{
		cfg:            cfg,
		logger:         logger,
		accountService: service,
	}
}

func NewWithAccountServices(cfg config.Config, logger *slog.Logger, service *account.Service, resolver *account.ContextResolver) *Server {
	return &Server{
		cfg:             cfg,
		logger:          logger,
		accountService:  service,
		contextResolver: resolver,
	}
}

func NewWithPostizServices(cfg config.Config, logger *slog.Logger, accountService *account.Service, resolver *account.ContextResolver, adminService *admin.Service, analyticsService *analytics.Service, announcementService *announcements.Service, approvedAppsService *approvedapps.Service, autopostService *autopost.Service, billingService *billing.Service, oauthAppService *oauthapps.Service, integrationService *integration.Service, postService *posts.Service, commentService *comments.Service, copilotService *copilot.Service, mediaService *media.Service, notificationService *notifications.Service, publicAgentService *publicagent.Service, reviewService *reviews.Service, setService *sets.Service, settingsService *settings.Service, signatureService *signatures.Service, subscriptionService *subscriptions.Service, teamService *teams.Service, thirdPartyService *thirdparty.Service, userSettingsService *users.Service, webhookService *webhooks.Service) *Server {
	return &Server{
		cfg:             cfg,
		logger:          logger,
		accountService:  accountService,
		contextResolver: resolver,
		adminSvc:        adminService,
		analyticsSvc:    analyticsService,
		announcementSvc: announcementService,
		approvedAppsSvc: approvedAppsService,
		autopostSvc:     autopostService,
		billingSvc:      billingService,
		oauthAppSvc:     oauthAppService,
		integrationSvc:  integrationService,
		postSvc:         postService,
		commentSvc:      commentService,
		copilotSvc:      copilotService,
		mediaSvc:        mediaService,
		notificationSvc: notificationService,
		publicAgentSvc:  publicAgentService,
		reviewSvc:       reviewService,
		setSvc:          setService,
		settingsSvc:     settingsService,
		signatureSvc:    signatureService,
		subscriptionSvc: subscriptionService,
		teamSvc:         teamService,
		thirdPartySvc:   thirdPartyService,
		userSettingsSvc: userSettingsService,
		webhookSvc:      webhookService,
	}
}

func (s *Server) Run(ctx context.Context) error {
	server := &http.Server{
		Addr:              net.JoinHostPort("", s.cfg.APIPort),
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("api listening", "port", s.cfg.APIPort)
		errCh <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return ctx.Err()
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func (s *Server) Handler() http.Handler {
	return s.routes()
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.root)
	mux.HandleFunc("GET /monitor/queue/{name}", s.queueMonitor)
	mux.HandleFunc("GET /health", s.health)
	stripeService := stripehook.NewServiceWithSigningKey(s.cfg.StripeSigningKey)
	if s.subscriptionSvc != nil {
		stripeService = stripehook.NewServiceWithSubscriptionsAndSigningKey(s.subscriptionSvc, s.cfg.StripeSigningKey)
	}
	RegisterStripeRoutes(mux, stripeService)
	RegisterEnterpriseRoutes(mux, s.cfg)
	RegisterPublicRoutes(mux, s.cfg, s.subscriptionSvc, s.publicAgentSvc)
	if s.accountService != nil {
		RegisterAuthRoutes(mux, s.cfg, s.accountService)
	}
	if s.contextResolver != nil {
		RegisterUserRoutes(mux, s.cfg, s.contextResolver)
	}
	if s.adminSvc != nil {
		RegisterAdminRoutes(mux, s.cfg, s.contextResolver, s.adminSvc)
	}
	if s.analyticsSvc != nil {
		RegisterAnalyticsRoutes(mux, s.cfg, s.contextResolver, s.analyticsSvc)
	}
	if s.announcementSvc != nil {
		RegisterAnnouncementRoutes(mux, s.cfg, s.contextResolver, s.announcementSvc)
	}
	if s.userSettingsSvc != nil {
		RegisterUserSettingsRoutes(mux, s.cfg, s.contextResolver, s.userSettingsSvc)
	}
	if s.approvedAppsSvc != nil {
		RegisterApprovedAppsRoutes(mux, s.cfg, s.contextResolver, s.approvedAppsSvc)
	}
	if s.autopostSvc != nil {
		RegisterAutopostRoutes(mux, s.cfg, s.contextResolver, s.autopostSvc)
	}
	if s.billingSvc != nil {
		RegisterBillingRoutes(mux, s.cfg, s.contextResolver, s.billingSvc)
	}
	if s.oauthAppSvc != nil {
		RegisterOAuthAppRoutes(mux, s.cfg, s.contextResolver, s.oauthAppSvc)
		RegisterOAuthRoutes(mux, s.cfg, s.contextResolver, s.oauthAppSvc)
	}
	if s.integrationSvc != nil {
		RegisterIntegrationRoutes(mux, s.cfg, s.contextResolver, s.integrationSvc)
	}
	if s.postSvc != nil {
		RegisterPostRoutes(mux, s.cfg, s.contextResolver, s.postSvc)
	}
	if s.commentSvc != nil {
		RegisterCommentRoutes(mux, s.cfg, s.contextResolver, s.commentSvc)
	}
	if s.copilotSvc != nil {
		RegisterCopilotRoutes(mux, s.cfg, s.contextResolver, s.copilotSvc)
	}
	if s.mediaSvc != nil {
		RegisterMediaRoutes(mux, s.cfg, s.contextResolver, s.mediaSvc)
	}
	if s.notificationSvc != nil {
		RegisterNotificationRoutes(mux, s.cfg, s.contextResolver, s.notificationSvc)
	}
	if s.reviewSvc != nil {
		RegisterReviewRoutes(mux, s.cfg, s.contextResolver, s.reviewSvc)
	}
	if s.setSvc != nil {
		RegisterSetRoutes(mux, s.cfg, s.contextResolver, s.setSvc)
	}
	if s.settingsSvc != nil {
		RegisterSettingsRoutes(mux, s.cfg, s.contextResolver, s.settingsSvc)
	}
	if s.signatureSvc != nil {
		RegisterSignatureRoutes(mux, s.cfg, s.contextResolver, s.signatureSvc)
	}
	if s.subscriptionSvc != nil {
		RegisterSubscriptionRoutes(mux, s.cfg, s.contextResolver, s.subscriptionSvc)
	}
	if s.teamSvc != nil {
		RegisterTeamRoutes(mux, s.cfg, s.contextResolver, s.teamSvc)
	}
	if s.thirdPartySvc != nil {
		RegisterThirdPartyRoutes(mux, s.cfg, s.contextResolver, s.thirdPartySvc)
	}
	if s.webhookSvc != nil {
		RegisterWebhookRoutes(mux, s.cfg, s.contextResolver, s.webhookSvc)
	}
	if s.contextResolver != nil && s.integrationSvc != nil && s.postSvc != nil && s.mediaSvc != nil && s.analyticsSvc != nil && s.notificationSvc != nil {
		RegisterPublicAPIRoutes(mux, s.cfg, s.contextResolver, s.integrationSvc, s.postSvc, s.mediaSvc, s.analyticsSvc, s.notificationSvc)
	}
	return withCommonHeaders(WithPostizCORS(s.cfg, mux))
}

func (s *Server) root(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("App is running!"))
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	missing := s.cfg.MissingRequired()
	if len(missing) > 0 {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status":  "degraded",
			"missing": missing,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	})
}

func (s *Server) queueMonitor(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "success",
		"message": "Queue " + name + " is healthy.",
	})
}

func withCommonHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		http.Error(w, fmt.Sprintf("encode response: %v", err), http.StatusInternalServerError)
	}
}
