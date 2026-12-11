package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"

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
		log.Fatal(err)
	}
}

func run(cfg config.Agent) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverURL := cfg.ServerURL()
	log.Printf("metrics agent reports to %s every %s (poll every %s, rate limit %d)",
		serverURL, cfg.ReportInterval, cfg.PollInterval, cfg.RateLimit)

	a := agent.New(agent.Config{
		ServerURL:      serverURL,
		Key:            cfg.Key,
		PollInterval:   cfg.PollInterval,
		ReportInterval: cfg.ReportInterval,
		RateLimit:      cfg.RateLimit,
	})
	if err := a.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}
