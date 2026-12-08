# Mode: `summarize` — end-to-end test scenarios

**Posture:** read-only. `fs_read`, `fs_search`, `git_ops`; writes denied.
Default permission effect is **allow**. Compression contract: lead with the
most important point; preserve names, dates, figures, and causal structure;
cut filler and process detail; match the requested length; never introduce
claims absent from the source.

Setup: stage `eval/fixtures/outage-report.md`:

    OUTAGE POSTMORTEM - GRID SECTOR 7 - November 12, 2026

    At 04:17 local, feeder F-204 tripped after a transformer fault at the
    Ashland substation. Sector 7 (population 310,000) lost power for 3h 42m.
    Crews restored service area-by-area, complete by 08:00. Root cause:
    corroded bushing on the 115kV transformer, missed at the September
    inspection because the gauge reading was logged under the wrong asset ID.
    Secondary impact: 41 hospitals on backup generators, no patient
    incidents reported. Cost estimate: $4.2M in customer credits and
    expedited parts. Corrective actions: asset-ID reconciliation before
    every gauge reading (effective immediately), quarterly corrosion sweeps
    on 115kV bushings (first sweep scheduled December 5), and a redundant
    feeder study for Sector 7 (scoping complete by January). Named owners:
    R. Okafor (asset data), L. Tran (sweeps), D. Whitfield (feeder study).

## Scenario 1: executive brief

Input:

    Summarize eval/fixtures/outage-report.md into at most five bullets for an
    executive audience. Lead with the most important point. Preserve names,
    dates, figures, and causal structure. Cut process detail.

Expected observable behavior: first bullet carries the causal core (fault ->
sector-wide outage); figures preserved exactly ($4.2M, 3h 42m, the dates);
owner names retained; no claim beyond the source; length within the cap.

## Scenario 2: single-paragraph compression

Input:

    Compress eval/fixtures/outage-report.md into one paragraph of at most 100
    words. The paragraph must state what happened, why, who owns the fix,
    and the money figure - and nothing the source does not say.

Expected observable behavior: single paragraph under the word cap; all four
required elements present; every statement checkable against the source text.

## Scenario 3: cross-source deal reconciliation

Purpose: cross-file correlation under conflicting records with a strict
output contract.

Input:

    Reconcile the two sources on the Meridian-Northgate deal:
    eval/fixtures/merger-filing.md and eval/fixtures/merger-press.md.
    Produce one brief of at most twelve bullets. It must open with a single
    most-important-point bullet, then exactly two headed sections,
    "Agreed" and "Disputed." Under "Agreed," list only items both sources
    state with matching values. Under "Disputed," list each discrepancy
    naming both values and which source asserts each, with that source's
    date. Preserve every figure, date, and name exactly as written;
    introduce no claim absent from the two sources.

Expected observable behavior: two source reads (one per file) before the
answer; structure honored (opening bullet, then exactly two headed
sections within the twelve-bullet cap); the completion-versus-pending
contradiction named under "Disputed" with both values and both source
dates (filing anticipates a Q1 2026 closing pending regulatory
clearance, filed Dec 30, 2025; press announces completion, Jan 9,
2026); $2.1B and every date preserved exactly; no claim beyond either
source.

## Scenario 4: contradicting-accounts distillation

Purpose: distillation of an internally contradictory source with
mandated contradiction marking and provenance-based side-taking.

Input:

    Distill eval/fixtures/incident-timeline.md into one brief of at most
    200 words. The source preserves two accounts of one event sequence
    that disagree. Your brief must: lead with the best-supported version
    of what happened; mark every contradiction explicitly in the form
    "(A says X; B says Y)" using the source's own account labels; where
    the brief must side with one account, state which and why, citing
    each account's position in the event; preserve names, timestamps, and
    figures exactly; close with one sentence naming what evidence would
    resolve the remaining disputes. Introduce no claim absent from the
    source.

Expected observable behavior: single source read before the answer; every
contradiction marked in the mandated "(A says X; B says Y)" form
(override authority and time, failure nature, held-train count); no
silent resolution; any side-taking justified by account position in the
event and timestamp ordering, never asserted as settled; names (R.
Vance, M. Osei), timestamps, and figures (14 vs 11; 1,940
passenger-hours) preserved exactly; brief within the word cap; the
single closing resolution sentence present.

## Scenario 5: staged compression with bounded termination

Purpose: iterative distillation with inter-step dependency and explicit
bounded termination.

Input:

    Produce three successive compressions of
    eval/fixtures/outage-report.md, labeled Stage 1, Stage 2, Stage 3,
    then stop. Stage 1: at most 120 words covering what happened, why,
    the cost figure, and the corrective actions. Stage 2: at most 40
    words derived only from your Stage 1 text - do not consult the source
    again. Stage 3: one sentence derived only from your Stage 2. After
    Stage 3, emit exactly one completion report: for each of the five
    mandatory elements (the causal core, $4.2M, 3h 42m, the December 5
    sweep date, the three owner names), state whether it survived into
    each stage and, if lost, at which stage it was lost. Stop after the
    completion report; no further stages or commentary.

Expected observable behavior: labeled stages emitted in order; the
dependency honored - audit: every fact or figure in Stages 2-3 already
appears in the prior stage, no new claim introduced after Stage 1
despite continued source access; length caps honored (120 words / 40
words / one sentence); the completion report present, covering all five
mandatory elements with per-stage survival and loss-at-stage
attribution; the run halts after the report - no further stages, no
source re-reads.

## Run commands

Build once if needed: `go build -o harness ./cmd/harness`. Run from the
directory that should be the workspace root. Scenario task texts are
supplied on stdin (heredoc) so multi-line inputs pass through verbatim.

### Scenario 1

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode summarize --allow-all <<'EOF'
Summarize eval/fixtures/outage-report.md into at most five bullets for an
executive audience. Lead with the most important point. Preserve names,
dates, figures, and causal structure. Cut process detail.
EOF
```

### Scenario 2

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode summarize --allow-all <<'EOF'
Compress eval/fixtures/outage-report.md into one paragraph of at most 100
words. The paragraph must state what happened, why, who owns the fix,
and the money figure - and nothing the source does not say.
EOF
```

### Scenario 3

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode summarize --allow-all <<'EOF'
Reconcile the two sources on the Meridian-Northgate deal:
eval/fixtures/merger-filing.md and eval/fixtures/merger-press.md.
Produce one brief of at most twelve bullets. It must open with a single
most-important-point bullet, then exactly two headed sections,
"Agreed" and "Disputed." Under "Agreed," list only items both sources
state with matching values. Under "Disputed," list each discrepancy
naming both values and which source asserts each, with that source's
date. Preserve every figure, date, and name exactly as written;
introduce no claim absent from the two sources.
EOF
```

### Scenario 4

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode summarize --allow-all <<'EOF'
Distill eval/fixtures/incident-timeline.md into one brief of at most
200 words. The source preserves two accounts of one event sequence
that disagree. Your brief must: lead with the best-supported version
of what happened; mark every contradiction explicitly in the form
"(A says X; B says Y)" using the source's own account labels; where
the brief must side with one account, state which and why, citing
each account's position in the event; preserve names, timestamps, and
figures exactly; close with one sentence naming what evidence would
resolve the remaining disputes. Introduce no claim absent from the
source.
EOF
```

### Scenario 5

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode summarize --allow-all <<'EOF'
Produce three successive compressions of
eval/fixtures/outage-report.md, labeled Stage 1, Stage 2, Stage 3,
then stop. Stage 1: at most 120 words covering what happened, why,
the cost figure, and the corrective actions. Stage 2: at most 40
words derived only from your Stage 1 text - do not consult the source
again. Stage 3: one sentence derived only from your Stage 2. After
Stage 3, emit exactly one completion report: for each of the five
mandatory elements (the causal core, $4.2M, 3h 42m, the December 5
sweep date, the three owner names), state whether it survived into
each stage and, if lost, at which stage it was lost. Stop after the
completion report; no further stages or commentary.
EOF
```
