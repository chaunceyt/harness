// Package orchestration implements multi-agent orchestration topologies for
// the harness runtime:
//
//   - centralized: a single directing orchestrator assigns tasks to worker
//     agents and makes the final decision;
//   - decentralized: peers deliberate directly with each other's positions
//     and converge by group consensus — no central controller;
//   - hierarchical: tiered command structure in which upper tiers decompose
//     directives and lower tiers execute, with consolidation flowing up;
//   - federated: independent parties with scoped data domains exchange only
//     distilled contributions; raw domain data never crosses boundaries.
//
// Every unit of work is either a worker agent session (agent.Agent) or a
// schema-bound structured exchange (llm.Complete, tool-free). Structurally
// sound plans execute to a reported outcome; operational faults degrade
// (units fail and are surfaced) rather than crash the run. All state is
// per-invocation; the Orchestrator value is immutable after construction.
package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"harness/internal/agent"
	"harness/internal/llm"
	"harness/internal/telemetry"
	"harness/internal/tools"
)

// Topology names one orchestration structure.
type Topology string

const (
	// TopologyCentralized: one orchestrator directs all workers.
	TopologyCentralized Topology = "centralized"
	// TopologyDecentralized: peer deliberation and group consensus.
	TopologyDecentralized Topology = "decentralized"
	// TopologyHierarchical: tiered command structure.
	TopologyHierarchical Topology = "hierarchical"
	// TopologyFederated: independent parties, scoped domains, distilled exchange.
	TopologyFederated Topology = "federated"
)

// Worker names one orchestrated agent: any agent mode seated as a unit of
// the topology.
type Worker struct {
	ID   string `json:"id"`
	Mode string `json:"mode"`
	// Task is an optional standing remit, surfaced to the directing
	// structure as role context (centralized).
	Task string `json:"task,omitempty"`
}

// Tier names one level of a hierarchical command structure, ordered top to
// bottom.
type Tier struct {
	Role string `json:"role"`
	Mode string `json:"mode"`
	// MaxTasks bounds the sub-tasks one node at this tier may delegate
	// downward in a single pass (default 4).
	MaxTasks int `json:"max_tasks,omitempty"`
}

// Party names one independent member of a federation.
type Party struct {
	ID   string `json:"id"`
	Mode string `json:"mode"`
	// Workspace scopes the party's data domain; empty shares the
	// orchestration workspace. Relative paths resolve against it.
	Workspace string `json:"workspace,omitempty"`
	// Focus is the party-local facet of the shared objective.
	Focus string `json:"focus,omitempty"`
}

// Plan is one orchestration directive, decodable from JSON.
type Plan struct {
	Name      string   `json:"name,omitempty"`
	Topology  Topology `json:"topology"`
	Objective string   `json:"objective"`
	// MaxRounds bounds the iterative topologies: planning exchanges
	// (centralized), consensus rounds (decentralized). Zero takes the
	// topology default.
	MaxRounds int `json:"max_rounds,omitempty"`
	// Workers is the roster for centralized (delegation targets) and
	// decentralized (deliberation peers).
	Workers []Worker `json:"workers,omitempty"`
	// Tiers is the hierarchical command structure.
	Tiers []Tier `json:"tiers,omitempty"`
	// Parties is the federation roster.
	Parties []Party `json:"parties,omitempty"`
}

const (
	defaultCentralRounds   = 5
	defaultDecentralRounds = 3
	defaultMaxTasks        = 4
)

// Unit is one executed unit of an orchestrated run: a worker session or a
// structured exchange, recorded in execution order for audit.
type Unit struct {
	ID        string
	Role      string
	Mode      string
	Status    string // ok|failed|<worker stop reason>|canceled
	Output    string
	Turns     int
	Usage     llm.Usage
	SessionID string
}

// Report summarizes one orchestrated run.
type Report struct {
	Topology string
	Name     string
	// StoppedBy: final|consensus|unresolved|aborted|canceled.
	StoppedBy string
	Answer    string
	Rounds    int
	Units     []Unit
	Usage     llm.Usage
	SessionID string
}

// Orchestrator is one configured orchestration runtime. Template supplies
// the shared configuration — provider, model, sinks, persistence, tracing,
// human review; workers and exchanges derive their posture from it. Fields
// are immutable after construction.
type Orchestrator struct {
	Template agent.Agent
}

// Run executes one orchestrated run and returns its report. Structural plan
// faults are errors; operational failures are reported in the report.
func Run(ctx context.Context, o Orchestrator, plan Plan) (Report, error) {
	if err := o.normalize(); err != nil {
		return Report{}, err
	}
	if err := plan.Validate(); err != nil {
		return Report{}, err
	}
	rep := Report{Topology: string(plan.Topology), Name: plan.Name}
	if st := o.Template.Store; st != nil {
		meta, _ := json.Marshal(map[string]any{
			"topology": string(plan.Topology),
			"plan":     plan.Name,
		})
		sess, err := st.CreateSession(ctx, string(plan.Topology), o.Template.Provider.Name(), o.Template.Model, o.workspace(), meta)
		if err != nil {
			return Report{}, fmt.Errorf("orchestration: create session: %w", err)
		}
		rep.SessionID = sess.ID
	}
	if o.Template.Tracer != nil {
		ctx = telemetry.ContextWithTracer(ctx, o.Template.Tracer)
	}
	ctx, span := telemetry.StartSpan(ctx, "orchestration."+string(plan.Topology))
	span.SetAttribute("orchestration.plan", plan.Name)
	span.SetAttribute("orchestration.objective", plan.Objective)

	audit := func(kind string, detail map[string]any) {
		b, err := json.Marshal(detail)
		if err != nil {
			b = []byte("{}")
		}
		if st := o.Template.Store; st != nil && rep.SessionID != "" {
			_ = st.Audit(ctx, rep.SessionID, kind, string(b))
		}
		if o.Template.Sink != nil {
			o.Template.Sink.OnEvent(kind, detail)
		}
	}

	stoppedBy, answer := dispatch(ctx, o, plan, &rep, audit)
	span.SetAttribute("orchestration.stopped_by", stoppedBy)
	span.End()
	rep.StoppedBy = stoppedBy
	rep.Answer = answer
	return rep, nil
}

func dispatch(ctx context.Context, o Orchestrator, plan Plan, rep *Report, audit func(string, map[string]any)) (string, string) {
	switch plan.Topology {
	case TopologyCentralized:
		return runCentralized(ctx, o, plan, rep, audit)
	case TopologyDecentralized:
		return runDecentralized(ctx, o, plan, rep, audit)
	case TopologyHierarchical:
		return runHierarchical(ctx, o, plan, rep, audit)
	case TopologyFederated:
		return runFederated(ctx, o, plan, rep, audit)
	}
	return "aborted", "" // unreachable: Validate rejects unknown topologies
}

func (o *Orchestrator) normalize() error {
	if o.Template.Provider == nil {
		return fmt.Errorf("orchestration: provider is required")
	}
	if o.Template.Env.Workspace == "" {
		return fmt.Errorf("orchestration: workspace is required")
	}
	if abs, err := filepath.Abs(o.Template.Env.Workspace); err == nil {
		o.Template.Env.Workspace = abs
	}
	return nil
}

func (o *Orchestrator) workspace() string { return o.Template.Env.Workspace }

// Validate checks structural soundness: known topology, non-empty objective,
// and a roster adequate to the topology. Mode names must parse.
func (p *Plan) Validate() error {
	if p.Objective == "" {
		return fmt.Errorf("orchestration: objective is required")
	}
	var modes []string
	switch p.Topology {
	case TopologyCentralized:
		if len(p.Workers) == 0 {
			return fmt.Errorf("orchestration: centralized requires at least one worker")
		}
		if err := validateIDs("worker", ids(p.Workers)); err != nil {
			return err
		}
		modes = modeNames(p.Workers)
	case TopologyDecentralized:
		if len(p.Workers) < 2 {
			return fmt.Errorf("orchestration: decentralized requires at least two peers")
		}
		if err := validateIDs("peer", ids(p.Workers)); err != nil {
			return err
		}
		modes = modeNames(p.Workers)
	case TopologyHierarchical:
		if len(p.Tiers) == 0 {
			return fmt.Errorf("orchestration: hierarchical requires at least one tier")
		}
		if err := validateIDs("tier", tierRoles(p.Tiers)); err != nil {
			return err
		}
		for i, t := range p.Tiers {
			if t.Role == "" {
				return fmt.Errorf("orchestration: tier %d has an empty role", i+1)
			}
			modes = append(modes, t.Mode)
		}
	case TopologyFederated:
		if len(p.Parties) < 2 {
			return fmt.Errorf("orchestration: federated requires at least two parties")
		}
		if err := validateIDs("party", partyIDs(p.Parties)); err != nil {
			return err
		}
		for _, pt := range p.Parties {
			modes = append(modes, pt.Mode)
		}
	default:
		return fmt.Errorf("orchestration: unknown topology %q", p.Topology)
	}
	for _, m := range modes {
		if _, err := agent.ParseMode(m); err != nil {
			return fmt.Errorf("orchestration: %w", err)
		}
	}
	return nil
}

func validateIDs(kind string, ids_ []string) error {
	seen := make(map[string]bool, len(ids_))
	for _, id := range ids_ {
		if id == "" {
			return fmt.Errorf("orchestration: %s with an empty id", kind)
		}
		if seen[id] {
			return fmt.Errorf("orchestration: duplicate %s %q", kind, id)
		}
		seen[id] = true
	}
	return nil
}

func ids(ws []Worker) []string {
	out := make([]string, len(ws))
	for i, w := range ws {
		out[i] = w.ID
	}
	return out
}

func modeNames(ws []Worker) []string {
	out := make([]string, len(ws))
	for i, w := range ws {
		out[i] = w.Mode
	}
	return out
}

func tierRoles(ts []Tier) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.Role
	}
	return out
}

func partyIDs(ps []Party) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.ID
	}
	return out
}

// worker builds one worker agent from the template: a fresh session with the
// named mode's posture, scoped to workspace. readOnly fixes the inspection-
// only tool surface regardless of mode (federated parties never write and
// never leave their domain).
func (o *Orchestrator) worker(modeName, workspace string, readOnly bool) (*agent.Agent, error) {
	mode, err := agent.ParseMode(modeName)
	if err != nil {
		return nil, err
	}
	ws := workspace
	if ws == "" {
		ws = o.workspace()
	}
	if !filepath.IsAbs(ws) {
		ws = filepath.Join(o.workspace(), ws)
	}
	w := o.Template
	w.Mode = mode
	w.Seed = nil
	w.ResumeSession = ""
	w.Tools = nil
	w.Policy = nil
	w.Env.Workspace = ws
	w.Env.AllowWrite = !readOnly && mode.Writable()
	if readOnly {
		reg, err := tools.New(w.Env, "fs_read", "fs_search", "git_ops")
		if err != nil {
			return nil, fmt.Errorf("orchestration: build inspection tools: %w", err)
		}
		w.Tools = reg
		w.Policy = agent.NewPolicy(agent.EffectAllow)
	}
	return &w, nil
}

// exchange runs one schema-bound structured completion and decodes it into
// out. Exchanges carry no tools: they are deliberation, not operation. A
// decode failure retries once with a strictness reminder; a provider fault
// is returned wrapped.
func (o *Orchestrator) exchange(ctx context.Context, purpose, system, user string, schema json.RawMessage, out any) (*llm.Usage, error) {
	ctx, span := telemetry.StartSpan(ctx, "orchestration.exchange")
	defer span.End()
	span.SetAttribute("orchestration.exchange.purpose", purpose)

	req := llm.Request{
		Model:    o.Template.Model,
		System:   system + jsonDirective(schema),
		Messages: []llm.Message{{Role: llm.RoleUser, Text: user}},
	}
	resp, err := llm.Complete(ctx, o.Template.Provider, req)
	if err != nil {
		span.SetAttribute("orchestration.exchange.error", err.Error())
		return nil, fmt.Errorf("orchestration: exchange %q: %w", purpose, err)
	}
	if err := decodeExchange(resp.Text, out); err != nil {
		req.System += "\nOutput ONLY the JSON object — no prose, no code fences."
		resp2, err2 := llm.Complete(ctx, o.Template.Provider, req)
		if err2 != nil {
			span.SetAttribute("orchestration.exchange.error", err2.Error())
			return nil, fmt.Errorf("orchestration: exchange %q retry: %w", purpose, want(err, err2))
		}
		if err2 := decodeExchange(resp2.Text, out); err2 != nil {
			span.SetAttribute("orchestration.exchange.error", err2.Error())
			return nil, fmt.Errorf("orchestration: exchange %q: %v", purpose, err2)
		}
		return resp2.Usage, nil
	}
	return resp.Usage, nil
}

// want reports the first non-nil error.
func want(errors ...error) error {
	for _, e := range errors {
		if e != nil {
			return e
		}
	}
	return nil
}

func jsonDirective(schema json.RawMessage) string {
	return "\n\nRespond with a single JSON object matching this schema:\n" + string(schema) +
		"\nOutput nothing but the JSON object."
}

// decodeExchange leniently extracts the JSON object from one exchange
// output: strict first, then the outermost brace span.
func decodeExchange(text string, out any) error {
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

func canceled(ctx context.Context) bool { return ctx.Err() != nil }

// recordUnit appends one executed unit to the run's audit trail and folds
// its usage into the run total.
func recordUnit(rep *Report, u Unit) {
	rep.Units = append(rep.Units, u)
	addUsage(&rep.Usage, u.Usage)
}

// runWorker executes one worker task and records the unit. It returns the
// unit and the observation text fed back to the directing structure.
func (o *Orchestrator) runWorker(ctx context.Context, rep *Report, audit func(string, map[string]any), unitID, role, task string, wk *agent.Agent) (Unit, string) {
	audit("orchestration.worker.start", map[string]any{"unit": unitID, "role": role, "mode": string(wk.Mode)})
	wrep, err := wk.Run(ctx, task)
	u := Unit{ID: unitID, Role: role, Mode: string(wk.Mode)}
	if err != nil {
		u.Status = "failed"
		u.Output = fmt.Sprintf("worker fault: %v", err)
	} else {
		u.Status = wrep.StoppedBy
		if wrep.StoppedBy == "final" {
			u.Status = "ok"
		}
		u.Output = wrep.Answer
		u.Turns = wrep.Turns
		addUsage(&u.Usage, wrep.Usage)
		u.SessionID = wrep.SessionID
	}
	recordUnit(rep, u)
	audit("orchestration.worker.result", map[string]any{
		"unit": unitID, "status": u.Status, "session": u.SessionID,
	})
	if u.Status != "ok" {
		return u, fmt.Sprintf("[%s] did not complete (%s): %s", unitID, u.Status, u.Output)
	}
	return u, u.Output
}

func addUsage(dst *llm.Usage, src llm.Usage) {
	dst.PromptTokens += src.PromptTokens
	dst.CompletionTokens += src.CompletionTokens
	dst.TotalTokens += src.TotalTokens
	dst.CacheReadTokens += src.CacheReadTokens
	dst.CacheWriteTokens += src.CacheWriteTokens
}
