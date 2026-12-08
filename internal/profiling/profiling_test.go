package profiling

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"harness/internal/telemetry"
)

func TestCountersAndReset(t *testing.T) {
	Reset()
	RecordRetry(1500 * time.Millisecond)
	AddTokens(1200)
	AddTokens(-5) // negative spend is ignored
	RecordCompaction()
	RecordSandboxRun(true)
	RecordSandboxRun(false)
	StreamStarted()
	AgentLoopStarted()
	SetContextUtilization(42.5)

	s := Metrics()
	if got := s.LLMRetries; got != 1 {
		t.Errorf("LLMRetries = %d, want 1", got)
	}
	if got := s.LLMBackoffNs; got != int64(1500*time.Millisecond) {
		t.Errorf("LLMBackoffNs = %d, want %d", got, int64(1500*time.Millisecond))
	}
	if got := s.TokensTotal; got != 1200 {
		t.Errorf("TokensTotal = %d, want 1200", got)
	}
	if got := s.Compactions; got != 1 {
		t.Errorf("Compactions = %d, want 1", got)
	}
	if got := s.SandboxRuns; got != 2 {
		t.Errorf("SandboxRuns = %d, want 2", got)
	}
	if got := s.SandboxTimeouts; got != 1 {
		t.Errorf("SandboxTimeouts = %d, want 1", got)
	}
	if got := s.ActiveStreams; got != 1 {
		t.Errorf("ActiveStreams = %d, want 1", got)
	}
	if got := s.ActiveAgentLoops; got != 1 {
		t.Errorf("ActiveAgentLoops = %d, want 1", got)
	}
	if got := s.ContextUtilPct; got != 42.5 {
		t.Errorf("ContextUtilPct = %v, want 42.5", got)
	}

	StreamStopped()
	AgentLoopStopped()
	Reset()
	s = Metrics()
	if s.LLMRetries != 0 || s.LLMBackoffNs != 0 || s.TokensTotal != 0 || s.Compactions != 0 ||
		s.SandboxRuns != 0 || s.SandboxTimeouts != 0 || s.ActiveStreams != 0 ||
		s.ActiveAgentLoops != 0 || s.ContextUtilPct != 0 {
		t.Errorf("after Reset, nonzero metrics: %#v", s)
	}
	if len(s.Spans) != 0 || len(s.Tools) != 0 {
		t.Errorf("after Reset, aggregation maps not empty")
	}
}

func TestSpanAggregationConcurrent(t *testing.T) {
	Reset()
	start := time.Now().Add(-time.Millisecond)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			OnSpan(telemetry.Record{
				Name:       fmt.Sprintf("agent.tool.tool%d", i%7),
				Start:      start,
				End:        start.Add(time.Millisecond),
				Attributes: map[string]any{"tool.name": fmt.Sprintf("tool%d", i%7)},
			})
		}(i)
	}
	wg.Wait()

	s := Metrics()
	var toolTotal, spanTotal int64
	for _, st := range s.Tools {
		toolTotal += st.Completions
	}
	for _, st := range s.Spans {
		spanTotal += st.Completions
	}
	if toolTotal != 64 || spanTotal != 64 {
		t.Fatalf("totals = tools %d, spans %d; want 64/64", toolTotal, spanTotal)
	}
	if got := s.Tools["tool0"].Completions; got != 10 { // 64 = 7*9+1
		t.Errorf("tool0 completions = %d, want 10", got)
	}
	if got := s.Tools["tool1"].Completions; got != 9 {
		t.Errorf("tool1 completions = %d, want 9", got)
	}
	if got := s.Spans["agent.tool.tool0"].Completions; got != 10 {
		t.Errorf("span-name completions = %d, want 10", got)
	}
	// One millisecond per completion => ~1ms mean (allow timer skew).
	if got := s.Tools["tool0"].MeanDurationMs; got < 0.9 || got > 1.1 {
		t.Errorf("mean duration = %vms, want ~1ms", got)
	}
}

func TestSpanKeyCap(t *testing.T) {
	Reset()
	total := spanKeyCap + 100
	start := time.Now()
	for i := 0; i < total; i++ {
		OnSpan(telemetry.Record{Name: fmt.Sprintf("unique-%d", i), Start: start, End: start})
	}
	s := Metrics()
	// The cap-th key fills the last slot; everything after folds in.
	if got := len(s.Spans); got != spanKeyCap+1 { // capped keys + "other"
		t.Fatalf("span key count = %d, want %d", got, spanKeyCap+1)
	}
	if got := s.Spans["other"].Completions; got != 100 {
		t.Errorf("overflow bucket = %d, want 100", got)
	}
	if _, present := s.Spans["unique-0"]; !present {
		t.Errorf("unique-0 missing from aggregation")
	}
}

func TestSpanEdgeCases(t *testing.T) {
	Reset()
	OnSpan(telemetry.Record{Start: time.Now()})                                             // unnamed, nil attributes
	OnSpan(telemetry.Record{Name: "x", Start: time.Now(), End: time.Now().Add(-time.Hour)}) // negative duration
	s := Metrics()
	if _, ok := s.Spans["(unnamed)"]; !ok {
		t.Errorf("unnamed span not folded under (unnamed)")
	}
	if got := meanMs(nil); got != 0 {
		t.Errorf("meanMs(nil) = %v, want 0", got)
	}
	if got := meanMs(&spanCounts{}); got != 0 {
		t.Errorf("meanMs(empty) = %v, want 0", got)
	}
}
