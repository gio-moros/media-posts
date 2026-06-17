package main

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/app"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/autopost"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
	postizworker "github.com/gitroomhq/postiz-app/apps/go-server/internal/worker"
	_ "github.com/jackc/pgx/v5/stdlib"
	"go.temporal.io/sdk/client"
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

	var starter posts.WorkflowStarter
	var autopostWorkflows autopost.WorkflowController
	if db != nil {
		temporalClient, closeTemporal, err := openTemporalClient(cfg)
		if err != nil {
			logger.Error("temporal connection failed", "error", err)
			os.Exit(1)
		}
		defer closeTemporal()
		temporalStarter := postizworker.NewTemporalStarter(temporalClient)
		starter = temporalStarter
		autopostWorkflows = temporalStarter
	}

	server := app.NewAPIServerWithWorkflowControllers(cfg, logger, db, starter, autopostWorkflows)

	if err := server.Run(context.Background()); err != nil {
		logger.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func openTemporalClient(cfg config.Config) (client.Client, func(), error) {
	temporalClient, err := client.Dial(client.Options{
		HostPort:  cfg.TemporalAddress,
		Namespace: cfg.TemporalNS,
	})
	if err != nil {
		return nil, nil, err
	}

	return temporalClient, temporalClient.Close, nil
}

func openDatabase(databaseURL string) (*sql.DB, func(), error) {
	if databaseURL == "" {
		return nil, func() {}, nil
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
