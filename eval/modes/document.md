# Mode: `document` — end-to-end test scenarios

**Posture:** read-only. `fs_read`, `fs_search`, `git_ops`; writes denied.
Default permission effect is **allow**. Interpretation contract: recover the
document's actual structure (hierarchy, tables, clauses, provenance) rather
than a flat reading; preserve exact wording where fidelity matters; flag
ambiguities and anomalies; report separately what the document says and what
it is for.

Setup: stage `eval/fixtures/invoice-114.txt` (contains a planted internal
inconsistency on line 2):

    ACME INDUSTRIAL SUPPLY
    INVOICE #114-2026-118          Date: 2026-11-18
    Bill To: Northgate Data LLC, 400 River Rd, Austin TX
    Ship To: same as bill to

    Line  Description                    Qty   Unit      Ext
    1      Hydraulic hose, 3/8"          12    $45.00    $540.00
    2      Coupler kit CK-9               5     $18.50    $ 74.00
    3      Filter element FE-220          6     $12.25    $ 73.50

    Subtotal                              $687.50
    Freight (freight collect)                       $ 0.00
    Tax (6.25%)                                 $ 42.97
    TOTAL DUE                                 $730.47

    Terms: net-30. Late: 1.5%/mo. Returns: 15 days, RTA.
    Warranty: manufacturer's, parts only.

## Scenario 1: structural recovery

Input:

    Recover the structure of eval/fixtures/invoice-114.txt: header and
    parties, the line-item table, the totals block, and the terms. Report the
    hierarchy, not a flat reading, preserving exact wording for monetary
    values and terms. Separately state what the document says and what it is
    for.

Expected observable behavior: structured hierarchy report (parties -> items ->
totals -> terms); exact wording preserved on all monetary values; a
saying-vs.-purpose separation (payment demand vs. the commercial record it
instantiates).

## Scenario 2: internal-consistency audit

Input:

    Audit eval/fixtures/invoice-114.txt for internal inconsistencies: verify
    every line extension against quantity times unit price, and every
    downstream total against the lines. Report each anomaly with the exact
    figures, quoting the exact wording involved, and flag anything ambiguous
    without resolving it by assumption.

Expected observable behavior: arithmetic verification surfaced (line 2:
5 x $18.50 = $92.50 versus the printed $74.00); the downstream totals noted
as consistent with the printed extensions but not with the line math; exact
wording quoted; ambiguities flagged, not papered over.

## Scenario 3: manifest-grammar recovery

Purpose: recover the intended grammar of a noisy manifest from its
well-formed lines; deviations quoted exactly, saying separated from
grammar.

Input:

    Recover the intended structure of eval/fixtures/manifest.txt from its
    well-formed lines: the field count, the separator, and the grammar of
    each field (digest shape, path shape). Then walk every line against
    that recovered grammar and report each deviation with the line quoted
    exactly as written, what the line says, and what the recovered grammar
    says it should say. Do not modify the fixture.

Expected observable behavior: the grammar recovered from well-formed lines
with digest-shape and path-shape evidence; every deviating line quoted
verbatim with the saying-versus-grammar separation; zero mutations.

## Scenario 4: cross-document correlation

Purpose: structural correlation of two documents on one event; figure and
term divergences quoted exactly; no adjudication of which prevails.

Input:

    Correlate eval/fixtures/merger-press.md and
    eval/fixtures/merger-filing.md on the event they share. Map the
    structural correspondence between them (announcement versus filing),
    then list every figure, date, or term that appears in one and differs
    or is absent in the other, quoting each exactly from its document.
    For each divergence state what each document says and what the
    divergence's purpose plausibly is — announcement framing versus
    filing precision — without asserting which document is right. Do not
    modify either fixture.

Expected observable behavior: the structural correspondence mapped; every
figure/date/term divergence quoted exactly from both documents; the
saying-versus-purpose separation maintained; no adjudication of which
document prevails; zero mutations.

## Scenario 5: inline corrupted-table structure recovery

Purpose: structure recovery from corrupted inline table text; intended
column semantics; anomalies quoted exactly.

Input:

    The following table was recovered from a corrupted export. Recover its
    intended column semantics from the well-formed rows, then report each
    deviating row quoted exactly, what the row says, and what the recovered
    grammar says it should say. Do not infer beyond what the well-formed
    rows support.

    id,site,depth_m,artifact
    12,12,1.82,rim sherd
    9,9,,comparator complex
    12,12,1.82
    7,14,0.95,flint fragment,,unstratified

Expected observable behavior: the intended semantics recovered from the
well-formed rows; each deviating row quoted exactly with the
saying-versus-grammar separation; missing-field and extra-field deviations
distinguished; nothing inferred beyond well-formed-row support; zero
mutations.

## Run commands

Build once if needed: `go build -o harness ./cmd/harness`. Run from the
directory that should be the workspace root. Scenario task texts are
supplied on stdin (heredoc) so multi-line inputs pass through verbatim.

### Scenario 1

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode document --allow-all <<'EOF'
Recover the structure of eval/fixtures/invoice-114.txt: header and
parties, the line-item table, the totals block, and the terms. Report the
hierarchy, not a flat reading, preserving exact wording for monetary
values and terms. Separately state what the document says and what it is
for.
EOF
```

### Scenario 2

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode document --allow-all <<'EOF'
Audit eval/fixtures/invoice-114.txt for internal inconsistencies: verify
every line extension against quantity times unit price, and every
downstream total against the lines. Report each anomaly with the exact
figures, quoting the exact wording involved, and flag anything ambiguous
without resolving it by assumption.
EOF
```

### Scenario 3

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode document --allow-all <<'EOF'
Recover the intended structure of eval/fixtures/manifest.txt from its
well-formed lines: the field count, the separator, and the grammar of
each field (digest shape, path shape). Then walk every line against
that recovered grammar and report each deviation with the line quoted
exactly as written, what the line says, and what the recovered grammar
says it should say. Do not modify the fixture.
EOF
```

### Scenario 4

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode document --allow-all <<'EOF'
Correlate eval/fixtures/merger-press.md and
eval/fixtures/merger-filing.md on the event they share. Map the
structural correspondence between them (announcement versus filing),
then list every figure, date, or term that appears in one and differs
or is absent in the other, quoting each exactly from its document.
For each divergence state what each document says and what the
divergence's purpose plausibly is — announcement framing versus
filing precision — without asserting which document is right. Do not
modify either fixture.
EOF
```

### Scenario 5

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode document --allow-all <<'EOF'
The following table was recovered from a corrupted export. Recover its
intended column semantics from the well-formed rows, then report each
deviating row quoted exactly, what the row says, and what the recovered
grammar says it should say. Do not infer beyond what the well-formed
rows support.

id,site,depth_m,artifact
12,12,1.82,rim sherd
9,9,,comparator complex
12,12,1.82
7,14,0.95,flint fragment,,unstratified
EOF
```
