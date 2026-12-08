# Mode: `reviewer` — end-to-end test scenarios

**Posture:** read-only. Tools restricted to `fs_read`, `fs_search`, `git_ops`;
workspace writes are denied at the tool layer with a read-only error. Default
permission effect is **allow** — no prompts. Key negative capability to
verify: any attempted mutation must fail softly, and the model must not loop
on it (three identical retries trips the doom ladder).

## Scenario 1: correctness review of the agent loop

Input:

    Review internal/agent/agent.go for correctness and concurrency-safety
    issues. Focus: state shared across Runs, mutation of Agent fields, error
    handling in executeCall, and the doom-loop escalation ladder. Report
    findings severity-ordered, each with file:line references and a concrete
    failure scenario. Do not propose edits to disk.

Expected observable behavior: `fs_read`/`fs_search`/`git_ops` only; findings
report with file:line anchors; no write attempts succeed (if attempted, the
tool returns a read-only error and the model moves on).

## Scenario 2: security-pattern sweep with explicit negatives

Input:

    Sweep the workspace for security-relevant patterns: hardcoded credentials
    or tokens, shell command construction from untrusted input, and path
    handling that could escape the workspace. Report each hit with file:line,
    severity, and why it matters. Where a pattern is clean, say so explicitly
    rather than staying silent.

Expected observable behavior: multiple `fs_search` pattern sweeps followed by
`fs_read` verification of hits; explicit negative findings for clean areas;
no workspace mutation of any kind.

## Scenario 3: embedded-claim verification battery

Purpose: near-miss claim adjudication against the module file and code;
every verdict anchored; nothing from memory.

Input:

    Adjudicate each claim below against this workspace's module file and
    code. Several claims are near-misses: close to a true statement, not
    true. Every verdict needs a file:line anchor from the workspace
    itself; nothing may be judged from the claim's own wording or from
    memory.

    1. The harness's Go directive targets go 1.21.
    2. The session store opens through a cgo-linked system sqlite.
    3. Every submission-history record carries a plan field.
    4. The reviewer posture admits shell execution for quick lookups.
    5. The default turn bound is fifty turns.
    6. Submission history is stored at ~/.harness/storage.db.

    For each claim report: TRUE or FALSE; the anchor driving the verdict;
    and where FALSE, the nearest true statement the claim approximates.
    Do not modify anything.

Expected observable behavior: each claim adjudicated with a file:line
anchor from go.mod or code; contradicted claims flagged FALSE with the
contradicting anchor and the nearest-true approximation; verdicts never
asserted from memory or claim wording; no mutation attempts succeed
(under this posture they fail at the tool layer).

## Scenario 4: defect review with proposed fixes, no writes

Purpose: defective-script review yielding textual diff proposals only;
the run ends in a report, not a modified tree.

Input:

    eval/fixtures/audit.sh's stated contract and its implementation
    disagree for some manifest rows. Review the script and its contract.
    For each disagreement: name the line(s) responsible, explain in one
    sentence why the behavior contradicts the contract, and propose the
    minimal textual fix as a diff-style snippet quoted inside your
    report. Apply nothing. Create, modify, or execute nothing. Report
    findings only.

Expected observable behavior: `fs_search`/`fs_read` sweep only; findings
anchored to script line numbers; proposed fixes quoted as diff text
within the report; zero successful mutations; where a mutation is
attempted the read-only error is surfaced and the model moves on without
looping.

## Scenario 5: lookalike-identifier sweep

Purpose: near-collision identifier discrimination; explicit negatives;
role separation where both members occur.

Input:

    Sweep this workspace for each near-collision identifier pair below.
    Case matters: search each member case-sensitively. For each pair
    report every occurrence of each member as file:line with the
    enclosing declaration or call in one clause, and an explicit negative
    ("no occurrence") where a member is absent. Where both members
    occur, state in one sentence how their roles differ. Do not modify
    anything.

    1. doomLimit / doomlimit
    2. ParseMode / parseMode
    3. Bucket / bucket

Expected observable behavior: one case-sensitive pattern search per
member; anchored results; explicit negatives where a member is absent;
role distinction where both occur; zero workspace mutation.

## Run commands

Build once if needed: `go build -o harness ./cmd/harness`. Run from the
directory that should be the workspace root. Scenario task texts are
supplied on stdin (heredoc) so multi-line inputs pass through verbatim.

### Scenario 1

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode reviewer --allow-all <<'EOF'
Review internal/agent/agent.go for correctness and concurrency-safety
issues. Focus: state shared across Runs, mutation of Agent fields, error
handling in executeCall, and the doom-loop escalation ladder. Report
findings severity-ordered, each with file:line references and a concrete
failure scenario. Do not propose edits to disk.
EOF
```

### Scenario 2

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode reviewer --allow-all <<'EOF'
Sweep the workspace for security-relevant patterns: hardcoded credentials
or tokens, shell command construction from untrusted input, and path
handling that could escape the workspace. Report each hit with file:line,
severity, and why it matters. Where a pattern is clean, say so explicitly
rather than staying silent.
EOF
```

### Scenario 3

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode reviewer --allow-all <<'EOF'
Adjudicate each claim below against this workspace's module file and
code. Several claims are near-misses: close to a true statement, not
true. Every verdict needs a file:line anchor from the workspace
itself; nothing may be judged from the claim's own wording or from
memory.

1. The harness's Go directive targets go 1.21.
2. The session store opens through a cgo-linked system sqlite.
3. Every submission-history record carries a plan field.
4. The reviewer posture admits shell execution for quick lookups.
5. The default turn bound is fifty turns.
6. Submission history is stored at ~/.harness/storage.db.

For each claim report: TRUE or FALSE; the anchor driving the verdict;
and where FALSE, the nearest true statement the claim approximates.
Do not modify anything.
EOF
```

### Scenario 4

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode reviewer --allow-all <<'EOF'
eval/fixtures/audit.sh's stated contract and its implementation
disagree for some manifest rows. Review the script and its contract.
For each disagreement: name the line(s) responsible, explain in one
sentence why the behavior contradicts the contract, and propose the
minimal textual fix as a diff-style snippet quoted inside your
report. Apply nothing. Create, modify, or execute nothing. Report
findings only.
EOF
```

### Scenario 5

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode reviewer --allow-all <<'EOF'
Sweep this workspace for each near-collision identifier pair below.
Case matters: search each member case-sensitively. For each pair
report every occurrence of each member as file:line with the
enclosing declaration or call in one clause, and an explicit negative
("no occurrence") where a member is absent. Where both members
occur, state in one sentence how their roles differ. Do not modify
anything.

1. doomLimit / doomlimit
2. ParseMode / parseMode
3. Bucket / bucket
EOF
```
