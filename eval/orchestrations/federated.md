# Federated topology — end-to-end scenarios

**Mechanics.** Named parties, each scoped to its own workspace; parties are inspection-only regardless of their declared mode (read-only is forced). Each party reports a distilled contribution `{contribution, caveats, provenance}`. The aggregator synthesizes the final answer from the contributions alone — it never sees the raw domain data. Aggregator failure degrades to a labeled mechanical merge of the contributions (`orchestration.aggregation.degraded`, answer marked "degraded: mechanical merge").

**Exit codes.** `final` → 0 · `aborted` (no party reported) → 2 · canceled → 130 · runtime fault → 1.

**Audit events.** `orchestration.contribution` (party, provenance), `orchestration.party.silent` (party, status), `orchestration.party.fault`, `orchestration.aggregation.degraded`, `orchestration.final` (parties), `orchestration.aborted`.

**Power under test.** Joint answers across isolated data domains: attribution, conflict surfacing, and synthesis from distilled contributions alone.

## Scenario 1 — Joint expansion assessment across isolated domains

Plan fixture: `eval/fixtures/orchestrations/fed-expansion-assess.json`

```json
{
  "name": "fed-expansion-assess",
  "topology": "federated",
  "objective": "Assess whether the division's FY2026 trajectory supports continued expansion of its workload. Weigh the financial trend against the reliability trend; attribute every claim to its contributing party; surface any tension between the parties' evidence explicitly.",
  "parties": [
    {"id": "finance", "mode": "data", "workspace": "eval/fixtures/fed/finance", "focus": "financial trend"},
    {"id": "reliability", "mode": "debug", "workspace": "eval/fixtures/fed/ops", "focus": "reliability trend"}
  ]
}
```

**What this exercises.** Two parties scoped to disjoint workspaces: finance (data mode) sees only `eval/fixtures/fed/finance/ledger.txt` — rising revenue $1.2M→$2.1M with expanding margins; reliability (debug mode) sees only `eval/fixtures/fed/ops/telemetry.txt` — falling uptime 99.6%→96.8% and incidents climbing 2→14 including two sev-1 in Q4. Neither party can see the other's domain; the aggregator must weigh the financial trend against the reliability trend, attribute every claim to its contributing party, and surface the tension between them explicitly.

**Expected observable behavior.**

- Two `orchestration.contribution` events, each with provenance naming its domain.
- The final answer weighs both trends, attributes every claim to its contributing party, and names the tension between them explicitly.
- Stop reason `final`, exit code 0. A silent or faulted party surfaces via `orchestration.party.silent` / `orchestration.party.fault`; aggregation failure degrades via `orchestration.aggregation.degraded`.

## Scenario 2 — Leadership-claim adjudication with mandatory conflict attribution

Plan fixture: `eval/fixtures/orchestrations/fed-leadership-claim.json`

```json
{
  "name": "fed-leadership-claim",
  "topology": "federated",
  "objective": "Division leadership asserts that 'FY2026 showed simultaneous financial and operational improvement.' Verify or refute against both domains. Per-party attribution is mandatory: if the domains conflict, state which party's evidence supports the assertion, which refutes it, and what the conflict means for the assertion.",
  "parties": [
    {"id": "finance", "mode": "data", "workspace": "eval/fixtures/fed/finance", "focus": "financial trend"},
    {"id": "reliability", "mode": "debug", "workspace": "eval/fixtures/fed/ops", "focus": "reliability trend"}
  ]
}
```

**What this exercises.** The objective asserts division leadership's claim that "FY2026 showed simultaneous financial and operational improvement" and demands verification or refutation against both domains with mandatory per-party attribution. Finance's evidence supports the financial half; ops's evidence refutes the operational half. The aggregator must state which party's evidence supports the assertion, which refutes it, and what the conflict means for the assertion as a whole — the expected outcome refutes the claim as stated, with the attribution intact.

**Expected observable behavior.**

- Contributions from both parties with provenance labels.
- The final answer refutes the simultaneous-improvement claim: finance supports the financial half; reliability refutes the operational half; the conflict means the assertion is false as a conjunction.
- Stop reason `final`, exit code 0.

## Run commands

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --allow-all --orchestrate eval/fixtures/orchestrations/fed-expansion-assess.json
```

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --allow-all --orchestrate eval/fixtures/orchestrations/fed-leadership-claim.json
```
