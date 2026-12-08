package profiling

import (
	"sync"
	"time"

	"harness/internal/telemetry"
)

// spanKeyCap bounds aggregation-map growth: span names and tool names derive
// partly from model output (untrusted), so beyond the cap new keys fold into
// a single overflow bucket rather than growing the map unboundedly.
const spanKeyCap = 512

type spanCounts struct {
	completions int64
	durationNs  int64
}

var (
	spanMu     sync.Mutex
	spanByName = map[string]*spanCounts{}
	spanByTool = map[string]*spanCounts{}
)

// recordSpan folds one completion under key into m. The caller holds spanMu.
func recordSpan(m map[string]*spanCounts, key string, d time.Duration) {
	if key == "" {
		key = "(unnamed)"
	}
	c, ok := m[key]
	if !ok {
		if len(m) >= spanKeyCap {
			key = "other"
		}
		c, ok = m[key]
		if !ok {
			c = &spanCounts{}
			m[key] = c
		}
	}
	c.completions++
	c.durationNs += int64(d)
}

// OnSpan is the telemetry exporter: invoked synchronously at span End with
// the completed record. Updates are map writes under one mutex — one lock
// acquisition per completed span, never blocking on external state.
func OnSpan(rec telemetry.Record) {
	d := rec.End.Sub(rec.Start)
	tool, _ := rec.Attributes["tool.name"].(string)
	spanMu.Lock()
	recordSpan(spanByName, rec.Name, d)
	if tool != "" {
		recordSpan(spanByTool, tool, d)
	}
	spanMu.Unlock()
}

func meanMs(c *spanCounts) float64 {
	if c == nil || c.completions == 0 {
		return 0
	}
	// Finite for any reachable durationNs (int64 ns overflows at ~292 years).
	return float64(c.durationNs) / float64(c.completions) / 1e6
}

func statsSnapshot(m map[string]*spanCounts) map[string]SpanStat {
	out := make(map[string]SpanStat, len(m))
	for k, c := range m {
		out[k] = SpanStat{Completions: c.completions, MeanDurationMs: meanMs(c)}
	}
	return out
}
