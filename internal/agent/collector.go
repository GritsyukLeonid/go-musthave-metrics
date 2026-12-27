package agent

import (
	"maps"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"

	models "github.com/GritsyukLeonid/go-musthave-metrics/internal/model"
)

const (
	PollCount   = "PollCount"
	RandomValue = "RandomValue"
)

type metricValue struct {
	name  string
	value float64
}

type Collector struct {
	mu           sync.Mutex
	gauges       map[string]float64
	pollCount    int64
	inFlight     int64
	extraMetrics map[string]float64
	readMemStats func(*runtime.MemStats)
	random       func() float64
}

func NewCollector() *Collector {
	return &Collector{
		gauges:       make(map[string]float64),
		extraMetrics: make(map[string]float64),
		readMemStats: runtime.ReadMemStats,
		random:       rand.Float64,
	}
}

func (c *Collector) Poll() {
	var ms runtime.MemStats
	c.readMemStats(&ms)
	gauges := memStatsGauges(&ms)
	gauges[RandomValue] = c.random()

	c.mu.Lock()
	c.gauges = gauges
	c.pollCount++
	c.mu.Unlock()
}

func (c *Collector) SetExtra(metrics []metricValue) {
	extra := make(map[string]float64, len(metrics))
	for _, m := range metrics {
		extra[m.name] = m.value
	}
	c.mu.Lock()
	c.extraMetrics = extra
	c.mu.Unlock()
}

func (c *Collector) Collect() []models.Metrics {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.collectLocked(c.pollCount)
}

// Reserve excludes increments already assigned to in-flight batches.
func (c *Collector) Reserve() []models.Metrics {
	c.mu.Lock()
	defer c.mu.Unlock()

	delta := c.pollCount - c.inFlight
	snapshot := c.collectLocked(delta)
	c.inFlight += delta
	return snapshot
}

func (c *Collector) collectLocked(delta int64) []models.Metrics {
	all := make(map[string]float64, len(c.gauges)+len(c.extraMetrics))
	for key, value := range c.gauges {
		all[key] = value
	}
	for key, value := range c.extraMetrics {
		all[key] = value
	}

	out := make([]models.Metrics, 0, len(all)+1)
	for _, name := range slices.Sorted(maps.Keys(all)) {
		value := all[name]
		out = append(out, models.Metrics{ID: name, MType: models.Gauge, Value: &value})
	}
	out = append(out, models.Metrics{ID: PollCount, MType: models.Counter, Delta: &delta})
	return out
}

// Ack removes delivered increments and their reservation only after success.
func (c *Collector) Ack(sent []models.Metrics) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range sent {
		if m.ID != PollCount || m.MType != models.Counter || m.Delta == nil {
			continue
		}
		c.pollCount -= *m.Delta
		if c.inFlight >= *m.Delta {
			c.inFlight -= *m.Delta
		} else {
			c.inFlight = 0
		}
	}
}

// Nack makes failed increments available to a subsequent report.
func (c *Collector) Nack(sent []models.Metrics) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range sent {
		if m.ID == PollCount && m.MType == models.Counter && m.Delta != nil {
			c.inFlight -= *m.Delta
		}
	}
}

func memStatsGauges(ms *runtime.MemStats) map[string]float64 {
	return map[string]float64{
		"Alloc":         float64(ms.Alloc),
		"BuckHashSys":   float64(ms.BuckHashSys),
		"Frees":         float64(ms.Frees),
		"GCCPUFraction": ms.GCCPUFraction,
		"GCSys":         float64(ms.GCSys),
		"HeapAlloc":     float64(ms.HeapAlloc),
		"HeapIdle":      float64(ms.HeapIdle),
		"HeapInuse":     float64(ms.HeapInuse),
		"HeapObjects":   float64(ms.HeapObjects),
		"HeapReleased":  float64(ms.HeapReleased),
		"HeapSys":       float64(ms.HeapSys),
		"LastGC":        float64(ms.LastGC),
		"Lookups":       float64(ms.Lookups),
		"MCacheInuse":   float64(ms.MCacheInuse),
		"MCacheSys":     float64(ms.MCacheSys),
		"MSpanInuse":    float64(ms.MSpanInuse),
		"MSpanSys":      float64(ms.MSpanSys),
		"Mallocs":       float64(ms.Mallocs),
		"NextGC":        float64(ms.NextGC),
		"NumForcedGC":   float64(ms.NumForcedGC),
		"NumGC":         float64(ms.NumGC),
		"OtherSys":      float64(ms.OtherSys),
		"PauseTotalNs":  float64(ms.PauseTotalNs),
		"StackInuse":    float64(ms.StackInuse),
		"StackSys":      float64(ms.StackSys),
		"Sys":           float64(ms.Sys),
		"TotalAlloc":    float64(ms.TotalAlloc),
	}
}
