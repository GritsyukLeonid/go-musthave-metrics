package config

import (
	"io"
	"testing"
	"time"
)

func TestParseAgent(t *testing.T) {
	defaults := Agent{
		Address:        DefaultAddress,
		ReportInterval: DefaultReportInterval,
		PollInterval:   DefaultPollInterval,
		RateLimit:      1,
	}

	tests := []struct {
		name    string
		args    []string
		want    Agent
		wantErr bool
	}{
		{
			name: "без аргументов берутся значения по умолчанию",
			args: nil,
			want: defaults,
		},
		{
			name: "все флаги разом",
			args: []string{"-a=localhost:9090", "-r=5", "-p=1", "-k=secret"},
			want: Agent{Address: "localhost:9090", ReportInterval: 5 * time.Second, PollInterval: time.Second, Key: "secret", RateLimit: 1},
		},
		{
			name: "флаги отдельными аргументами",
			args: []string{"-a", "localhost:9090", "-r", "5", "-p", "1"},
			want: Agent{Address: "localhost:9090", ReportInterval: 5 * time.Second, PollInterval: time.Second, RateLimit: 1},
		},
		{
			name: "заданное значение не затирает остальные умолчания",
			args: []string{"-p=1"},
			want: Agent{Address: DefaultAddress, ReportInterval: DefaultReportInterval, PollInterval: time.Second, RateLimit: 1},
		},
		{
			name:    "неизвестный флаг",
			args:    []string{"-x=1"},
			wantErr: true,
		},
		{
			name:    "лишний аргумент за флагами",
			args:    []string{"-r=5", "run"},
			wantErr: true,
		},
		{
			name:    "интервал не число",
			args:    []string{"-r=5s"},
			wantErr: true,
		},
		{
			name:    "нулевой интервал опроса",
			args:    []string{"-p=0"},
			wantErr: true,
		},
		{
			name:    "отрицательный интервал отправки",
			args:    []string{"-r=-1"},
			wantErr: true,
		},
		{
			name:    "пустой адрес",
			args:    []string{"-a="},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// io.Discard: пакет flag печатает ошибку и список флагов сам,
			// и в выводе теста этот шум только мешает.
			got, err := parseAgent(tt.args, io.Discard)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseAgent(%q) вернул %+v; ожидалась ошибка", tt.args, got)
				}
				return
			}

			if err != nil {
				t.Fatalf("parseAgent(%q) вернул ошибку %v", tt.args, err)
			}
			if got != tt.want {
				t.Errorf("parseAgent(%q) = %+v; ожидалось %+v", tt.args, got, tt.want)
			}
		})
	}
}

func TestParseAgentKeyEnvironment(t *testing.T) {
	t.Setenv("KEY", "env-secret")
	got, err := parseAgent(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got.Key != "env-secret" {
		t.Fatalf("Key = %q", got.Key)
	}
}

func TestAgentServerURL(t *testing.T) {
	tests := []struct {
		name    string
		address string
		want    string
	}{
		{
			name:    "адрес без схемы получает http",
			address: "localhost:8080",
			want:    "http://localhost:8080",
		},
		{
			name:    "адрес по умолчанию",
			address: DefaultAddress,
			want:    "http://" + DefaultAddress,
		},
		{
			name:    "заданная схема сохраняется",
			address: "https://example.com:8080",
			want:    "https://example.com:8080",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Agent{Address: tt.address}).ServerURL(); got != tt.want {
				t.Errorf("ServerURL() = %q; ожидалось %q", got, tt.want)
			}
		})
	}
}

func TestParseAgentRateLimit(t *testing.T) {
	got, err := parseAgent([]string{"-l=4"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got.RateLimit != 4 {
		t.Fatalf("RateLimit = %d, want 4", got.RateLimit)
	}
}
func TestParseAgentRateLimitEnvironment(t *testing.T) {
	t.Setenv("RATE_LIMIT", "5")
	got, err := parseAgent(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got.RateLimit != 5 {
		t.Fatalf("RateLimit = %d, want 5", got.RateLimit)
	}
}
func TestParseAgentInvalidRateLimit(t *testing.T) {
	for _, args := range [][]string{{"-l=0"}, {"-l=-1"}} {
		if _, err := parseAgent(args, io.Discard); err == nil {
			t.Errorf("parseAgent(%v) expected error", args)
		}
	}
}
func TestParseAgentInvalidRateLimitEnvironment(t *testing.T) {
	t.Setenv("RATE_LIMIT", "invalid")
	if _, err := parseAgent(nil, io.Discard); err == nil {
		t.Fatal("expected invalid RATE_LIMIT error")
	}
}

// Explicit flags must win over the environment, including the signing key.
func TestParseAgentFlagsOverrideEnvironment(t *testing.T) {
	t.Setenv("ADDRESS", "env:1234")
	t.Setenv("KEY", "environment-key")
	t.Setenv("RATE_LIMIT", "5")
	t.Setenv("REPORT_INTERVAL", "15")
	t.Setenv("POLL_INTERVAL", "12")
	got, err := parseAgent([]string{"-a=flag:9090", "-k=flag-key", "-l=3", "-r=6", "-p=2"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got.Address != "flag:9090" || got.Key != "flag-key" ||
		got.RateLimit != 3 || got.ReportInterval != 6*time.Second || got.PollInterval != 2*time.Second {
		t.Fatalf("flags must override environment: %+v", got)
	}
}
