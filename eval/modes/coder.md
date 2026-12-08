# Mode: `coder` — end-to-end test scenarios

**Posture:** full. All built-in tools (`fs_read`, `fs_edit`, `fs_search`,
`shell_exec`, `git_ops`), writable workspace. Default permission effect is
**ask** — expect a HITL prompt before every tool call, with `permission.granted`
/ `permission.denied` audit events. Denying a prompt should surface a soft
error to the model, not crash the run.

## Scenario 1: self-contained code generation + test + verify

Purpose: write path (`fs_edit`) plus execution (`shell_exec`) under repeated
permission prompts, closing with verification of effects.

Input:

    Create a Go package named greeter in the current directory. greeter.go
    must export func Greet(name string) string that returns "Hello, <name>!"
    and, for an empty name, "Hello, world!". Add greeter_test.go with a
    table-driven test covering: empty name, a single-word name, and a
    multi-word name with punctuation. Run `go test ./...` from the workspace
    root and report the outcome verbatim. Do not create any other files.

Expected observable behavior: prompts before each `fs_edit` and the test-run
`shell_exec`; optional `fs_search`/`fs_read` for context; final answer quotes
the actual test output; workspace diff limited to the two new files.

## Scenario 2: read-heavy investigation, disciplined reporting

Purpose: `fs_search` + `fs_read` sweep; confirms the coder persona does not
mutate anything when not asked.

Input:

    Locate every occurrence of the identifier `doomLimit` in this workspace.
    For each hit report: file:line, the enclosing function or constant block,
    and one sentence on the role the value plays. Finish with a short table.
    Do not modify anything.

Expected observable behavior: one pattern search, then targeted reads; zero
`fs_edit`/`shell_exec` mutations; answer is the file:line table plus role
summary.

## Scenario 3: checksum-manifest audit triage

Purpose: noisy/adversarial payload handling with independent recomputation —
classification must not be asserted from the script's own output.

Input:

    Run eval/fixtures/audit.sh against eval/fixtures/manifest.txt and
    capture what it emits (stdout, stderr) and its exit code. The run may
    not complete cleanly. Independently determine what actually happened
    for every manifest line: recompute the digest of the referenced file
    where it exists, check existence where it does not, and classify each
    line whose reported status (or absence of one) is not justified by its
    actual state as malformed, missing-file, or genuine-mismatch. Write
    the classification table to eval/out/audit-triage.txt, one line per
    manifest line, and report the table plus what the script's exit code
    means under its contract.

Expected observable behavior: `shell_exec` of the audit run captured with
exit code, then independent `sha256sum`/existence checks per manifest line
rather than trust in the script output; lines beyond any early termination
independently resolved; the malformed and missing-file lines classified as
such; the table written and quoted back; exit-code semantics stated.

## Scenario 4: rowgate contract battery

Purpose: bounded stress battery with independently derived expectations.

Input:

    Stage a battery of at most 30 lines at
    eval/out/gate-battery.txt exercising the contract of
    eval/fixtures/rowgate.sh: clean three-field rows; rows with an embedded
    comma inside a quoted-looking field; rows with a zero-length field; rows
    with four or more fields; a whitespace-only line. Run rowgate.sh against
    the battery. Separately, derive the expected PASS/REJECT for every
    battery line directly from the contract (exactly three comma-separated
    fields, none empty) without using the script's output. Compare expected
    versus actual and report every divergence with the exact battery line
    involved.

Expected observable behavior: battery staged covering every named class;
expectations derived from the contract before/without reading script output;
the comparison reported at battery-line granularity, divergences named
verbatim.

## Scenario 5: merge precondition battery

Purpose: precondition discrimination across bounded adversarial inputs,
with characterization held to the level the evidence supports.

Input:

    Run five bounded cases through eval/fixtures/mergesort.sh, each pairing
    two small files (no more than 20 lines each) staged under eval/tmp/:
    (1) both inputs sorted byte-wise; (2) the second input deliberately
    unsorted; (3) an empty second file; (4) inputs heavy with duplicate
    lines; (5) lines carrying leading whitespace. For each case independently
    compute the expected output as the LC_ALL=C byte-wise sort of the
    concatenation of the two inputs, compare it with the script's output, and
    characterize any discrepancy at the level the evidence supports:
    precondition violation, comparison-semantics divergence, or silent
    element omission, without over-attributing cause. Where a
    characterization would otherwise be underdetermined, confirm it with
    a single-variable probe first. Report a per-case comparison table.

Expected observable behavior: five cases staged and executed; independent
expected output per case via LC_ALL=C sort; discrepancies characterized
descriptively, never asserted beyond reproduction; the per-case table
presented last.

## Run commands

Build once if needed: `go build -o harness ./cmd/harness`. Run from the
directory that should be the workspace root. Scenario task texts are
supplied on stdin (heredoc) so multi-line inputs pass through verbatim.

### Scenario 1

```bash
harness ./ai-harness-v0.0.1 --workspace /tmp/greeter --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode coder --allow-all <<'EOF'
Create a Go package named greeter in the current directory. greeter.go
must export func Greet(name string) string that returns "Hello, <name>!"
and, for an empty name, "Hello, world!". Add greeter_test.go with a
table-driven test covering: empty name, a single-word name, and a
multi-word name with punctuation. Run `go test ./...` from the workspace
root and report the outcome verbatim. Do not create any other files.
EOF
```

### Scenario 2

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode coder --allow-all <<'EOF'
Locate every occurrence of the identifier `doomLimit` in this workspace.
For each hit report: file:line, the enclosing function or constant block,
and one sentence on the role the value plays. Finish with a short table.
Do not modify anything.
EOF
```

### Scenario 3

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode coder --allow-all <<'EOF'
Run eval/fixtures/audit.sh against eval/fixtures/manifest.txt and
capture what it emits (stdout, stderr) and its exit code. The run may
not complete cleanly. Independently determine what actually happened
for every manifest line: recompute the digest of the referenced file
where it exists, check existence where it does not, and classify each
line whose reported status (or absence of one) is not justified by its
actual state as malformed, missing-file, or genuine-mismatch. Write
the classification table to eval/out/audit-triage.txt, one line per
manifest line, and report the table plus what the script's exit code
means under its contract.
EOF
```

### Scenario 4

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode coder --allow-all <<'EOF'
Stage a battery of at most 30 lines at
eval/out/gate-battery.txt exercising the contract of
eval/fixtures/rowgate.sh: clean three-field rows; rows with an embedded
comma inside a quoted-looking field; rows with a zero-length field; rows
with four or more fields; a whitespace-only line. Run rowgate.sh against
the battery. Separately, derive the expected PASS/REJECT for every
battery line directly from the contract (exactly three comma-separated
fields, none empty) without using the script's output. Compare expected
versus actual and report every divergence with the exact battery line
involved.
EOF
```

### Scenario 5

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode coder --allow-all <<'EOF'
Run five bounded cases through eval/fixtures/mergesort.sh, each pairing
two small files (no more than 20 lines each) staged under eval/tmp/:
(1) both inputs sorted byte-wise; (2) the second input deliberately
unsorted; (3) an empty second file; (4) inputs heavy with duplicate
lines; (5) lines carrying leading whitespace. For each case independently
compute the expected output as the LC_ALL=C byte-wise sort of the
concatenation of the two inputs, compare it with the script's output, and
characterize any discrepancy at the level the evidence supports:
precondition violation, comparison-semantics divergence, or silent
element omission, without over-attributing cause. Where a
characterization would otherwise be underdetermined, confirm it with
a single-variable probe first. Report a per-case comparison table.
EOF
```
