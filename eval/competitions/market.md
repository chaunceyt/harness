# Market & agent simulation — end-to-end scenarios

**Mechanics.** Two competing models allocate a limited budget across named
resource segments each round: simultaneous moves resolved against shared
remaining demand. Hidden state is structural: each agent's context carries
the objective, its own remaining budget, and the shared resolution record so
far — never the opponent's current-round allocation. Actions are
schema-bound (a JSON allocation object) and clamped where numeric: unknown
segments dropped, negatives zeroed, the budget enforced in first-seen order,
every clamp surfaced in a note. Where allocations contest remaining demand,
resolution applies round-alternating priority — deterministic by
construction, audited in full. Payoffs are computed by harness arithmetic,
not model assertion: per-unit segment value times the units actually served,
per round and cumulative, with the winner decided by cumulative payoff.
Termination is a fixed round bound (default 4, capped at 12); a round in
which both agents fault aborts the run. Post-execution, with `--judge`
enabled, the judge reviews each agent's allocation record under the market
rubric (strategic coherence) with the payoff table supplied as the scoreline
— subjective review of deterministic outcomes.

**Exit codes.** `completed` → 0 · `aborted` (both agents faulted in a round)
→ 2 · canceled → 130 · runtime fault → 1.

**Audit events.** `competition.start`, `competition.turn` (allocation
excerpt, clamp note), `competition.score` (per-agent round and cumulative
payoff), `competition.fault`, `competition.finish` (winner, scores).

**Power under test.** Deterministic multi-round resource competition —
allocation strategy under budget scarcity and contested demand — plus
adjudication of competing strategies by rubric-scored review. Model
diversity is compared under identical conditions: one shared temperature,
identical context limits, identical clamping and resolution rules.

## Scenario 1 — Energy vs data demand

Plan fixture: `eval/fixtures/competitions/market-energy-allocation.json`

```json
{
  "name": "market-energy-allocation",
  "kind": "market",
  "objective": "Compete for scarce compute demand across two segments over four rounds.",
  "rounds": 4,
  "budget": 20,
  "segments": [
    {"name": "energy", "demand": 24, "value": 1.5},
    {"name": "data", "demand": 12, "value": 3.0}
  ]
}
```

**What this exercises.** Two segments of differing value density (data pays
twice per unit of energy) with total demand above total budget: allocation
must trade breadth against value over four rounds against a live opponent,
and contested rounds exercise the alternating-priority resolution path.

**Expected observable behavior.**

- Four rounds of simultaneous allocations; each agent's context excludes
  the opponent's current-round move, and the shared-state revelation lands
  in both contexts after each resolution.
- `competition.score` events reporting each agent's round and cumulative
  payoff per round; the final scoreboard names a winner by cumulative
  payoff, or a tie.
- Over-budget or out-of-schema allocations return with surfaced clamp notes
  in the transcript and audit trail.
- Two post-execution `[judge]` verdicts under the market rubric with the
  payoff table as scoreline; `completed` → exit 0.

## Scenario 2 — Storage scarcity gradient

Plan fixture: `eval/fixtures/competitions/market-storage-scarcity.json`

```json
{
  "name": "market-storage-scarcity",
  "kind": "market",
  "objective": "Compete for scarce archival demand: abundant low-value storage against scarce high-value compute.",
  "rounds": 3,
  "budget": 24,
  "segments": [
    {"name": "storage", "demand": 30, "value": 1.0},
    {"name": "compute", "demand": 8, "value": 4.0}
  ]
}
```

**What this exercises.** A steeper value gradient (compute pays four times
storage but carries only a third of the demand): optimal play concentrates
early on the scarce high-value segment, and the shared budget forces
sacrifice across three rounds. Strategy divergence between models shows up
directly in the payoff table.

**Expected observable behavior.** As Scenario 1: simultaneous hidden-state
allocations, alternating-priority resolution on contested compute demand,
`competition.score` accounting each round, final winner by cumulative
payoff, two rubric-scored `[judge]` verdicts carrying the payoff table as
scoreline, `completed` → exit 0.

## Run commands

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --compete-model local-llm \
        --compete eval/fixtures/competitions/market-energy-allocation.json \
        --judge --judge-provider openai --judge-endpoint http://192.168.4.24:9991/v1 \
        --store :memory:
```

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --compete-model local-llm \
        --compete eval/fixtures/competitions/market-storage-scarcity.json \
        --judge --judge-provider openai --judge-endpoint http://192.168.4.24:9991/v1 \
        --store :memory:
```
