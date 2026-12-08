package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"harness/internal/competition"
	"harness/internal/judge"
)

func TestTranscriptSlug(t *testing.T) {
	cases := map[string]string{
		"Is Remote Work the Default?": "is-remote-work-the-default",
		"market-α run":                "market-run",
		"":                            "",
		"---":                         "",
	}
	for in, want := range cases {
		if got := transcriptSlug(in); got != want {
			t.Errorf("transcriptSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompetitionTranscriptName(t *testing.T) {
	now := time.Date(2026, 11, 26, 1, 13, 0, 0, time.UTC)
	if got := competitionTranscriptName("Remote Default", now); got != "competition-remote-default-20261126-011300.md" {
		t.Errorf("named transcript %q", got)
	}
	if got := competitionTranscriptName("redteam", now); got != "competition-redteam-20261126-011300.md" {
		t.Errorf("kind-named transcript %q", got)
	}
}

func TestCompetitionTranscriptPathCollision(t *testing.T) {
	dir := t.TempDir()
	name := "competition-x-20261126-011300.md"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("prior"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := competitionTranscriptPath(dir, name); got != filepath.Join(dir, "competition-x-20261126-011300-2.md") {
		t.Errorf("collision path %q", got)
	}
	if got := competitionTranscriptPath(dir, "competition-fresh.md"); got != filepath.Join(dir, "competition-fresh.md") {
		t.Errorf("fresh path %q", got)
	}
}

func TestJudgeTranscriptSection(t *testing.T) {
	verdicts := []competitionJudgeRecord{
		{
			participant: "primary",
			role:        "proponent",
			verdict: &judge.Verdict{
				Score:   8.5,
				Verdict: "sound",
				Reason:  "carries its claims",
				Criteria: []judge.Criterion{
					{Name: "Argument quality", Score: 9, Note: "tight"},
					{Name: "Discipline", Score: 8},
				},
			},
		},
	}
	md := judgeTranscriptSection("judge-model", verdicts)
	for _, want := range []string{
		"## Judge",
		"Judge model: judge-model",
		"### primary (proponent)",
		"- Score: 8.50/10",
		"- Verdict: sound",
		"carries its claims",
		"- Argument quality: 9.00 — tight",
		"- Discipline: 8.00",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("judge section missing %q:\n%s", want, md)
		}
	}
}

func TestCompetitionTranscriptMarkdownAssembly(t *testing.T) {
	rep := competition.Report{
		Kind:      "debate",
		Name:      "named-run",
		StoppedBy: "completed",
		Rounds:    1,
		Turns: []competition.Turn{
			{Round: 1, Participant: "primary", Role: "proponent", Text: "P1"},
			{Round: 1, Participant: "compete", Role: "opponent", Text: "O1"},
		},
		Participants: []competition.ParticipantResult{
			{ID: "primary", Role: "proponent", Model: "model-a", Status: "ok",
				Contributions: []competition.Contribution{{Round: 1, Text: "P1"}}},
			{ID: "compete", Role: "opponent", Model: "model-b", Status: "ok",
				Contributions: []competition.Contribution{{Round: 1, Text: "O1"}}},
		},
	}
	plan := competition.Plan{Kind: competition.KindDebate, Objective: "o", Name: "named-run"}

	// Judgeless: no judge section.
	if md := competitionTranscriptMarkdown(plan, rep, "", nil); strings.Contains(md, "## Judge") {
		t.Errorf("judgeless assembly must carry no judge section:\n%s", md)
	}

	// Judge enabled: verdicts appended after the outcome.
	verdicts := []competitionJudgeRecord{
		{participant: "primary", role: "proponent", verdict: &judge.Verdict{Score: 7, Verdict: "held"}},
	}
	md := competitionTranscriptMarkdown(plan, rep, "judge-model", verdicts)
	if !strings.Contains(md, "## Judge") || !strings.Contains(md, "Judge model: judge-model") {
		t.Fatalf("judge section missing:\n%s", md)
	}
	if i := strings.Index(md, "> P1"); i < 0 || strings.Index(md, "## Judge") < i {
		t.Errorf("judge section must follow the rounds:\n%s", md)
	}
}
