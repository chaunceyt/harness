package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"harness/internal/history"
)

var uuidv4Re = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func decodeRecord(t *testing.T, home string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(home, ".harness", "history.jsonl"))
	if err != nil {
		t.Fatalf("read history: %v", err)
	}
	var rec map[string]any
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("unmarshal history: %v", err)
	}
	return rec
}

func checkCore(t *testing.T, rec map[string]any, task string) {
	t.Helper()
	if !uuidv4Re.MatchString(asString(t, rec["sessionId"])) {
		t.Errorf("sessionId %v", rec["sessionId"])
	}
	if ts, _ := rec["timestamp"].(float64); ts <= 0 {
		t.Errorf("timestamp %v", rec["timestamp"])
	}
	cwd, _ := os.Getwd()
	if rec["project"] != cwd {
		t.Errorf("project %v, want %v", rec["project"], cwd)
	}
	if task != "" && rec["display"] == "" {
		t.Errorf("display empty for task submission")
	}
}

func TestRecordSubmissionSingleLine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var diag strings.Builder
	recordSubmission(submission{Task: "summarize the incident", Vector: "task", Mode: "qa", Judge: true}, history.NewID(), &diag)

	rec := decodeRecord(t, home)
	checkCore(t, rec, "summarize the incident")
	if rec["display"] != "summarize the incident" {
		t.Errorf("display %v", rec["display"])
	}
	if pc, _ := rec["pastedContents"].(map[string]any); len(pc) != 0 {
		t.Errorf("pastedContents %v", pc)
	}
	if rec["vector"] != "task" {
		t.Errorf("vector %v", rec["vector"])
	}
	if rec["mode"] != "qa" {
		t.Errorf("mode %v", rec["mode"])
	}
	if rec["judge"] != true {
		t.Errorf("judge %v", rec["judge"])
	}
	if _, present := rec["plan"]; present {
		t.Errorf("plan key must be omitted when empty")
	}
	if diag.String() != "" {
		t.Errorf("unexpected diagnostics: %s", diag.String())
	}
}

func TestRecordSubmissionMultiLine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	task := "Getting the following error\nline two\nline three\nFix."
	var diag strings.Builder
	recordSubmission(submission{Task: task, Vector: "task", Mode: "coder"}, history.NewID(), &diag)

	rec := decodeRecord(t, home)
	checkCore(t, rec, task)
	if want := "[Pasted text #1 +4 lines]"; rec["display"] != want {
		t.Errorf("display %v, want %v", rec["display"], want)
	}
	pc, _ := rec["pastedContents"].(map[string]any)
	entry, _ := pc["1"].(map[string]any)
	if entry == nil {
		t.Fatalf("pastedContents[1] missing: %v", pc)
	}
	if entry["id"] != float64(1) || entry["type"] != "text" || entry["content"] != task {
		t.Errorf("pastedContents[1] = %v", entry)
	}
	if rec["judge"] != false {
		t.Errorf("judge %v", rec["judge"])
	}
}

func TestRecordSubmissionPlanVector(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	plan := "eval/fixtures/competitions/debate-remote-work.json"
	var diag strings.Builder
	recordSubmission(submission{Plan: plan, Vector: "compete", Mode: "coder", Judge: true}, history.NewID(), &diag)

	rec := decodeRecord(t, home)
	checkCore(t, rec, "")
	if rec["display"] != plan {
		t.Errorf("display %v, want plan path", rec["display"])
	}
	if pc, _ := rec["pastedContents"].(map[string]any); len(pc) != 0 {
		t.Errorf("pastedContents %v", pc)
	}
	if rec["vector"] != "compete" || rec["plan"] != plan {
		t.Errorf("vector %v / plan %v", rec["vector"], rec["plan"])
	}
	if rec["judge"] != true {
		t.Errorf("judge %v", rec["judge"])
	}
}

func TestRecordSubmissionTaskWithPlan(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	task := "triage the failing deployment\nwith recent events attached"
	var diag strings.Builder
	recordSubmission(submission{Task: task, Vector: "workflow", Plan: "gate.json", Mode: "automator"}, history.NewID(), &diag)

	rec := decodeRecord(t, home)
	checkCore(t, rec, task)
	if want := "[Pasted text #1 +2 lines]"; rec["display"] != want {
		t.Errorf("display %v, want %v", rec["display"], want)
	}
	if rec["vector"] != "workflow" || rec["plan"] != "gate.json" {
		t.Errorf("vector %v / plan %v", rec["vector"], rec["plan"])
	}
	if rec["mode"] != "automator" {
		t.Errorf("mode %v", rec["mode"])
	}
}

func TestRecordSubmissionFaultIsAdvisory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// A regular file at the .harness path makes MkdirAll fail deterministically.
	if err := os.WriteFile(filepath.Join(home, ".harness"), []byte("x"), 0o644); err != nil {
		t.Fatalf("seed fault: %v", err)
	}
	var diag strings.Builder
	recordSubmission(submission{Task: "task", Vector: "task"}, history.NewID(), &diag)
	if !strings.Contains(diag.String(), "harness: history:") {
		t.Errorf("expected advisory diagnostic, got %q", diag.String())
	}
}

func asString(t *testing.T, v any) string {
	t.Helper()
	s, _ := v.(string)
	return s
}
