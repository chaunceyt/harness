package profiling

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

var testHTTP = &http.Client{Timeout: 5 * time.Second}

func get(t *testing.T, addr, path string) (int, string) {
	t.Helper()
	resp, err := testHTTP.Get("http://" + addr + path)
	if err != nil {
		t.Fatalf("GET %s%s: %v", addr, path, err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 1<<20)
	n, _ := resp.Body.Read(buf)
	return resp.StatusCode, string(buf[:n])
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("freeAddr: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func TestStartExplicitPort(t *testing.T) {
	Reset()
	addr := freeAddr(t)
	var warns []string
	stop := Start(addr, func(f string, a ...any) { warns = append(warns, fmt.Sprintf(f, a...)) })
	defer stop()

	code, body := get(t, addr, "/debug/harness/metrics")
	if code != 200 {
		t.Fatalf("metrics status = %d, want 200", code)
	}
	var snap Snapshot
	if err := json.Unmarshal([]byte(body), &snap); err != nil {
		t.Fatalf("metrics JSON: %v\n%s", err, body)
	}
	if snap.Timestamp == "" {
		t.Errorf("metrics timestamp empty")
	}

	code, body = get(t, addr, "/debug/pprof/goroutine")
	if code != 200 || body == "" {
		t.Errorf("pprof goroutine: status %d, %d bytes; want 200 with profile data", code, len(body))
	}
	if code, _ = get(t, addr, "/debug/pprof/"); code != 200 {
		t.Errorf("pprof index status = %d, want 200", code)
	}
	if code, body = get(t, addr, "/debug/statsviz/"); code != 200 || body == "" {
		t.Errorf("statsviz UI: status %d, %d bytes; want 200 with content", code, len(body))
	}

	if len(warns) != 0 {
		t.Fatalf("unexpected warnings: %v", warns)
	}
	stop()
	stop() // idempotent
}

func TestStartPortContentionFallsBack(t *testing.T) {
	Reset()
	addr := freeAddr(t)
	hold, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("hold listener: %v", err)
	}
	defer hold.Close()

	var warns []string
	stop := Start(addr, func(f string, a ...any) { warns = append(warns, fmt.Sprintf(f, a...)) })
	defer stop()

	if len(warns) != 1 || !strings.Contains(warns[0], "ephemeral") {
		t.Fatalf("contention warnings = %q, want one naming the ephemeral port", warns)
	}
	// The notice carries the fallback address; probe it end to end.
	fallbackAddr := strings.TrimSpace(warns[0][strings.LastIndex(warns[0], " ")+1:])
	code, _ := get(t, fallbackAddr, "/debug/harness/metrics")
	if code != 200 {
		t.Errorf("fallback metrics status = %d, want 200", code)
	}
}

func TestStartRejectsNonLoopback(t *testing.T) {
	var warns []string
	stop := Start("10.0.0.1:6060", func(f string, a ...any) { warns = append(warns, fmt.Sprintf(f, a...)) })
	defer stop()
	if len(warns) != 1 || !strings.Contains(warns[0], "not a loopback") {
		t.Fatalf("warnings = %q, want loopback refusal", warns)
	}
}

func TestStartDisabled(t *testing.T) {
	var warns []string
	stop := Start("", func(f string, a ...any) { warns = append(warns, f) })
	stop()
	stop()
	if len(warns) != 0 {
		t.Fatalf("disabled warnings = %q, want none", warns)
	}
}
