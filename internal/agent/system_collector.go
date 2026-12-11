package agent

import (
	"fmt"
	"strconv"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
)

type systemStats struct {
	virtualMemory func() (*mem.VirtualMemoryStat, error)
	cpuPercent     func(bool) ([]float64, error)
	cpuCount       func() (int, error)
}

func newSystemStats() systemStats {
	return systemStats{
		virtualMemory: mem.VirtualMemory,
		cpuPercent: func(bool) ([]float64, error) {
			return cpu.Percent(0, true)
		},
		cpuCount: func() (int, error) {
			return cpu.Counts(true)
		},
	}
}

// collectSystemMetrics collects host memory and per-logical-CPU utilization.
func collectSystemMetrics(stats systemStats) ([]metricValue, error) {
	vm, err := stats.virtualMemory()
	if err != nil {
		return nil, fmt.Errorf("read virtual memory: %w", err)
	}

	cpuCount, err := stats.cpuCount()
	if err != nil {
		return nil, fmt.Errorf("count logical CPUs: %w", err)
	}

	perCPU, err := stats.cpuPercent(true)
	if err != nil {
		return nil, fmt.Errorf("read per-CPU utilization: %w", err)
	}
	if len(perCPU) != cpuCount {
		return nil, fmt.Errorf("CPU utilization count %d does not match logical CPU count %d", len(perCPU), cpuCount)
	}

	metrics := make([]metricValue, 0, 2+cpuCount)
	metrics = append(metrics,
		metricValue{name: "TotalMemory", value: float64(vm.Total)},
		metricValue{name: "FreeMemory", value: float64(vm.Free)},
	)
	for i, utilization := range perCPU {
		metrics = append(metrics, metricValue{
			name:  "CPUutilization" + strconv.Itoa(i+1),
			value: utilization,
		})
	}
	return metrics, nil
}
