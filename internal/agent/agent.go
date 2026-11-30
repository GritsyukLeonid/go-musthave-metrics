package agent

import (
	"context"
	"fmt"
	"log"
	"time"

	models "github.com/GritsyukLeonid/go-musthave-metrics/internal/model"
)

type Sender interface { Send(ctx context.Context, m models.Metrics) error }
// BatchSender is optional so existing Sender implementations remain compatible.
type BatchSender interface { SendBatch(ctx context.Context, metrics []models.Metrics) error }

type Config struct {
	ServerURL string
	PollInterval time.Duration
	ReportInterval time.Duration
}
type Agent struct {
	collector *Collector
	sender Sender
	pollInterval time.Duration
	reportInterval time.Duration
}
func New(cfg Config) *Agent {
	return newAgent(NewCollector(), NewClient(cfg.ServerURL), cfg.PollInterval, cfg.ReportInterval)
}
func newAgent(collector *Collector, sender Sender, poll, report time.Duration) *Agent {
	return &Agent{collector: collector, sender: sender, pollInterval: poll, reportInterval: report}
}
func (a *Agent) Run(ctx context.Context) error {
	if a.pollInterval <= 0 || a.reportInterval <= 0 {
		return fmt.Errorf("agent: intervals must be positive: poll=%s, report=%s", a.pollInterval, a.reportInterval)
	}
	poll := time.NewTicker(a.pollInterval); defer poll.Stop()
	report := time.NewTicker(a.reportInterval); defer report.Stop()
	for {
		select {
		case <-ctx.Done(): return ctx.Err()
		case <-poll.C: a.collector.Poll()
		case <-report.C: a.report(ctx)
		}
	}
}
func (a *Agent) report(ctx context.Context) {
	metrics := a.collector.Collect()
	if len(metrics) == 0 { return }
	if batch, ok := a.sender.(BatchSender); ok {
		if err := batch.SendBatch(ctx, metrics); err != nil {
			log.Printf("agent: batch report failed: %v", err); return
		}
		a.collector.Ack(metrics)
		return
	}
	for _, m := range metrics {
		if err := a.sender.Send(ctx, m); err != nil {
			log.Printf("agent: report failed: %v", err); return
		}
	}
	a.collector.Ack(metrics)
}
