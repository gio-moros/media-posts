package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/autopost"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/email"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/media"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/reviews"
	postizworker "github.com/gitroomhq/postiz-app/apps/go-server/internal/worker"
	_ "github.com/jackc/pgx/v5/stdlib"
	"go.temporal.io/sdk/client"
	temporalworker "go.temporal.io/sdk/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg := config.LoadFromEnv()

	db, closeDB, err := openDatabase(cfg.DatabaseURL)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer closeDB()

	temporalClient, err := client.Dial(client.Options{
		HostPort:  cfg.TemporalAddress,
		Namespace: cfg.TemporalNS,
	})
	if err != nil {
		logger.Error("temporal connection failed", "error", err)
		os.Exit(1)
	}
	defer temporalClient.Close()

	postStore := posts.NewPostgresStore(db)
	postService := posts.NewService(postStore)
	autopostService := autopost.NewService(autopost.NewPostgresStore(db))
	autopostService.SetPostCreator(postService)
	if cfg.OpenAIAPIKey != "" {
		autopostService.SetContentGenerator(autopost.NewOpenAIContentGenerator(cfg.OpenAIAPIKey, cfg.OpenAIChatModel))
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
			Alt:                optionalString(row.Alt),
			Thumbnail:          optionalString(row.Thumbnail),
			ThumbnailTimestamp: row.ThumbnailTimestamp,
		}, nil
	}))
	publisher := postizworker.NewPublisher(postizworker.NewPostgresStore(db))
	if cfg.TelegramToken != "" {
		publisher.RegisterProvider("telegram", postizworker.NewTelegramPublisher(postizworker.TelegramPublisherConfig{
			BotToken: cfg.TelegramToken,
			BaseURL:  cfg.TelegramAPIBaseURL,
		}))
	}
	publisher.RegisterProvider("moltbook", postizworker.NewMoltbookPublisher(postizworker.MoltbookPublisherConfig{
		APIBaseURL: cfg.MoltbookAPIBaseURL,
	}))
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
	reviewService := reviews.NewService(reviews.Config{FrontendURL: cfg.FrontendURL}, reviews.NewPostgresStore(db))
	reviewService.SetWorkflowStarter(postizworker.NewTemporalStarter(temporalClient))
	reviewService.SetEmailSender(emailService)
	postService.SetReviewSubmitter(reviewService)
	publisher.SetEmailSender(emailService)
	publisher.SetDigestEmailNotifier(postizworker.NewTemporalDigestEmailNotifier(temporalClient))
	publisher.SetStreakNotifier(postizworker.NewTemporalStreakNotifier(temporalClient))
	activities := postizworker.NewActivitiesWithAutopost(publisher, autopostService)
	workflowWorker := temporalworker.New(temporalClient, postizworker.MainTaskQueue, temporalworker.Options{})
	workflowWorker.RegisterWorkflow(postizworker.PostWorkflow)
	workflowWorker.RegisterWorkflow(postizworker.AutoPostWorkflow)
	workflowWorker.RegisterWorkflow(postizworker.DigestEmailWorkflow)
	workflowWorker.RegisterWorkflow(postizworker.StreakWorkflow)
	workflowWorker.RegisterActivity(activities)

	activityWorkers, err := startActivityWorkers(temporalClient, activities, cfg.WorkerTaskQueues)
	if err != nil {
		logger.Error("activity worker start failed", "error", err)
		os.Exit(1)
	}
	defer stopWorkers(activityWorkers)
	dispatcherCtx, stopDispatcher := context.WithCancel(context.Background())
	defer stopDispatcher()
	go runReviewEmailDispatcher(dispatcherCtx, logger, reviewService)

	logger.Info("worker listening", "workflow_task_queue", postizworker.MainTaskQueue, "activity_task_queues", postizworker.ProviderActivityTaskQueues(cfg.WorkerTaskQueues), "temporal_address", cfg.TemporalAddress, "temporal_namespace", cfg.TemporalNS)
	if err := workflowWorker.Run(temporalworker.InterruptCh()); err != nil {
		logger.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}

func runReviewEmailDispatcher(ctx context.Context, logger *slog.Logger, service *reviews.Service) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		if err := service.SendPendingEmails(ctx, 25); err != nil && logger != nil {
			logger.Warn("compliance review email dispatch failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func startActivityWorkers(temporalClient client.Client, activities *postizworker.Activities, configuredQueues []string) ([]temporalworker.Worker, error) {
	queues := postizworker.ProviderActivityTaskQueues(configuredQueues)
	workers := make([]temporalworker.Worker, 0, len(queues))
	for _, queue := range queues {
		activityWorker := temporalworker.New(temporalClient, queue, temporalworker.Options{})
		activityWorker.RegisterActivity(activities)
		if err := activityWorker.Start(); err != nil {
			stopWorkers(workers)
			return nil, err
		}
		workers = append(workers, activityWorker)
	}
	return workers, nil
}

func stopWorkers(workers []temporalworker.Worker) {
	for index := len(workers) - 1; index >= 0; index-- {
		workers[index].Stop()
	}
}

func optionalString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func openDatabase(databaseURL string) (*sql.DB, func(), error) {
	if databaseURL == "" {
		return nil, nil, errors.New("DATABASE_URL is required")
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, nil, err
	}

	return db, func() { _ = db.Close() }, nil
}
