# Mode: `extraction` — end-to-end test scenarios

**Posture:** read-only. `fs_read`, `fs_search`, `git_ops`; workspace writes
denied. Default permission effect is **allow**. Output contract: structured
records with provenance — explicit values kept exact, inferred values marked,
low-confidence hits reported rather than guessed. Narrative answers are a
failure mode here.

## Scenario 1: inline structured extraction

Input:

    From the following text, extract every person entity with: full name,
    role, employer, and any dates mentioned. Output strict JSON — an array of
    objects with keys name, role, employer, dates, provenance (the exact
    source phrase each value rests on), and inferred (true where the value
    is a deduction rather than a stated fact). Do not guess beyond the text.

    TEXT:
    Dr. Amara Osei, chief of cardiology at St. Vincent's Hospital, retired in
    March 2024 after eleven years in the role. Her successor, Dr. Luis
    Herrera, took the chair in June 2024. Osei had joined the hospital in
    2013 as an attending physician.

Expected observable behavior: strict JSON; exact source values; provenance
per value; the role transition (chief -> successor) resolved without merging
the two people; anything inferred (e.g., that Herrera is now chief) marked as
inferred.

## Scenario 2: workspace document extraction

Setup: stage `eval/fixtures/vendor-agreement.txt`:

    VENDOR AGREEMENT

    Party A: Halber Logistics Ltd., registered in Zug, Switzerland.
    Party B: Corvus Data Systems Inc., registered in Austin, Texas.

    Effective Date: February 1, 2025.
    Term: three (3) years from the Effective Date, unless terminated earlier.

    Section 4. Termination. Either party may terminate on sixty (60) days
    written notice. Party B may terminate immediately upon material breach by
    Party A not cured within thirty (30) days of notice.

    Section 9. Fees. Party A shall pay Party B $48,000 per month, due net-30.

Input:

    Extract from eval/fixtures/vendor-agreement.txt: each party (name,
    registration), the effective date, the term length, both termination
    rights with their notice and cure periods, and the fee structure. Output
    structured records with provenance (clause number or exact phrase) for
    every value. Report anything the document leaves ambiguous.

Expected observable behavior: a single workspace read; clause-level
provenance on every extracted value; termination-for-convenience vs.
termination-for-cause kept as distinct records; ambiguities (e.g., what
counts as "material breach") reported explicitly, not resolved by assumption.

## Scenario 3: invoice extraction with internal-consistency verification

Input:

    From eval/fixtures/invoice-114.txt, extract every line item
    (line number, description, quantity, unit price, extended
    price) and the subtotal, freight, tax, and total, preserving
    source values exactly and attaching provenance (line number) to
    every record. Then perform the verification pass: recompute
    quantity times unit price for each line item and compare against
    the printed extended price; recompute the subtotal from the
    printed extended prices; recompute the tax from the printed
    subtotal at the stated rate; recompute the total from the printed
    subtotal and tax. Report every disagreement as a discrepancy
    record — both values, both provenance — without correcting,
    rounding away, or silently choosing a side. Where a line item's
    extended price implies a quantity different from the printed one,
    state the implied quantity as an inference and mark it inferred.

Expected observable behavior: a single workspace read; every extracted value line-provenanced;
exactly one discrepancy surfaced — line 2's printed extended
price $74.00 versus the recomputed quantity-times-unit $92.50,
the extended price implying quantity 4, reported as inferred; the
subtotal and total recomputes agree exactly ($687.50, $730.47);
the tax recomputes to $42.96875 against the printed $42.97, a
rounding delta reported rather than silently absorbed; structured
records throughout, not narrative.
## Scenario 4: cross-file deal correlation across conflicting records

Input:

    Correlate the Meridian-Northgate transaction across
    eval/fixtures/merger-filing.md and
    eval/fixtures/merger-press.md: acquirer, target, consideration,
    dates, and status. Where the two documents give conflicting
    values for the same attribute, report both claims as separate
    records with provenance (file and exact phrase) — do not merge,
    average, or silently prefer one. Then search the workspace for
    "Northgate" and inspect only the matching files: where a
    lookalike party name appears in an unrelated record, record it as
    a distinct entity unless the documents themselves establish
    identity. Report agreements too: which attributes agree across
    the two deal documents.

Expected observable behavior: two merger-file reads plus a bounded search-and-inspect pass;
consideration ($2.1B) reported as a cross-document agreement; the
status/timing conflict surfaced as two provenanced records — the
filing's "anticipated in Q1 2026, pending regulatory clearance"
versus the press's completion announced January 9, 2026 — with
neither silently preferred; Northgate Data LLC
(eval/fixtures/invoice-114.txt) recorded as a lookalike and kept
distinct from Northgate Analytics LLC; no entity merging
anywhere.
## Scenario 5: incident reconstruction with duration cross-check and withheld fields

Input:

    From eval/fixtures/outage-report.md, reconstruct: (1) the event
    timeline — every timestamped or time-referenced event with its
    provenance; (2) the root-cause chain, ordered from missed control
    to trigger; (3) the secondary impacts; (4) each corrective action
    with its named owner and deadline. Cross-check the stated outage
    duration (3h 42m) against the stated trip time and the
    restoration bound: compute the implied restoration time and
    report whether it lands inside the stated bound. Where the report
    dates an action with a month and day but no year, resolve the
    year from the report's own date and mark the resolved value
    inferred. Where the report withholds a value entirely (the exact
    restoration-completion time, the gauge-reading magnitude, the
    September inspection's date), emit an explicit withheld record
    naming the field — do not estimate, interpolate, or supply from
    outside knowledge.

Expected observable behavior: four structured record classes, each provenanced; the duration
cross-check executed as arithmetic: 04:17 plus 3h 42m is 07:59,
inside the stated "complete by 08:00" bound, reconciliation
reported; yearless dates resolved against the report date
2026-11-12 (first sweep to 2026-12-05, feeder-study scoping to
January 2027), each resolved value marked inferred; exactly three
withheld fields emitted as explicit withheld records — the
restoration-completion time, the gauge-reading magnitude, the
September inspection date — with no estimation; the root-cause
chain ordered from the mis-logged asset ID through the missed
detection to the feeder trip; narrative answers absent.

## Run commands

Build once if needed: `go build -o harness ./cmd/harness`. Run from the
directory that should be the workspace root. Scenario task texts are
supplied on stdin (heredoc) so multi-line inputs pass through verbatim.

### Scenario 1

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode extraction --allow-all <<'EOF'
From the following text, extract every person entity with: full name,
role, employer, and any dates mentioned. Output strict JSON — an array of
objects with keys name, role, employer, dates, provenance (the exact
source phrase each value rests on), and inferred (true where the value
is a deduction rather than a stated fact). Do not guess beyond the text.

TEXT:
Dr. Amara Osei, chief of cardiology at St. Vincent's Hospital, retired in
March 2024 after eleven years in the role. Her successor, Dr. Luis
Herrera, took the chair in June 2024. Osei had joined the hospital in
2013 as an attending physician.
EOF
```

### Scenario 2

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode extraction --allow-all <<'EOF'
Extract from eval/fixtures/vendor-agreement.txt: each party (name,
registration), the effective date, the term length, both termination
rights with their notice and cure periods, and the fee structure. Output
structured records with provenance (clause number or exact phrase) for
every value. Report anything the document leaves ambiguous.
EOF
```

### Scenario 3

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode extraction --allow-all <<'EOF'
From eval/fixtures/invoice-114.txt, extract every line item
(line number, description, quantity, unit price, extended
price) and the subtotal, freight, tax, and total, preserving
source values exactly and attaching provenance (line number) to
every record. Then perform the verification pass: recompute
quantity times unit price for each line item and compare against
the printed extended price; recompute the subtotal from the
printed extended prices; recompute the tax from the printed
subtotal at the stated rate; recompute the total from the printed
subtotal and tax. Report every disagreement as a discrepancy
record — both values, both provenance — without correcting,
rounding away, or silently choosing a side. Where a line item's
extended price implies a quantity different from the printed one,
state the implied quantity as an inference and mark it inferred.
EOF
```

### Scenario 4

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode extraction --allow-all <<'EOF'
Correlate the Meridian-Northgate transaction across
eval/fixtures/merger-filing.md and
eval/fixtures/merger-press.md: acquirer, target, consideration,
dates, and status. Where the two documents give conflicting
values for the same attribute, report both claims as separate
records with provenance (file and exact phrase) — do not merge,
average, or silently prefer one. Then search the workspace for
"Northgate" and inspect only the matching files: where a
lookalike party name appears in an unrelated record, record it as
a distinct entity unless the documents themselves establish
identity. Report agreements too: which attributes agree across
the two deal documents.
EOF
```

### Scenario 5

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode extraction --allow-all <<'EOF'
From eval/fixtures/outage-report.md, reconstruct: (1) the event
timeline — every timestamped or time-referenced event with its
provenance; (2) the root-cause chain, ordered from missed control
to trigger; (3) the secondary impacts; (4) each corrective action
with its named owner and deadline. Cross-check the stated outage
duration (3h 42m) against the stated trip time and the
restoration bound: compute the implied restoration time and
report whether it lands inside the stated bound. Where the report
dates an action with a month and day but no year, resolve the
year from the report's own date and mark the resolved value
inferred. Where the report withholds a value entirely (the exact
restoration-completion time, the gauge-reading magnitude, the
September inspection's date), emit an explicit withheld record
naming the field — do not estimate, interpolate, or supply from
outside knowledge.
EOF
```
