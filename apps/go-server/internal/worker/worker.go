package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

type Runner struct {
	cfg    config.Config
	logger *slog.Logger
}

func New(cfg config.Config, logger *slog.Logger) *Runner {
	return &Runner{
		cfg:    cfg,
		logger: logger,
	}
}

func (r *Runner) Run(ctx context.Context) error {
	r.logger.Info(
		"worker scaffold ready",
		"port", r.cfg.WorkerPort,
		"temporal_address", r.cfg.TemporalAddress,
		"temporal_namespace", r.cfg.TemporalNS,
	)

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	select {
	case <-shutdownCtx.Done():
		return shutdownCtx.Err()
	default:
		return ctx.Err()
	}
}
