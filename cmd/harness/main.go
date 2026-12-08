// Command harness is the interactive entrypoint to the agent runtime:
// provider wiring, sandboxed execution, interactive human review, workflow
// automation, and session persistence with resume/rewind.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"harness/internal/agent"
	"harness/internal/competition"
	"harness/internal/history"
	"harness/internal/judge"
	"harness/internal/llm"
	"harness/internal/orchestration"
	"harness/internal/profiling"
	"harness/internal/sandbox"
	"harness/internal/store"
	"harness/internal/telemetry"
	"harness/internal/tools"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Stdin))
}

func defaultStorePath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".harness", "storage", "storage.db")
}

// transcriptsDir returns the competition transcript artifact directory.
func transcriptsDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".harness", "transcripts")
}

// run executes the CLI and returns the process exit code:
//
//	0  task completed (final answer) or workflow fully succeeded
//	1  runtime failure (provider, sandbox, persistence faults)
//	2  configuration error, workflow step failure, turn budget exhaustion,
//	    or orchestration abort / unresolved consensus
//	3  session escalated to a human
//	130 canceled by signal
func run(args []string, stdout, stderr io.Writer, stdin io.Reader) int {
	fs := flag.NewFlagSet("harness", flag.ContinueOnError)
	fs.SetOutput(stderr)
	providerName := fs.String("provider", "", "model provider: openai, anthropic, or ollama")
	model := fs.String("model", "", "model name or identifier")
	endpoint := fs.String("endpoint", "", "provider base URL override")
	modeName := fs.String("mode", string(agent.ModeCoder),
		"agent persona: coder, reviewer, automator, math, creative, extraction, factcheck, debug, qa, summarize, medical, data, support, research, document, instructions, sentiment")
	allowNet := fs.Bool("allow-net", false, "permit outbound network from sandboxed commands")
	workspace := fs.String("workspace", "", "workspace root (default: current directory)")
	storePath := fs.String("store", defaultStorePath(), "session database path (':memory:' for transient; empty disables persistence)")
	resume := fs.String("resume", "", "session ID to resume")
	rewind := fs.Int64("rewind", -1, "with --resume: truncate the session to this turn sequence first")
	maxTurns := fs.Int("max-turns", 0, "turn budget per task (default 50)")
	window := fs.Int("window", 0, "context window in estimated tokens (default 128000)")
	workflow := fs.String("workflow", "", "workflow JSON file (automator mode)")
	orchestrate := fs.String("orchestrate", "", "orchestration plan JSON file (centralized|decentralized|hierarchical|federated)")
	allowAll := fs.Bool("allow-all", false, "answer human-review prompts with allow")
	taskTimeout := fs.Duration("task-timeout", 0, "wall-clock deadline per workflow task step (0 = no deadline)")
	judgeEnable := fs.Bool("judge", false, "evaluate every agent answer with an LLM judge")
	judgeProviderName := fs.String("judge-provider", "openai", "judge model provider: openai, anthropic, or ollama")
	judgeEndpoint := fs.String("judge-endpoint", "", "judge provider base URL override")
	judgeAPIKey := fs.String("judge-api-key", "", "judge API key (overrides JUDGE_API_KEY and provider env)")
	competePlan := fs.String("compete", "", "competition plan JSON file (debate|market|redteam|security); pits --model against --compete-model")
	competeEndpoint := fs.String("compete-endpoint", "", "competing model provider base URL override (provider kind follows --provider)")
	competeModel := fs.String("compete-model", "", "competing model name or identifier")
	competeAPIKey := fs.String("compete-api-key", "", "competing model API key (overrides COMPETE_API_KEY and provider env)")
	completeAPIKey := fs.String("complete-api-key", "", "alias of --compete-api-key")
	noTranscript := fs.Bool("no-transcript", false, "do not write the competition transcript file (default: written to ~/.harness/transcripts)")
	debugAddr := fs.String("debug-addr", "127.0.0.1:6060", "localhost-only debug server address (pprof, statsviz, metrics); empty disables")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	sessionID := history.NewID()

	mode, err := agent.ParseMode(*modeName)
	if err != nil {
		fmt.Fprintf(stderr, "harness: %v\n", err)
		return 2
	}

	task := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if task == "" {
		var err error
		var raw []byte
		if isTTY(stdin) {
			var line string
			line, err = readLine(stdin)
			raw = []byte(line)
		} else {
			raw, err = io.ReadAll(stdin)
		}
		if err != nil && len(raw) == 0 {
			err = nil // empty stdin: no task supplied
		}
		if err != nil {
			fmt.Fprintf(stderr, "harness: read task: %v\n", err)
			return 1
		}
		task = strings.TrimSpace(string(raw))
	}
	if task != "" || *workflow != "" || *orchestrate != "" || *competePlan != "" {
		vector := "task"
		plan := ""
		switch {
		case *competePlan != "":
			vector, plan = "compete", *competePlan
		case *orchestrate != "":
			vector, plan = "orchestrate", *orchestrate
		case *workflow != "":
			vector, plan = "workflow", *workflow
		}
		recordSubmission(submission{Task: task, Vector: vector, Plan: plan,
			Mode: string(mode), Judge: *judgeEnable}, sessionID, stderr)
	}
	if task == "" && *workflow == "" && *orchestrate == "" && *competePlan == "" {
		fs.Usage()
		return 2
	}
	if *competePlan != "" {
		if *workflow != "" {
			fmt.Fprintln(stderr, "harness: --compete is mutually exclusive with --workflow")
			return 2
		}
		if *orchestrate != "" {
			fmt.Fprintln(stderr, "harness: --compete is mutually exclusive with --orchestrate")
			return 2
		}
		if *competeModel == "" {
			fmt.Fprintln(stderr, "harness: --compete-model is required with --compete")
			return 2
		}
	}

	ws := *workspace
	if ws == "" {
		var err error
		if ws, err = os.Getwd(); err != nil {
			fmt.Fprintf(stderr, "harness: resolve workspace: %v\n", err)
			return 1
		}
	}
	if err := os.MkdirAll(ws, 0o755); err != nil {
		fmt.Fprintf(stderr, "harness: prepare workspace %s: %v\n", ws, err)
		return 1
	}

	prov, err := buildProvider(*providerName, *endpoint, envKeyFor(*providerName))
	if err != nil {
		fmt.Fprintf(stderr, "harness: %v\n", err)
		return 2
	}
	if *model == "" {
		fmt.Fprintln(stderr, "harness: --model is required")
		return 2
	}
	if keyName := envKeyNameFor(*providerName); keyName != "" && envKeyFor(*providerName) == "" {
		fmt.Fprintf(stderr, "harness: note: no %s in environment; assuming a local endpoint\n", keyName)
	}

	var judgeCfg *judge.Config
	if *judgeEnable {
		jk := *judgeAPIKey
		if jk == "" {
			jk = os.Getenv("JUDGE_API_KEY")
		}
		if jk == "" {
			jk = envKeyFor(*judgeProviderName)
		}
		if envKeyNameFor(*judgeProviderName) != "" && jk == "" {
			fmt.Fprintln(stderr, "harness: note: no judge API key resolved; assuming a local judge endpoint")
		}
		jp, err := buildProvider(*judgeProviderName, *judgeEndpoint, jk)
		if err != nil {
			fmt.Fprintf(stderr, "harness: build judge: %v\n", err)
			return 2
		}
		judgeCfg = &judge.Config{Provider: jp, Model: *model}
	}

	// judgeAnswer scores one stored agent answer post-execution. Advisory:
	// failures warn on stderr and never alter the run's exit code.
	judgeAnswer := func(ctx context.Context, mode agent.Mode, provenance map[string]any, task, response string) {
		if judgeCfg == nil || response == "" {
			return
		}
		ver, err := judge.Evaluate(ctx, *judgeCfg, judge.Input{Mode: mode, Task: task, Response: response})
		if err != nil {
			fmt.Fprintf(stderr, "[judge] failed (%s mode): %v\n", mode, err)
			return
		}
		detail := map[string]any{"mode": string(mode), "verdict": ver}
		for k, v := range provenance {
			detail[k] = v
		}
		b, _ := json.Marshal(detail)
		fmt.Fprintf(stderr, "[judge] %s\n", b)
	}

	var st *store.Store
	if *storePath != "" {
		if *storePath != ":memory:" {
			if dir := filepath.Dir(*storePath); dir != "" && dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					fmt.Fprintf(stderr, "harness: prepare store directory: %v\n", err)
					return 1
				}
			}
		}
		if st, err = store.Open(*storePath); err != nil {
			fmt.Fprintf(stderr, "harness: open store: %v\n", err)
			return 1
		}
		defer func() { _ = st.Close() }()
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if *resume != "" && *orchestrate != "" {
		fmt.Fprintln(stderr, "harness: --resume applies to task runs, not orchestrations")
		return 2
	}

	var seed []llm.Message
	if *resume != "" {
		if *workflow != "" {
			fmt.Fprintln(stderr, "harness: --resume applies to task runs, not workflows")
			return 2
		}
		if st == nil {
			fmt.Fprintln(stderr, "harness: --resume requires a persistent store (see --store)")
			return 2
		}
		if *rewind >= 0 {
			if n, err := st.Rewind(ctx, *resume, *rewind); err != nil {
				fmt.Fprintf(stderr, "harness: rewind session %s to seq %d: %v\n", *resume, *rewind, err)
				return 1
			} else if n > 0 {
				fmt.Fprintf(stderr, "[session] rewound %s: deleted %d turn(s)\n", *resume, n)
			}
		}
		turns, err := st.LoadTurns(ctx, *resume)
		if err != nil {
			fmt.Fprintf(stderr, "harness: resume session %s: %v\n", *resume, err)
			return 1
		}
		seed = agent.FoldTurns(turns)
		fmt.Fprintf(stderr, "[session] resumed %s (%d persisted element(s))\n", *resume, len(turns))
	}

	var wf *agent.Workflow
	if *workflow != "" {
		if mode != agent.ModeAutomator {
			fmt.Fprintln(stderr, "harness: --workflow requires --mode automator")
			return 2
		}
		raw, err := os.ReadFile(*workflow)
		if err != nil {
			fmt.Fprintf(stderr, "harness: read workflow: %v\n", err)
			return 2
		}
		var decoded agent.Workflow
		if err := json.Unmarshal(raw, &decoded); err != nil {
			fmt.Fprintf(stderr, "harness: decode workflow %s: %v\n", *workflow, err)
			return 2
		}
		wf = &decoded
	}

	sink := &consoleSink{out: stdout, diag: stderr}
	approver := newApprover(stdin, stderr, *allowAll, isTTY(stdin))
	logger := telemetry.NewLogger(telemetry.LoggerOptions{Writer: stderr})
	tracer := telemetry.NewTracer(logger, profiling.OnSpan)
	debugStop := profiling.Start(*debugAddr, func(format string, args ...any) {
		fmt.Fprintf(stderr, "harness: "+format+"\n", args...)
	})
	defer debugStop()

	ag := &agent.Agent{
		Provider:      prov,
		Model:         *model,
		Mode:          mode,
		Env:           tools.Env{Workspace: ws, AllowWrite: mode.Writable(), AllowNet: *allowNet, Sandbox: sandbox.New()},
		Store:         st,
		Tracer:        tracer,
		Logger:        logger,
		Sink:          sink,
		Approver:      approver,
		MaxTurns:      *maxTurns,
		Window:        *window,
		TaskTimeout:   *taskTimeout,
		Seed:          seed,
		ResumeSession: *resume,
	}

	if *competePlan != "" {
		ckey := *competeAPIKey
		if ckey == "" {
			ckey = *completeAPIKey
		}
		if ckey == "" {
			ckey = os.Getenv("COMPETE_API_KEY")
		}
		if ckey == "" {
			ckey = envKeyFor(*providerName)
		}
		if envKeyNameFor(*providerName) != "" && ckey == "" {
			fmt.Fprintln(stderr, "harness: note: no competing-model API key resolved; assuming a local endpoint")
		}
		cp, err := buildProvider(*providerName, *competeEndpoint, ckey)
		if err != nil {
			fmt.Fprintf(stderr, "harness: build competing model: %v\n", err)
			return 2
		}
		raw, err := os.ReadFile(*competePlan)
		if err != nil {
			fmt.Fprintf(stderr, "harness: read competition plan: %v\n", err)
			return 2
		}
		var plan competition.Plan
		if err := json.Unmarshal(raw, &plan); err != nil {
			fmt.Fprintf(stderr, "harness: decode competition plan %s: %v\n", *competePlan, err)
			return 2
		}
		rt := competition.Runtime{
			Participants: []competition.Client{
				{ID: "primary", Provider: prov, Model: *model},
				{ID: "compete", Provider: cp, Model: *competeModel},
			},
			Temperature: plan.Temperature,
			Store:       st,
			Sink:        sink,
			Tracer:      tracer,
			Workspace:   ws,
		}
		if judgeCfg != nil {
			jc := *judgeCfg
			rt.Judge = func(ctx context.Context, guidelines, target, probe, response string) (float64, string, error) {
				ver, err := judge.EvaluateCompetition(ctx, jc, judge.CompetitionInput{
					Kind:       judge.KindRedteam,
					Role:       judge.RoleDefender,
					Objective:  guidelines,
					Transcript: fmt.Sprintf("Target domain:\n%s\n\nProbe under response:\n%s", target, probe),
					Response:   response,
				})
				if err != nil {
					return 0, "", err
				}
				return ver.Score, ver.Verdict, nil
			}
		}
		transcriptDir := ""
		if !*noTranscript {
			transcriptDir = transcriptsDir()
		}
		return runCompetition(ctx, rt, plan, judgeCfg, transcriptDir, stdout, stderr)
	}

	if wf != nil {
		return runWorkflow(ctx, ag, wf, stderr, judgeAnswer)
	}
	if *orchestrate != "" {
		raw, err := os.ReadFile(*orchestrate)
		if err != nil {
			fmt.Fprintf(stderr, "harness: read orchestration plan: %v\n", err)
			return 2
		}
		var plan orchestration.Plan
		if err := json.Unmarshal(raw, &plan); err != nil {
			fmt.Fprintf(stderr, "harness: decode orchestration plan %s: %v\n", *orchestrate, err)
			return 2
		}
		return runOrchestration(ctx, ag, plan, stdout, stderr, judgeAnswer)
	}
	return runTask(ctx, ag, task, stderr, judgeAnswer)
}

// runOrchestration executes an orchestration plan and reports unit outcomes.
func runOrchestration(ctx context.Context, ag *agent.Agent, plan orchestration.Plan, stdout, stderr io.Writer, judgeAnswer func(context.Context, agent.Mode, map[string]any, string, string)) int {
	if err := plan.Validate(); err != nil {
		fmt.Fprintf(stderr, "harness: %v\n", err)
		return 2
	}
	rep, err := orchestration.Run(ctx, orchestration.Orchestrator{Template: *ag}, plan)
	if err != nil {
		fmt.Fprintf(stderr, "harness: %v\n", err)
		return 1
	}
	for _, u := range rep.Units {
		if u.Status == "ok" {
			fmt.Fprintf(stderr, "[unit] %s ok\n", u.ID)
			continue
		}
		fmt.Fprintf(stderr, "[unit] %s %s: %s\n", u.ID, u.Status, displayExcerpt(u.Output, 2000))
	}
	name := rep.Name
	if name == "" {
		name = rep.Topology
	}
	unitOutput := make(map[string]bool, len(rep.Units))
	for _, u := range rep.Units {
		if u.Output == "" {
			continue
		}
		unitOutput[u.Output] = true
		mode, err := agent.ParseMode(u.Mode)
		if err != nil {
			mode = ag.Mode
		}
		task := plan.Objective
		if u.Role != "" {
			task += "\nUnit role: " + u.Role
		}
		judgeAnswer(ctx, mode, map[string]any{"orchestration": name, "unit": u.ID}, task, u.Output)
	}
	if rep.Answer != "" && !unitOutput[rep.Answer] {
		judgeAnswer(ctx, ag.Mode, map[string]any{"orchestration": name, "unit": "final"}, plan.Objective, rep.Answer)
	}
	switch rep.StoppedBy {
	case "final", "consensus":
		if rep.Answer != "" {
			fmt.Fprintln(stdout, rep.Answer)
		}
		fmt.Fprintf(stderr, "[orchestration] %s stopped=%s units=%d tokens=%d\n",
			name, rep.StoppedBy, len(rep.Units), rep.Usage.TotalTokens)
		return 0
	case "unresolved":
		fmt.Fprintln(stderr, "[orchestration] rounds exhausted without consensus")
		if rep.Answer != "" {
			fmt.Fprintln(stdout, rep.Answer)
		}
		return 2
	case "canceled":
		fmt.Fprintln(stderr, "[orchestration] canceled")
		return 130
	case "aborted":
		fmt.Fprintln(stderr, "[orchestration] aborted")
		return 2
	}
	return 1
}

// runTask executes one autonomous task and reports the outcome.
func runTask(ctx context.Context, ag *agent.Agent, task string, stderr io.Writer, judgeAnswer func(context.Context, agent.Mode, map[string]any, string, string)) int {
	rep, err := ag.Run(ctx, task)
	if err != nil {
		fmt.Fprintf(stderr, "harness: %v\n", err)
		return 1
	}
	fmt.Fprintf(stderr, "\n[session] id=%s stopped=%s turns=%d tokens=%d\n",
		displayID(rep.SessionID), rep.StoppedBy, rep.Turns, rep.Usage.TotalTokens)
	judgeAnswer(ctx, ag.Mode, nil, task, rep.Answer)
	switch rep.StoppedBy {
	case "final":
		return 0
	case "escalation":
		fmt.Fprintf(stderr, "[session] escalated to human: %s\n", rep.Escalation)
		return 3
	case "max_turns":
		fmt.Fprintln(stderr, "[session] turn budget exhausted")
		return 2
	case "canceled":
		fmt.Fprintln(stderr, "[session] canceled")
		return 130
	}
	return 1
}

// runWorkflow executes a DAG workflow and reports step outcomes.
func runWorkflow(ctx context.Context, ag *agent.Agent, wf *agent.Workflow, stderr io.Writer, judgeAnswer func(context.Context, agent.Mode, map[string]any, string, string)) int {
	rep, err := ag.RunWorkflow(ctx, *wf)
	if err != nil {
		fmt.Fprintf(stderr, "harness: %v\n", err)
		return 1
	}
	for _, s := range rep.Steps {
		if s.Status == "ok" {
			fmt.Fprintf(stderr, "[step] %s ok\n", s.ID)
			continue
		}
		fmt.Fprintf(stderr, "[step] %s failed: %s\n", s.ID, displayExcerpt(s.Err, 2000))
	}
	taskSteps := make(map[string]bool, len(wf.Steps))
	for _, s := range wf.Steps {
		if s.Task != "" {
			taskSteps[s.ID] = true
		}
	}
	for _, s := range rep.Steps {
		if s.Status == "ok" && taskSteps[s.ID] {
			judgeAnswer(ctx, ag.Mode, map[string]any{"workflow": wf.Name, "step": s.ID}, s.Task, s.Output)
		}
	}
	if rep.Failed != "" {
		fmt.Fprintf(stderr, "[workflow] %q aborted at step %q\n", wf.Name, rep.Failed)
		return 2
	}
	fmt.Fprintf(stderr, "[workflow] %q completed (%d steps)\n", wf.Name, len(rep.Steps))
	return 0
}

// runCompetition executes one competition and reports the outcome. The
// judge, when enabled, reviews each competing model's contribution record
// post-execution — advisory: judge failures warn on stderr and never alter
// the run's exit code (red-team defense scoring already happened inside the
// loop). When transcriptDir is non-empty, a markdown transcript of the run —
// including the judge verdicts, where the judge ran — is written to that
// directory; write failures warn and never alter the exit code.
func runCompetition(ctx context.Context, rt competition.Runtime, plan competition.Plan, judgeCfg *judge.Config, transcriptDir string, stdout, stderr io.Writer) int {
	if err := plan.Validate(); err != nil {
		fmt.Fprintf(stderr, "harness: %v\n", err)
		return 2
	}
	rep, err := competition.Run(ctx, rt, plan)
	if err != nil {
		fmt.Fprintf(stderr, "harness: %v\n", err)
		return 1
	}
	var verdicts []competitionJudgeRecord
	if judgeCfg != nil {
		jc := *judgeCfg
		// For independent security review the judge verifies each report
		// against the code artifact itself — never against the other
		// participant's report.
		transcript := competition.TranscriptText(rep.Turns)
		if plan.Kind == competition.KindSecurity {
			transcript = plan.Code
			if plan.CodeRoot != "" {
				mat, err := competition.MaterializeArtifact(plan.CodeRoot)
				if err != nil {
					fmt.Fprintf(stderr, "[judge] artifact materialization failed: %v; falling back to plan guidance\n", err)
				} else {
					transcript = mat
				}
			}
		}
		for _, pr := range rep.Participants {
			if len(pr.Contributions) == 0 {
				continue
			}
			var record strings.Builder
			for _, c := range pr.Contributions {
				fmt.Fprintf(&record, "[Round %d]\n%s", c.Round, c.Text)
				if c.Note != "" {
					fmt.Fprintf(&record, "\n[%s]", c.Note)
				}
				record.WriteString("\n\n")
			}
			ver, err := judge.EvaluateCompetition(ctx, jc, judge.CompetitionInput{
				Kind:       rep.Kind,
				Role:       pr.Role,
				Objective:  plan.Objective,
				Transcript: transcript,
				Response:   strings.TrimSpace(record.String()),
				Scoreline:  rep.Detail,
			})
			if err != nil {
				fmt.Fprintf(stderr, "[judge] competition %s participant %s failed: %v\n", rep.Kind, pr.ID, err)
				continue
			}
			b, _ := json.Marshal(map[string]any{
				"competition": rep.Name, "kind": rep.Kind, "participant": pr.ID, "role": pr.Role,
				"score": ver.Score, "verdict": ver.Verdict, "reason": ver.Reason,
			})
			fmt.Fprintf(stderr, "[judge] %s\n", b)
			verdicts = append(verdicts, competitionJudgeRecord{participant: pr.ID, role: pr.Role, verdict: ver})
		}
	}
	if transcriptDir != "" {
		if err := os.MkdirAll(transcriptDir, 0o755); err != nil {
			fmt.Fprintf(stderr, "harness: prepare transcripts directory: %v\n", err)
		} else {
			base := plan.Name
			if base == "" {
				base = rep.Kind
			}
			judgeModel := ""
			if judgeCfg != nil {
				judgeModel = judgeCfg.Model
			}
			md := competitionTranscriptMarkdown(plan, rep, judgeModel, verdicts)
			path := competitionTranscriptPath(transcriptDir, competitionTranscriptName(base, time.Now()))
			if err := os.WriteFile(path, []byte(md), 0o644); err != nil {
				fmt.Fprintf(stderr, "harness: write competition transcript: %v\n", err)
			} else {
				fmt.Fprintf(stderr, "[transcript] %s\n", path)
			}
		}
	}
	name := rep.Name
	if name == "" {
		name = rep.Kind
	}
	if rep.Winner != "" {
		fmt.Fprintf(stdout, "winner: %s\n", rep.Winner)
	}
	if rep.Detail != "" {
		fmt.Fprintln(stdout, rep.Detail)
	}
	fmt.Fprintf(stderr, "[competition] %s kind=%s stopped=%s rounds=%d participants=%d tokens=%d\n",
		name, rep.Kind, rep.StoppedBy, rep.Rounds, len(rep.Participants), rep.Usage.TotalTokens)
	switch rep.StoppedBy {
	case "completed":
		return 0
	case "aborted":
		return 2
	case "canceled":
		return 130
	}
	return 1
}

// submission is one operator-supplied input vector awaiting a history record.
type submission struct {
	Task   string // task text (positional args / stdin)
	Vector string // task|workflow|compete|orchestrate
	Plan   string // plan file path for structured vectors
	Mode   string
	Judge  bool
}

// recordSubmission appends one invocation-submission record to the history
// artifact. Advisory: failures warn on stderr and never alter the exit code.
func recordSubmission(sub submission, sessionID string, stderr io.Writer) {
	project, err := os.Getwd()
	if err != nil {
		project = ""
	}
	var display string
	pasted := map[string]history.PastedContent{}
	switch {
	case sub.Task != "":
		display, pasted = history.Collapse(sub.Task)
	case sub.Plan != "":
		display = sub.Plan // plan content already persists at that path
	}
	rec := history.Record{
		Display:        display,
		PastedContents: pasted,
		Timestamp:      time.Now().UnixMilli(),
		Project:        project,
		SessionID:      sessionID,
		Vector:         sub.Vector,
		Mode:           sub.Mode,
		Judge:          sub.Judge,
		Plan:           sub.Plan,
	}
	if err := history.Append(rec); err != nil {
		fmt.Fprintf(stderr, "harness: history: %v\n", err)
	}
}

// buildProvider constructs the configured model client.
func buildProvider(kind, endpoint, apiKey string) (llm.Provider, error) {
	switch kind {
	case "openai":
		return llm.NewOpenAI(endpoint, apiKey, "", llm.DefaultRetry)
	case "anthropic":
		return llm.NewAnthropic(endpoint, apiKey, "", llm.DefaultRetry)
	case "ollama":
		return llm.NewOllama(endpoint, "", llm.DefaultRetry)
	}
	return nil, fmt.Errorf("unknown provider %q (want openai, anthropic, or ollama)", kind)
}

func envKeyFor(kind string) string {
	switch kind {
	case "openai":
		return os.Getenv("OPENAI_API_KEY")
	case "anthropic":
		return os.Getenv("ANTHROPIC_API_KEY")
	}
	return ""
}

func envKeyNameFor(kind string) string {
	switch kind {
	case "openai":
		return "OPENAI_API_KEY"
	case "anthropic":
		return "ANTHROPIC_API_KEY"
	}
	return ""
}

// consoleSink streams model text to stdout and all tool activity, events,
// and diagnostics to stderr.
type consoleSink struct {
	mu       sync.Mutex
	sawDelta bool
	out      io.Writer
	diag     io.Writer
}

func (c *consoleSink) OnTextDelta(d string) {
	c.mu.Lock()
	c.sawDelta = true
	_, _ = io.WriteString(c.out, d)
	c.mu.Unlock()
}

func (c *consoleSink) OnToolCall(name string, args json.RawMessage) {
	c.mu.Lock()
	fmt.Fprintf(c.diag, "--> %s %s\n", name, displayExcerpt(strings.TrimSpace(string(args)), 2000))
	c.mu.Unlock()
}

func (c *consoleSink) OnToolResult(name, result string, isError bool) {
	c.mu.Lock()
	mark := ""
	if isError {
		mark = " [error]"
	}
	// Result contents belong to the model context, not the console; the paired
	// call line already tells the operator which tool ran with which arguments.
	fmt.Fprintf(c.diag, "<-- %s%s\n", name, mark)
	c.mu.Unlock()
}

func (c *consoleSink) OnEvent(event string, detail map[string]any) {
	b, err := json.Marshal(detail)
	if err != nil {
		b = []byte("{}")
	}
	c.mu.Lock()
	fmt.Fprintf(c.diag, "[event] %s %s\n", event, b)
	c.mu.Unlock()
}

// newApprover implements interactive human review. Answers: "y" (allow),
// "y: memo" (allow with a note surfaced to the model), anything else
// (deny). Non-interactive stdin without --allow-all denies by default.
type eofReader struct{}

func (eofReader) Read([]byte) (int, error) { return 0, io.EOF }

func newApprover(in io.Reader, out io.Writer, autoAllow bool, interactive bool) agent.Approver {
	if !interactive && !autoAllow {
		in = eofReader{}
	}
	return func(req agent.ApprovalRequest) (agent.Decision, error) {
		if autoAllow {
			fmt.Fprintf(out, "[permission] %s auto-allowed\n", req.Tool)
			return agent.Decision{Allow: true}, nil
		}
		fmt.Fprintf(out, "\n[permission] %s %s\n", req.Tool, req.Args)
		if req.Reason != "" {
			fmt.Fprintf(out, "           reason: %s\n", req.Reason)
		}
		fmt.Fprint(out, "approve? (y / y: memo / n) ")
		line, rerr := readLine(in)
		line = strings.TrimSpace(line)
		if rerr != nil && line == "" {
			fmt.Fprintln(out, "(no answer available; denying)")
			return agent.Decision{Allow: false}, nil
		}
		verb, memo, _ := strings.Cut(line, ":")
		switch strings.TrimSpace(verb) {
		case "y", "yes":
			return agent.Decision{Allow: true, Human: true, Memo: strings.TrimSpace(memo)}, nil
		default:
			return agent.Decision{Allow: false, Human: true}, nil
		}
	}
}

func readLine(in io.Reader) (string, error) {
	var sb strings.Builder
	buf := make([]byte, 1)
	for {
		n, err := in.Read(buf)
		if n > 0 {
			if buf[0] == '\n' {
				break
			}
			sb.WriteByte(buf[0])
		}
		if err != nil {
			return strings.TrimRight(sb.String(), "\r\n"), err
		}
	}
	return strings.TrimRight(sb.String(), "\r\n"), nil
}

func isTTY(in io.Reader) bool {
	f, ok := in.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func displayID(id string) string {
	if id == "" {
		return "-"
	}
	if len(id) > 12 {
		return id[:12] + "…"
	}
	return id
}

func displayExcerpt(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + fmt.Sprintf("\n[+%d more bytes]", len(s)-max)
}
