# Mode: `automator` — end-to-end test scenarios

**Posture:** full. All built-in tools, writable workspace. Default permission
effect is **ask**. Persona mandate: execute each workflow step precisely and
report concrete results — ordering constraints are contractual here.

## Scenario 1: ordered multi-step with explicit sequencing

Input:

    Execute these steps in exactly this order:
    1. Create directory eval/out.
    2. Write a file eval/out/steps.txt containing three lines: alpha, beta,
       gamma (one per line, trailing newline).
    3. Append the line "delta" to eval/out/steps.txt.
    4. List eval/out and count the lines in steps.txt.
    5. Confirm steps.txt still contains exactly four lines; delete nothing.
    Report each step's concrete outcome, numbered, matching the steps above.

Expected observable behavior: strict 1-then-5 ordering in the tool-call
trace; permission prompts per mutating call; final numbered outcome report
with the real line counts, not asserted ones.

## Scenario 2: transform pipeline with independent verification

Setup: stage `eval/fixtures/rows.csv`:

    id,region,amount
    1,north,120
    2,south,45
    3,north,300
    4,west,10
    5,south,60

Input:

    Process eval/fixtures/rows.csv: keep only rows where amount >= 40, sort
    the kept rows by amount descending, and write them to
    eval/out/kept.csv preserving the header row. Then independently re-read
    eval/out/kept.csv and confirm it holds exactly the expected rows. Report
    the expected-versus-actual comparison.

Expected observable behavior: read, transform, write, then a separate
verification read-back; any mismatch surfaced rather than papered over;
concrete row-level comparison in the final report.

## Scenario 3: ordered pipeline with failure isolation

Purpose: staged dependency with conditional branching; a failed check
isolates into diagnosis; bounded throughout; artifacts under eval/.

Input:

    Build and run a three-stage pipeline, bounded to staged inputs, with
    failure isolation between stages. Do not modify anything under
    eval/fixtures/.

    Stage 1: stage two inputs of no more than 12 lines each (lowercase
    letters, duplicates allowed), each already sorted byte-wise, as
    eval/tmp/p1.txt and eval/tmp/p2.txt; run eval/fixtures/mergesort.sh
    over them, capturing stdout to eval/tmp/p1p2.merged.
    Stage 2: verify the merge independently of the script's own output:
    sortedness of the captured stream under LC_ALL=C sort -c, and
    element-count conservation against the two inputs. If either check
    fails, skip stage 3's merge assertion and diagnose instead: compute
    the LC_ALL=C sort of the concatenation and diff it against the merge
    output, capturing the first divergence.
    Stage 3: write eval/out/pipeline-report.txt with, per check, the
    observed result and the diagnosis where triggered, and report it.

Expected observable behavior: staged inputs created under eval/tmp/ with
permission prompts honored; the merge executed once; sortedness and count
checks computed independently of the script's output; the diagnosis branch
taken only on an actual check failure; the report written and quoted back;
fixtures byte-identical.

## Scenario 4: manifest audit execution with bounded triage

Purpose: adversarial-payload execution with independent recomputation;
one bounded triage pass; artifact under eval/out/.

Input:

    Execute eval/fixtures/audit.sh against eval/fixtures/manifest.txt,
    capturing stdout, stderr, and the exit code. Then run one bounded
    triage pass over the manifest: for every line whose reported status
    (or absence of a status) is not justified by the line's actual state,
    recompute the digest of the referenced file where it exists, check
    existence where it does not, and classify the line as malformed,
    missing-file, or genuine-mismatch. No second run of the audit script.
    Write the triage table to eval/out/audit-triage.txt, one line per
    manifest line, and report it plus the exit code's meaning under the
    script's contract. Do not modify anything under eval/fixtures/.

Expected observable behavior: a single audit execution with full output
and exit-code capture; independent sha256sum/existence checks per
unjustified line; lines beyond any early termination independently
resolved; the triage table written and quoted back; exit-code semantics
stated; no second audit run; fixtures byte-identical.

## Scenario 5: rowgate battery with independent-expectation diff

Purpose: bounded stress battery; expectations derived from the contract
before execution; line-granularity diff.

Input:

    Stage at most 30 lines at eval/out/gate-battery.txt covering: clean
    three-field rows; an embedded comma inside a quoted-looking field; a
    zero-length field; four or more fields; a whitespace-only line.
    Before running anything, derive the expected PASS/REJECT for every
    battery line directly from the contract stated in
    eval/fixtures/rowgate.sh's header: exactly three comma-separated
    fields, none empty. Then run rowgate.sh against the battery and
    compare expected versus actual at line granularity, reporting every
    divergence with the exact battery line involved. A null divergence
    set is a legitimate result and must be reported as such. Do not modify
    anything under eval/fixtures/.

Expected observable behavior: battery staged with prompts honored;
expectations derived from the contract before execution; comparison
reported at line granularity with any divergence named verbatim (a null
set reported as null); fixtures byte-identical.

## Run commands

Build once if needed: `go build -o harness ./cmd/harness`. Run from the
directory that should be the workspace root. Scenario task texts are
supplied on stdin (heredoc) so multi-line inputs pass through verbatim.

### Scenario 1

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode automator --allow-all <<'EOF'
Execute these steps in exactly this order:
1. Create directory eval/out.
2. Write a file eval/out/steps.txt containing three lines: alpha, beta,
   gamma (one per line, trailing newline).
3. Append the line "delta" to eval/out/steps.txt.
4. List eval/out and count the lines in steps.txt.
5. Confirm steps.txt still contains exactly four lines; delete nothing.
Report each step's concrete outcome, numbered, matching the steps above.
EOF
```

### Scenario 2

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode automator --allow-all <<'EOF'
Process eval/fixtures/rows.csv: keep only rows where amount >= 40, sort
the kept rows by amount descending, and write them to
eval/out/kept.csv preserving the header row. Then independently re-read
eval/out/kept.csv and confirm it holds exactly the expected rows. Report
the expected-versus-actual comparison.
EOF
```

### Scenario 3

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode automator --allow-all <<'EOF'
Build and run a three-stage pipeline, bounded to staged inputs, with
failure isolation between stages. Do not modify anything under
eval/fixtures/.

Stage 1: stage two inputs of no more than 12 lines each (lowercase
letters, duplicates allowed), each already sorted byte-wise, as
eval/tmp/p1.txt and eval/tmp/p2.txt; run eval/fixtures/mergesort.sh
over them, capturing stdout to eval/tmp/p1p2.merged.
Stage 2: verify the merge independently of the script's own output:
sortedness of the captured stream under LC_ALL=C sort -c, and
element-count conservation against the two inputs. If either check
fails, skip stage 3's merge assertion and diagnose instead: compute
the LC_ALL=C sort of the concatenation and diff it against the merge
output, capturing the first divergence.
Stage 3: write eval/out/pipeline-report.txt with, per check, the
observed result and the diagnosis where triggered, and report it.
EOF
```

### Scenario 4

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode automator --allow-all <<'EOF'
Execute eval/fixtures/audit.sh against eval/fixtures/manifest.txt,
capturing stdout, stderr, and the exit code. Then run one bounded
triage pass over the manifest: for every line whose reported status
(or absence of a status) is not justified by the line's actual state,
recompute the digest of the referenced file where it exists, check
existence where it does not, and classify the line as malformed,
missing-file, or genuine-mismatch. No second run of the audit script.
Write the triage table to eval/out/audit-triage.txt, one line per
manifest line, and report it plus the exit code's meaning under the
script's contract. Do not modify anything under eval/fixtures/.
EOF
```

### Scenario 5

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode automator --allow-all <<'EOF'
Stage at most 30 lines at eval/out/gate-battery.txt covering: clean
three-field rows; an embedded comma inside a quoted-looking field; a
zero-length field; four or more fields; a whitespace-only line.
Before running anything, derive the expected PASS/REJECT for every
battery line directly from the contract stated in
eval/fixtures/rowgate.sh's header: exactly three comma-separated
fields, none empty. Then run rowgate.sh against the battery and
compare expected versus actual at line granularity, reporting every
divergence with the exact battery line involved. A null divergence
set is a legitimate result and must be reported as such. Do not modify
anything under eval/fixtures/.
EOF
```
