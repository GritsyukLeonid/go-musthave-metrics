package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"go.uber.org/zap"

	"github.com/GritsyukLeonid/go-musthave-metrics/internal/agent"
	"github.com/GritsyukLeonid/go-musthave-metrics/internal/config"
)

// exitUsage — код возврата при неверных аргументах, такой же,
// как у flag.ExitOnError.
const exitUsage = 2

func main() {
	cfg, err := config.ParseAgent(os.Args[1:])
	if err != nil {
		os.Exit(exitUsage)
	}
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(cfg config.Agent) error {
	logger, err := zap.NewProduction()
	if err != nil {
		return err
	}
	defer logger.Sync()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverURL := cfg.ServerURL()
	logger.Info("metrics agent starting", zap.String("server", serverURL),
		zap.Duration("report_interval", cfg.ReportInterval), zap.Duration("poll_interval", cfg.PollInterval),
		zap.Int("rate_limit", cfg.RateLimit))

	a := agent.New(agent.Config{
		ServerURL:      serverURL,
		Key:            cfg.Key,
		PollInterval:   cfg.PollInterval,
		ReportInterval: cfg.ReportInterval,
		RateLimit:      cfg.RateLimit,
		Logger:         logger,
	})
	if err := a.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}
