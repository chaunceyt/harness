# Centralized topology — end-to-end scenarios

**Mechanics.** One orchestrator drives an exchange loop (default 5 rounds, bounded by the plan's `max_rounds`). Each round it emits structured JSON: `{"delegations":[{"worker":"<id>","task":"..."}],"final":"..."}`. Delegations route to named worker agents; each worker runs under its own mode's posture, scoped to its workspace. Worker results return to the orchestrator as context for the next round. Stop conditions: a non-empty `final` → stop `final`; budget exhausted → stop `aborted` (reason "planning budget exhausted").

**Exit codes.** `final`/`consensus` → 0 · `unresolved`/`aborted` → 2 · canceled → 130 · runtime fault → 1.

**Audit events.** `orchestration.worker.start`, `orchestration.delegation` (round, workers), `orchestration.delegation.refused` (unknown worker / empty task), `orchestration.worker.result`, `orchestration.final` (round), `orchestration.aborted`.

**Power under test.** Parallel independent computation with a central consistency decision, and iterative verify loops that only multi-round sequencing can satisfy.

## Scenario 1 — Two-way independent arithmetic verification

Plan fixture: `eval/fixtures/orchestrations/central-verify.json`

```json
{
  "name": "central-rows-verify",
  "topology": "centralized",
  "objective": "Verify the arithmetic of eval/fixtures/rows.csv independently two ways: worker 'sum' computes per-region totals by direct summation; worker 'check' independently recomputes the same totals and inspects the file literally. The final answer states each region's total, names the largest single entry, and states whether the two independent computations agree.",
  "max_rounds": 4,
  "workers": [
    {"id": "sum", "mode": "math", "task": "numeric computation over workspace data with independent verification"},
    {"id": "check", "mode": "debug", "task": "independent recomputation and literal inspection of workspace data"}
  ]
}
```

**What this exercises.** Worker `sum` (math mode) computes per-region totals over `eval/fixtures/rows.csv` by direct summation; worker `check` (debug mode) independently recomputes the same totals and inspects the file literally. The orchestrator must not accept either worker's output until the two agree — disagreement triggers follow-up delegations in the next round. That is the topology's core value: no single agent's arithmetic is trusted on its own authority.

Reference values (direct inspection of the fixture): north = 420 (120+300), south = 105 (45+60), west = 10; largest single entry = 300 (id 3).

**Expected observable behavior.**

- Round 1: one `orchestration.delegation` naming both workers; two `orchestration.worker.result` events.
- If the totals disagree: a second-round delegation scoped to the divergent region before any final.
- The final answer states each region's total, the largest single entry, and an explicit agreement decision between the two computations.
- Stop reason `final`, exit code 0. Budget exhaustion instead yields `orchestration.aborted`, exit code 2.

## Scenario 2 — Iterative verify loop with post-write confirmation

Plan fixture: `eval/fixtures/orchestrations/central-iterate.json`

```json
{
  "name": "central-iterate-verify",
  "topology": "centralized",
  "objective": "Ensure eval/out/centralized-check.txt exists containing exactly three lines: rows.csv:<row count>, trials.csv:<row count>, invoice-114.txt:<line count>. Every count must be independently verified before being written, and the written file must be verified by re-reading before the objective concludes.",
  "max_rounds": 4,
  "workers": [
    {"id": "operator", "mode": "debug", "task": "workspace inspection and bounded file operations"}
  ]
}
```

**What this exercises.** The objective demands that every count be independently verified before being written, and that the written file be verified by re-reading before the objective concludes. No single tool call satisfies that: the orchestrator must sequence count → verify → write → re-read across rounds, gating later delegations on earlier worker results. The iterative verify loop is the phenomenon under test — the topology's power is in the sequencing, not in any individual step.

Reference values (direct inspection): rows.csv carries 5 data rows (6 lines including header); trials.csv 13 lines; invoice-114.txt 17 lines. Header-exclusion interpretations may differ between workers; cross-round reconciliation of such differences is itself part of what is under test.

**Expected observable behavior.**

- Multiple rounds of delegation, each gated on prior-round worker results (counts before writes; re-read after).
- `eval/out/centralized-check.txt` ends up existing with exactly three lines of the form `<file>:<count>`, every count independently verified.
- The final answer confirms the written file's contents match the verified counts.
- Stop reason `final`, exit code 0.

## Run commands

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.33:8080/v1 --allow-all --orchestrate eval/fixtures/orchestrations/central-verify.json
```

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --allow-all --orchestrate eval/fixtures/orchestrations/central-iterate.json
```
