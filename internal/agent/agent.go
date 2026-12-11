package agent

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	models "github.com/GritsyukLeonid/go-musthave-metrics/internal/model"
)

type Sender interface {
	Send(ctx context.Context, m models.Metrics) error
}

type BatchSender interface {
	SendBatch(ctx context.Context, metrics []models.Metrics) error
}

type Config struct {
	ServerURL      string
	Key            string
	PollInterval   time.Duration
	ReportInterval time.Duration
	RateLimit      int
}

type Agent struct {
	collector      *Collector
	systemStats    systemStats
	sender         Sender
	pollInterval   time.Duration
	reportInterval time.Duration
	rateLimit      int
}

func New(cfg Config) *Agent {
	return newAgentWithSystemStats(
		NewCollector(),
		NewClient(cfg.ServerURL, cfg.Key),
		cfg.PollInterval,
		cfg.ReportInterval,
		cfg.RateLimit,
		newSystemStats(),
	)
}

func newAgent(collector *Collector, sender Sender, poll, report time.Duration) *Agent {
	return newAgentWithSystemStats(collector, sender, poll, report, 1, newSystemStats())
}

func newAgentWithSystemStats(collector *Collector, sender Sender, poll, report time.Duration, limit int, stats systemStats) *Agent {
	return &Agent{
		collector:      collector,
		sender:         sender,
		pollInterval:   poll,
		reportInterval: report,
		rateLimit:      limit,
		systemStats:    stats,
	}
}

func (a *Agent) Run(ctx context.Context) error {
	if a.pollInterval <= 0 || a.reportInterval <= 0 {
		return fmt.Errorf("agent: intervals must be positive: poll=%s, report=%s", a.pollInterval, a.reportInterval)
	}
	if a.rateLimit <= 0 {
		return fmt.Errorf("agent: rate limit must be positive: %d", a.rateLimit)
	}

	jobs := make(chan models.Metrics, a.rateLimit)
	var workers sync.WaitGroup

	for i := 0; i < a.rateLimit; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			a.sendWorker(ctx, jobs)
		}()
	}

	pollDone := make(chan struct{})
	go func() {
		defer close(pollDone)
		a.pollLoop(ctx)
	}()

	systemDone := make(chan struct{})
	go func() {
		defer close(systemDone)
		a.systemPollLoop(ctx)
	}()

	reportDone := make(chan struct{})
	go func() {
		defer close(reportDone)
		a.reportLoop(ctx, jobs)
	}()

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

	// Take the first snapshot immediately; do not make the first report wait.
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
		log.Printf("agent: collect system metrics: %v", err)
		return
	}
	a.collector.SetExtra(metrics)
}

func (a *Agent) reportLoop(ctx context.Context, jobs chan<- models.Metrics) {
	ticker := time.NewTicker(a.reportInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			metrics := a.collector.Collect()
			for _, metric := range metrics {
				select {
				case jobs <- metric:
				case <-ctx.Done():
					return
				}
			}
			// PollCount represents increments already enqueued for delivery.
			// Workers retry failed sends, so the counter is not duplicated by
			// subsequent snapshots while older jobs are still in flight.
			a.collector.Ack(metrics)
		}
	}
}

func (a *Agent) sendWorker(ctx context.Context, jobs <-chan models.Metrics) {
	for {
		select {
		case <-ctx.Done():
			return
		case metric, ok := <-jobs:
			if !ok {
				return
			}
			if err := a.sender.Send(ctx, metric); err != nil {
				log.Printf("agent: send metric %s failed: %v", metric.ID, err)
			}
		}
	}
}
