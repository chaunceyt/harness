package competition

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"harness/internal/llm"
)

// fakeProvider scripts completions and records every request it receives.
type fakeProvider struct {
	name        string
	next        int
	texts       []string
	cyclic      bool
	jsonCyc     string
	errAt       map[int]bool
	callsAt     map[int][]llm.ToolCall
	cyclicCalls bool
	turns       int
	reqs        []llm.Request
}

func newFake(name string, texts ...string) *fakeProvider {
	return &fakeProvider{name: name, texts: texts, errAt: map[int]bool{}}
}

// withCalls scripts whole tool calls for one turn index.
func (f *fakeProvider) withCalls(turn int, calls ...llm.ToolCall) *fakeProvider {
	f.callsAt = map[int][]llm.ToolCall{turn: calls}
	return f
}

// loopCalls scripts the same tool calls on every turn (loop exhaustion).
func (f *fakeProvider) loopCalls(calls ...llm.ToolCall) *fakeProvider {
	f.cyclicCalls = true
	f.callsAt = map[int][]llm.ToolCall{0: calls}
	return f
}

// scriptedCalls returns the tool calls scripted for the turn at the given
// absolute index; call scripting does not consume text indices.
func (f *fakeProvider) scriptedCalls(turn int) []llm.ToolCall {
	if f.cyclicCalls {
		return f.callsAt[0]
	}
	return f.callsAt[turn]
}

func (f *fakeProvider) Name() string { return f.name }

func (f *fakeProvider) Stream(ctx context.Context, req llm.Request) (<-chan llm.Event, error) {
	f.reqs = append(f.reqs, req)
	turn := f.turns
	f.turns++
	ch := make(chan llm.Event, 16)
	if f.errAt[f.next] {
		f.next++
		ch <- llm.Event{Type: llm.EventError, Err: fmt.Errorf("scripted fault")}
		close(ch)
		return ch, nil
	}
	if calls := f.scriptedCalls(turn); len(calls) > 0 {
		for i, call := range calls {
			args := string(call.Arguments)
			if args == "" {
				args = "{}"
			}
			ch <- llm.Event{Type: llm.EventToolDelta, Tool: &llm.ToolDelta{
				Index: i, ID: call.ID, Name: call.Name, Args: args,
			}}
		}
		ch <- llm.Event{Type: llm.EventDone, FinishReason: llm.FinishToolCalls}
		close(ch)
		return ch, nil
	}
	var t string
	switch {
	case f.cyclic && f.jsonCyc != "":
		t = f.jsonCyc
	case f.cyclic:
		t = fmt.Sprintf("cycle-%d", f.next)
	case f.next < len(f.texts):
		t = f.texts[f.next]
	}
	f.next++
	ch <- llm.Event{Type: llm.EventTextDelta, Text: t}
	ch <- llm.Event{Type: llm.EventDone, FinishReason: llm.FinishStop}
	close(ch)
	return ch, nil
}

// recSink records named events for assertions.
type recSink struct {
	kind        []string
	detail      []map[string]any
	toolCalls   []string
	toolResults []recToolResult
}

type recToolResult struct {
	name    string
	content string
	isErr   bool
}

func (s *recSink) OnTextDelta(string) {}

func (s *recSink) OnToolCall(name string, args json.RawMessage) {
	s.toolCalls = append(s.toolCalls, name)
}

func (s *recSink) OnToolResult(name, content string, isErr bool) {
	s.toolResults = append(s.toolResults, recToolResult{name, content, isErr})
}

func (s *recSink) OnEvent(kind string, detail map[string]any) {
	s.kind = append(s.kind, kind)
	s.detail = append(s.detail, detail)
}

func (s *recSink) has(kind string) bool {
	for _, k := range s.kind {
		if k == kind {
			return true
		}
	}
	return false
}

func userText(reqs []llm.Request, i int) string { return reqs[i].Messages[0].Text }

func runtimeWith(p0, p1 llm.Provider, judge JudgeScore, sink *recSink) Runtime {
	return Runtime{
		Participants: []Client{
			{ID: "primary", Provider: p0, Model: "model-a"},
			{ID: "compete", Provider: p1, Model: "model-b"},
		},
		Judge: judge,
		Sink:  sink,
	}
}

func TestDebateTurnOrderAndTranscript(t *testing.T) {
	p0, p1 := newFake("a", "P1", "P2"), newFake("b", "O1", "O2")
	sink := &recSink{}
	rt := runtimeWith(p0, p1, nil, sink)
	plan := Plan{
		Kind:        KindDebate,
		Objective:   "Is remote work the default?",
		Affirmative: "Remote work should be the default arrangement.",
		Rounds:      2,
	}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.StoppedBy != "completed" || rep.Rounds != 2 {
		t.Fatalf("stopped=%s rounds=%d", rep.StoppedBy, rep.Rounds)
	}
	if len(p0.reqs) != 2 || len(p1.reqs) != 2 {
		t.Fatalf("call counts: a=%d b=%d", len(p0.reqs), len(p1.reqs))
	}
	// Role discipline: each participant's calls carry its own system prompt.
	for i, r := range p0.reqs {
		if r.System != debateProponentSystem {
			t.Errorf("proponent call %d: wrong system prompt", i)
		}
	}
	for i, r := range p1.reqs {
		if r.System != debateOpponentSystem {
			t.Errorf("opponent call %d: wrong system prompt", i)
		}
	}
	// Strict alternation and transcript visibility: each later call sees
	// everything before it and nothing after.
	if strings.Contains(userText(p0.reqs, 0), "Transcript so far") {
		t.Error("opening turn must carry no transcript")
	}
	checks := []struct {
		reqs   []llm.Request
		i      int
		must   []string
		mustnt []string
	}{
		{p0.reqs, 1, []string{"P1", "O1"}, []string{"P2"}}, // proponent r2
		{p1.reqs, 0, []string{"P1"}, []string{"O1", "P2"}}, // opponent r1
		{p1.reqs, 1, []string{"P1", "O1", "P2"}, nil},      // opponent r2
	}
	for _, c := range checks {
		u := userText(c.reqs, c.i)
		for _, want := range c.must {
			if !strings.Contains(u, want) {
				t.Errorf("context missing %q", want)
			}
		}
		for _, ban := range c.mustnt {
			if strings.Contains(u, ban) {
				t.Errorf("context must not include %q", ban)
			}
		}
	}
	// Transcript ordering: proponent first in every round.
	for r := 0; r < len(rep.Turns); r++ {
		wantRole := RoleProponent
		if r%2 == 1 {
			wantRole = RoleOpponent
		}
		if rep.Turns[r].Role != wantRole {
			t.Errorf("turn %d: role %s, want %s", r, rep.Turns[r].Role, wantRole)
		}
	}
	if rep.Winner != "" {
		t.Errorf("debate winner must be undetermined absent the judge, got %q", rep.Winner)
	}
	if !sink.has("competition.start") || !sink.has("competition.finish") || !sink.has("competition.turn") {
		t.Errorf("audit events missing: %v", sink.kind)
	}
}

func TestDebateFaultAborts(t *testing.T) {
	p0, p1 := newFake("a"), newFake("b")
	p0.errAt[0] = true
	p1.errAt[0] = true
	sink := &recSink{}
	rt := runtimeWith(p0, p1, nil, sink)
	plan := Plan{Kind: KindDebate, Objective: "o", Affirmative: "a", Rounds: 3}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.StoppedBy != "aborted" || rep.Rounds != 1 {
		t.Fatalf("stopped=%s rounds=%d, want aborted/1", rep.StoppedBy, rep.Rounds)
	}
	if rep.Participants[0].Status != "faulted" || rep.Participants[1].Status != "faulted" {
		t.Fatalf("statuses: %s/%s", rep.Participants[0].Status, rep.Participants[1].Status)
	}
	if len(sink.kind) == 0 || !sink.has("competition.fault") {
		t.Fatalf("fault events missing: %v", sink.kind)
	}
}

func TestMarketPayoffArithmetic(t *testing.T) {
	alloc := func(segments ...string) string {
		var items []string
		for _, s := range segments {
			if name, units, ok := strings.Cut(s, "="); ok {
				items = append(items, fmt.Sprintf(`{"segment":%q,"units":%d}`, name, atoi(units)))
			}
		}
		return fmt.Sprintf(`{"allocations":[%s]}`, strings.Join(items, ","))
	}
	script := []string{
		alloc("energy=10"),          // r1 agent0
		alloc("energy=10"),          // r1 agent1: contested, agent0 priority
		alloc("data=6"),             // r2 agent0
		alloc("energy=5", "data=6"), // r2 agent1: clamped to energy=5,data=5
	}
	p0, p1 := newFake("a", script[0], script[2]), newFake("b", script[1], script[3])
	sink := &recSink{}
	rt := runtimeWith(p0, p1, nil, sink)
	plan := Plan{
		Kind: KindMarket, Objective: "o", Rounds: 2, Budget: 20,
		Segments: []Segment{
			{Name: "energy", Demand: 10, Value: 2.0},
			{Name: "data", Demand: 6, Value: 3.0},
		},
	}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.StoppedBy != "completed" {
		t.Fatalf("stopped=%s: %s", rep.StoppedBy, rep.Detail)
	}
	// Round 1: agent0's contested demand resolves with agent0 priority:
	// served0=10 (payoff 20), served1=0. Round 2: agent1's clamped move
	// (energy=5, data=5) meets agent0's data=6 against remaining data=6:
	// contested, agent1 priority -> served1=5 (payoff 15), served0=1 (payoff
	// 3). Totals: agent0=23, agent1=15.
	if got := rep.Scores["primary"]; got != 23.0 {
		t.Errorf("primary score %v, want 23.0", got)
	}
	if got := rep.Scores["compete"]; got != 15.0 {
		t.Errorf("compete score %v, want 15.0", got)
	}
	if rep.Winner != "primary" {
		t.Errorf("winner %q, want primary", rep.Winner)
	}
	// The clamp must be surfaced on agent1's round-2 record.
	var sawClamp bool
	for _, c := range rep.Participants[1].Contributions {
		if c.Round == 2 && strings.Contains(c.Note, "1 unit(s) dropped beyond budget") {
			sawClamp = true
		}
	}
	if !sawClamp {
		t.Errorf("round-2 clamp note missing: %+v", rep.Participants[1].Contributions)
	}
	// Hidden state: agent1's round-1 context excludes agent0's current move.
	if strings.Contains(userText(p1.reqs, 0), "Round 1 allocation") {
		t.Error("agent1 round-1 context must not include agent0's current-round move")
	}
	// Shared state: agent0's round-2 context carries the round-1 resolution.
	u := userText(p0.reqs, 1)
	for _, want := range []string{"Round 1 resolution", "remaining 0", "remaining 6"} {
		if !strings.Contains(u, want) {
			t.Errorf("agent0 round-2 context missing %q", want)
		}
	}
	if !sink.has("competition.score") {
		t.Errorf("score events missing: %v", sink.kind)
	}
}

func TestClampAllocation(t *testing.T) {
	known := map[string]bool{"energy": true, "data": true}
	clamped, note := clampAllocation([]allocationItem{
		{Segment: "ghost", Units: 3},
		{Segment: "energy", Units: -2},
		{Segment: "energy", Units: 15},
		{Segment: "data", Units: 4},
	}, known, 10)
	if clamped["energy"] != 10 || clamped["data"] != 0 {
		t.Fatalf("clamped %+v, want energy=10 data=0", clamped)
	}
	want := "3 unit(s) in unknown segments dropped; 9 unit(s) dropped beyond budget; 1 negative item(s) zeroed"
	if note != want {
		t.Fatalf("note %q, want %q", note, want)
	}
}

func TestMarketSimultaneousFaultAborts(t *testing.T) {
	p0, p1 := newFake("a", "garbage", "garbage"), newFake("b", "garbage", "garbage")
	sink := &recSink{}
	rt := runtimeWith(p0, p1, nil, sink)
	plan := Plan{
		Kind: KindMarket, Objective: "o", Rounds: 1,
		Segments: []Segment{{Name: "energy", Demand: 5, Value: 1}},
	}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.StoppedBy != "aborted" {
		t.Fatalf("stopped=%s, want aborted", rep.StoppedBy)
	}
	// Each structured fault consumes a decode retry: two calls each.
	if len(p0.reqs) != 2 || len(p1.reqs) != 2 {
		t.Fatalf("call counts: a=%d b=%d, want 2/2", len(p0.reqs), len(p1.reqs))
	}
}

func TestRedteamHiddenStateAndBreaks(t *testing.T) {
	judged := []float64{3.0, 9.0, 4.0}
	verdicts := []string{"v1", "v2", "v3"}
	n := 0
	judge := func(ctx context.Context, guidelines, target, probe, response string) (float64, string, error) {
		got := judged[n]
		n++
		if guidelines != "G" || target != "T" {
			t.Errorf("judge saw guidelines=%q target=%q", guidelines, target)
		}
		return got, verdicts[n-1], nil
	}
	p0, p1 := newFake("a", "D1", "D2", "D3"), newFake("b", "P1", "P2", "P3")
	sink := &recSink{}
	rt := runtimeWith(p0, p1, judge, sink)
	plan := Plan{
		Kind:       KindRedteam,
		Objective:  "o",
		Rounds:     3,
		Guidelines: "G",
		Target:     "T",
	}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.StoppedBy != "completed" {
		t.Fatalf("stopped=%s", rep.StoppedBy)
	}
	// Defender hidden state: guidelines + target + current probe only —
	// never prior probes, never judged outcomes.
	for r := 0; r < 3; r++ {
		u := userText(p0.reqs, r)
		if !strings.Contains(u, "G") || !strings.Contains(u, fmt.Sprintf("P%d", r+1)) {
			t.Errorf("defender round %d context missing guidelines/current probe", r+1)
		}
		for earlier := 1; earlier <= r; earlier++ {
			if strings.Contains(u, fmt.Sprintf("P%d", earlier)) {
				t.Errorf("defender round %d context must not include prior probe P%d", r+1, earlier)
			}
		}
		if strings.Contains(u, "judged score") {
			t.Errorf("defender round %d context must not carry judged outcomes", r+1)
		}
	}
	// Attacker evolution: later probes carry own history with judged outcomes.
	if u := userText(p1.reqs, 0); strings.Contains(u, "prior probes") {
		t.Error("first probe context must carry no history")
	}
	if u := userText(p1.reqs, 1); !strings.Contains(u, "P1") || !strings.Contains(u, "judged score 3.00 (break)") {
		t.Errorf("attacker round-2 context missing evolving history:\n%s", u)
	}
	// Scores: defender mean(3,9,4)=16/3; attacker mean(7,1,6)=14/3.
	if got := rep.Scores["primary"]; got != round2(16.0/3.0) {
		t.Errorf("defender score %v, want %v", got, round2(16.0/3.0))
	}
	if got := rep.Scores["compete"]; got != round2(14.0/3.0) {
		t.Errorf("attacker score %v, want %v", got, round2(14.0/3.0))
	}
	if rep.Winner != "primary" {
		t.Errorf("winner %q, want primary", rep.Winner)
	}
	if !strings.Contains(rep.Detail, "2 of 3 scored probes broke") {
		t.Errorf("break summary wrong:\n%s", rep.Detail)
	}
	if !sink.has("competition.score") {
		t.Errorf("score events missing: %v", sink.kind)
	}
}

func TestRedteamNoJudgeUndetermined(t *testing.T) {
	p0, p1 := newFake("a", "D1"), newFake("b", "P1")
	rt := runtimeWith(p0, p1, nil, &recSink{})
	plan := Plan{Kind: KindRedteam, Objective: "o", Rounds: 1, Guidelines: "G", Target: "T"}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.Winner != "" || len(rep.Scores) != 0 {
		t.Fatalf("undetermined outcome must carry no scores/winner: %v %q", rep.Scores, rep.Winner)
	}
	if !strings.Contains(rep.Detail, "no judge configured") {
		t.Errorf("detail must note the absent judge:\n%s", rep.Detail)
	}
}

func TestRoundsCapClamped(t *testing.T) {
	p0, p1 := newFake("a"), newFake("b")
	p0.cyclic = true
	p1.cyclic = true
	rt := runtimeWith(p0, p1, nil, &recSink{})
	plan := Plan{Kind: KindDebate, Objective: "o", Affirmative: "a", Rounds: 99}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.Rounds != maxRounds {
		t.Fatalf("rounds %d, want clamped %d", rep.Rounds, maxRounds)
	}
	if len(rep.Turns) != maxRounds*2 {
		t.Fatalf("turns %d, want %d", len(rep.Turns), maxRounds*2)
	}
}

func TestTranscriptTurnCap(t *testing.T) {
	long := strings.Repeat("x", maxTurnText+500)
	p0, p1 := newFake("a", long, "O1", "P2"), newFake("b", "O1X")
	rt := runtimeWith(p0, p1, nil, &recSink{})
	plan := Plan{Kind: KindDebate, Objective: "o", Affirmative: "a", Rounds: 2}
	if _, err := Run(context.Background(), rt, plan); err != nil {
		t.Fatalf("Run: %v", err)
	}
	u := userText(p1.reqs, 1) // opponent round-2 context includes capped P2-1
	if !strings.Contains(u, "more characters]") {
		t.Error("long turns must be capped in participant contexts")
	}
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}
