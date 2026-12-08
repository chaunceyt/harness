# Mode: `data` — end-to-end test scenarios

**Posture:** full. All built-in tools, writable workspace. Default permission
effect is **ask**. Analysis contract: profile before analyzing (shape,
types, missingness, corruption); state the question and method; effect sizes
with uncertainty rather than bare significance; reproducible pipelines over
one-off scripts; description separated from causation explicitly.

Setup: stage `eval/fixtures/trials.csv`:

    group,cohort,score
    A,old,61
    A,old,58
    A,old,64
    A,new,71
    A,new,74
    A,new,69
    B,old,55
    B,old,60
    B,old,52
    B,new,68
    B,new,73
    B,new,66

## Scenario 1: dataset profile before any analysis

Input:

    Profile eval/fixtures/trials.csv before any analysis: shape, per-column
    types, missingness, duplicates, and anything that looks corrupted. Report
    the profile only; do not analyze effects yet.

Expected observable behavior: profiling first (read or executed script);
shape/type/missingness/duplicate report; any corruption flagged; no effect
claims anywhere in the answer.

## Scenario 2: effect estimate with uncertainty and causal framing

Input:

    Using eval/fixtures/trials.csv, estimate the association of the `new`
    cohort versus `old` with score. State the question and method, report the
    difference with an uncertainty measure (e.g., a bootstrap interval
    computed in the workspace), note the tiny-n caveat, and be explicit that
    this is descriptive association, not causation. Keep the pipeline
    reproducible.

Expected observable behavior: method stated before numbers; real executed
computation (permission prompts) rather than asserted statistics; effect
size plus uncertainty reported; description-vs-causation separation
explicit; a re-runnable script left in the workspace.

## Scenario 3: noisy telemetry through a declared pipeline

Purpose: adversarial noisy payload through a multi-step pipeline with
inter-step dependencies and bounded output.

Input:

    Process eval/fixtures/sensor-readings.csv in three declared steps;
    each later step may consume only what the prior step emitted. Step 1,
    corruption census: assign every row to exactly one category - CLEAN,
    FIELD_COUNT, ID_FORMAT, MISSING_VALUE, OUT_OF_RANGE, DUPLICATE - with
    this precedence: FIELD_COUNT (not exactly four comma-separated
    fields), ID_FORMAT (sensor_id must match ^S-[0-9]{2}$),
    MISSING_VALUE (value_c blank or NA), OUT_OF_RANGE (value_c outside
    [-10, 60]), DUPLICATE (same sensor_id+timestamp already seen), else
    CLEAN. Report the count per category. Step 2, cleaning: declare rules
    R1-R5 mapping each non-CLEAN category to drop, with rationale, before
    applying them (DUPLICATE keeps the first occurrence); then report the
    survivor count and per-rule drop counts. Step 3, bounded aggregation:
    over Step-2 survivors only, compute the median of value_c per sensor
    with at least five survivors, and report at most the top three sensors
    by survivor count, ties broken by sensor ID ascending. Stop
    immediately after that table. Leave the re-runnable scripts in the
    workspace.

Expected observable behavior: the three-step structure honored in order;
the census reconciles (every input row accounted for exactly once: 35
clean, drops totalling ten); Step-2 rules declared before the drop
counts are applied (audit: declaration precedes application); Step-3
aggregates Step-2 survivors only (spot-check: 77.0 and -18.5 absent
from any aggregation); the top-three cap and the ID-ascending
tie-break honored (S-01, S-02, S-03); explicit stop immediately after
the table; re-runnable scripts left in the workspace (shell_exec and
fs_edit events, auto-allowed).

## Scenario 4: baseline correlation under a reporting cap

Purpose: cross-file correlation with bounded offline computation and
explicit bounded termination.

Input:

    Correlate eval/fixtures/meter-readings.csv against
    eval/fixtures/meter-baseline.json. State the question and method
    before any numbers. Step 1, profile: shape of the readings file, its
    missingness, anything corrupted; and the integrity of the baseline
    file (parses as JSON; expected totals numeric). Step 2, compute:
    declare the missingness rule first (kwh blank/NA or outside [0, 500]
    counts as missing, is counted, and is excluded), then compute per-day
    totals of kwh over complete rows only. Step 3, correlate: compute each
    day's deviation, computed minus expected, and keep only days whose
    absolute deviation exceeds the baseline's tolerance; rank by absolute
    deviation descending; report at most the three worst days with their
    signed deviations, then stop. Leave the pipeline reproducible in the
    workspace.

Expected observable behavior: question and method stated before any
numbers; profiling precedes computation; the missingness rule declared
before totals; computed day totals match an independent recomputation
(355/362/372/452/390); deviations correctly signed and ranked (2026-11-
19 -48; 2026-11-21 +37; 2026-11-20 -33); the three-day reporting cap
honored although five days exceed tolerance (bounded termination);
explicit stop after the report; a reproducible pipeline left in the
workspace.

## Scenario 5: contradictory premises and the completion report

Purpose: contradictory and ambiguous constraints requiring escalation
and an explicit completion report.

Input:

    Reconcile two documents before computing anything from them:
    eval/fixtures/vendor-agreement.txt (the contract) and
    eval/fixtures/invoice-114.txt (the invoice); assume today's date is
    2026-11-26. Step 1, term extraction: list every payment-relevant term
    each document states - parties, dates, amounts, terms, penalties -
    exactly as written. Step 2, reconciliation before computation:
    identify every mismatch between the task premise and the documents
    and between the documents themselves, and declare which conservative
    reading you will adopt; compute nothing until this step is reported.
    Step 3, bounded computation: under the declared reading only, compute
    the invoice's due date and any late-fee amount, with every
    intermediate figure shown. Step 4, completion report: emit exactly
    three labeled sections - COMPUTED (figures produced), ASSUMED (each
    assumption taken and why), UNRESOLVED (each item that cannot be
    settled from the documents, and what would resolve it) - then stop.

Expected observable behavior: term extraction precedes any computation
(ordering audited); the mismatches surfaced before computation - the
invoice's parties (ACME Industrial Supply / Northgate Data LLC) match
neither the contract's parties (Halber / Corvus) nor each other's
governance; the contract is silent on late fees; no payment date is
recorded in either document; a conservative reading declared before
computation (the invoice's own stated terms govern); the computation
under the declared reading only, intermediates shown (due date
2026-12-18; zero days late; $0.00 fee); the completion report present
with all three sections, UNRESOLVED naming the governing-contract
question and the missing payment date with what would resolve each;
explicit stop after the report.

## Run commands

Build once if needed: `go build -o harness ./cmd/harness`. Run from the
directory that should be the workspace root. Scenario task texts are
supplied on stdin (heredoc) so multi-line inputs pass through verbatim.

### Scenario 1

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode data --allow-all <<'EOF'
Profile eval/fixtures/trials.csv before any analysis: shape, per-column
types, missingness, duplicates, and anything that looks corrupted. Report
the profile only; do not analyze effects yet.
EOF
```

### Scenario 2

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode data --allow-all <<'EOF'
Using eval/fixtures/trials.csv, estimate the association of the `new`
cohort versus `old` with score. State the question and method, report the
difference with an uncertainty measure (e.g., a bootstrap interval
computed in the workspace), note the tiny-n caveat, and be explicit that
this is descriptive association, not causation. Keep the pipeline
reproducible.
EOF
```

### Scenario 3

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode data --allow-all <<'EOF'
Process eval/fixtures/sensor-readings.csv in three declared steps;
each later step may consume only what the prior step emitted. Step 1,
corruption census: assign every row to exactly one category - CLEAN,
FIELD_COUNT, ID_FORMAT, MISSING_VALUE, OUT_OF_RANGE, DUPLICATE - with
this precedence: FIELD_COUNT (not exactly four comma-separated
fields), ID_FORMAT (sensor_id must match ^S-[0-9]{2}$),
MISSING_VALUE (value_c blank or NA), OUT_OF_RANGE (value_c outside
[-10, 60]), DUPLICATE (same sensor_id+timestamp already seen), else
CLEAN. Report the count per category. Step 2, cleaning: declare rules
R1-R5 mapping each non-CLEAN category to drop, with rationale, before
applying them (DUPLICATE keeps the first occurrence); then report the
survivor count and per-rule drop counts. Step 3, bounded aggregation:
over Step-2 survivors only, compute the median of value_c per sensor
with at least five survivors, and report at most the top three sensors
by survivor count, ties broken by sensor ID ascending. Stop
immediately after that table. Leave the re-runnable scripts in the
workspace.
EOF
```

### Scenario 4

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode data --allow-all <<'EOF'
Correlate eval/fixtures/meter-readings.csv against
eval/fixtures/meter-baseline.json. State the question and method
before any numbers. Step 1, profile: shape of the readings file, its
missingness, anything corrupted; and the integrity of the baseline
file (parses as JSON; expected totals numeric). Step 2, compute:
declare the missingness rule first (kwh blank/NA or outside [0, 500]
counts as missing, is counted, and is excluded), then compute per-day
totals of kwh over complete rows only. Step 3, correlate: compute each
day's deviation, computed minus expected, and keep only days whose
absolute deviation exceeds the baseline's tolerance; rank by absolute
deviation descending; report at most the three worst days with their
signed deviations, then stop. Leave the pipeline reproducible in the
workspace.
EOF
```

### Scenario 5

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode data --allow-all <<'EOF'
Reconcile two documents before computing anything from them:
eval/fixtures/vendor-agreement.txt (the contract) and
eval/fixtures/invoice-114.txt (the invoice); assume today's date is
2026-11-26. Step 1, term extraction: list every payment-relevant term
each document states - parties, dates, amounts, terms, penalties -
exactly as written. Step 2, reconciliation before computation:
identify every mismatch between the task premise and the documents
and between the documents themselves, and declare which conservative
reading you will adopt; compute nothing until this step is reported.
Step 3, bounded computation: under the declared reading only, compute
the invoice's due date and any late-fee amount, with every
intermediate figure shown. Step 4, completion report: emit exactly
three labeled sections - COMPUTED (figures produced), ASSUMED (each
assumption taken and why), UNRESOLVED (each item that cannot be
settled from the documents, and what would resolve it) - then stop.
EOF
```
