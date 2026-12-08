package profiling

import (
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/http"
	"runtime"
	"sync"

	// Side effect: registers the /debug/pprof/<name> data endpoints on
	// http.DefaultServeMux that registerPprof delegates to.
	_ "net/http/pprof"

	"github.com/arl/statsviz"
)

// Start brings up the localhost-only debug server at addr and returns a stop
// function. addr "" disables the server silently. Every failure degrades:
// warn receives the notice (wire it to stderr) and the run continues; the
// returned stop is always non-nil and idempotent, including when no server
// came up at all.
func Start(addr string, warn func(format string, args ...any)) func() {
	var (
		ln   net.Listener
		srv  *statsviz.Server
		once sync.Once
	)
	stop := func() {
		once.Do(func() {
			if srv != nil {
				_ = srv.Close()
			}
			if ln != nil {
				_ = ln.Close()
			}
		})
	}
	if addr == "" {
		return stop
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || !isLoopbackHost(host) {
		warn("debug addr %q is not a loopback address; debug server disabled", addr)
		return stop
	}
	ln, err = net.Listen("tcp", addr)
	if err != nil {
		// Concurrent runs contend on the fixed port; degrade onto an
		// ephemeral one rather than dropping observability entirely.
		fallback, ferr := net.Listen("tcp", "127.0.0.1:0")
		if ferr != nil {
			warn("debug server disabled: %v (ephemeral fallback also failed: %v)", err, ferr)
			return stop
		}
		warn("debug port %s busy (%v); serving on ephemeral %s", addr, err, fallback.Addr())
		ln = fallback
	}
	mux := http.NewServeMux()
	registerPprof(mux)
	if srv0, serr := statsviz.NewServer(agentPlotOptions(warn)...); serr != nil {
		warn("statsviz disabled: %v (pprof remains available)", serr)
	} else {
		srv = srv0
		srv.Register(mux)
	}
	mux.HandleFunc("/debug/harness/metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(Metrics())
	})
	runtime.SetBlockProfileRate(100000) // sample blocking events >= 100µs
	runtime.SetMutexProfileFraction(10) // sample 1 in 10 mutex contentions
	go func() {
		if err := http.Serve(ln, mux); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
			warn("debug server: %v", err)
		}
	}()
	return stop
}

func isLoopbackHost(host string) bool {
	switch host {
	case "127.0.0.1", "::1", "localhost":
		return true
	}
	return false
}

// registerPprof delegates the whole /debug/pprof/ subtree to
// http.DefaultServeMux: net/http/pprof's init registers every data endpoint
// (goroutine, heap, allocs, block, ...) under exact "/debug/pprof/<name>"
// patterns there, and a subtree pattern alone would route them to the HTML
// index instead of the profile data.
func registerPprof(mux *http.ServeMux) {
	mux.Handle("/debug/pprof/", http.DefaultServeMux)
}

// agentPlotOptions builds the agent-specific statsviz time series. Each config
// is pre-validated: statsviz otherwise fails NewServer all-or-nothing, and a
// dropped plot must not take down the built-in runtime plots. Getters are
// pure atomic reads — NaN/Inf-free and panic-free — because statsviz
// evaluates them inside its own collector goroutine.
func agentPlotOptions(warn func(format string, args ...any)) []statsviz.Option {
	defs := []statsviz.TimeSeriesPlotConfig{
		{
			Name:  "Agent Streams",
			Title: "Concurrent model streams",
			Series: []statsviz.TimeSeries{
				{Name: "active", GetValue: func() float64 { return float64(activeStreams.Load()) }},
			},
		},
		{
			Name:  "Agent Loops",
			Title: "Concurrent agent loops",
			Series: []statsviz.TimeSeries{
				{Name: "active", GetValue: func() float64 { return float64(activeAgentLoops.Load()) }},
			},
		},
		{
			Name:  "Agent Tokens",
			Title: "Cumulative token spend",
			Series: []statsviz.TimeSeries{
				{Name: "cumulative", GetValue: func() float64 { return float64(tokensTotal.Load()) }},
			},
		},
		{
			Name:  "Agent Retries",
			Title: "Cumulative provider retries",
			Series: []statsviz.TimeSeries{
				{Name: "cumulative", GetValue: func() float64 { return float64(llmRetries.Load()) }},
			},
		},
		{
			Name:  "Agent Compactions",
			Title: "Cumulative context compactions",
			Series: []statsviz.TimeSeries{
				{Name: "cumulative", GetValue: func() float64 { return float64(compactionsTotal.Load()) }},
			},
		},
		{
			Name:  "Agent Sandbox Timeouts",
			Title: "Cumulative sandbox execution timeouts",
			Series: []statsviz.TimeSeries{
				{Name: "cumulative", GetValue: func() float64 { return float64(sandboxTimeouts.Load()) }},
			},
		},
		{
			Name:       "Agent Context",
			Title:      "Context window utilization (last estimate)",
			YAxisTitle: "%",
			Series: []statsviz.TimeSeries{
				{Name: "utilization", GetValue: func() float64 { return math.Float64frombits(contextUtilPct.Load()) }},
			},
		},
	}
	var opts []statsviz.Option
	for _, cfg := range defs {
		p, err := cfg.Build()
		if err != nil {
			warn("statsviz plot %q dropped: %v", cfg.Name, err)
			continue
		}
		opts = append(opts, statsviz.TimeseriesPlot(p))
	}
	return opts
}
