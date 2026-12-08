// Package profiling provides the harness's runtime observability layer:
// process-lifetime agent metrics, span-completion aggregation, and a
// localhost-only debug server combining net/http/pprof, statsviz, and a JSON
// metrics endpoint. Every component is advisory: instrumentation failures
// degrade to stderr warnings and never alter run outcomes or exit codes.
package profiling

import (
	"math"
	"sync/atomic"
	"time"
)

// Process-lifetime counters and gauges, mirroring runtime/pprof's own
// globals: they accumulate over the life of one harness invocation.
var (
	llmRetries       atomic.Int64
	llmBackoffNs     atomic.Int64
	tokensTotal      atomic.Int64
	compactionsTotal atomic.Int64
	sandboxRuns      atomic.Int64
	sandboxTimeouts  atomic.Int64

	activeStreams    atomic.Int64
	activeAgentLoops atomic.Int64

	// contextUtilPct holds the bits of the last context-window utilization
	// estimate written (percent); semantics are last-writer-wins, per turn.
	contextUtilPct atomic.Uint64
)

// RecordRetry meters one executed retry backoff. elapsed is the time actually
// slept, not the nominal delay (jitter and cancellation make the nominal
// value misleading). Cancelled backoffs are not recorded.
func RecordRetry(elapsed time.Duration) {
	llmRetries.Add(1)
	llmBackoffNs.Add(int64(elapsed))
}

// AddTokens records token spend for one completed exchange.
func AddTokens(n int) {
	if n > 0 {
		tokensTotal.Add(int64(n))
	}
}

// RecordCompaction records one context compaction.
func RecordCompaction() { compactionsTotal.Add(1) }

// RecordSandboxRun records one completed sandboxed execution.
func RecordSandboxRun(timedOut bool) {
	sandboxRuns.Add(1)
	if timedOut {
		sandboxTimeouts.Add(1)
	}
}

// SetContextUtilization stores the latest context-window utilization percent.
func SetContextUtilization(pct float64) { contextUtilPct.Store(math.Float64bits(pct)) }

// StreamStarted/StreamStopped bracket one concurrent model stream. Pair each
// Started with exactly one deferred Stopped so every exit path balances.
func StreamStarted() { activeStreams.Add(1) }
func StreamStopped() { activeStreams.Add(-1) }

// AgentLoopStarted/AgentLoopStopped bracket one concurrent agent loop.
func AgentLoopStarted() { activeAgentLoops.Add(1) }
func AgentLoopStopped() { activeAgentLoops.Add(-1) }

// SpanStat aggregates completed spans under one key.
type SpanStat struct {
	Completions    int64   `json:"completions"`
	MeanDurationMs float64 `json:"mean_duration_ms"`
}

// Snapshot is one point-in-time export of all metrics.
type Snapshot struct {
	Timestamp        string              `json:"timestamp"`
	LLMRetries       int64               `json:"llm_retries"`
	LLMBackoffNs     int64               `json:"llm_backoff_ns"`
	TokensTotal      int64               `json:"tokens_total"`
	Compactions      int64               `json:"compactions"`
	SandboxRuns      int64               `json:"sandbox_runs"`
	SandboxTimeouts  int64               `json:"sandbox_timeouts"`
	ActiveStreams    int64               `json:"active_streams"`
	ActiveAgentLoops int64               `json:"active_agent_loops"`
	ContextUtilPct   float64             `json:"context_utilization_pct"`
	Spans            map[string]SpanStat `json:"spans"`
	Tools            map[string]SpanStat `json:"tools"`
}

// Metrics exports a point-in-time snapshot of every metric.
func Metrics() Snapshot {
	spanMu.Lock()
	spans := statsSnapshot(spanByName)
	tools := statsSnapshot(spanByTool)
	spanMu.Unlock()
	return Snapshot{
		Timestamp:        time.Now().UTC().Format(time.RFC3339),
		LLMRetries:       llmRetries.Load(),
		LLMBackoffNs:     llmBackoffNs.Load(),
		TokensTotal:      tokensTotal.Load(),
		Compactions:      compactionsTotal.Load(),
		SandboxRuns:      sandboxRuns.Load(),
		SandboxTimeouts:  sandboxTimeouts.Load(),
		ActiveStreams:    activeStreams.Load(),
		ActiveAgentLoops: activeAgentLoops.Load(),
		ContextUtilPct:   math.Float64frombits(contextUtilPct.Load()),
		Spans:            spans,
		Tools:            tools,
	}
}

// Reset zeroes all metrics. Intended for tests; not safe under live load.
func Reset() {
	llmRetries.Store(0)
	llmBackoffNs.Store(0)
	tokensTotal.Store(0)
	compactionsTotal.Store(0)
	sandboxRuns.Store(0)
	sandboxTimeouts.Store(0)
	activeStreams.Store(0)
	activeAgentLoops.Store(0)
	contextUtilPct.Store(0)
	spanMu.Lock()
	spanByName = map[string]*spanCounts{}
	spanByTool = map[string]*spanCounts{}
	spanMu.Unlock()
}
