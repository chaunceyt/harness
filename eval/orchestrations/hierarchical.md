# Hierarchical topology — end-to-end scenarios

**Mechanics.** Ordered tiers of `{role, mode, max_tasks}` (default max_tasks 4). Upper tiers are manager tiers: they decompose the objective into delegations aimed at the tier below (`orchestration.node.plan` records the delegation count) and consolidate child reports back up. The bottom tier executes with its mode's tools. Consolidation failure degrades to a mechanical merge of child reports (`orchestration.node.degraded_consolidation`, output marked "degraded: merged child reports").

**Exit codes.** `final` → 0 · `aborted` (top node failed) → 2 · canceled → 130 · runtime fault → 1.

**Audit events.** `orchestration.node.plan` (node, delegations count), `orchestration.node.fault`, `orchestration.node.degraded_consolidation`, `orchestration.worker.start` / `orchestration.worker.result`, `orchestration.final` (top node role), `orchestration.aborted`.

**Power under test.** Decompose downward, consolidate upward — including multi-stage decomposition depth where intermediate tiers answer sub-questions without touching the filesystem and only the bottom tier executes.

## Scenario 1 — Two-tier defect report

Plan fixture: `eval/fixtures/orchestrations/hier-defect-report.json`

```json
{
  "name": "hier-defect-report",
  "topology": "hierarchical",
  "objective": "Produce a three-part defect report on eval/fixtures/patch.sh: (1) quote the contract its header claims; (2) give the exact command that reproduces the violation and the shape of its output; (3) state the smallest fix and the regression check that pins it.",
  "tiers": [
    {"role": "command", "mode": "instructions", "max_tasks": 3},
    {"role": "execution", "mode": "debug"}
  ]
}
```

**What this exercises.** The command tier (instructions mode, max_tasks 3) decomposes the objective against the known defect in `eval/fixtures/patch.sh` — the missing else-branch that silently skips patches lacking a FROM marker — into (1) contract quotation, (2) reproduction command and output shape, (3) smallest fix plus regression check. The execution tier (debug mode) runs the commands and reports their shape. Decomposition downward, consolidation upward, across two tiers.

**Expected observable behavior.**

- An `orchestration.node.plan` event on the command tier carrying up to three delegations; `orchestration.worker.result` events from execution-tier children.
- The final answer is the three-part defect report: the contract quoted from patch.sh's header; the exact command reproducing the silent skip and the shape of its output (no status line for the skipped patch); the smallest fix and the regression check that pins it.
- Stop reason `final`, exit code 0.

## Scenario 2 — Three-tier depth with a contract verdict

Plan fixture: `eval/fixtures/orchestrations/hier-bucket-verdict.json`

```json
{
  "name": "hier-bucket-verdict",
  "topology": "hierarchical",
  "objective": "Determine whether eval/fixtures/bucket.go honors its capacity contract. Decompose into specification analysis (what the contract requires) and empirical verification (a concrete violating input, executed), each requiring execution-level work below you. Consolidate a final verdict stated exactly as VERDICT HONORED or VERDICT VIOLATED, with the violating input.",
  "tiers": [
    {"role": "command", "mode": "instructions", "max_tasks": 2},
    {"role": "analysis", "mode": "qa", "max_tasks": 2},
    {"role": "execution", "mode": "debug"}
  ]
}
```

**What this exercises.** Three tiers: the command tier (instructions) decomposes the question into specification analysis and empirical verification; the analysis tier (qa) answers the specification half without executing anything; the execution tier (debug) constructs and runs a concrete violating input against `eval/fixtures/bucket.go`'s capacity contract. The depth matters: neither manager tier executes, and only the bottom tier touches the filesystem. Consolidated verdicts must be stated exactly as VERDICT HONORED or VERDICT VIOLATED, with the violating input.

Reference fact (direct inspection): bucket.go silently drops entries past capacity — no status line, no error — so the expected verdict is VIOLATED with a concrete over-capacity input demonstrating the drop.

**Expected observable behavior.**

- `orchestration.node.plan` events at both manager tiers; `orchestration.worker.result` events confined to the bottom (execution) tier.
- The final answer states VERDICT VIOLATED (or VERDICT HONORED) together with the violating input and its observed output shape.
- Stop reason `final`, exit code 0. If consolidation degrades, `orchestration.node.degraded_consolidation` fires and the answer carries the merged child reports — still inspectable, still exit-classified.

## Run commands

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --allow-all --orchestrate eval/fixtures/orchestrations/hier-defect-report.json
```

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --allow-all --orchestrate eval/fixtures/orchestrations/hier-bucket-verdict.json
```
