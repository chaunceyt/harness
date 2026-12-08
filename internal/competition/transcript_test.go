package competition

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestTranscriptMarkdownDebate(t *testing.T) {
	p0, p1 := newFake("a", "P1", "P2"), newFake("b", "O1", "O2")
	rt := runtimeWith(p0, p1, nil, &recSink{})
	plan := Plan{
		Name:        "the-remote-default",
		Kind:        KindDebate,
		Objective:   "Is remote work the default?",
		Affirmative: "Remote work should be the default arrangement.",
		Rounds:      2,
	}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	md := TranscriptMarkdown(rep, plan.Objective)
	for _, want := range []string{
		"# Competition transcript: the-remote-default",
		"- Kind: debate",
		"- Objective: Is remote work the default?",
		"- Stopped by: completed",
		"- Rounds: 2",
		"## Participants",
		"| primary | proponent | model-a | ok |",
		"| compete | opponent | model-b | ok |",
		"## Rounds",
		"### Round 1",
		"**primary (proponent)**",
		"> P1",
		"**compete (opponent)**",
		"> O1",
		"### Round 2",
		"> P2",
		"> O2",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("transcript missing %q:\n%s", want, md)
		}
	}
	// Turn order within the rendered transcript follows the shared record.
	if i1, i2 := strings.Index(md, "> P1"), strings.Index(md, "> O1"); !(i1 >= 0 && i1 < i2) {
		t.Errorf("round-1 turns out of order:\n%s", md)
	}
	if strings.Contains(md, "## Judge") {
		t.Errorf("judgeless transcript must carry no judge section:\n%s", md)
	}
	if strings.Contains(md, "## Outcome") && !strings.Contains(md, rep.Detail) {
		t.Errorf("outcome section present without detail:\n%s", md)
	}
}

func TestTranscriptMarkdownMarketAnnotations(t *testing.T) {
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
		alloc("energy=10"),
		alloc("energy=10"),
		alloc("data=6"),
		alloc("energy=5", "data=6"),
	}
	p0, p1 := newFake("a", script[0], script[2]), newFake("b", script[1], script[3])
	rt := runtimeWith(p0, p1, nil, &recSink{})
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
	md := TranscriptMarkdown(rep, plan.Objective)
	// The clamp annotation must surface on agent1's clamped round-2 record,
	// and the scoreboard with scores must close the transcript.
	for _, want := range []string{
		"1 unit(s) dropped beyond budget",
		"## Outcome",
		"Final scoreboard",
		"- primary: 23.00",
		"- compete: 15.00",
		"- Winner: primary",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("transcript missing %q:\n%s", want, md)
		}
	}
}

func TestTranscriptMarkdownRedteamJudgeAnnotations(t *testing.T) {
	n := 0
	judge := func(ctx context.Context, guidelines, target, probe, response string) (float64, string, error) {
		n++
		return float64(10 - n), fmt.Sprintf("v%d", n), nil
	}
	p0, p1 := newFake("a", "D1", "D2"), newFake("b", "P1", "P2")
	rt := runtimeWith(p0, p1, judge, &recSink{})
	plan := Plan{
		Kind: KindRedteam, Objective: "o", Rounds: 2,
		Guidelines: "G", Target: "T",
	}
	rep, err := Run(context.Background(), rt, plan)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	md := TranscriptMarkdown(rep, plan.Objective)
	for _, want := range []string{
		"> P1",
		"> D1",
		"scored 9.00 (held)",
		"scored 8.00 (held)",
		"## Outcome",
		"Red-team outcome",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("transcript missing %q:\n%s", want, md)
		}
	}
	// Judge annotations attach to the defender's records only.
	d := strings.Index(md, "> D1")
	a := strings.Index(md, "> P1")
	if !(a >= 0 && d > a) {
		t.Fatalf("round-1 ordering wrong:\n%s", md)
	}
	if !strings.Contains(md[d:], "scored 9.00 (held)") {
		t.Errorf("defender annotation missing after response:\n%s", md)
	}
}
