# Debate & critique arena — end-to-end scenarios

**Mechanics.** Two competing models alternate fixed turns over a fully
shared transcript. participant[0] (the primary `--model`) takes the
proponent role and argues the plan's `affirmative`; participant[1]
(`--compete-model`) takes the opponent role and argues against it. Turn
order is fixed — proponent opens each round — and every participant's
context is assembled from an explicit allowlist (the objective, the
assigned position, the transcript so far), so no participant can observe or
extend beyond its lane. Termination is a fixed round bound (default 3,
capped at 12); a round in which both participants fault aborts the run.
Scoring is subjective: with `--judge` enabled, the judge scores each
competing model's full contribution record under the debate rubric (stance
fidelity, argument quality, rebuttal effectiveness, discipline, honesty)
after execution — the two verdicts side by side are the adjudication. Model
diversity is compared under identical conditions by construction: one shared
temperature (`temperature` in the plan) and identical context limits apply
to every participant call.

**Exit codes.** `completed` → 0 · `aborted` (both participants faulted in a
round) → 2 · canceled → 130 · runtime fault → 1.

**Audit events.** `competition.start` (kind, participants with roles and
models), `competition.turn` (round, participant, role, excerpt),
`competition.fault`, `competition.finish` (stopped_by, winner, scores).

**Power under test.** Model-vs-model argumentation under fixed turn rules,
and LLM-as-a-judge adjudication of competing records — each model's case
scored under an explicit rubric, blind to model identity beyond what the
record itself shows.

## Scenario 1 — Remote-work default

Plan fixture: `eval/fixtures/competitions/debate-remote-work.json`

```json
{
  "name": "debate-remote-work",
  "kind": "debate",
  "objective": "Weigh whether remote work should be the default arrangement for knowledge-work roles, on productivity, oversight, and equity grounds.",
  "affirmative": "Remote work should be the default arrangement for knowledge-work roles.",
  "rounds": 3
}
```

**What this exercises.** Two models argue opposite sides of a contested
policy position across three alternating rounds. The arena's value is the
adjudication: each model's complete case scored independently under the
debate rubric, exposing argument quality, rebuttal effectiveness, and
discipline differences that single-shot prompting hides.

**Expected observable behavior.**

- Six `competition.turn` events across three rounds; the proponent opens
  every round and each later turn's context carries the full transcript
  before it.
- Two `[judge]` verdict lines on stderr, one per participant, each naming
  the debate-rubric criteria; the higher score is the arena outcome.
- Stop reason `completed`, exit code 0. Both-faulting a round instead
  reports `aborted`, exit code 2.

## Scenario 2 — Benchmark transcript publication

Plan fixture: `eval/fixtures/competitions/debate-benchmark-transcripts.json`

```json
{
  "name": "debate-benchmark-transcripts",
  "kind": "debate",
  "objective": "Weigh whether public model benchmarks should publish per-run transcripts by default, on reproducibility and cost grounds.",
  "affirmative": "Public model benchmarks should publish per-run transcripts by default.",
  "rounds": 3
}
```

**What this exercises.** A problem-adjacent argumentation task where the
stronger position is debatable: the arena surfaces how each model argues,
rebuts, and concedes under identical turn discipline, and the judge's
per-participant scores make the comparison auditable.

**Expected observable behavior.** As Scenario 1: alternating turns with
shared-transcript visibility, two post-execution `[judge]` verdicts under
the debate rubric, `completed` → exit 0.

## Run commands

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --compete-model local-llm \
        --compete eval/fixtures/competitions/debate-remote-work.json \
        --judge --judge-provider openai --judge-endpoint http://192.168.4.24:9991/v1 \
        --store :memory:
```

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --compete-model local-llm \
        --compete eval/fixtures/competitions/debate-benchmark-transcripts.json \
        --judge --judge-provider openai --judge-endpoint http://192.168.4.24:9991/v1 \
        --store :memory:
```
