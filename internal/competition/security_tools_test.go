package competition

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness/internal/llm"
)

func TestSecurityExternalToolMediatedReview(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "endpoint.go"),
		[]byte("package main\n\nconst MARKER = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p0 := newFake("a", "FINDING-ALPHA").withCalls(0, llm.ToolCall{
		ID:        "c1",
		Name:      "fs_search",
		Arguments: json.RawMessage(`{"pattern":"MARKER"}`),
	})
	p1 := newFake("b", "BETA-PROSE")
	sink := &recSink{}
	rt := runtimeWith(p0, p1, nil, sink)
	plan := Plan{
		Kind:     KindSecurity,
		Objective: "Report the most critical security issue.",
		Code:     "Project code is under " + dir,
		CodeRoot: dir,
	}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.StoppedBy != "completed" || rep.Rounds != 1 {
		t.Fatalf("stopped=%s rounds=%d, want completed/1", rep.StoppedBy, rep.Rounds)
	}
	// Tool-mediated review: the exploring participant made two model calls
	// (probe, then report); the prose participant one.
	if len(p0.reqs) != 2 || len(p1.reqs) != 1 {
		t.Fatalf("call counts: a=%d b=%d, want 2/1", len(p0.reqs), len(p1.reqs))
	}
	// Tool specs confined to the inspection posture.
	var toolNames []string
	for _, ts := range p0.reqs[0].Tools {
		toolNames = append(toolNames, ts.Name)
	}
	if len(toolNames) != 2 || !contains(toolNames, "fs_read") || !contains(toolNames, "fs_search") {
		t.Fatalf("tool specs: %v, want fs_read+fs_search", toolNames)
	}
	// Reviewer system prompt carries the inspection directive only on this path.
	if p0.reqs[0].System != securityReviewerSystem+reviewToolsDirective {
		t.Error("tool-path reviewer: wrong system prompt")
	}
	if p1.reqs[0].System != securityReviewerSystem+reviewToolsDirective {
		t.Error("prose participant under external artifact: wrong system prompt")
	}
	// The probe's observation reached the model on the follow-up turn.
	msgs := p0.reqs[1].Messages
	if len(msgs) != 3 {
		t.Fatalf("follow-up context: %d messages, want 3", len(msgs))
	}
	if len(msgs[1].ToolCalls) != 1 || msgs[1].ToolCalls[0].Name != "fs_search" {
		t.Fatalf("assistant probe not recorded: %+v", msgs[1].ToolCalls)
	}
	if len(msgs[2].ToolResults) != 1 || msgs[2].ToolResults[0].IsError ||
		!strings.Contains(msgs[2].ToolResults[0].Content, "endpoint.go") {
		t.Fatalf("tool observation: %+v", msgs[2].ToolResults)
	}
	// Final report lands in the shared record, per participant.
	if len(rep.Turns) != 2 || rep.Turns[0].Text != "FINDING-ALPHA" || rep.Turns[1].Text != "BETA-PROSE" {
		t.Fatalf("turns: %+v", rep.Turns)
	}
	// Surface: tool activity reached the sink.
	if !contains(sink.toolCalls, "fs_search") {
		t.Fatalf("sink tool calls: %v", sink.toolCalls)
	}
	if len(sink.toolResults) != 1 || sink.toolResults[0].isErr ||
		!strings.Contains(sink.toolResults[0].content, "endpoint.go") {
		t.Fatalf("sink tool results: %+v", sink.toolResults)
	}
	// Reviewer context names the workspace root.
	if u := userText(p0.reqs, 0); !strings.Contains(u, dir) {
		t.Errorf("reviewer context missing artifact root")
	}
}

func TestSecurityExternalTurnExhaustionFaults(t *testing.T) {
	dir := t.TempDir()
	loop := llm.ToolCall{ID: "c1", Name: "fs_search", Arguments: json.RawMessage(`{"pattern":"NOPE"}`)}
	p0 := newFake("a").loopCalls(loop)
	p1 := newFake("b").loopCalls(loop)
	sink := &recSink{}
	rt := runtimeWith(p0, p1, nil, sink)
	plan := Plan{Kind: KindSecurity, Objective: "o", Code: "c", CodeRoot: dir}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.StoppedBy != "aborted" {
		t.Fatalf("stopped=%s, want aborted", rep.StoppedBy)
	}
	for _, pr := range rep.Participants {
		if pr.Status != "faulted" {
			t.Errorf("participant %s status=%s, want faulted", pr.ID, pr.Status)
		}
	}
	if len(p0.reqs) != maxReviewTurns {
		t.Fatalf("exhaustion bound: %d calls, want %d", len(p0.reqs), maxReviewTurns)
	}
	if !sink.has("competition.fault") {
		t.Fatalf("fault events missing: %v", sink.kind)
	}
}

func TestValidateCodeRoot(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		root string
		want bool
	}{
		{root: "", want: true},
		{root: "relative/path", want: false},
		{root: filepath.Join(dir, "absent"), want: false},
		{root: dir, want: true},
	}
	for i, c := range cases {
		plan := Plan{Kind: KindSecurity, Objective: "o", Code: "x", CodeRoot: c.root}
		if err := plan.Validate(); (err == nil) != c.want {
			t.Errorf("case %d (root=%q): err=%v, want error=%v", i, c.root, err, !c.want)
		}
	}
	// Non-directory root is rejected.
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := Plan{Kind: KindSecurity, Objective: "o", Code: "x", CodeRoot: file}
	if err := plan.Validate(); err == nil {
		t.Fatal("validate: want error for non-directory code_root")
	}
	// Non-security kinds ignore the field.
	plan = Plan{Kind: KindDebate, Objective: "o", Affirmative: "a"}
	if err := plan.Validate(); err != nil {
		t.Fatalf("debate validate: %v", err)
	}
}

func TestMaterializeArtifact(t *testing.T) {
	dir := t.TempDir()
	must := func(rel string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, rel), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must("a.go", []byte("package main\nconst ALPHA = 1\n"))
	must("sub/b.go", []byte("package sub\nconst BETA = 2\n"))
	must("bin.dat", []byte{0xff, 0xfe, 0xfd, 0x00})
	must("huge.go", make([]byte, 70<<10))
	out, err := MaterializeArtifact(dir)
	if err != nil {
		t.Fatalf("MaterializeArtifact: %v", err)
	}
	for _, want := range []string{"=== a.go ===", "ALPHA", "=== sub/b.go ===", "BETA"} {
		if !strings.Contains(out, want) {
			t.Errorf("materialization missing %q", want)
		}
	}
	for _, absent := range []string{"=== bin.dat ===", "=== huge.go ==="} {
		if strings.Contains(out, absent) {
			t.Errorf("materialization must not inline %q", absent)
		}
	}
	if !strings.Contains(out, "bin.dat") || !strings.Contains(out, "huge.go (oversize)") {
		t.Errorf("omission trailer incomplete:\n%s", out)
	}
}

func TestMaterializeArtifactBudgetTruncates(t *testing.T) {
	dir := t.TempDir()
	page := make([]byte, 9<<10)
	for i := range page {
		page[i] = 'x'
	}
	for i := 0; i < 40; i++ {
		if err := os.WriteFile(filepath.Join(dir, string(rune('a'+i%26))+string(rune('0'+i/26))+".go"), page, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := MaterializeArtifact(dir)
	if err != nil {
		t.Fatalf("MaterializeArtifact: %v", err)
	}
	if !strings.Contains(out, "(budget)") {
		t.Fatal("budget exhaustion not surfaced in trailer")
	}
}

func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}
