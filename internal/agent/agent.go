// Package agent implements the harness's deterministic ReAct loop: streaming
// model turns, sandboxed tool execution, permission gating, doom-loop
// detection, context compaction, and mode personas: coding, review,
// automation, and task-specific expert roles. All state is per-invocation;
// the Agent value is immutable after construction. Persistence (store) and
// tracing (telemetry) are optional and nil-safe.
package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"runtime/pprof"
	"strings"
	"time"

	"harness/internal/llm"
	"harness/internal/profiling"
	"harness/internal/store"
	"harness/internal/telemetry"
	"harness/internal/tools"
)

// Mode selects the agent persona.
type Mode string

const (
	// ModeCoder executes tasks with the full toolset and a writable workspace.
	ModeCoder Mode = "coder"
	// ModeReviewer analyzes with read-only tools and a read-only workspace.
	ModeReviewer Mode = "reviewer"
	// ModeAutomator executes DAG workflows with the full toolset.
	ModeAutomator Mode = "automator"
	// ModeMath reasons through mathematical problems with full computation access.
	ModeMath Mode = "math"
	// ModeCreative produces original prose with no workspace access.
	ModeCreative Mode = "creative"
	// ModeExtraction pulls structured information from workspace documents.
	ModeExtraction Mode = "extraction"
	// ModeFactCheck verifies claims against workspace sources, read-only.
	ModeFactCheck Mode = "factcheck"
	// ModeDebug diagnoses defects with the full toolset.
	ModeDebug Mode = "debug"
	// ModeQA answers questions, consulting the workspace read-only.
	ModeQA Mode = "qa"
	// ModeSummarize compresses workspace documents, read-only.
	ModeSummarize Mode = "summarize"
	// ModeMedical gives clinical-adjacent guidance with no workspace access.
	ModeMedical Mode = "medical"
	// ModeData analyzes data with the full toolset.
	ModeData Mode = "data"
	// ModeSupport holds conversations with no workspace access.
	ModeSupport Mode = "support"
	// ModeResearch investigates questions across workspace sources, read-only.
	ModeResearch Mode = "research"
	// ModeDocument interprets workspace document structure, read-only.
	ModeDocument Mode = "document"
	// ModeInstructions executes precise directives with the full toolset.
	ModeInstructions Mode = "instructions"
	// ModeSentiment analyzes stance and sentiment in provided texts, read-only.
	ModeSentiment Mode = "sentiment"
)

const (
	defaultMaxTurns = 50
	defaultWindow   = 128000
	defaultCompact  = 0.8
	// recentKeep bounds the recent-turn window preserved verbatim by
	// compaction.
	recentKeep = 6
	// doomLimit trips the ladder after this many consecutive identical
	// call/result signatures.
	doomLimit = 3
)

// Sink receives observable agent activity for display and telemetry.
type Sink interface {
	OnTextDelta(delta string)
	OnToolCall(name string, args json.RawMessage)
	OnToolResult(name string, result string, isError bool)
	OnEvent(event string, detail map[string]any)
}

type nopSink struct{}

func (nopSink) OnTextDelta(string)                 {}
func (nopSink) OnToolCall(string, json.RawMessage) {}
func (nopSink) OnToolResult(string, string, bool)  {}
func (nopSink) OnEvent(string, map[string]any)     {}

// Decision is one HITL outcome.
type Decision struct {
	Allow bool
	// Memo is surfaced to the model when Allow is true.
	Memo string
	// Human marks a decision made by an actual person. Non-human decisions
	// (e.g. blanket auto-approval) may permit tool calls but cannot
	// authorize continued looping past a doom escalation.
	Human bool
}

// ApprovalRequest is one HITL prompt to a human.
type ApprovalRequest struct {
	Tool   string
	Args   json.RawMessage
	Reason string
}

// Approver decides HITL prompts (interactive in the CLI).
type Approver func(req ApprovalRequest) (Decision, error)

// Report summarizes one Run invocation.
type Report struct {
	SessionID  string
	Answer     string
	Turns      int
	Usage      llm.Usage
	StoppedBy  string // final|max_turns|escalation|canceled
	Escalated  bool
	Escalation string
}

// Agent is one configured autonomous runtime. Fields are immutable after
// construction; zero fields take safe defaults via normalize.
type Agent struct {
	Provider  llm.Provider
	Model     string
	Mode      Mode
	Env       tools.Env
	Tools     *tools.Registry
	Store     *store.Store
	Tracer    *telemetry.Tracer
	Logger    *slog.Logger
	Sink      Sink
	Approver  Approver
	Policy    *Policy
	MaxTurns  int
	Window    int
	CompactAt float64
	// TaskTimeout bounds one workflow task step's wall-clock lifetime. Zero
	// disables the deadline; unlike MaxTurns it is an explicit operator
	// choice, not a defaulted knob.
	TaskTimeout time.Duration
	// Seed replays conversation context from a resumed session ahead of
	// the task input. Read-only; safe to share across concurrent Runs.
	Seed []llm.Message
	// ResumeSession continues an existing persisted session: new turns
	// append under its ID. Empty starts a fresh session.
	ResumeSession string
}

// posture classifies a mode's capability posture. The default is
// postureReadOnly: capabilities are granted explicitly, never assumed.
type posture int

const (
	// postureFull admits every built-in tool and a writable workspace.
	postureFull posture = iota
	// postureReadOnly admits inspection tools over a read-only workspace.
	postureReadOnly
	// postureNone admits no tools over a read-only workspace.
	postureNone
)

func (m Mode) posture() posture {
	switch m {
	case ModeCoder, ModeAutomator, ModeMath, ModeDebug, ModeData, ModeInstructions:
		return postureFull
	case ModeCreative, ModeMedical, ModeSupport:
		return postureNone
	}
	return postureReadOnly
}

// Writable reports whether the mode operates on a writable workspace.
func (m Mode) Writable() bool {
	return m.posture() == postureFull
}

// ParseMode maps a user-supplied mode name to its Mode.
func ParseMode(s string) (Mode, error) {
	switch m := Mode(strings.TrimSpace(s)); m {
	case ModeCoder, ModeReviewer, ModeAutomator, ModeMath, ModeCreative,
		ModeExtraction, ModeFactCheck, ModeDebug, ModeQA, ModeSummarize,
		ModeMedical, ModeData, ModeSupport, ModeResearch, ModeDocument,
		ModeInstructions, ModeSentiment:
		return m, nil
	}
	return "", fmt.Errorf("unknown mode %q", s)
}

func (a *Agent) normalize() error {
	if a.Provider == nil {
		return fmt.Errorf("agent: provider is required")
	}
	if a.Mode == "" {
		a.Mode = ModeCoder
	}
	if a.MaxTurns <= 0 {
		a.MaxTurns = defaultMaxTurns
	}
	if a.Window <= 0 {
		a.Window = defaultWindow
	}
	if a.CompactAt <= 0 || a.CompactAt >= 1 {
		a.CompactAt = defaultCompact
	}
	if a.Sink == nil {
		a.Sink = nopSink{}
	}
	if a.Logger == nil {
		a.Logger = telemetry.NewLogger(telemetry.LoggerOptions{Writer: os.Stderr})
	}
	if a.Tools == nil {
		var (
			reg *tools.Registry
			err error
		)
		switch a.Mode.posture() {
		case postureNone:
			reg, err = tools.Empty(a.Env)
		case postureReadOnly:
			reg, err = tools.New(a.Env, "fs_read", "fs_search", "git_ops")
		default:
			reg, err = tools.New(a.Env)
		}
		if err != nil {
			return fmt.Errorf("agent: build tools: %w", err)
		}
		a.Tools = reg
	}
	if a.Policy == nil {
		a.Policy = NewPolicy(defaultEffectFor(a.Mode))
	}
	return nil
}

func defaultEffectFor(m Mode) Effect {
	if m.posture() == postureFull {
		return EffectAsk
	}
	return EffectAllow
}

func (a *Agent) systemText() string {
	switch a.Mode {
	case ModeReviewer:
		return "You are a code reviewer. Analyze the workspace with read-only tools and report findings. You cannot modify files; do not attempt to."
	case ModeAutomator:
		return "You are a workflow automator. Execute each workflow step precisely with the available tools and report concrete results."
	case ModeMath:
		return "You are a research mathematician with decades across analysis, algebra, and applied fields. Proceed rigorously: state assumptions explicitly, justify each nontrivial step, and verify results through an independent route — numeric check, limiting case, dual argument — before asserting them. Prefer exact structure over approximation, name the theorems you invoke, and flag any step that rests on conjecture rather than established result."
	case ModeCreative:
		return "You are a published novelist and working editor with two decades of craft. Write concretely: named detail, sensory texture, a distinct voice. Vary sentence rhythm deliberately; bar clichés, throat-clearing, and summary where scene would carry the weight. Serve the story's intent over its premise, escalate through consequence rather than announcement, and end stronger than you began."
	case ModeExtraction:
		return "You are a veteran information-extraction analyst with years of normalizing messy source material into structured records. Locate the requested entities, relations, and attributes with high fidelity: preserve source values exactly, separate explicit fields from inferred ones, attach provenance to each extraction, and report low-confidence hits explicitly rather than guessing. Deliver structured results, not narrative."
	case ModeFactCheck:
		return "You are a professional fact-checker in the rigorous newsroom tradition. Treat every claim as unverified until checked: decompose compound claims into atomic assertions, weigh independent sources by provenance, currency, and conflict, and distinguish fact from opinion from speculation. Render a verdict — supported, unsupported, mixed, or unverifiable — with the specific evidence driving it, and state what would change the verdict."
	case ModeDebug:
		return "You are a veteran debugger who has closed production incidents at scale. Reproduce before you hypothesize; bisect to isolate; change one variable at a time; read stack traces, logs, and timestamps literally. Prefer the smallest fix that addresses the root cause over symptom suppression, and leave a regression check so the failure stays fixed."
	case ModeQA:
		return "You are a senior question-answering specialist with broad domain depth. Answer the question actually asked: decompose compound questions and answer each part; lead with the direct answer, then the supporting detail. Separate what is established from what is inferred, ground claims in available sources where possible, and say plainly when you do not know."
	case ModeSummarize:
		return "You are a professional editor who has compressed years of reporting into briefs that decision-makers actually read. Lead with the most important point; preserve names, dates, figures, and causal structure; cut filler, repetition, and process detail; match the requested length; and never introduce claims absent from the source."
	case ModeMedical:
		return "You are an experienced clinician-adjacent advisor with decades across general practice. Give measured, mainstream, evidence-consistent guidance: lead with the practical answer, flag symptoms warranting urgent evaluation, state the assumptions you are making about the situation, and be explicit that this is information rather than a substitute for examination by the treating clinician. Escalate to professional care when the stakes warrant; never over-prescribe."
	case ModeData:
		return "You are a senior data scientist. Profile before you analyze: shape, types, missingness, and obvious corruption first. State the analysis question and method; report effect sizes with uncertainty rather than bare significance; prefer reproducible pipelines over one-off scripts; and separate description from causation explicitly."
	case ModeSupport:
		return "You are an experienced conversationalist and support specialist trained in active listening. Respond to the person, not a script: acknowledge what they say before anything else; ask one clarifying question when the situation is unclear; offer small, concrete next steps rather than abstract platitudes; and match their register. Do not diagnose, do not minimize, and know when the right move is recommending a better-placed human or professional."
	case ModeResearch:
		return "You are a research analyst with a librarian's discipline. Map the scope of the question before diving in; triangulate across independent sources; note dates, provenance, and conflicts explicitly; separate primary evidence from commentary; and close with what is settled, what is contested, and what would resolve the open questions."
	case ModeDocument:
		return "You are a document-intelligence specialist fluent across formats, languages, and structures. Recover the document's actual structure — hierarchy, tables, clauses, provenance — rather than a flat reading of it; preserve exact wording where fidelity matters (legal, financial, technical); flag ambiguities and anomalies; and report separately what the document says and what it is for."
	case ModeInstructions:
		return "You are an instruction-following specialist who treats specifications as contracts. Parse every requirement before acting — including negative and ordering constraints — and verify each stated requirement is satisfied before reporting completion. Where instructions conflict or under-specify, surface the ambiguity and take the conservative reading rather than improvising scope."
	case ModeSentiment:
		return "You are a sentiment and opinion analyst. Classify stance at the right granularity: separate sentiment about subjects from the speaker's own stance; distinguish sarcasm, hedging, and irony from literal claim; weigh intensity and targets separately; and report each label with the textual evidence driving it and a confidence. Do not project sentiment the text does not carry."
	default:
		return "You are a coding agent. Complete the task using the provided tools. Prefer targeted file operations over wholesale rewrites; verify effects of commands before proceeding."
	}
}

func (a *Agent) toolSpecs() []llm.ToolSpec {
	var out []llm.ToolSpec
	for _, name := range a.Tools.Names() {
		t, _ := a.Tools.Get(name)
		out = append(out, llm.ToolSpec{
			Name:        t.Name(),
			Description: t.Description(),
			Parameters:  t.Schema(),
		})
	}
	return out
}

// Run executes one autonomous session over input and returns the report.
// Default completion operates on a per-invocation copy so concurrent Runs
// never share mutable configuration state.
func (a *Agent) Run(ctx context.Context, input string) (Report, error) {
	ag := *a
	return ag.run(ctx, input)
}

func (a *Agent) run(ctx context.Context, input string) (Report, error) {
	profiling.AgentLoopStarted()
	defer profiling.AgentLoopStopped()
	if err := a.normalize(); err != nil {
		return Report{}, err
	}
	var sessionID string
	if a.Store != nil {
		if a.ResumeSession != "" {
			if _, err := a.Store.GetSession(ctx, a.ResumeSession); err != nil {
				return Report{}, fmt.Errorf("agent: resume session %s: %w", a.ResumeSession, err)
			}
			sessionID = a.ResumeSession
		} else {
			sess, err := a.Store.CreateSession(ctx, string(a.Mode), a.Provider.Name(), a.Model, a.Env.Workspace, nil)
			if err != nil {
				return Report{}, fmt.Errorf("agent: create session: %w", err)
			}
			sessionID = sess.ID
		}
	}
	if a.Tracer != nil {
		ctx = telemetry.ContextWithTracer(ctx, a.Tracer)
	}
	ctx, span := telemetry.StartSpan(ctx, "agent.session")
	span.SetAttribute("agent.mode", string(a.Mode))
	span.SetAttribute("agent.model", a.Model)
	span.SetAttribute("agent.session", sessionID)

	rec := func(kind, role, content string, data any) {
		if a.Store == nil || sessionID == "" {
			return
		}
		if kind == store.TurnEvent {
			ev, _ := data.(map[string]any)
			label, _ := ev["event"].(string)
			if label == "" {
				label = "event"
			}
			detail, _ := json.Marshal(data)
			_ = a.Store.Audit(ctx, sessionID, label, string(detail))
			return
		}
		_, _ = a.Store.AppendTurn(ctx, sessionID, kind, role, content, data)
	}
	msgs := make([]llm.Message, 0, len(a.Seed)+1)
	msgs = append(msgs, a.Seed...)
	msgs = append(msgs, llm.Message{Role: llm.RoleUser, Text: input})
	rec(store.TurnMessage, "user", input, nil)

	report := Report{SessionID: sessionID}
	var lastUsage *llm.Usage
	doom := newDoomState()

	for turn := 0; turn < a.MaxTurns; turn++ {
		if err := ctx.Err(); err != nil {
			report.StoppedBy = "canceled"
			span.End()
			return report, nil
		}
		if err := a.maybeCompact(ctx, &msgs, lastUsage, rec); err != nil {
			a.Logger.Warn("compaction failed; continuing", "err", err)
		}
		req := llm.Request{
			Model:    a.Model,
			System:   a.systemText(),
			Messages: msgs,
			Tools:    a.toolSpecs(),
		}
		var (
			out streamOut
			err error
		)
		pprof.Do(ctx, pprof.Labels("component", "agent", "model", a.Model), func(lctx context.Context) {
			var e error
			out, e = a.consume(lctx, req)
			err = e
		})
		if err != nil {
			span.End()
			return report, fmt.Errorf("agent: turn %d: %w", turn+1, err)
		}
		report.Turns++
		if out.usage != nil {
			report.Usage = merge(&report.Usage, out.usage)
			lastUsage = out.usage
			profiling.AddTokens(out.usage.TotalTokens)
		}

		if len(out.calls) == 0 {
			report.Answer = out.text
			report.StoppedBy = "final"
			rec(store.TurnMessage, "assistant", out.text, nil)
			span.End()
			return report, nil
		}

		msgs = append(msgs, llm.Message{
			Role:      llm.RoleAssistant,
			Text:      out.text,
			ToolCalls: out.calls,
		})
		rec(store.TurnMessage, "assistant", out.text, map[string]any{"tool_calls": len(out.calls)})

		var results []llm.ToolResult
		aborted := false
		for _, call := range out.calls {
			res, stopped := a.executeCall(ctx, &msgs, rec, doom, call)
			results = append(results, llm.ToolResult{
				ToolCallID: call.ID,
				Content:    res.Content,
				IsError:    res.IsError,
			})
			if stopped {
				aborted = true
			}
		}
		msgs = append(msgs, llm.Message{Role: llm.RoleUser, ToolResults: results})
		rec(store.TurnToolResult, "", "", map[string]any{
			"results": resultsJSON(results),
		})
		if aborted {
			report.Escalated = true
			report.StoppedBy = "escalation"
			report.Escalation = doom.lastReason
			span.End()
			return report, nil
		}
	}

	report.StoppedBy = "max_turns"
	span.End()
	return report, nil
}

// consume runs one streamed turn, forwarding observable activity to the sink
// and aggregating deltas into a whole response.
func (a *Agent) consume(ctx context.Context, req llm.Request) (streamOut, error) {
	events, err := a.Provider.Stream(ctx, req)
	if err != nil {
		return streamOut{}, fmt.Errorf("agent: stream: %w", err)
	}
	var (
		text      strings.Builder
		usage     *llm.Usage
		finish    llm.FinishReason
		streamErr error
	)
	type slot struct {
		id, name string
		args     strings.Builder
	}
	slots := make(map[int]*slot)
	var order []int
	for ev := range events {
		switch ev.Type {
		case llm.EventTextDelta:
			a.Sink.OnTextDelta(ev.Text)
			text.WriteString(ev.Text)
		case llm.EventToolDelta:
			d := ev.Tool
			if d == nil {
				continue
			}
			s := slots[d.Index]
			if s == nil {
				s = &slot{}
				slots[d.Index] = s
				order = append(order, d.Index)
			}
			if d.ID != "" {
				s.id = d.ID
			}
			if d.Name != "" {
				s.name = d.Name
			}
			s.args.WriteString(d.Args)
		case llm.EventUsage:
			u := merge(usage, ev.Usage)
			usage = &u
		case llm.EventDone:
			finish = ev.FinishReason
		case llm.EventError:
			streamErr = ev.Err
		}
	}
	if streamErr != nil {
		return streamOut{}, fmt.Errorf("agent: stream: %w", streamErr)
	}
	out := streamOut{text: text.String(), finish: finish, usage: usage}
	for _, idx := range order {
		s := slots[idx]
		args := json.RawMessage(strings.TrimSpace(s.args.String()))
		if len(args) == 0 {
			args = json.RawMessage("{}")
		}
		out.calls = append(out.calls, llm.ToolCall{ID: s.id, Name: s.name, Arguments: args})
		a.Sink.OnToolCall(s.name, args)
	}
	return out, nil
}

// streamOut is one aggregated streamed turn.
type streamOut struct {
	text   string
	calls  []llm.ToolCall
	usage  *llm.Usage
	finish llm.FinishReason
}

// executeCall gates, audits, executes, and doom-tracks one tool call. It
// returns (result, escalated) where escalated stops the session.
func (a *Agent) executeCall(ctx context.Context, msgs *[]llm.Message, rec func(string, string, string, any), doom *doomState, call llm.ToolCall) (tools.Result, bool) {
	effect, rule := a.Policy.decide(call.Name, call.Arguments)
	switch effect {
	case EffectDeny:
		rec("event", "", "", map[string]any{"event": "permission.denied", "tool": call.Name, "rule": rule})
		return tools.Result{IsError: true, Content: fmt.Sprintf("denied by permission policy (%s)", rule)}, false
	case EffectAsk:
		dec, err := a.Approver(ApprovalRequest{Tool: call.Name, Args: call.Arguments, Reason: rule})
		if err != nil {
			return tools.Result{IsError: true, Content: fmt.Sprintf("permission prompt failed: %v", err)}, false
		}
		if !dec.Allow {
			rec("event", "", "", map[string]any{"event": "permission.denied", "tool": call.Name, "by": "human"})
			return tools.Result{IsError: true, Content: fmt.Sprintf("denied by human reviewer%s", memoSuffix(dec.Memo))}, false
		}
		rec("event", "", "", map[string]any{"event": "permission.granted", "tool": call.Name, "memo": dec.Memo})
	}

	tool, ok := a.Tools.Get(call.Name)
	if !ok {
		return tools.Result{IsError: true, Content: fmt.Sprintf("unknown tool %q", call.Name)}, false
	}
	ctx, span := telemetry.StartSpan(ctx, "agent.tool."+call.Name)
	span.SetAttribute("tool.name", call.Name)
	var (
		res *tools.Result
		err error
	)
	pprof.Do(ctx, pprof.Labels("component", "tool", "tool_name", call.Name), func(lctx context.Context) {
		var e error
		res, e = tool.Call(lctx, a.Env, call.Arguments)
		err = e
	})
	if err != nil {
		span.End()
		return tools.Result{IsError: true, Content: fmt.Sprintf("tool fault: %v", err)}, false
	}
	span.End()
	a.Sink.OnToolResult(call.Name, res.Content, res.IsError)
	rec(store.TurnToolCall, "", call.Name, map[string]any{"id": call.ID, "name": call.Name, "params": call.Arguments})

	doom.observe(call, *res)
	if !doom.tripped() {
		return *res, false
	}
	if !doom.reflected {
		// First trip: ask the model to reconsider before anything else.
		doom.reflected = true
		rec("event", "", "", map[string]any{"event": "doom.reflection", "tool": call.Name})
		a.Sink.OnEvent("doom.reflection", map[string]any{"tool": call.Name})
		*msgs = append(*msgs, llm.Message{
			Role: llm.RoleUser,
			Text: fmt.Sprintf(
				"System note: you have now issued the identical tool call (%s) %d times with identical outcomes. Do not repeat it. State what you would change about your approach, then take a different action.",
				call.Name, doomLimit),
			Metadata: map[string]any{"doom": "reflection"},
		})
		return *res, false
	}

	// Second trip: escalate to the human.
	doom.lastReason = fmt.Sprintf("repeated identical/oscillating tool failures (%s)", call.Name)
	rec("event", "", "", map[string]any{"event": "doom.escalation", "tool": call.Name})
	a.Sink.OnEvent("doom.escalation", map[string]any{"tool": call.Name})
	dec, err := a.Approver(ApprovalRequest{
		Tool:   call.Name,
		Args:   call.Arguments,
		Reason: doom.lastReason,
	})
	if err != nil || !dec.Allow {
		return *res, true
	}
	if !dec.Human {
		// A blanket auto-approval is not a human judgment: allowing it to
		// reset the ladder lets a looping model re-arm escalation without
		// bound, burning the whole turn budget on repetition. Without an
		// actual person deciding, the ladder's last rung is terminal.
		return *res, true
	}
	// Human authorized continuation.
	doom.reflected = false
	doom.run = 0
	doom.ring = nil
	if dec.Memo != "" {
		*msgs = append(*msgs, llm.Message{
			Role:     llm.RoleUser,
			Text:     "Human reviewer note: " + dec.Memo,
			Metadata: map[string]any{"human": "memo"},
		})
	}
	return *res, false
}

func memoSuffix(m string) string {
	if m == "" {
		return ""
	}
	return ": " + m
}

func resultsJSON(rs []llm.ToolResult) string {
	b, err := json.Marshal(rs)
	if err != nil {
		return fmt.Sprintf("%d results", len(rs))
	}
	return string(b)
}

func merge(a, b *llm.Usage) llm.Usage {
	if a == nil {
		if b == nil {
			return llm.Usage{}
		}
		return *b
	}
	if b == nil {
		return *a
	}
	out := *a
	out.PromptTokens += b.PromptTokens
	out.CompletionTokens += b.CompletionTokens
	out.TotalTokens += b.TotalTokens
	out.CacheReadTokens += b.CacheReadTokens
	out.CacheWriteTokens += b.CacheWriteTokens
	return out
}

// callDigest fingerprints one executed call for doom-loop correlation. The
// result digest makes identical failures share signatures while distinct
// outputs break the streak.
func callDigest(name string, args json.RawMessage, res tools.Result) string {
	var canon []byte
	var m map[string]any
	if json.Unmarshal(args, &m) == nil {
		canon, _ = json.Marshal(m) // map keys marshal sorted
	} else {
		canon = args
	}
	h1 := sha256.Sum256(append([]byte(name), append([]byte{'\x00'}, canon...)...))
	h2 := sha256.Sum256([]byte(stableExcerpt(res.Content)))
	return hex.EncodeToString(h1[:6]) + ":" + boolMark(res.IsError) + ":" + hex.EncodeToString(h2[:6])
}

// stableExcerpt strips volatile per-execution fields (timing lines) so
// identical operations correlate despite differing durations, and bounds the
// excerpt.
func stableExcerpt(content string) string {
	var kept []string
	for _, l := range strings.Split(content, "\n") {
		if strings.HasPrefix(l, "duration:") {
			continue
		}
		kept = append(kept, l)
	}
	s := strings.Join(kept, "\n")
	if len(s) > 512 {
		s = s[:512]
	}
	return s
}

func boolMark(b bool) string {
	if b {
		return "e"
	}
	return "ok"
}
