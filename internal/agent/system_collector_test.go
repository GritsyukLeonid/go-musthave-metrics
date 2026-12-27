package agent

import (
	"errors"
	"testing"

	"github.com/shirou/gopsutil/v4/mem"
)

func TestCollectSystemMetrics(t *testing.T) {
	perCPUCalled := false
	stats := systemStats{
		virtualMemory: func() (*mem.VirtualMemoryStat, error) {
			return &mem.VirtualMemoryStat{Total: 100, Free: 40}, nil
		},
		cpuCount: func() (int, error) { return 3, nil },
		cpuPercent: func() ([]float64, error) {
			perCPUCalled = true
			return []float64{1, 2, 3}, nil
		},
	}

	got, err := collectSystemMetrics(stats)
	if err != nil {
		t.Fatal(err)
	}
	if !perCPUCalled {
		t.Fatal("cpu.Percent was called without per-CPU mode")
	}

	want := map[string]float64{
		"TotalMemory": 100, "FreeMemory": 40,
		"CPUutilization1": 1, "CPUutilization2": 2, "CPUutilization3": 3,
	}
	if len(got) != len(want) {
		t.Fatalf("got %d metrics, want %d", len(got), len(want))
	}
	for _, metric := range got {
		value, ok := want[metric.name]
		if !ok {
			t.Errorf("unexpected metric %q", metric.name)
			continue
		}
		if metric.value != value {
			t.Errorf("%s = %v, want %v", metric.name, metric.value, value)
		}
	}
}

func TestCollectSystemMetricsRejectsCPUCountMismatch(t *testing.T) {
	stats := systemStats{
		virtualMemory: func() (*mem.VirtualMemoryStat, error) { return &mem.VirtualMemoryStat{}, nil },
		cpuCount:      func() (int, error) { return 2, nil },
		cpuPercent:    func() ([]float64, error) { return []float64{10}, nil },
	}
	if _, err := collectSystemMetrics(stats); err == nil {
		t.Fatal("expected CPU count mismatch error")
	}
}

func TestCollectSystemMetricsPropagatesErrors(t *testing.T) {
	tests := []struct {
		name  string
		stats systemStats
	}{
		{
			name: "memory",
			stats: systemStats{
				virtualMemory: func() (*mem.VirtualMemoryStat, error) { return nil, errors.New("memory") },
			},
		},
		{
			name: "cpu count",
			stats: systemStats{
				virtualMemory: func() (*mem.VirtualMemoryStat, error) { return &mem.VirtualMemoryStat{}, nil },
				cpuCount:      func() (int, error) { return 0, errors.New("count") },
			},
		},
		{
			name: "cpu utilization",
			stats: systemStats{
				virtualMemory: func() (*mem.VirtualMemoryStat, error) { return &mem.VirtualMemoryStat{}, nil },
				cpuCount:      func() (int, error) { return 1, nil },
				cpuPercent:    func() ([]float64, error) { return nil, errors.New("cpu") },
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := collectSystemMetrics(tt.stats); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

// stubSystemStats avoids host-dependent calls during worker-pool tests.
func stubSystemStats() systemStats {
	return systemStats{
		virtualMemory: func() (*mem.VirtualMemoryStat, error) { return &mem.VirtualMemoryStat{}, nil },
		cpuCount:      func() (int, error) { return 1, nil },
		cpuPercent:    func() ([]float64, error) { return []float64{0}, nil },
	}
}
