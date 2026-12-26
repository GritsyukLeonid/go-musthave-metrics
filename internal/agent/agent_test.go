package agent

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	models "github.com/GritsyukLeonid/go-musthave-metrics/internal/model"
)

var errSendFailed = errors.New("сервер недоступен")

// stubSender заменяет HTTP-клиент: запоминает отправленное и умеет
// «ломаться» по требованию теста. Run работает в своей горутине,
// поэтому доступ к полям закрыт мьютексом — иначе -race поймает гонку.
type stubSender struct {
	mu   sync.Mutex
	sent []models.Metrics
	err  error

	// reports получает сигнал после каждого полного отчёта: PollCount
	// идёт в снимке последним, значит, дошло всё остальное.
	reports chan struct{}
}

func newStubSender() *stubSender {
	return &stubSender{reports: make(chan struct{}, 1)}
}

func (s *stubSender) Send(ctx context.Context, m models.Metrics) error {
	return s.SendBatch(ctx, []models.Metrics{m})
}

func (s *stubSender) SendBatch(_ context.Context, metrics []models.Metrics) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.err != nil {
		return s.err
	}

	s.sent = append(s.sent, metrics...)
	for _, m := range metrics {
		if m.ID == PollCount {
			// Неблокирующая отправка: тест может ещё не ждать сигнал,
			// а агент не должен на нём вставать.
			select {
			case s.reports <- struct{}{}:
			default:
			}
			break
		}
	}
	return nil
}

func (s *stubSender) setErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.err = err
}

func (s *stubSender) snapshot() []models.Metrics {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]models.Metrics(nil), s.sent...)
}

// TestNewKeepsConfig: интервалы задаёт пакет config, агент их не
// подправляет — что передали, с тем он и работает.
func TestNewKeepsConfig(t *testing.T) {
	a := New(Config{ServerURL: "http://example.com", PollInterval: time.Second, ReportInterval: time.Minute})

	if a.pollInterval != time.Second || a.reportInterval != time.Minute {
		t.Errorf("заданные интервалы (%s, %s) не сохранились", a.pollInterval, a.reportInterval)
	}
}

// TestAgentRunRejectsNonPositiveIntervals: на неположительном интервале
// time.NewTicker паникует, поэтому Run обязан вернуть ошибку.
func TestAgentRunRejectsNonPositiveIntervals(t *testing.T) {
	tests := []struct {
		name   string
		poll   time.Duration
		report time.Duration
	}{
		{
			name: "нулевой Config",
		},
		{
			name:   "нулевой poll",
			report: time.Second,
		},
		{
			name:   "отрицательный report",
			poll:   time.Second,
			report: -time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newAgent(newTestCollector(), newStubSender(), tt.poll, tt.report)

			if err := a.Run(t.Context()); err == nil {
				t.Error("Run() вернул nil; ожидалась ошибка о неположительных интервалах")
			}
		})
	}
}

// TestAgentRunReportsAllMetrics — сквозная проверка цикла: за отведённое
// время агент успевает опросить рантайм и отправить весь набор метрик.
func TestAgentRunReportsAllMetrics(t *testing.T) {
	sender := newStubSender()
	a := newAgent(newTestCollector(), sender, time.Millisecond, 5*time.Millisecond)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()

	select {
	case <-sender.reports:
	case <-time.After(5 * time.Second):
		t.Fatal("агент не отправил ни одного отчёта за 5 секунд")
	}

	cancel()

	select {
	case err := <-done:
		// Отмена контекста — штатная остановка, и Run обязан о ней сообщить,
		// а не вернуть nil: main отличает её от настоящей ошибки.
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Run() вернул %v; ожидалось context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run() не завершился после отмены контекста")
	}

	sent := sender.snapshot()
	seen := make(map[string]models.Metrics, len(sent))
	for _, m := range sent {
		seen[m.ID] = m
	}

	// Список из задания: 27 метрик runtime плюс RandomValue и PollCount.
	want := []string{
		"Alloc", "BuckHashSys", "Frees", "GCCPUFraction", "GCSys", "HeapAlloc",
		"HeapIdle", "HeapInuse", "HeapObjects", "HeapReleased", "HeapSys",
		"LastGC", "Lookups", "MCacheInuse", "MCacheSys", "MSpanInuse", "MSpanSys",
		"Mallocs", "NextGC", "NumForcedGC", "NumGC", "OtherSys", "PauseTotalNs",
		"StackInuse", "StackSys", "Sys", "TotalAlloc", RandomValue, PollCount,
	}
	for _, name := range want {
		if _, ok := seen[name]; !ok {
			t.Errorf("метрика %s не отправлена", name)
		}
	}

	if poll := seen[PollCount]; poll.Delta == nil || *poll.Delta < 1 {
		t.Errorf("%s = %v; ожидалось значение не меньше 1", PollCount, poll.Delta)
	}
}

func TestAgentRunStopsOnCanceledContext(t *testing.T) {
	// Интервалы большие: единственная причина выйти из цикла — контекст.
	a := newAgent(newTestCollector(), newStubSender(), time.Hour, time.Hour)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Run() вернул %v; ожидалось context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run() не завершился с отменённым контекстом")
	}
}

func TestAgentRunKeepsGoingAfterError(t *testing.T) {
	sender := newStubSender()
	sender.setErr(errSendFailed)

	a := newAgent(newTestCollector(), sender, time.Millisecond, 5*time.Millisecond)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()

	// Сервер «поднимается» после нескольких неудачных отчётов.
	time.Sleep(20 * time.Millisecond)
	sender.setErr(nil)

	select {
	case <-sender.reports:
	case <-time.After(5 * time.Second):
		t.Fatal("агент не отправил отчёт после восстановления сервера")
	}

	cancel()
	<-done
}

// senderFunc позволяет подставить отправщика одной функцией,
// когда полноценная заглушка тесту не нужна.
type senderFunc func(ctx context.Context, batch []models.Metrics) error

func (f senderFunc) SendBatch(ctx context.Context, metrics []models.Metrics) error {
	return f(ctx, metrics)
}

var _ BatchSender = senderFunc(nil)

func TestWorkerPoolBoundsConcurrentRequests(t *testing.T) {
	var active, maxActive atomic.Int32
	started := make(chan struct{}, 16)
	release := make(chan struct{})
	sender := senderFunc(func(context.Context, []models.Metrics) error {
		n := active.Add(1)
		for {
			old := maxActive.Load()
			if n <= old || maxActive.CompareAndSwap(old, n) {
				break
			}
		}
		started <- struct{}{}
		<-release
		active.Add(-1)
		return nil
	})
	a := newAgentWithSystemStats(newTestCollector(), sender, time.Hour, 2*time.Millisecond, 2, stubSystemStats())
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("workers did not start")
		}
	}
	if got := maxActive.Load(); got != 2 {
		t.Fatalf("active sends = %d, want exactly 2", got)
	}
	cancel()
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("agent did not stop")
	}
}

// A counter is not acknowledged when a send is still outstanding or fails.
func TestBatchAckOnlyOnSuccess(t *testing.T) {
	collector := newTestCollector()
	collector.Poll()
	initial := collector.Reserve()
	if got := pollCountOf(t, initial); got != 1 {
		t.Fatalf("first delta = %d", got)
	}
	if got := pollCountOf(t, collector.Collect()); got != 1 {
		t.Fatalf("counter acknowledged before delivery: %d", got)
	}
	another := collector.Reserve()
	if got := pollCountOf(t, another); got != 0 {
		t.Fatalf("in-flight delta duplicated: %d", got)
	}
	collector.Nack(initial)
	collector.Ack(another)
	retry := collector.Reserve()
	if got := pollCountOf(t, retry); got != 1 {
		t.Fatalf("failed delta not retried: %d", got)
	}
	collector.Ack(retry)
	if got := pollCountOf(t, collector.Collect()); got != 0 {
		t.Fatalf("delivered delta remains: %d", got)
	}
}

func TestReportLoopEnqueuesOneBatch(t *testing.T) {
	collector := newTestCollector()
	collector.Poll()
	a := newAgentWithSystemStats(collector, newStubSender(), time.Hour, time.Millisecond, 1, stubSystemStats())
	jobs := make(chan []models.Metrics, 1)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { a.reportLoop(ctx, jobs); close(done) }()
	select {
	case batch := <-jobs:
		if len(batch) < 20 {
			t.Fatalf("batch only has %d metrics", len(batch))
		}
		if got := pollCountOf(t, batch); got != 1 {
			t.Fatalf("delta = %d", got)
		}
		if got := pollCountOf(t, collector.Collect()); got != 1 {
			t.Fatalf("ack before send: %d", got)
		}
		collector.Ack(batch)
	case <-time.After(time.Second):
		t.Fatal("no batch enqueued")
	}
	cancel()
	<-done
}
