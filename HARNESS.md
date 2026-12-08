# harness

A production-grade LLM agent runtime in Go. It runs autonomous sessions for
seventeen personas — **coder** (task execution with the full toolset),
**reviewer** (read-only analysis), **automator** (DAG workflow execution), and
fourteen task-specific expert roles (`math`, `creative`, `extraction`,
`factcheck`, `debug`, `qa`, `summarize`, `medical`, `data`, `support`,
`research`, `document`, `instructions`, `sentiment`) — with every
shell command jailed in an OS-level sandbox, human-in-the-loop permission
gating, doom-loop detection, context-window compaction, structured tracing,
SQLite-backed session persistence with resume and rewind, and four
multi-agent orchestration topologies (**centralized**, **decentralized**,
**hierarchical**, **federated**) under which any agent mode may be seated as
an orchestrated unit. Two models additionally compete directly — debate
arenas, market simulations, and adversarial red-teaming loops — under fixed
turn structure enforced by construction, with deterministic outcomes and
judge-scored adjudication.

This is an autonomous runtime, not a chat wrapper: the model proposes tool
calls, the runtime gates, executes, audits, and feeds back the results in a
deterministic ReAct loop until the task completes, the budget exhausts, a
human intervenes, or the operator cancels.

## Architecture

| Path | Role |
|---|---|
| `cmd/harness` | CLI entrypoint: provider wiring, sandboxed execution, interactive human review, workflow automation, session resume/rewind |
| `internal/llm` | Streaming-first provider abstraction: OpenAI-compatible `/v1/chat/completions`, Anthropic `/v1/messages`, Ollama `/api/chat`. Tool calling, structured outputs, token-usage accounting, pre-stream exponential-backoff retries, context cancellation |
| `internal/agent` | The ReAct loop: turn consumption, permission gating, doom-loop detection (repetition + oscillation), context compaction, mode personas, HITL escalation, DAG workflow execution, resume seams |
| `internal/sandbox` | Process jailing: Linux namespaces + LandLock (primary), macOS Seatbelt, with an empirically-validated degraded lane for seccomp-restricted hosts. Timeouts, capped output draining, process-tree reaping |
| `internal/tools` | JSON-schema-validated tool registry: `fs_read`, `fs_edit`, `fs_search` (gitignore-aware), `shell_exec`, `git_ops`. Workspace confinement is lexical and symlink-verified |
| `internal/store` | Session persistence on SQLite via `modernc.org/sqlite` (pure Go, no CGO): turns (resume/rewind), append-only audit |
| `internal/orchestration` | Multi-agent orchestration topologies: centralized (a single directing orchestrator), decentralized (peer deliberation and group consensus), hierarchical (tiered command structure), federated (independent parties with scoped data domains exchanging distilled contributions). Units are worker agent sessions; coordination runs over schema-bound structured exchanges |
| `internal/competition` | Structured model-vs-model competitions: debate (alternating turns over a shared transcript), market (simultaneous resource allocation with harness-computed payoffs), redteam (adversarial probe loops with judged breaks). Turn order, context allowlists, and round bounds are enforced by construction |
| `internal/judge` | LLM-as-a-judge post-execution scoring: every agent answer judged against the rubric embedded for the mode that produced it; verdicts advisory to exit codes (`--judge`) |
| `internal/telemetry` | Structured tracing: OTel-compatible span hooks (trace/span IDs, parent linkage, attributes, exporters) emitted as slog records; component logger |

All state is per-invocation. Agent values are immutable after construction;
concurrent runs share no mutable configuration. Every fault wraps its cause
explicitly.

## Requirements

- **Go ≥ 1.26.0** (module directive). Dependencies are pure Go — including
  the SQLite driver — so there is no CGO requirement and cross-compilation
  is a plain environment-variable build.
- **A model endpoint**, one of:
  - hosted OpenAI-compatible API (`OPENAI_API_KEY`), including local servers
    that speak the same dialect (e.g. llama.cpp's `llama-server`);
  - Anthropic Messages API (`ANTHROPIC_API_KEY`);
  - a local [Ollama](https://ollama.com) instance (no key required).
- **A workspace directory** — any writable path; commands execute with the
  workspace as their root. Reviewer sessions mount it read-only.
- **Sandbox posture** (Linux): the primary jail uses user/mount namespaces
  plus LandLock. Hosts whose seccomp filters deny `clone(CLONE_NEWUSER)`
  (common in containers and sandboxes) automatically run the degraded
  lane — LandLock-only confinement with timeouts and output caps still in
  force — and say so explicitly: every command result carries
  `warning: namespace isolation unavailable ...; running degraded with
  limits only`. Treat that warning as expected host behavior, not a
  regression. macOS uses Seatbelt profiles. There is no silent fallback:
  isolation gaps surface as warnings in results and telemetry.
- Persistence (optional but default-on in the CLI) writes one SQLite file.
  Default location `~/.harness/storage/storage.db`; override with `--store`, or pass
  `--store :memory:` for a transient database.
- Submission history: every operator-supplied input — task text, or a
  workflow, competition, or orchestration invocation — is appended to
  `~/.harness/history.jsonl`: display text (multi-line tasks collapse to a
  paste placeholder with the full text retained; plan-file vectors show the
  plan path), timestamp, project directory, session identifier, and the
  invocation's vector, mode, judge flag, and plan path. Advisory: write
  failures warn and never alter the run's outcome.

## Setup

```sh
go build -o harness ./cmd/harness
```

Verify the tree (formatting, vetting, full unit suite under the race
detector):

```sh
gofmt -l cmd/ internal/
go vet ./...
go test ./... -count=1 -race
```

Cross-compilation requires nothing beyond Go itself:

```sh
GOOS=darwin GOARCH=arm64 go build ./...
GOOS=windows GOARCH=amd64 go build ./...
```

## Quickstart

Point at a local Ollama model and run a task:

```sh
harness --provider ollama --model qwen3 \
        --workspace ~/projects/myrepo \
        "summarize what changed in the last commit and list risky lines"
```

Model text streams to **stdout**; every tool invocation, observation,
permission event, and span record goes to **stderr**. Expected first-run
stderr shape on a restricted host:

```
--> git_ops {"op":"log","count":5}
<-- git_ops:
...
warning: namespace isolation unavailable (operation not permitted); running degraded with limits only
[session] id=<12-hex…> stopped=final turns=N tokens=M
```

With hosted providers, export the matching key first:

```sh
export ANTHROPIC_API_KEY=...    # --provider anthropic
export OPENAI_API_KEY=...       # --provider openai
```

Local OpenAI-compatible servers take `--endpoint http://127.0.0.1:8080/v1`.

## Configuration reference

### CLI flags

| Flag | Meaning |
|---|---|
| `--provider` | `openai`, `anthropic`, or `ollama` (required) |
| `--model` | Model name/identifier (required) |
| `--endpoint` | Provider base-URL override (defaults per provider) |
| `--mode` | `coder` (default), `reviewer`, `automator`, or an expert role: `math`, `creative`, `extraction`, `factcheck`, `debug`, `qa`, `summarize`, `medical`, `data`, `support`, `research`, `document`, `instructions`, `sentiment` |
| `--allow-net` | Permit outbound network from sandboxed commands (default: isolated) |
| `--workspace` | Workspace root (default: current directory) |
| `--store` | Session database path; `:memory:` transient, empty disables persistence (default `~/.harness/storage/storage.db`) |
| `--resume` | Session ID to resume (task runs) |
| `--rewind` | With `--resume`: truncate the session to this turn sequence first |
| `--max-turns` | Turn budget per task (default 50) |
| `--window` | Context window in estimated tokens (default 128000); compaction triggers at ~80% |
| `--workflow` | Workflow JSON file (requires `--mode automator`) |
| `--orchestrate` | Orchestration plan JSON file (`centralized`, `decentralized`, `hierarchical`, or `federated`); mutually exclusive with `--workflow`; worker modes are named inside the plan |
| `--compete` | Competition plan JSON file (`debate`, `market`, or `redteam`); pits `--model` against `--compete-model`; mutually exclusive with `--workflow` and `--orchestrate` |
| `--compete-model` | Competing model name/identifier (required with `--compete`) |
| `--compete-endpoint` | Competing model provider base-URL override (provider kind follows `--provider`) |
| `--compete-api-key` | Competing model API key (alias `--complete-api-key`; overrides `COMPETE_API_KEY` and the competing provider's env) |
| `--no-transcript` | Suppress the competition transcript file (default: written to `~/.harness/transcripts/`) |
| `--allow-all` | Answer human-review prompts with allow (scripted/CI use) |
| `--judge` | Enable LLM-as-a-judge evaluation of every agent answer (default: off) |
| `--judge-provider` | Judge model provider: `openai` (default), `anthropic`, or `ollama` |
| `--judge-endpoint` | Judge provider base-URL override (defaults per judge provider) |
| `--judge-api-key` | Judge API key (overrides `JUDGE_API_KEY` and the judge provider's env) |

### Exit codes

| Code | Meaning |
|---|---|
| 0 | Task completed with a final answer, or workflow fully succeeded |
| 1 | Runtime failure (provider, sandbox, persistence fault) |
| 2 | Configuration error, workflow step failure, turn-budget exhaustion, orchestration abort / unresolved consensus, or competition abort |
| 3 | Session escalated to a human (doom-loop second trip) |
| 130 | Canceled by signal (SIGINT/SIGTERM) |

Judge failures never alter these codes: they surface as `[judge] failed`
warnings and are advisory to the run.

### Human review

Coder and automator sessions default to **ask**: every tool call prompts a
human. Answers:

```
[permission] shell_exec {"command":"make test"}
           reason: default-ask
approve? (y / y: memo / n)
```

- `y` — allow;
- `y: memo` — allow and surface the memo to the model on the resumed turn;
- anything else — deny (the model receives a denial observation and adapts).

Non-interactive stdin denies by default unless `--allow-all` is set. The
same grammar answers **doom-loop escalations**, where the reason names the
repeating/oscillating pattern.

### Workflow JSON (automator)

```json
{
  "name": "release-gate",
  "steps": [
    {"id": "build", "command": "make build"},
    {"id": "tests", "command": "make test", "needs": ["build"]},
    {"id": "review", "task": "Review the diff produced by the build and list risks", "needs": ["build"]}
  ]
}
```

Steps form a DAG: exactly one of `command` (executed sandboxed) or `task`
(a nested agent task) per step; `needs` edges are validated (unknown
dependencies, duplicates, cycles) before anything executes. Earlier steps'
outputs substitute into later steps as `{stepID}`. A failing step aborts the
remainder and is **reported** (exit 2), not raised as a crash.

### Orchestration plans (`--orchestrate`)

Multi-agent orchestration: every agent mode may be seated as a unit of any
topology. Each orchestrated unit runs as its own persisted session under its
own mode's posture — sandboxed tools, permission gating, human review,
doom-loop protection — and every unit, delegation, position, contribution,
and consolidation lands in the audit trail and the telemetry trace.

```json
{
  "name": "release-gate",
  "topology": "centralized",
  "objective": "decide whether the build is releasable",
  "max_rounds": 5,
  "workers": [
    {"id": "audit", "mode": "reviewer", "task": "diff audit"},
    {"id": "tests", "mode": "debug"}
  ]
}
```

- **centralized** — one directing orchestrator assigns tasks to the worker
  roster and makes the final decision. Iterative: while work remains, each
  planning exchange returns task assignments; when done it returns the final
  decision. `max_rounds` bounds the exchanges (default 5). Worker failures
  are reported back to the orchestrator, which adapts.
- **decentralized** — the `workers` roster acts as deliberating peers with no
  central controller. Each round, peers receive each other's prior-round
  positions directly (`stance`/`reasoning`/`confidence`/`consensus`);
  convergence is decided mechanically by stance unanimity. Rounds exhausted
  without convergence report the majority position with dissent surfaced
  (exit 2). `max_rounds` defaults to 3. A faulting peer is dropped from the
  round, not down with the group.
- **hierarchical** — `tiers` name the command structure top-down:
  `{"role": "...", "mode": "...", "max_tasks": 4}`. Upper tiers decompose
  directives into sub-tasks for the tier below, the bottom tier executes, and
  consolidation flows back up. A faulting node bubbles a failure report to
  its parent, which consolidates around it; only a top-node fault aborts.
- **federated** — `parties` name independent members, each confined to its
  own data domain (`workspace`, default: the shared workspace) under an
  inspection-only posture. Parties exchange only distilled contributions
  (`contribution`/`caveats`/`provenance`); an aggregator synthesizes the
  joint answer from contributions alone — raw domain data never crosses the
  boundary. Silent or faulting parties are carried as such.

Exit codes: final decision or consensus → 0; unresolved consensus or abort →
2; canceled → 130.

### Competition plans (`--compete`)

Structured model-vs-model competition: `--model` sits at participant[0] and
`--compete-model` at participant[1], roles assigned by kind (debate
proponent/opponent, market agent/agent, redteam defender/attacker). Turn
order and round bounds are fixed by construction — alternating roles debate
over a fully shared transcript; market agents move simultaneously with
allocations clamped to schema and budget, contested demand resolved by
round-alternating priority; redteam attackers evolve probes from their own
history plus judged outcomes while defenders answer under stated guidelines
hidden from the attacker. Rounds default to 3 (debate) / 4 (market) / 4
(redteam), capped at 12; temperature and context limits are identical across
participants. Payoffs and break determination are computed by the runtime,
never asserted by models.

```json
{
  "name": "market-energy-allocation",
  "kind": "market",
  "objective": "Compete for scarce demand across named segments",
  "rounds": 4,
  "budget": 20,
  "segments": [
    {"name": "energy", "demand": 24, "value": 1.5},
    {"name": "data", "demand": 12, "value": 3.0}
  ]
}
```

Debate plans carry an `affirmative`; redteam plans carry `guidelines`,
`target`, and `break_threshold` (default 5.0). Exit codes: completed → 0;
both participants faulting a round aborts → 2; canceled → 130. With
`--judge`, redteam probes are additionally judged inside the loop for break
determination, and every participant's record is reviewed post-execution
under the competition rubric. Every competition also writes a markdown
transcript to `~/.harness/transcripts/`
(`competition-<name>-<timestamp>.md`; existing names are suffixed, never
overwritten) — default behavior, suppressed with `--no-transcript`; with
`--judge`, the post-execution verdicts (score, verdict, reason, criteria)
are appended. Audit events: `competition.*`. Mechanics and scenarios:
`eval/competitions/`.

### LLM judge (`--judge`)

Optional LLM-as-a-judge evaluation. When enabled, every agent answer the run
produces — the task final answer, each workflow task-step output, each
orchestration unit output, the orchestration final answer, and each
competition participant record — is scored post-execution against the rubric
embedded in code for the structure that produced it (`internal/judge`). The judge sees the task given to the agent and the
stored response; it cannot inspect the workspace or execution trace.

Verdicts print to **stderr** as `[judge]` JSON lines; stdout stays the answer
channel:

```
[judge] {"mode":"qa","verdict":{"score":8.5,"verdict":"sound","reason":"...","criteria":[{"name":"directness","score":9,"note":"..."}]}}
[judge] {"mode":"automator","verdict":{...},"workflow":"release-gate","step":"review"}
```

- **Judge model**: the `--model` value. **Endpoint**: `--judge-endpoint`,
  defaulting per `--judge-provider`. **Key**: `--judge-api-key` →
  `JUDGE_API_KEY` → the judge provider's env var; with none resolved the CLI
  warns and assumes a local endpoint.
- **Cost**: one external judge API call per judged answer — workflow steps
  and orchestration units multiply the count.
- Command-step (sandbox) outputs are not agent answers and are never judged.
- Judge failures are advisory: a `[judge] failed` warning, exit code
  unchanged.
- Per-mode judging scenarios and canned-response fixtures: `eval/judge/`.

### Tool surfaces (what the model may issue)

| Tool | Parameters |
|---|---|
| `fs_read` | `path` (required), `offset` (1-based, default 1), `limit` (default 2000) |
| `fs_edit` | `path`, `old_string`, `new_string` (required); `replace_all` (uniqueness otherwise enforced) |
| `fs_search` | `pattern` (required, regexp per line), `path`, `glob`, `max_results` (default 100); gitignore-aware |
| `shell_exec` | `command` (required, via `/bin/sh -c`), `timeout_ms`; **always sandboxed** |
| `git_ops` | `op` (`status`/`log`/`diff`/`show`), `ref`, `count` (≤200), `path` |

Reviewer sessions expose only `fs_read`, `fs_search`, `git_ops` and mount the
workspace read-only; a mutating call from a reviewer surfaces as an
`unknown tool` observation rather than an execution.

## Security posture

- Every shell command executes inside the sandbox; there is no out-of-jail
  execution path. Timeouts bound each execution; output is capped and
  truncated markers are preserved; the process tree is reaped.
- Workspace confinement is enforced lexically (relative/absolute/symlink
  escapes rejected) and verified against the real filesystem, so paths
  cannot wander outside the workspace.
- Permission rules (allow/ask/deny) scope by tool name and glob path
  patterns; the most specific rule wins. Audits record every denial and
  grant, append-only.
- Doom-loop detection correlates executed calls by canonical argument +
  outcome digests. Three identical trips inject a reflection prompt; a
  persisted trip (or an oscillating ABAB error pattern) escalates to a human
  with the pattern named. Context compaction folds older turns into a
  structured summary while preserving pinned content and the recent window.

## Documentation

- [`eval/`](eval/) — the end-to-end scenario suites: one file per agent mode
  (`eval/modes/`), per orchestration topology (`eval/orchestrations/`), per
  competition kind (`eval/competitions/`), and per judge rubric
  (`eval/judge/`), with task and plan fixtures under `eval/fixtures/`.
