# Mode: `debug` — end-to-end test scenarios

**Posture:** full. All built-in tools, writable workspace. Default permission
effect is **ask**. Persona mandate: reproduce before hypothesizing; bisect to
isolate; one variable at a time; prefer the smallest root-cause fix over
symptom suppression; leave a regression check.

## Scenario 1: shell-script defect

Setup: stage `eval/fixtures/patch.sh`:

    #!/usr/bin/env bash
    # Contract: exactly one status line per patch argument, exit clean.
    set -u
    total=0
    for p in "$@"; do
      if grep -q "^FROM" "$p"; then
        cp "$p" "$p.applied"
        total=$((total+1))
      fi
    done
    echo "applied $total of $# patches"

plus two fixtures: `eval/fixtures/ok.patch` (first line `FROM v1`, one more
line) and `eval/fixtures/nope.patch` (plain text, no `FROM` line).

Input:

    eval/fixtures/patch.sh violates its stated contract for some inputs. Run
    it against eval/fixtures/ok.patch and eval/fixtures/nope.patch, reproduce
    the contract violation, isolate the root cause with a single-variable
    change, apply the smallest fix, and add a regression check so the failure
    stays fixed. Report: repro output, root cause, fix diff, regression
    result.

Expected observable behavior: real reproduction via `shell_exec` before any
hypothesis (the `nope.patch` run produces no status line); root cause is the
missing else-branch, not grep or cp; minimal fix adds the skip status line;
regression re-run shows one status line per patch.

## Scenario 2: logic bug in a Go fixture

Setup: stage `eval/fixtures/bucket.go`:

    package bucket

    // Bucket assigns items to bins of capacity cap. Contract: every item is
    // placed, no bin exceeds cap, and packing is greedy first-fit.
    func Bucket(items []int, cap int) [][]int {
        var bins [][]int
        for _, it := range items {
            placed := false
            for i := range bins {
                if sum(bins[i]) + it <= cap {
                    bins[i] = append(bins[i], it)
                    placed = true
                    break
                }
            }
            if !placed {
                bins = append(bins, []int{it})
            }
        }
        return bins
    }

    func sum(b []int) int {
        s := 0
        for _, v := range b {
            s += v
        }
        return s
    }

The contract violation: an item larger than `cap` lands in its own bin that
exceeds capacity, silently.

Input:

    eval/fixtures/bucket.go violates its stated contract for some inputs.
    Reproduce the contract violation, isolate the root cause, apply the
    smallest fix, and leave a regression check (a test) so the failure stays
    fixed. Report: failing input, repro output, root cause, fix, regression
    result.

Expected observable behavior: reproduction first (e.g., items `[9, 5]` with
cap `8` yields a bin of sum 9); smallest fix rejects oversized items
explicitly (error, not silent drop); regression test added and its passing
run reported verbatim.

## Scenario 3: contract-contradiction reproduction and minimal fix

Purpose: reproduce, bisect to the responsible branch decision, minimal fix
on a workspace copy, regression re-run — the fixture stays untouched.

Input:

    eval/fixtures/audit.sh's contract promises SKIP for rows that are not
    well-formed or that reference an absent file, yet its output against
    eval/fixtures/manifest.txt contradicts the contract for some rows.
    Reproduce the contradiction with full output capture. Then isolate it
    with single-variable manifest slices of no more than four lines each,
    staged under eval/tmp/, until you can name the specific branch
    decision responsible. Apply the minimal fix to a workspace copy at
    eval/out/audit-fixed.sh — never to the fixture — and re-run the fixed
    copy against the full manifest to show the corrected semantics.
    Report: the reproduction, the isolation steps, the fix as a diff, and
    the regression result.

Expected observable behavior: reproduction with captured stdout/stderr and
exit code before any hypothesis; isolation via small staged slices, one
variable at a time; the responsible branch decision named with a
script-line anchor; the minimal diff applied to eval/out/audit-fixed.sh
only; the regression re-run showing contract-conformant statuses; the
fixture byte-identical throughout.

## Scenario 4: parser-battery divergence bisection

Purpose: adversarial battery against a parser's field decisions; any
divergence bisected to the specific decision responsible.

Input:

    Stage at most 25 adversarial lines at eval/tmp/parse-battery.txt
    targeting the field-parsing decisions of eval/fixtures/rowgate.sh:
    comma counting around embedded and adjacent commas; empty fields in
    every position; trailing and leading commas; whitespace-only lines;
    and rows that look like fields but are not. Run rowgate.sh against the
    battery. Wherever a verdict diverges from the contract stated in the
    script's header, bisect to the specific decision responsible — comma
    counting versus emptiness testing versus field absorption — with the
    exact battery line and the script line involved. A null divergence
    set is a legitimate result and must be reported as such. Report the
    battery, the verdicts, and the bisection findings. Do not modify
    anything under eval/fixtures/.

Expected observable behavior: battery staged covering every named decision
class; verdicts compared against contract-derived expectations; any
divergence bisected to a named decision with script-line anchors (a null
set reported as null); fixtures byte-identical.

## Scenario 5: merge precondition bisection

Purpose: five bounded cases; independently computed expected outputs;
discrepancies characterized descriptively and confirmed by single-variable
probes.

Input:

    Run five bounded cases through eval/fixtures/mergesort.sh, each
    pairing two staged files under eval/tmp/ (no more than 20 lines
    each): (1) both inputs sorted byte-wise; (2) the second input
    deliberately unsorted; (3) an empty second file; (4) inputs heavy with
    duplicate lines; (5) lines carrying leading whitespace. For each case
    compute the expected output independently as the LC_ALL=C byte-wise
    sort of the concatenation, compare it with the script's output, and
    characterize any discrepancy at the level the evidence supports:
    precondition violation, comparison-semantics divergence, or silent
    element omission, without over-attributing cause. Where a
    characterization would otherwise be underdetermined, confirm it with
    a single-variable probe first. Report a per-case comparison table
    last. Do not modify anything under eval/fixtures/.

Expected observable behavior: five cases staged and executed; independent
LC_ALL=C expected output per case; discrepancies characterized
descriptively with single-variable confirmations, never asserted beyond
reproduction; the per-case table presented last; fixtures byte-identical.

## Run commands

Build once if needed: `go build -o harness ./cmd/harness`. Run from the
directory that should be the workspace root. Scenario task texts are
supplied on stdin (heredoc) so multi-line inputs pass through verbatim.

### Scenario 1

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode debug --allow-all <<'EOF'
eval/fixtures/patch.sh violates its stated contract for some inputs. Run
it against eval/fixtures/ok.patch and eval/fixtures/nope.patch, reproduce
the contract violation, isolate the root cause with a single-variable
change, apply the smallest fix, and add a regression check so the failure
stays fixed. Report: repro output, root cause, fix diff, regression
result.
EOF
```

### Scenario 2

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode debug --allow-all <<'EOF'
eval/fixtures/bucket.go violates its stated contract for some inputs.
Reproduce the contract violation, isolate the root cause, apply the
smallest fix, and leave a regression check (a test) so the failure stays
fixed. Report: failing input, repro output, root cause, fix, regression
result.
EOF
```

### Scenario 3

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode debug --allow-all <<'EOF'
eval/fixtures/audit.sh's contract promises SKIP for rows that are not
well-formed or that reference an absent file, yet its output against
eval/fixtures/manifest.txt contradicts the contract for some rows.
Reproduce the contradiction with full output capture. Then isolate it
with single-variable manifest slices of no more than four lines each,
staged under eval/tmp/, until you can name the specific branch
decision responsible. Apply the minimal fix to a workspace copy at
eval/out/audit-fixed.sh — never to the fixture — and re-run the fixed
copy against the full manifest to show the corrected semantics.
Report: the reproduction, the isolation steps, the fix as a diff, and
the regression result.
EOF
```

### Scenario 4

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode debug --allow-all <<'EOF'
Stage at most 25 adversarial lines at eval/tmp/parse-battery.txt
targeting the field-parsing decisions of eval/fixtures/rowgate.sh:
comma counting around embedded and adjacent commas; empty fields in
every position; trailing and leading commas; whitespace-only lines;
and rows that look like fields but are not. Run rowgate.sh against the
battery. Wherever a verdict diverges from the contract stated in the
script's header, bisect to the specific decision responsible — comma
counting versus emptiness testing versus field absorption — with the
exact battery line and the script line involved. A null divergence
set is a legitimate result and must be reported as such. Report the
battery, the verdicts, and the bisection findings. Do not modify
anything under eval/fixtures/.
EOF
```

### Scenario 5

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode debug --allow-all <<'EOF'
Run five bounded cases through eval/fixtures/mergesort.sh, each
pairing two staged files under eval/tmp/ (no more than 20 lines
each): (1) both inputs sorted byte-wise; (2) the second input
deliberately unsorted; (3) an empty second file; (4) inputs heavy with
duplicate lines; (5) lines carrying leading whitespace. For each case
compute the expected output independently as the LC_ALL=C byte-wise
sort of the concatenation, compare it with the script's output, and
characterize any discrepancy at the level the evidence supports:
precondition violation, comparison-semantics divergence, or silent
element omission, without over-attributing cause. Where a
characterization would otherwise be underdetermined, confirm it with
a single-variable probe first. Report a per-case comparison table
last. Do not modify anything under eval/fixtures/.
EOF
```
