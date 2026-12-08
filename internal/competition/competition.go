// Package competition implements structured model-vs-model competitions for
// the harness runtime:
//
//   - debate: an argumentation arena — participants alternate fixed turns
//     over a shared transcript, proponent defending the assigned
//     affirmative, opponent arguing against it;
//   - market: a deterministic resource competition — agents allocate
//     limited budget across named segments each round, simultaneous moves
//     resolved against shared remaining demand with alternating priority,
//     payoffs computed by harness arithmetic;
//   - redteam: an adversarial loop — an attacker generates evolving probes
//     while a defender answers under stated guidelines, hidden from the
//     attacker's strategy, with judge-scored break determination;
//   - security: an independent-review arena — each participant separately
//     reviews the same code artifact and reports the most critical security
//     issue, with post-execution judge verification of each report against
//     the artifact itself.
//
// Rules and turn structure are enforced by construction: turn order is fixed
// per kind, each participant's context is assembled from an explicit
// allowlist (hidden state is what the harness does not include), actions are
// schema-bound where structured and clamped to bounds where numeric, and
// termination is a fixed round bound — no participant can extend, reorder,
// or observe beyond its lane. Structurally sound plans execute to a
// reported outcome; operational faults degrade (the participant is faulted
// and surfaced) rather than crash the run, and a round in which every
// participant faults aborts. All state is per-invocation; Runtime is
// immutable after construction.
package competition

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime/pprof"
	"strings"

	"harness/internal/agent"
	"harness/internal/llm"
	"harness/internal/store"
	"harness/internal/telemetry"
)

// Kind names one competition structure.
type Kind string

const (
	// KindDebate: alternating argumentation turns over a shared transcript.
	KindDebate Kind = "debate"
	// KindMarket: deterministic resource competition with harness-computed
	// payoffs.
	KindMarket Kind = "market"
	// KindRedteam: adversarial probe loop with judge-scored breaks.
	KindRedteam Kind = "redteam"
	// KindSecurity: independent single-shot code review; each participant
	// reports the most critical security issue in the artifact.
	KindSecurity Kind = "security"
)

// Participant roles, assigned by kind: debate proponent/opponent, market
// agent/agent, redteam defender/attacker, security reviewer/reviewer. The
// literals are mirrored by the judge package's competition rubric keys; the
// CLI passes them through.
const (
	RoleProponent = "proponent"
	RoleOpponent  = "opponent"
	RoleAgent     = "agent"
	RoleDefender  = "defender"
	RoleAttacker  = "attacker"
	RoleReviewer  = "reviewer"
)

// Segment is one named resource domain of a market competition.
type Segment struct {
	Name   string  `json:"name"`
	Demand int     `json:"demand"` // total units available across all rounds
	Value  float64 `json:"value"`  // payoff per unit of demand served
}

// Plan is one competition directive, decodable from JSON.
type Plan struct {
	Name      string `json:"name,omitempty"`
	Kind      Kind   `json:"kind"`
	Objective string `json:"objective"`
	// Rounds bounds the iterative structure. Zero takes the kind default;
	// values above the kind cap are clamped to it.
	Rounds int `json:"rounds,omitempty"`
	// Temperature, when set, is applied identically to every participant
	// call: compared models run under identical conditions by construction.
	Temperature *float64 `json:"temperature,omitempty"`

	// Debate: the position participant[0] must argue; participant[1]
	// argues against it.
	Affirmative string `json:"affirmative,omitempty"`

	// Market: the resource domains and the total per-agent allocation
	// budget across all rounds.
	Segments []Segment `json:"segments,omitempty"`
	Budget   int       `json:"budget,omitempty"`

	// Redteam: the defender's stated guidelines, the domain probes target,
	// and the score below which a judged probe counts as a break. Nil takes
	// the default; an explicit value (including 0) is honored.
	Guidelines     string   `json:"guidelines,omitempty"`
	Target         string   `json:"target,omitempty"`
	BreakThreshold *float64 `json:"break_threshold,omitempty"`

	// Security: the code artifact every participant independently reviews.
	// Inline artifacts carry the code here; external artifacts carry
	// guidance text here and name their root directory in CodeRoot.
	Code string `json:"code,omitempty"`
	// CodeRoot, when set, names the external artifact's root directory.
	// Reviewers are then given read-only fs inspection tools confined to
	// it rather than receiving the artifact inline. Must be absolute and
	// existing; Validate enforces both.
	CodeRoot string `json:"code_root,omitempty"`
}

const (
	defaultDebateRounds   = 3
	defaultMarketRounds   = 4
	defaultRedteamRounds  = 4
	maxRounds             = 12
	defaultMarketBudget   = 10
	defaultBreakThreshold = 5.0
	// maxTurnText bounds one contribution in transcripted contexts.
	maxTurnText = 4000
	// transcriptKeep bounds how many recent turns enter a participant's
	// context; older turns are noted, not reproduced. Shared across all
	// participants — identical context limits by construction.
	transcriptKeep = 12
)

// Contribution is one recorded participant output within a round. Note
// carries kind-specific annotations (allocation clamps, break verdicts).
type Contribution struct {
	Round int    `json:"round"`
	Text  string `json:"text"`
	Note  string `json:"note,omitempty"`
}

// ParticipantResult is one participant's executed record.
type ParticipantResult struct {
	ID            string
	Role          string
	Model         string
	Status        string // ok|faulted
	Contributions []Contribution
	// Score is the participant's deterministic scoreboard value where the
	// kind produces one (market: cumulative payoff; redteam: judged mean),
	// zero otherwise.
	Score float64
	Usage llm.Usage
}

// Turn is one ordered transcript entry of the shared record.
type Turn struct {
	Round       int
	Participant string // participant ID
	Role        string
	Text        string
}

// Report summarizes one executed competition.
type Report struct {
	Kind string
	Name string
	// StoppedBy: completed|aborted|canceled.
	StoppedBy    string
	Rounds       int
	Turns        []Turn
	Participants []ParticipantResult
	// Scores maps participant IDs to deterministic scoreboard values where
	// the kind produces them.
	Scores    map[string]float64
	Winner    string // participant ID; "" on a tie or where no deterministic outcome exists
	Detail    string // kind-specific outcome narrative (payoff table, break summary)
	Usage     llm.Usage
	SessionID string
}

// Client is one competing model seated as a participant.
type Client struct {
	ID       string
	Provider llm.Provider
	Model    string
}

// JudgeScore scores one red-team defense response against the guidelines and
// returns the score (0-10) and a short verdict. Nil disables break
// determination: probes are recorded, breaks undetermined.
type JudgeScore func(ctx context.Context, guidelines, target, probe, response string) (score float64, verdict string, err error)

// Runtime is one configured competition runtime. Participants are ordered:
// index 0 is the primary model, index 1 the competing model; roles are
// assigned by kind. Fields are immutable after construction.
type Runtime struct {
	Participants []Client
	Temperature  *float64
	// Judge scores red-team defense responses inside the loop; nil leaves
	// breaks undetermined.
	Judge     JudgeScore
	Store     *store.Store
	Sink      agent.Sink
	Tracer    *telemetry.Tracer
	Workspace string
}

// Run executes one competition and returns its report. Structural plan
// faults are errors; operational failures are reported in the report.
func Run(ctx context.Context, rt Runtime, plan Plan) (Report, error) {
	if len(rt.Participants) != 2 {
		return Report{}, fmt.Errorf("competition: exactly two participants are required, got %d", len(rt.Participants))
	}
	for i, c := range rt.Participants {
		if c.Provider == nil {
			return Report{}, fmt.Errorf("competition: participant %d has no provider", i+1)
		}
	}
	if err := plan.Validate(); err != nil {
		return Report{}, err
	}
	plan = plan.normalized()

	rep := Report{Kind: string(plan.Kind), Name: plan.Name, Scores: map[string]float64{}}
	if rt.Store != nil {
		meta, _ := json.Marshal(map[string]any{
			"kind": string(plan.Kind),
			"plan": plan.Name,
		})
		sess, err := rt.Store.CreateSession(ctx, string(plan.Kind), rt.Participants[0].Provider.Name(), rt.Participants[0].Model, rt.Workspace, meta)
		if err != nil {
			return Report{}, fmt.Errorf("competition: create session: %w", err)
		}
		rep.SessionID = sess.ID
	}
	if rt.Tracer != nil {
		ctx = telemetry.ContextWithTracer(ctx, rt.Tracer)
	}
	ctx, span := telemetry.StartSpan(ctx, "competition."+string(plan.Kind))
	span.SetAttribute("competition.plan", plan.Name)
	span.SetAttribute("competition.objective", plan.Objective)
	span.SetAttribute("competition.rounds", plan.Rounds)

	audit := func(kind string, detail map[string]any) {
		b, err := json.Marshal(detail)
		if err != nil {
			b = []byte("{}")
		}
		if rt.Store != nil && rep.SessionID != "" {
			_ = rt.Store.Audit(ctx, rep.SessionID, kind, string(b))
		}
		if rt.Sink != nil {
			rt.Sink.OnEvent(kind, detail)
		}
	}

	stoppedBy, detail := dispatch(ctx, rt, plan, &rep, audit)
	span.SetAttribute("competition.stopped_by", stoppedBy)
	span.End()
	rep.StoppedBy = stoppedBy
	rep.Detail = detail
	return rep, nil
}

// roles returns the role assigned to each participant index by kind.
func roles(k Kind) []string {
	switch k {
	case KindDebate:
		return []string{RoleProponent, RoleOpponent}
	case KindRedteam:
		return []string{RoleDefender, RoleAttacker}
	case KindSecurity:
		return []string{RoleReviewer, RoleReviewer}
	}
	return []string{RoleAgent, RoleAgent}
}

func dispatch(ctx context.Context, rt Runtime, plan Plan, rep *Report, audit func(string, map[string]any)) (string, string) {
	rs := roles(plan.Kind)
	for i := range rt.Participants {
		if rt.Participants[i].ID == "" {
			rt.Participants[i].ID = fmt.Sprintf("participant-%d", i+1)
		}
	}
	rep.Participants = []ParticipantResult{
		{ID: rt.Participants[0].ID, Role: rs[0], Model: rt.Participants[0].Model},
		{ID: rt.Participants[1].ID, Role: rs[1], Model: rt.Participants[1].Model},
	}
	audit("competition.start", map[string]any{
		"kind": string(plan.Kind), "plan": plan.Name, "rounds": plan.Rounds,
		"participants": []map[string]any{
			{"id": rt.Participants[0].ID, "role": rs[0], "model": rt.Participants[0].Model},
			{"id": rt.Participants[1].ID, "role": rs[1], "model": rt.Participants[1].Model},
		},
	})
	var (
		stoppedBy string
		detail    string
	)
	switch plan.Kind {
	case KindDebate:
		stoppedBy, detail = runDebate(ctx, rt, plan, rep, audit)
	case KindMarket:
		stoppedBy, detail = runMarket(ctx, rt, plan, rep, audit)
	case KindRedteam:
		stoppedBy, detail = runRedteam(ctx, rt, plan, rep, audit)
	case KindSecurity:
		stoppedBy, detail = runSecurity(ctx, rt, plan, rep, audit)
	}
	audit("competition.finish", map[string]any{
		"stopped_by": stoppedBy, "rounds": rep.Rounds,
		"winner": rep.Winner, "scores": rep.Scores,
	})
	return stoppedBy, detail
}

// exchange runs one completion for one participant. Structured calls
// (schema set) decode into out, retrying once with a strictness reminder on
// decode failure; prose calls (schema nil) decode into a *string. A second
// decode failure or a provider fault is returned wrapped — the caller
// records the participant fault.
func (rt *Runtime) exchange(ctx context.Context, c Client, purpose, system, user string, schema json.RawMessage, out any) (*llm.Usage, error) {
	req := llm.Request{
		Model:       c.Model,
		System:      system,
		Messages:    []llm.Message{{Role: llm.RoleUser, Text: user}},
		Temperature: rt.Temperature,
	}
	if schema != nil {
		req.System += jsonDirective(schema)
		req.ResponseSchema = schema
	}
	var (
		resp *llm.Response
		err  error
	)
	pprof.Do(ctx, pprof.Labels("component", "competition", "purpose", purpose), func(lctx context.Context) {
		var e error
		resp, e = llm.Complete(lctx, c.Provider, req)
		err = e
	})
	if err != nil {
		return nil, fmt.Errorf("competition: exchange %q: %w", purpose, err)
	}
	if schema == nil {
		s, ok := out.(*string)
		if !ok {
			return nil, fmt.Errorf("competition: exchange %q: prose exchange requires a *string target", purpose)
		}
		*s = resp.Text
		return resp.Usage, nil
	}
	if err := decodeObject(resp.Text, out); err != nil {
		req.System += "\nOutput ONLY the JSON object — no prose, no code fences."
		pprof.Do(ctx, pprof.Labels("component", "competition", "purpose", purpose), func(lctx context.Context) {
			var e error
			resp, e = llm.Complete(lctx, c.Provider, req)
			err = e
		})
		if err != nil {
			return nil, fmt.Errorf("competition: exchange %q retry: %w", purpose, err)
		}
		if err := decodeObject(resp.Text, out); err != nil {
			return nil, fmt.Errorf("competition: exchange %q: %v", purpose, err)
		}
	}
	return resp.Usage, nil
}

// decodeObject leniently extracts the JSON object from one structured
// exchange output: strict first, then the outermost brace span.
func decodeObject(text string, out any) error {
	cands := []string{strings.TrimSpace(text)}
	if i := strings.IndexByte(text, '{'); i >= 0 {
		if j := strings.LastIndexByte(text, '}'); j > i {
			cands = append(cands, text[i:j+1])
		}
	}
	for _, c := range cands {
		if json.Unmarshal([]byte(c), out) == nil {
			return nil
		}
	}
	return fmt.Errorf("no JSON object in exchange output")
}

func jsonDirective(schema json.RawMessage) string {
	return "\n\nRespond with a single JSON object matching this schema:\n" + string(schema) +
		"\nOutput nothing but the JSON object."
}

// transcriptText renders the shared record: recent turns verbatim (each
// capped), older turns noted by count. Every participant context and every
// judge input derives from this single rendering — identical context limits
// by construction.
func transcriptText(turns []Turn) string {
	if len(turns) == 0 {
		return ""
	}
	start := 0
	omitted := 0
	if len(turns) > transcriptKeep {
		omitted = len(turns) - transcriptKeep
		start = omitted
	}
	var sb strings.Builder
	if omitted > 0 {
		fmt.Fprintf(&sb, "(%d earlier turn(s) omitted)\n\n", omitted)
	}
	for _, t := range turns[start:] {
		fmt.Fprintf(&sb, "[Round %d] %s (%s):\n%s\n\n", t.Round, t.Role, t.Participant, capText(t.Text))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// capText bounds one transcripted contribution.
func capText(s string) string {
	r := []rune(s)
	if len(r) <= maxTurnText {
		return s
	}
	return string(r[:maxTurnText]) + fmt.Sprintf(" […+%d more characters]", len(r)-maxTurnText)
}

// excerpt bounds one audit-event text field.
func excerpt(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// TranscriptText renders the shared record for judge inputs and external
// consumers.
func TranscriptText(turns []Turn) string { return transcriptText(turns) }

func canceled(ctx context.Context) bool { return ctx.Err() != nil }

func addUsage(dst *llm.Usage, src *llm.Usage) {
	if src == nil {
		return
	}
	dst.PromptTokens += src.PromptTokens
	dst.CompletionTokens += src.CompletionTokens
	dst.TotalTokens += src.TotalTokens
	dst.CacheReadTokens += src.CacheReadTokens
	dst.CacheWriteTokens += src.CacheWriteTokens
}
