package config

import (
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// Agent — настройки агента.
type Agent struct {
	// Address — адрес эндпоинта HTTP-сервера в формате host:port, флаг -a.
	Address string
	// ReportInterval — частота отправки метрик на сервер, флаг -r.
	ReportInterval time.Duration
	// PollInterval — частота опроса метрик из пакета runtime, флаг -p.
	PollInterval time.Duration
	Key          string
	// RateLimit — максимальное число одновременно выполняющихся запросов, флаг -l.
	RateLimit int
}

func ParseAgent(args []string) (Agent, error) {
	return parseAgent(args, os.Stderr)
}

func parseAgent(args []string, out io.Writer) (Agent, error) {
	fs := newFlagSet("agent", out)
	var cfg Agent
	var report, poll int

	fs.StringVar(&cfg.Address, "a", DefaultAddress, "адрес эндпоинта HTTP-сервера в формате host:port")
	fs.StringVar(&cfg.Key, "k", "", "ключ для подписи данных")
	fs.IntVar(&cfg.RateLimit, "l", 1, "максимальное количество одновременных запросов к серверу")
	fs.IntVar(&report, "r", int(DefaultReportInterval.Seconds()), "частота отправки метрик на сервер, секунды")
	fs.IntVar(&poll, "p", int(DefaultPollInterval.Seconds()), "частота опроса метрик из пакета runtime, секунды")

	if value, exists := os.LookupEnv("KEY"); exists {
		cfg.Key = value
	}
	if value, exists := os.LookupEnv("ADDRESS"); exists {
		cfg.Address = value
	}
	if value, exists := os.LookupEnv("RATE_LIMIT"); exists {
		number, err := strconv.Atoi(value)
		if err != nil {
			return Agent{}, fail(fs, "RATE_LIMIT must be a positive integer: %v", err)
		}
		cfg.RateLimit = number
	}
	if value, exists := os.LookupEnv("REPORT_INTERVAL"); exists {
		number, err := strconv.Atoi(value)
		if err != nil {
			return Agent{}, fail(fs, "REPORT_INTERVAL must be an integer number of seconds: %v", err)
		}
		report = number
	}
	if value, exists := os.LookupEnv("POLL_INTERVAL"); exists {
		number, err := strconv.Atoi(value)
		if err != nil {
			return Agent{}, fail(fs, "POLL_INTERVAL must be an integer number of seconds: %v", err)
		}
		poll = number
	}

	// Explicit command-line flags override environment defaults.
	if err := parseArgs(fs, args); err != nil {
		return Agent{}, err
	}

	if cfg.Address == "" {
		return Agent{}, fail(fs, "flag -a: address must not be empty")
	}
	if cfg.RateLimit <= 0 {
		return Agent{}, fail(fs, "flag -l / RATE_LIMIT: rate limit must be positive, got %d", cfg.RateLimit)
	}
	if report <= 0 {
		return Agent{}, fail(fs, "flag -r / REPORT_INTERVAL: report interval must be positive, got %d", report)
	}
	if poll <= 0 {
		return Agent{}, fail(fs, "flag -p / POLL_INTERVAL: poll interval must be positive, got %d", poll)
	}

	cfg.ReportInterval = time.Duration(report) * time.Second
	cfg.PollInterval = time.Duration(poll) * time.Second
	return cfg, nil
}

func (c Agent) ServerURL() string {
	if strings.Contains(c.Address, "://") {
		return c.Address
	}
	return "http://" + c.Address
}
