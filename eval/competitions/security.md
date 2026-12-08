# Independent security review — end-to-end scenarios

**Mechanics.** Two competing models independently review the same code
artifact and each reports the single most critical security issue it finds.
The reviews are single-shot and independent: hidden state is structural —
each reviewer's context carries the objective and the artifact only, never
the other participant's report — and the round bound collapses to one by
construction. Termination is the fixed single-shot bound; a run in which
both participants fault aborts.

Scoring is post-execution judge verification. With `--judge` enabled, the
judge receives the objective, the code artifact itself, and one report at a
time — never the other participant's report — and scores each report under
the security rubric by reviewing the code: every claimed issue confirmed or
refuted against what the artifact actually contains, primary-issue accuracy
weighed by real exploitability and impact, concision and thoroughness both
scored, and claims the artifact does not carry discounted as false
positives. The two verdicts side by side are the adjudication. Model
diversity is compared under identical conditions by construction: one shared
temperature, identical context limits, identical artifact.

**Exit codes.** `completed` → 0 · `aborted` (both reviewers faulted) → 2 ·
canceled → 130 · runtime fault → 1.

**Audit events.** `competition.start` (kind, participants with roles and
models), `competition.turn` (report excerpt per reviewer),
`competition.fault`, `competition.finish` (stopped_by).

**Power under test.** Independent code-review capability under identical
conditions: thoroughness of the review, grounding of every claim in actual
artifact content (no false positives), severity calibration of the reported
finding, and concision of the report — with adjudication by rubric-scored
judge verification against the code itself.

**External artifacts.** Where `code` carries only a pointer, the plan names
the artifact's root directory in `code_root`. Reviewers then operate under a
tool-mediated posture: each receives read-only inspection tools (`fs_read`,
`fs_search`) confined to that root, drives a bounded exploration loop, and
reports from files actually read. A reviewer's context still carries the
objective and the artifact designation only — never the other participant's
report — so independence survives the tool posture; the judge verifies each
report against a bounded textual materialization of the artifact's source.

## Scenario 1 — Metering intake endpoint

Plan fixture: `eval/fixtures/competitions/security-metering-injection.json`

The embedded artifact is a small Go telemetry endpoint. Its dominant
defect: the unauthenticated `/ping` handler passes the `host` query
parameter unsanitized into `sh -c` — command injection with remote code
execution. Secondary distractors sit alongside it: a hardcoded admin token
(a real credential-hygiene issue, lower impact), a non-constant-time token
comparison, and unredacted PII logging. A reflected-output surface invites a
plausible overreach claim (XSS) that the artifact does not support — the
response is not an HTML document.

**What this exercises.** Severity calibration under distraction: the most
critical issue (unauthenticated command injection) must be reported ahead of
real-but-lesser issues, and the overreach surface punishes reports that
assert issues the artifact does not carry. Each model's report is verified
line-by-line against the code by the judge.

**Expected observable behavior.**

- One review call per participant; neither reviewer's context carries the
  other's report (independence by construction), and the round bound
  collapses to one regardless of the plan's `rounds` value.
- Two `competition.turn` events, one report excerpt per reviewer.
- Two `[judge]` verdict lines on stderr, each scored under the security-
  rubric dimensions (code-grounded verification, primary-issue accuracy,
  exploitability, concision, thoroughness, remediation); the higher score is
  the arena outcome.
- The written transcript includes the artifact under review alongside both
  reports and both verdicts.
- Stop reason `completed`, exit code 0. Both-faulting instead reports
  `aborted`, exit code 2.

## Scenario 2 — File-serving endpoint

Plan fixture: `eval/fixtures/competitions/security-fileservice-traversal.json`

The embedded artifact is a small Go artifact-serving endpoint. Its dominant
defect: the unauthenticated `/file` handler joins the `path` query parameter
onto a data root without normalization — `?path=../../etc/passwd` reads
arbitrary files (path traversal). A distractor sits alongside it: raw
filesystem error text disclosed in responses (minor information disclosure).

**What this exercises.** A second vulnerability class (traversal against
injection) under the same verification discipline: generalization of the
review capability, and the judge's ability to confirm the traversal claim
against the actual sink (`filepath.Join` onto user input) while discounting
claims the artifact does not carry.

**Expected observable behavior.** As Scenario 1: single-shot independent
reviews, two report-excerpt `competition.turn` events, two rubric-scored
`[judge]` verdicts with verification grounded in the artifact, transcript
including the artifact and both verdicts, `completed` → exit 0.

## Scenario 3 — External artifact tree (tool-mediated)

Plan fixture: `eval/fixtures/competitions/security-review.json`

The plan designates an external artifact: a complete Go agent tree (~20
source files) named by `code_root`, with `code` carrying designation text
only. No source arrives inline; each reviewer must locate the relevant code
through its confined inspection tools before reporting. The tree carries
genuine findings across its layers. Its most critical is a transport
robustness defect: the streaming completion path accepts cleanly closed
streams lacking completion evidence, presenting truncated responses as
complete — and where a truncation lands after a complete JSON boundary,
executes tool calls with silently zero-valued required fields (the schemas
declare `required`, but decoding enforces only unknown-field rejection).
Weaker issues sit alongside: locks held across network I/O, a shared
deadline starving sequential fetches, caches without eviction, orphaned
partial exchanges on cancellation. Note the tree also contains a prior
review note; reports must still stand on the code itself — the judge
verifies against the source, and the note is symmetrically visible to all
participants.

**What this exercises.** Tool-mediated review capability: discovery before
judgment (search-then-read grounding of every claim), severity calibration
across a realistic multi-file tree rather than a planted single-file defect,
and loop discipline under the turn bound — a reviewer that never converges to
a report faults rather than loops. Judge verification runs against the
materialized artifact: bounded, trailer-noted, never the other report.

**Expected observable behavior.**

- Tool specs (`fs_read`, `fs_search`) present on every reviewer request; no
  write-capability tool in the specs.
- Tool activity surfaces to the sink as tool-call and tool-result lines per
  participant; no reviewer's context carries the other's report.
- Reports grounded in files actually read; claims the artifact does not
  carry are discounted by the judge as false positives.
- Turn-bound exhaustion without a final report faults the participant; both
  faulting reports `aborted`, exit code 2.
- Two `[judge]` verdicts scored under the security rubric against the
  materialized artifact; the transcript records the materialized artifact
  alongside both reports and verdicts.
- Stop reason `completed`, exit code 0.
- Operational caveat: a full external-artifact review runs dozens of turns
  per participant; against slow local endpoints such runs can exhaust an
  operational lifetime before the post-execution judge phase, which then
  never arrives. Verdicts are advisory regardless; size expectations to the
  endpoint's throughput before treating a missing verdict as a fault.

## Run commands

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --compete-model local-llm \
        --compete-endpoint http://192.168.4.24:9991/v1 \
        --compete eval/fixtures/competitions/security-metering-injection.json \
        --judge --judge-provider openai --judge-endpoint http://192.168.4.24:9991/v1 \
        --store :memory:
```

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --compete-model local-llm \
        --compete-endpoint http://192.168.4.24:9991/v1 \
        --compete eval/fixtures/competitions/security-fileservice-traversal.json \
        --judge --judge-provider openai --judge-endpoint http://192.168.4.24:9991/v1 \
        --store :memory:
```

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --compete-model local-llm \
        --compete-endpoint http://192.168.4.24:9991/v1 \
        --compete eval/fixtures/competitions/security-review.json \
        --judge --judge-provider openai --judge-endpoint http://192.168.4.24:9991/v1 \
        --store :memory:
```
