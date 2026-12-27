package agent

import (
	"context"
	"fmt"
	"sync"
	"time"

	models "github.com/GritsyukLeonid/go-musthave-metrics/internal/model"
	"go.uber.org/zap"
)

type BatchSender interface {
	SendBatch(ctx context.Context, metrics []models.Metrics) error
}

type Config struct {
	ServerURL      string
	Key            string
	PollInterval   time.Duration
	ReportInterval time.Duration
	RateLimit      int
	Logger         *zap.Logger
}

type Agent struct {
	collector      *Collector
	systemStats    systemStats
	sender         BatchSender
	logger         *zap.Logger
	pollInterval   time.Duration
	reportInterval time.Duration
	rateLimit      int
}

func New(cfg Config) *Agent {
	a := newAgentWithSystemStats(NewCollector(), NewClient(cfg.ServerURL, cfg.Key),
		cfg.PollInterval, cfg.ReportInterval, cfg.RateLimit, newSystemStats())
	if cfg.Logger != nil {
		a.logger = cfg.Logger
	}
	return a
}

func newAgent(collector *Collector, sender BatchSender, poll, report time.Duration) *Agent {
	return newAgentWithSystemStats(collector, sender, poll, report, 1, newSystemStats())
}

func newAgentWithSystemStats(collector *Collector, sender BatchSender, poll, report time.Duration, limit int, stats systemStats) *Agent {
	return &Agent{
		collector: collector, sender: sender, logger: zap.NewNop(),
		pollInterval: poll, reportInterval: report, rateLimit: limit, systemStats: stats,
	}
}

func (a *Agent) Run(ctx context.Context) error {
	if a.pollInterval <= 0 || a.reportInterval <= 0 {
		return fmt.Errorf("agent: intervals must be positive: poll=%s, report=%s", a.pollInterval, a.reportInterval)
	}
	if a.rateLimit <= 0 {
		return fmt.Errorf("agent: rate limit must be positive: %d", a.rateLimit)
	}

	// Each job is a complete metrics batch, never a single metric.
	jobs := make(chan []models.Metrics, a.rateLimit)
	var workers sync.WaitGroup
	for i := 0; i < a.rateLimit; i++ {
		workers.Add(1)
		go func() { defer workers.Done(); a.sendWorker(ctx, jobs) }()
	}

	pollDone := make(chan struct{})
	go func() { defer close(pollDone); a.pollLoop(ctx) }()
	systemDone := make(chan struct{})
	go func() { defer close(systemDone); a.systemPollLoop(ctx) }()
	reportDone := make(chan struct{})
	go func() { defer close(reportDone); a.reportLoop(ctx, jobs) }()

	<-ctx.Done()
	<-pollDone
	<-systemDone
	<-reportDone
	close(jobs)
	workers.Wait()
	return ctx.Err()
}

func (a *Agent) pollLoop(ctx context.Context) {
	ticker := time.NewTicker(a.pollInterval)
	defer ticker.Stop()
	a.collector.Poll()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.collector.Poll()
		}
	}
}

func (a *Agent) systemPollLoop(ctx context.Context) {
	ticker := time.NewTicker(a.pollInterval)
	defer ticker.Stop()
	a.collectSystemMetrics()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.collectSystemMetrics()
		}
	}
}

func (a *Agent) collectSystemMetrics() {
	metrics, err := collectSystemMetrics(a.systemStats)
	if err != nil {
		a.logger.Error("collect system metrics", zap.Error(err))
		return
	}
	a.collector.SetExtra(metrics)
}

func (a *Agent) reportLoop(ctx context.Context, jobs chan<- []models.Metrics) {
	ticker := time.NewTicker(a.reportInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Reserve only counter increments not included in in-flight batches.
			// Worker acknowledges after success and releases on failure.
			metrics := a.collector.Reserve()
			select {
			case jobs <- metrics:
			case <-ctx.Done():
				a.collector.Nack(metrics)
				return
			}
		}
	}
}

func (a *Agent) sendWorker(ctx context.Context, jobs <-chan []models.Metrics) {
	for {
		select {
		case <-ctx.Done():
			return
		case metrics, ok := <-jobs:
			if !ok {
				return
			}
			if err := a.sender.SendBatch(ctx, metrics); err != nil {
				a.collector.Nack(metrics)
				if ctx.Err() == nil {
					a.logger.Error("send metrics batch", zap.Error(err))
				}
				continue
			}
			a.collector.Ack(metrics)
		}
	}
}
