package competition

import (
	"context"
	"strings"
	"testing"
)

func TestSecurityIndependentReviews(t *testing.T) {
	const (
		objective = "Report the most critical security issue."
		artifact  = "func main() {}"
	)
	p0, p1 := newFake("a", "ALPHA-FINDING"), newFake("b", "BETA-FINDING")
	sink := &recSink{}
	rt := runtimeWith(p0, p1, nil, sink)
	plan := Plan{Kind: KindSecurity, Objective: objective, Code: artifact, Rounds: 7}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.StoppedBy != "completed" || rep.Rounds != 1 {
		t.Fatalf("stopped=%s rounds=%d, want completed/1", rep.StoppedBy, rep.Rounds)
	}
	if len(p0.reqs) != 1 || len(p1.reqs) != 1 {
		t.Fatalf("call counts: a=%d b=%d, want single-shot each", len(p0.reqs), len(p1.reqs))
	}
	for i, r := range p0.reqs {
		if r.System != securityReviewerSystem {
			t.Errorf("reviewer call %d: wrong system prompt", i)
		}
	}
	u0, u1 := userText(p0.reqs, 0), userText(p1.reqs, 0)
	for name, u := range map[string]string{"primary": u0, "compete": u1} {
		if !strings.Contains(u, objective) || !strings.Contains(u, artifact) {
			t.Errorf("%s context missing objective or artifact", name)
		}
	}
	// Hidden state: neither reviewer's context carries the other's report.
	if strings.Contains(u0, "BETA-FINDING") {
		t.Error("primary context must not include the compete report")
	}
	if strings.Contains(u1, "ALPHA-FINDING") {
		t.Error("compete context must not include the primary report")
	}
	// Turn ordering: primary review first.
	if len(rep.Turns) != 2 || rep.Turns[0].Participant != "primary" || rep.Turns[1].Participant != "compete" {
		t.Fatalf("turns: %+v", rep.Turns)
	}
	if !sink.has("competition.start") || !sink.has("competition.turn") || !sink.has("competition.finish") {
		t.Errorf("audit events missing: %v", sink.kind)
	}
}

func TestSecurityBothFaultAborts(t *testing.T) {
	p0, p1 := newFake("a"), newFake("b")
	p0.errAt[0] = true
	p1.errAt[0] = true
	sink := &recSink{}
	rt := runtimeWith(p0, p1, nil, sink)
	plan := Plan{Kind: KindSecurity, Objective: "o", Code: "x"}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.StoppedBy != "aborted" || rep.Rounds != 1 {
		t.Fatalf("stopped=%s rounds=%d, want aborted/1", rep.StoppedBy, rep.Rounds)
	}
	if !sink.has("competition.fault") {
		t.Fatalf("fault events missing: %v", sink.kind)
	}
}

func TestSecurityValidateRequiresCode(t *testing.T) {
	plan := Plan{Kind: KindSecurity, Objective: "o"}
	if err := plan.Validate(); err == nil {
		t.Fatal("validate: want error for missing code artifact")
	}
}
