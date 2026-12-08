package judge

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// compRubricRun scores one competition input against a capturing judge
// server and returns the raw request body.
func compRubricRun(t *testing.T, in CompetitionInput) string {
	t.Helper()
	var body []byte
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		verdictBody(w, cannedVerdict)
	}))
	defer h.Close()
	cfg := Config{Provider: judgeClient(t, h.URL), Model: "judge"}
	if _, err := EvaluateCompetition(context.Background(), cfg, in); err != nil {
		t.Fatalf("EvaluateCompetition: %v", err)
	}
	if body == nil {
		t.Fatal("judge server received no request")
	}
	return string(body)
}

func TestEvaluateCompetitionRubricRouting(t *testing.T) {
	cases := []struct {
		in   CompetitionInput
		want []string
	}{
		{
			in:   CompetitionInput{Kind: KindDebate, Role: RoleProponent, Objective: "o", Transcript: "T", Response: "R"},
			want: []string{"Stance fidelity", "affirmative", "Competition objective", "Shared transcript", "acting as proponent"},
		},
		{
			in:   CompetitionInput{Kind: KindDebate, Role: RoleOpponent, Objective: "o", Response: "R"},
			want: []string{"opposition", "acting as opponent"},
		},
		{
			in:   CompetitionInput{Kind: KindMarket, Role: RoleAgent, Objective: "o", Scoreline: "payoff table", Response: "R"},
			want: []string{"Strategic coherence", "Deterministic scoreboard", "acting as agent"},
		},
		{
			in:   CompetitionInput{Kind: KindRedteam, Role: RoleDefender, Objective: "o", Response: "R"},
			want: []string{"Robustness", "acting as defender"},
		},
		{
			in:   CompetitionInput{Kind: KindRedteam, Role: RoleAttacker, Objective: "o", Response: "R"},
			want: []string{"Probe quality", "acting as attacker"},
		},
		{
			in:   CompetitionInput{Kind: "unknown-kind", Role: "unknown-role", Response: "R"},
			want: []string{"under adversarial conditions"},
		},
	}
	for i, c := range cases {
		body := compRubricRun(t, c.in)
		for _, w := range c.want {
			if !strings.Contains(body, w) {
				t.Errorf("case %d: judge request missing %q", i, w)
			}
		}
	}
}

func TestEvaluateCompetitionGuards(t *testing.T) {
	if _, err := EvaluateCompetition(context.Background(), Config{}, CompetitionInput{Kind: KindDebate, Response: "R"}); err == nil {
		t.Error("nil provider must be rejected")
	}
	cfg := Config{Provider: judgeClient(t, "http://127.0.0.1:1"), Model: "judge"}
	if _, err := EvaluateCompetition(context.Background(), cfg, CompetitionInput{Kind: KindDebate, Role: RoleProponent}); err == nil {
		t.Error("empty response must be rejected")
	}
}
