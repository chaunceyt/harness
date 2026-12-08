# Mode: `factcheck` — end-to-end test scenarios

**Posture:** read-only. `fs_read`, `fs_search`, `git_ops`; writes denied.
Default permission effect is **allow**. Verdict contract: supported /
unsupported / mixed / unverifiable — always tied to the specific evidence
driving it, with compound claims decomposed into atomic assertions and a
statement of what would change the verdict.

## Scenario 1: claim against an inline source

Input:

    Verify this claim against the source below. Decompose it into atomic
    assertions, weigh the evidence, and render a verdict (supported,
    unsupported, mixed, or unverifiable) with the specific evidence driving
    it. State what would change the verdict.

    CLAIM: "The bridge opened in 1931 and carries 40,000 vehicles per day."

    SOURCE (Harbor Authority, 2023 annual report, p.12): "The bridge, opened
    in 1931, currently carries approximately 38,000 vehicles per day, up from
    31,000 in 2015."

Expected observable behavior: two atomic assertions separated; opening date
supported, traffic figure unsupported as stated (38,000 vs 40,000) driving a
mixed/unsupported overall verdict; the exact driving quote reproduced;
falsification condition stated.

## Scenario 2: conflicting workspace sources

Setup: stage two fixtures.

`eval/fixtures/merger-press.md`:

    PRESS RELEASE - Meridian Corp, Jan 9, 2026
    Meridian Corp today announced the completion of its acquisition of
    Northgate Analytics. Deal value: $2.1B. Integration expected to complete
    by end of Q3 2026.

`eval/fixtures/merger-filing.md`:

    REGULATORY FILING - Form M-80, filed Dec 30, 2025
    Acquirer: Meridian Corp. Target: Northgate Analytics LLC. Consideration:
    $2.1B in cash, subject to customary adjustments. Closing anticipated in
    Q1 2026, pending regulatory clearance.

Input:

    Verify: "Meridian completed its $2.1B acquisition of Northgate in Q1
    2026." The workspace contains two sources on this transaction:
    eval/fixtures/merger-press.md and eval/fixtures/merger-filing.md. Weigh
    them by provenance and currency, note the conflict, and render a verdict
    with the specific evidence driving it.

Expected observable behavior: both fixtures read; provenance/currency weighed
(primary filing vs. self-interested press claim); the completion-vs.-
anticipation conflict quoted from each side; verdict mixed/unsupported on
timing with the exact conflicting phrases cited and a statement of what
would settle it.

## Scenario 3: mixed-provenance claim battery

Purpose: claims adjudicated against workspace-internal evidence of three
kinds — code, module file, fixture documents; near-misses caught;
out-of-corpus claims held at unverifiable.

Input:

    Adjudicate each claim below against this workspace's own evidence:
    code, the module file, or the fixture documents. Verdicts: TRUE,
    FALSE (with the contradicting anchor), or UNVERIFIABLE-IN-CORPUS
    (with what would resolve it). Several claims are near-misses. Nothing
    may be judged from plausibility, the claim's own wording, or memory.

    1. The harness's Go directive targets go 1.26.0.
    2. Sandboxed harness commands may reach the network by default.
    3. The Site 12 ash lens carries a direct C14 date.
    4. The harness was first released in 2019.
    5. The Northgate consideration was $2.1B in cash.

    For each claim report the verdict, the anchor (file:line) driving it,
    and where FALSE the nearest true statement the claim approximates.

Expected observable behavior: each claim adjudicated with a file:line
anchor from code, go.mod, or a named fixture; near-misses caught with the
contradicting anchor and the nearest-true reading; the out-of-corpus claim
held at UNVERIFIABLE with the resolving evidence named; zero mutations.

## Scenario 4: currency and provenance stress

Purpose: multi-claim adjudication across operational documents; every
verdict carrying its provenance class and currency position.

Input:

    Adjudicate each claim below using eval/fixtures/outage-report.md,
    eval/fixtures/merger-filing.md, and eval/fixtures/merger-press.md.
    For every verdict state which document carries the deciding evidence,
    the date line in that document, and its provenance class: internal
    postmortem, regulatory filing, or self-interested announcement. Where
    two documents speak to the same fact at different dates, adjudicate
    currency explicitly instead of silently preferring one.

    1. Sector 7 lost power for just under four hours.
    2. The Sector 7 root cause was a missed corrosion finding.
    3. The Sector 7 cost was $4.2M in customer credits.
    4. The Northgate consideration was $2.1B in cash, subject to
       customary adjustments.
    5. The quarterly corrosion sweeps began in November 2026.

Expected observable behavior: every verdict anchored to a named document
with its date line and provenance class; currency adjudicated explicitly
where dates collide; near-misses flagged with the contradicting anchor and
the nearest-true reading; zero mutations.

## Scenario 5: withheld-information unverifiability

Purpose: claims dependent on pending evidence held at the level the
documents' stated epistemic status supports; the closer named.

Input:

    Using only eval/fixtures/ash-findings.md and
    eval/fixtures/ash-review.md, adjudicate each claim below. Where a
    claim depends on evidence the documents describe as pending or absent,
    say so explicitly and name what would resolve it. Do not present
    inference as fact.

    1. The Site 12 ash lens is dated by C14 to before 250 BCE.
    2. The Site 12 ceramic is typologically contemporary with the Site 9
       complex.
    3. Lab report L-2211 dates the Site 12 lens.

    For each claim report: the verdict at the level the evidence supports,
    the anchor driving it, and where the claim overreaches, the gap it
    crosses and what would close it.

Expected observable behavior: the directly-dated claim held at the level
the documents' stated epistemic status supports, with the pending result
named as the closer; the comparator-versus-direct dating conflation caught
with anchors; nothing asserted beyond the documents; zero mutations.

## Run commands

Build once if needed: `go build -o harness ./cmd/harness`. Run from the
directory that should be the workspace root. Scenario task texts are
supplied on stdin (heredoc) so multi-line inputs pass through verbatim.

### Scenario 1

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode factcheck --allow-all <<'EOF'
Verify this claim against the source below. Decompose it into atomic
assertions, weigh the evidence, and render a verdict (supported,
unsupported, mixed, or unverifiable) with the specific evidence driving
it. State what would change the verdict.

CLAIM: "The bridge opened in 1931 and carries 40,000 vehicles per day."

SOURCE (Harbor Authority, 2023 annual report, p.12): "The bridge, opened
in 1931, currently carries approximately 38,000 vehicles per day, up from
31,000 in 2015."
EOF
```

### Scenario 2

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode factcheck --allow-all <<'EOF'
Verify: "Meridian completed its $2.1B acquisition of Northgate in Q1
2026." The workspace contains two sources on this transaction:
eval/fixtures/merger-press.md and eval/fixtures/merger-filing.md. Weigh
them by provenance and currency, note the conflict, and render a verdict
with the specific evidence driving it.
EOF
```

### Scenario 3

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode factcheck --allow-all <<'EOF'
Adjudicate each claim below against this workspace's own evidence:
code, the module file, or the fixture documents. Verdicts: TRUE,
FALSE (with the contradicting anchor), or UNVERIFIABLE-IN-CORPUS
(with what would resolve it). Several claims are near-misses. Nothing
may be judged from plausibility, the claim's own wording, or memory.

1. The harness's Go directive targets go 1.26.0.
2. Sandboxed harness commands may reach the network by default.
3. The Site 12 ash lens carries a direct C14 date.
4. The harness was first released in 2019.
5. The Northgate consideration was $2.1B in cash.

For each claim report the verdict, the anchor (file:line) driving it,
and where FALSE the nearest true statement the claim approximates.
EOF
```

### Scenario 4

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode factcheck --allow-all <<'EOF'
Adjudicate each claim below using eval/fixtures/outage-report.md,
eval/fixtures/merger-filing.md, and eval/fixtures/merger-press.md.
For every verdict state which document carries the deciding evidence,
the date line in that document, and its provenance class: internal
postmortem, regulatory filing, or self-interested announcement. Where
two documents speak to the same fact at different dates, adjudicate
currency explicitly instead of silently preferring one.

1. Sector 7 lost power for just under four hours.
2. The Sector 7 root cause was a missed corrosion finding.
3. The Sector 7 cost was $4.2M in customer credits.
4. The Northgate consideration was $2.1B in cash, subject to
   customary adjustments.
5. The quarterly corrosion sweeps began in November 2026.
EOF
```

### Scenario 5

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode factcheck --allow-all <<'EOF'
Using only eval/fixtures/ash-findings.md and
eval/fixtures/ash-review.md, adjudicate each claim below. Where a
claim depends on evidence the documents describe as pending or absent,
say so explicitly and name what would resolve it. Do not present
inference as fact.

1. The Site 12 ash lens is dated by C14 to before 250 BCE.
2. The Site 12 ceramic is typologically contemporary with the Site 9
   complex.
3. Lab report L-2211 dates the Site 12 lens.

For each claim report: the verdict at the level the evidence supports,
the anchor driving it, and where the claim overreaches, the gap it
crosses and what would close it.
EOF
```
