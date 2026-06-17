package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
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

	publisher := postizworker.NewPublisher(postizworker.NewPostgresStore(db))
	activities := postizworker.NewActivities(publisher)
	worker := temporalworker.New(temporalClient, postizworker.MainTaskQueue, temporalworker.Options{})
	worker.RegisterWorkflow(postizworker.PostWorkflow)
	worker.RegisterActivity(activities)

	logger.Info("worker listening", "task_queue", postizworker.MainTaskQueue, "temporal_address", cfg.TemporalAddress, "temporal_namespace", cfg.TemporalNS)
	if err := worker.Run(temporalworker.InterruptCh()); err != nil {
		logger.Error("worker stopped", "error", err)
		os.Exit(1)
	}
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
