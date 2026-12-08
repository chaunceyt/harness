package orchestration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness/internal/agent"
	"harness/internal/llm"
	"harness/internal/sandbox"
	"harness/internal/store"
	"harness/internal/tools"
)

// fakeProvider replays scripted event turns; calls beyond the scripts yield a
// final text turn. It records each request for assertions.
type fakeProvider struct {
	turns   [][]llm.Event
	calls   int
	lastReq llm.Request
}

func (f *fakeProvider) Name() string { return "fake" }

func (f *fakeProvider) Stream(ctx context.Context, req llm.Request) (<-chan llm.Event, error) {
	f.lastReq = req
	i := f.calls
	f.calls++
	var evs []llm.Event
	if i < len(f.turns) {
		evs = f.turns[i]
	} else {
		evs = []llm.Event{
			{Type: llm.EventTextDelta, Text: "fallback"},
			{Type: llm.EventDone, FinishReason: llm.FinishStop},
		}
	}
	ch := make(chan llm.Event, len(evs))
	go func() {
		for _, e := range evs {
			select {
			case ch <- e:
			case <-ctx.Done():
				ch <- llm.Event{Type: llm.EventError, Err: ctx.Err()}
				return
			}
		}
		close(ch)
	}()
	return ch, nil
}

func textTurn(text string) []llm.Event {
	return []llm.Event{
		{Type: llm.EventTextDelta, Text: text},
		{Type: llm.EventDone, FinishReason: llm.FinishStop},
	}
}

func toolTurn(id, name, args string) []llm.Event {
	return []llm.Event{
		{Type: llm.EventToolDelta, Tool: &llm.ToolDelta{Index: 0, ID: id, Name: name, Args: args}},
		{Type: llm.EventDone, FinishReason: llm.FinishToolCalls},
	}
}

// captureSink records observable agent activity.
type captureSink struct {
	deltas []string
	events []string
}

func (c *captureSink) OnTextDelta(d string)               { c.deltas = append(c.deltas, d) }
func (c *captureSink) OnToolCall(string, json.RawMessage) {}
func (c *captureSink) OnToolResult(string, string, bool)  {}
func (c *captureSink) OnEvent(event string, _ map[string]any) {
	c.events = append(c.events, event)
}

func (c *captureSink) eventsJoined() string { return strings.Join(c.events, "\n") }

// scriptedOrchestrator builds an orchestrator over a temp workspace with a
// scripted provider and capturing sink.
func scriptedOrchestrator(t *testing.T, scripts ...[]llm.Event) (*Orchestrator, *fakeProvider, *captureSink, string) {
	t.Helper()
	ws, err := os.MkdirTemp("", "orch-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(ws) })
	sink := &captureSink{}
	fake := &fakeProvider{turns: scripts}
	o := &Orchestrator{Template: agent.Agent{
		Provider: fake,
		Model:    "fake-model",
		Env:      tools.Env{Workspace: ws, Sandbox: sandbox.New()},
		Sink:     sink,
	}}
	return o, fake, sink, ws
}

// withObjective fills the plan's objective for validation-table brevity.
func withObjective(p Plan) Plan {
	p.Objective = "objective"
	return p
}

func TestPlanValidation(t *testing.T) {
	cases := []struct {
		name string
		plan Plan
		want string
	}{
		{"unknown topology", withObjective(Plan{Topology: "mesh"}), "unknown topology"},
		{"empty objective", Plan{Topology: TopologyCentralized, Workers: []Worker{{ID: "w", Mode: "reviewer"}}}, "objective"},
		{"no workers", withObjective(Plan{Topology: TopologyCentralized}), "at least one worker"},
		{"one peer", withObjective(Plan{Topology: TopologyDecentralized, Workers: []Worker{{ID: "a", Mode: "qa"}}}), "at least two peers"},
		{"no parties", withObjective(Plan{Topology: TopologyFederated}), "at least two parties"},
		{"duplicate worker", withObjective(Plan{
			Topology: TopologyCentralized,
			Workers:  []Worker{{ID: "w", Mode: "reviewer"}, {ID: "w", Mode: "qa"}},
		}), "duplicate"},
		{"unknown mode", withObjective(Plan{
			Topology: TopologyCentralized,
			Workers:  []Worker{{ID: "w", Mode: "warp"}},
		}), "unknown mode"},
		{"no tiers", withObjective(Plan{Topology: TopologyHierarchical}), "at least one tier"},
	}
	for _, tc := range cases {
		err := tc.plan.Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want error containing %q", tc.name, err, tc.want)
		}
	}
	for _, ok := range []Plan{
		withObjective(Plan{Topology: TopologyCentralized, Workers: []Worker{{ID: "w", Mode: "reviewer"}}}),
		withObjective(Plan{Topology: TopologyDecentralized, Workers: []Worker{{ID: "a", Mode: "qa"}, {ID: "b", Mode: "research"}}}),
		withObjective(Plan{Topology: TopologyHierarchical, Tiers: []Tier{{Role: "s", Mode: "research"}}}),
		withObjective(Plan{Topology: TopologyFederated, Parties: []Party{{ID: "p1", Mode: "research"}, {ID: "p2", Mode: "qa"}}}),
	} {
		if err := ok.Validate(); err != nil {
			t.Errorf("sound plan rejected: %v", err)
		}
	}
}

const (
	delegationJSON = `{"delegations":[{"worker":"rev","task":"audit the diff"}],"final":""}`
	finalJSON      = `{"delegations":[],"final":"FINAL: ship it"}`
)

func TestCentralizedDelegationAndFinal(t *testing.T) {
	o, _, sink, _ := scriptedOrchestrator(t,
		textTurn(delegationJSON),
		textTurn("audit findings"),
		textTurn(finalJSON),
	)
	plan := withObjective(Plan{
		Topology:  TopologyCentralized,
		Objective: "ship the build",
		Workers:   []Worker{{ID: "rev", Mode: "reviewer", Task: "diff audit"}},
	})
	rep, err := Run(context.Background(), *o, plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "final" || rep.Answer != "FINAL: ship it" || rep.Rounds != 2 {
		t.Fatalf("report = %+v", rep)
	}
	var workerUnit bool
	for _, u := range rep.Units {
		if u.ID == "rev/round1/1" && u.Role == "rev" && u.Status == "ok" && u.Output == "audit findings" {
			workerUnit = true
		}
	}
	if !workerUnit {
		t.Errorf("worker unit missing: %+v", rep.Units)
	}
	ev := sink.eventsJoined()
	for _, want := range []string{"orchestration.delegation", "orchestration.final", "orchestration.worker.result"} {
		if !strings.Contains(ev, want) {
			t.Errorf("sink events missing %q:\n%s", want, ev)
		}
	}
}

func TestCentralizedUnknownWorker(t *testing.T) {
	o, _, _, _ := scriptedOrchestrator(t,
		textTurn(`{"delegations":[{"worker":"ghost","task":"haunt"}],"final":""}`),
		textTurn(finalJSON),
	)
	plan := withObjective(Plan{
		Topology: TopologyCentralized,
		Workers:  []Worker{{ID: "rev", Mode: "reviewer"}},
	})
	rep, err := Run(context.Background(), *o, plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "final" || rep.Answer != "FINAL: ship it" {
		t.Fatalf("report = %+v", rep)
	}
	if len(rep.Units) != 0 {
		t.Errorf("no worker should have executed: %+v", rep.Units)
	}
}

func TestCentralizedBudgetExhaustion(t *testing.T) {
	o, _, _, _ := scriptedOrchestrator(t,
		textTurn(delegationJSON),
		textTurn("audit findings"),
	)
	plan := withObjective(Plan{
		Topology:  TopologyCentralized,
		MaxRounds: 1,
		Workers:   []Worker{{ID: "rev", Mode: "reviewer"}},
	})
	rep, err := Run(context.Background(), *o, plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "aborted" {
		t.Fatalf("report = %+v", rep)
	}
}

const (
	posApprove = `{"stance":"approve","reasoning":"the diff is contained","confidence":0.6,"consensus":false}`
	posDeny    = `{"stance":"deny","reasoning":"untested path","confidence":0.8,"consensus":false}`
	posConcede = `{"stance":"approve","reasoning":"conceded on the evidence","confidence":0.7,"consensus":true}`
)

func TestDecentralizedConsensus(t *testing.T) {
	o, fake, _, _ := scriptedOrchestrator(t,
		textTurn(posApprove),
		textTurn(posDeny),
		textTurn(posApprove),
		textTurn(posConcede),
	)
	plan := withObjective(Plan{
		Topology:  TopologyDecentralized,
		MaxRounds: 2,
		Workers:   []Worker{{ID: "a", Mode: "qa"}, {ID: "b", Mode: "research"}},
	})
	rep, err := Run(context.Background(), *o, plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "consensus" || rep.Rounds != 2 {
		t.Fatalf("report = %+v", rep)
	}
	if !strings.Contains(rep.Answer, "Position (consensus): approve") {
		t.Errorf("answer = %q", rep.Answer)
	}
	// The second round carried the first round's positions directly.
	user := fake.lastReq.Messages[0].Text
	if !strings.Contains(user, "Previous-round positions") || !strings.Contains(user, "stance=deny") {
		t.Errorf("round-2 digest missing:\n%s", user)
	}
}

func TestDecentralizedUnresolvedMajority(t *testing.T) {
	o, _, _, _ := scriptedOrchestrator(t,
		textTurn(`{"stance":"x","reasoning":"rx","confidence":0.5,"consensus":false}`),
		textTurn(`{"stance":"y","reasoning":"ry","confidence":0.9,"consensus":false}`),
	)
	plan := withObjective(Plan{
		Topology:  TopologyDecentralized,
		MaxRounds: 1,
		Workers:   []Worker{{ID: "a", Mode: "qa"}, {ID: "b", Mode: "research"}},
	})
	rep, err := Run(context.Background(), *o, plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "unresolved" {
		t.Fatalf("report = %+v", rep)
	}
	// Tie on count: mean confidence breaks toward b's stance.
	if !strings.Contains(rep.Answer, "Position (majority, 1 of 2 peers): y") {
		t.Errorf("answer = %q", rep.Answer)
	}
	if !strings.Contains(rep.Answer, "Dissent") || !strings.Contains(rep.Answer, "stance=x") {
		t.Errorf("dissent not surfaced:\n%s", rep.Answer)
	}
}

func TestDecentralizedPeerFaultResilience(t *testing.T) {
	o, _, _, _ := scriptedOrchestrator(t,
		textTurn("I decline to structure"), // a round-1 attempt
		textTurn("still prose"),            // a round-1 retry
		textTurn(`{"stance":"sail","reasoning":"proceed","confidence":0.9,"consensus":false}`), // b round-1
		textTurn("I decline to structure"), // a round-2 attempt
		textTurn("still prose"),            // a round-2 retry
		textTurn(`{"stance":"sail","reasoning":"hold","confidence":0.9,"consensus":false}`), // b round-2
	)
	plan := withObjective(Plan{
		Topology:  TopologyDecentralized,
		MaxRounds: 2,
		Workers:   []Worker{{ID: "a", Mode: "qa"}, {ID: "b", Mode: "research"}},
	})
	rep, err := Run(context.Background(), *o, plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "unresolved" {
		t.Fatalf("report = %+v", rep)
	}
	var faulted bool
	for _, u := range rep.Units {
		if u.ID == "a/round1" && u.Status == "failed" {
			faulted = true
		}
	}
	if !faulted {
		t.Errorf("faulting peer not recorded: %+v", rep.Units)
	}
	if !strings.Contains(rep.Answer, "sail") {
		t.Errorf("lone position not carried:\n%s", rep.Answer)
	}
}

const (
	hierPlanJSON   = `{"delegations":[{"task":"do X","note":"carefully"}],"consolidated":""}`
	hierDirectJSON = `{"delegations":[],"consolidated":"DIRECT"}`
	hierFinalJSON  = `{"delegations":[],"consolidated":"STRATEGY ANSWER"}`
)

func twoTierPlan() Plan {
	return withObjective(Plan{
		Topology: TopologyHierarchical,
		Tiers:    []Tier{{Role: "strategy", Mode: "research"}, {Role: "exec", Mode: "coder"}},
	})
}

func TestHierarchicalDecomposeAndConsolidate(t *testing.T) {
	o, _, _, _ := scriptedOrchestrator(t,
		textTurn(hierPlanJSON),
		textTurn("executed X"),
		textTurn(hierFinalJSON),
	)
	rep, err := Run(context.Background(), *o, twoTierPlan())
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "final" || rep.Answer != "STRATEGY ANSWER" {
		t.Fatalf("report = %+v", rep)
	}
	var planned, executed, consolidated bool
	for _, u := range rep.Units {
		switch u.ID {
		case "strategy:plan":
			planned = u.Status == "ok" && strings.Contains(u.Output, "delegations=1")
		case "strategy/1":
			executed = u.Status == "ok" && u.Output == "executed X"
		case "strategy:consolidate":
			consolidated = u.Status == "ok" && u.Output == "STRATEGY ANSWER"
		}
	}
	if !planned || !executed || !consolidated {
		t.Errorf("audit trail incomplete (plan=%v exec=%v consol=%v): %+v", planned, executed, consolidated, rep.Units)
	}
}

func TestHierarchicalDirectAnswer(t *testing.T) {
	o, fake, _, _ := scriptedOrchestrator(t, textTurn(hierDirectJSON))
	rep, err := Run(context.Background(), *o, twoTierPlan())
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "final" || rep.Answer != "DIRECT" {
		t.Fatalf("report = %+v", rep)
	}
	if fake.calls != 1 {
		t.Errorf("direct answer should consume one exchange, consumed %d", fake.calls)
	}
	if len(rep.Units) != 2 || rep.Units[0].ID != "strategy:plan" || rep.Units[1].ID != "strategy:consolidate" || rep.Units[1].Output != "DIRECT" {
		t.Errorf("units = %+v", rep.Units)
	}
}

func TestHierarchicalTopNodeFault(t *testing.T) {
	o, _, _, _ := scriptedOrchestrator(t,
		textTurn("prose only"),
		textTurn("still prose only"),
	)
	rep, err := Run(context.Background(), *o, twoTierPlan())
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "aborted" {
		t.Fatalf("report = %+v", rep)
	}
}

func TestHierarchicalExcessDelegation(t *testing.T) {
	o, _, _, _ := scriptedOrchestrator(t,
		textTurn(`{"delegations":[{"task":"a"},{"task":"b"},{"task":"c"},{"task":"d"},{"task":"e"}],"consolidated":""}`),
	)
	plan := twoTierPlan()
	plan.Tiers[0].MaxTasks = 4
	rep, err := Run(context.Background(), *o, plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "aborted" {
		t.Fatalf("report = %+v", rep)
	}
	var bounded bool
	for _, u := range rep.Units {
		if u.Status == "failed" && strings.Contains(u.Output, "bound 4") {
			bounded = true
		}
	}
	if !bounded {
		t.Errorf("excess delegation not bounded: %+v", rep.Units)
	}
}

const fedAggJSON = `{"answer":"JOINT ANSWER"}`

func TestFederatedRun(t *testing.T) {
	o, fake, _, ws := scriptedOrchestrator(t,
		toolTurn("c1", "fs_read", `{"path":"secret.txt"}`),
		textTurn("found: SECRET"),
		textTurn("no data in my domain"),
		textTurn(fedAggJSON),
	)
	d1 := filepath.Join(ws, "d1")
	d2 := filepath.Join(ws, "d2")
	for _, d := range []string{d1, d2} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(d1, "secret.txt"), []byte("SECRET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := withObjective(Plan{
		Topology: TopologyFederated,
		Parties: []Party{
			{ID: "p1", Mode: "research", Workspace: "d1"},
			{ID: "p2", Mode: "qa", Workspace: "d2"},
		},
	})
	rep, err := Run(context.Background(), *o, plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "final" || rep.Answer != "JOINT ANSWER" {
		t.Fatalf("report = %+v", rep)
	}
	status := map[string]string{}
	for _, u := range rep.Units {
		status[u.ID] = u.Status
	}
	if status["p1"] != "ok" || status["p2"] != "ok" || status["aggregation"] != "ok" {
		t.Errorf("unit statuses = %v", status)
	}
	// The aggregation saw the distilled contributions only — p1's scoped
	// read of its own domain, p2's silence about its own.
	user := fake.lastReq.Messages[0].Text
	for _, want := range []string{"found: SECRET", "no data in my domain", "Shared objective"} {
		if !strings.Contains(user, want) {
			t.Errorf("aggregation payload missing %q:\n%s", want, user)
		}
	}
}

func TestFederatedSilentParty(t *testing.T) {
	o, fake, _, ws := scriptedOrchestrator(t,
		textTurn("finding-2"),
		textTurn(`{"answer":"FROM P2 ALONE"}`),
	)
	// p1's domain collides with a regular file: provisioning faults and the
	// party is carried as silent.
	if err := os.WriteFile(filepath.Join(ws, "blocker"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := withObjective(Plan{
		Topology: TopologyFederated,
		Parties: []Party{
			{ID: "p1", Mode: "qa", Workspace: "blocker"},
			{ID: "p2", Mode: "research"},
		},
	})
	rep, err := Run(context.Background(), *o, plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "final" || rep.Answer != "FROM P2 ALONE" {
		t.Fatalf("report = %+v", rep)
	}
	user := fake.lastReq.Messages[0].Text
	if !strings.Contains(user, "(party p1 did not report)") {
		t.Errorf("silent party not carried:\n%s", user)
	}
}

func TestFederatedDegradedAggregation(t *testing.T) {
	o, _, _, _ := scriptedOrchestrator(t,
		textTurn("finding-1"),
		textTurn("finding-2"),
		textTurn("not json at all"), // aggregation attempt
		textTurn("still not json"),  // aggregation retry
	)
	plan := withObjective(Plan{
		Topology: TopologyFederated,
		Parties:  []Party{{ID: "p1", Mode: "qa"}, {ID: "p2", Mode: "research"}},
	})
	rep, err := Run(context.Background(), *o, plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "final" {
		t.Fatalf("report = %+v", rep)
	}
	if !strings.Contains(rep.Answer, "mechanical merge") || !strings.Contains(rep.Answer, "finding-1") {
		t.Errorf("degraded merge missing:\n%s", rep.Answer)
	}
}

func TestExchangeLenientDecode(t *testing.T) {
	o, _, _, _ := scriptedOrchestrator(t,
		textTurn(`Sure: {"stance":"x","reasoning":"r","confidence":0.5,"consensus":false} — hope that helps`),
	)
	var pos peerPosition
	if _, err := o.exchange(context.Background(), "test", "system", "user", json.RawMessage(decentralizedSchema), &pos); err != nil {
		t.Fatal(err)
	}
	if pos.Stance != "x" || pos.Confidence != 0.5 {
		t.Errorf("decode = %+v", pos)
	}
}

func TestOrchestrationAudit(t *testing.T) {
	o, _, _, _ := scriptedOrchestrator(t,
		textTurn(delegationJSON),
		textTurn("audit findings"),
		textTurn(finalJSON),
	)
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	o.Template.Store = st
	plan := withObjective(Plan{
		Topology: TopologyCentralized,
		Workers:  []Worker{{ID: "rev", Mode: "reviewer"}},
	})
	rep, err := Run(context.Background(), *o, plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.SessionID == "" {
		t.Fatal("no orchestration session")
	}
	sess, err := st.GetSession(context.Background(), rep.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if sess.Mode != "centralized" {
		t.Errorf("session mode = %q", sess.Mode)
	}
	log, err := st.AuditLog(context.Background(), rep.SessionID, 100)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, e := range log {
		kinds[e.Kind] = true
	}
	for _, want := range []string{"orchestration.delegation", "orchestration.worker.result", "orchestration.final"} {
		if !kinds[want] {
			t.Errorf("audit missing %q: %v", want, kinds)
		}
	}
}

func TestOrchestrationCanceled(t *testing.T) {
	o, fake, _, _ := scriptedOrchestrator(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	plan := withObjective(Plan{
		Topology: TopologyCentralized,
		Workers:  []Worker{{ID: "rev", Mode: "reviewer"}},
	})
	rep, err := Run(ctx, *o, plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.StoppedBy != "canceled" {
		t.Fatalf("report = %+v", rep)
	}
	if fake.calls != 0 {
		t.Errorf("canceled run made %d provider calls", fake.calls)
	}
}
