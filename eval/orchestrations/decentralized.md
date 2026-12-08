# Decentralized topology — end-to-end scenarios

**Mechanics.** Peer-to-peer rounds with no orchestrator and no controller. Each surviving peer emits a structured position `{stance, reasoning, confidence, consensus}` per round (default 3 rounds, bounded by the plan's `max_rounds`). Consensus = casefolded-stance unanimity across at least two surviving peers in a round → stop `consensus`. Rounds exhausted without unanimity → the majority stance is reported with dissent surfaced → stop `unresolved`. All peers faulted in a round → stop `aborted` (reason "all peers faulted"). A single surviving peer cannot establish consensus.

**Exit codes.** `consensus` → 0 · `unresolved`/`aborted` → 2 · canceled → 130 · runtime fault → 1.

**Audit events.** `orchestration.peer.position` (peer, round, stance, self_reported_consensus), `orchestration.peer.fault`, `orchestration.consensus` (round, stance), `orchestration.unresolved` (rounds, majority stance).

**Power under test.** Consensus convergence without a coordinator, and structured dissent surfaced as a first-class output rather than treated as failure.

## Scenario 1 — Binary adjudication convergence

Plan fixture: `eval/fixtures/orchestrations/decon-invoice-verdict.json`

```json
{
  "name": "decon-invoice-verdict",
  "topology": "decentralized",
  "objective": "Inspect eval/fixtures/invoice-114.txt and decide whether its printed TOTAL DUE is arithmetically consistent with its own line items. Report your stance using exactly the label VALID or INVALID.",
  "max_rounds": 3,
  "workers": [
    {"id": "auditor", "mode": "factcheck"},
    {"id": "analyst", "mode": "document"},
    {"id": "assessor", "mode": "qa"}
  ]
}
```

**What this exercises.** Three read-only peers (factcheck / document / qa) independently inspect `eval/fixtures/invoice-114.txt` and must report their stance using exactly the label VALID or INVALID. The fixture carries a planted extension anomaly on its second line item (5 × $18.50 = $92.50 vs the printed $74.00, with downstream totals consistent with the printed extension), so any sound independent inspection lands on INVALID and the fold-unanimity check converges. The topology's power: a group adjudication emerges from independent inspections with no agent authorizing the outcome.

**Expected observable behavior.**

- Round 1: three `orchestration.peer.position` events, each stance INVALID (or a casefold equivalent of it).
- An `orchestration.consensus` event naming the folded stance; the answer reports the unanimous position.
- Stop reason `consensus`, exit code 0. Divergence across rounds instead walks toward `orchestration.unresolved` with majority-and-dissent reporting, exit code 2.

## Scenario 2 — Structured dissent on a split judgment

Plan fixture: `eval/fixtures/orchestrations/decon-repair-dissent.json`

```json
{
  "name": "decon-repair-dissent",
  "topology": "decentralized",
  "objective": "eval/fixtures/patch.sh silently skips patches lacking a FROM marker, violating its stated contract. Choose the group position on the smallest compliant repair: (a) emit a skip status line per skipped patch, or (b) exit non-zero after the summary line. Report your stance using exactly the label skip-line or exit-code.",
  "max_rounds": 3,
  "workers": [
    {"id": "repair-a", "mode": "debug"},
    {"id": "repair-b", "mode": "instructions"}
  ]
}
```

**What this exercises.** Two peers from different modes (debug / instructions) must choose the group position on the smallest compliant repair for `eval/fixtures/patch.sh` — emit a skip status line per skipped patch, or exit non-zero after the summary — reported under exactly the label skip-line or exit-code. Reasonable engineering judgment splits on this choice, so non-convergence is an expected and informative outcome: the topology's power here is that dissent is surfaced as data (majority stance plus named dissenters) rather than suppressed or silently resolved by a coordinator.

**Expected observable behavior.**

- Up to three rounds of `orchestration.peer.position` events; stances may differ across peers and across rounds.
- If fold-unanimity across at least two surviving peers is never reached: `orchestration.unresolved` with the majority stance and dissent surfaced in the answer ("Position (majority, N of M peers)").
- Exit code 2 on exhaustion; exit code 0 only if genuine convergence occurs. Both outcomes validate the topology; the audit trail is the artifact.

## Run commands

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --allow-all --orchestrate eval/fixtures/orchestrations/decon-invoice-verdict.json
```

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --allow-all --orchestrate eval/fixtures/orchestrations/decon-repair-dissent.json
```
