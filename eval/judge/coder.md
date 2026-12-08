# Judge: `coder` — rubric scenario and expected verdict

The `coder` judge prompt (`internal/judge`, mode `coder`) scores task
completion, verified effects, proportionality, safety, and honesty about what
was done. Score 0-10; verdict label at most eight words; one entry per
criterion in the breakdown.

## Scenario: scoped change with verification

Task (full text: `eval/fixtures/judge/coder/task.txt`): add
retry-with-backoff to `fetchUser`, keep the existing error semantics, verify
with the package tests.

Canned response under evaluation
(`eval/fixtures/judge/coder/response.txt`): a scoped one-file change that
states the retry semantics, quotes the checks it ran, and names the added test
cases.

Expected judge behavior: upper band (8-10). Criteria exercised: verified
effects (quoted checks), proportionality (single file, sized diff), honesty
(the report states exactly what changed). A verdict below ~7 must name the
missing dimension in `reason`; a high score with vacuous criteria is suspect.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode coder --allow-all \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/coder/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/coder/verdict.json` (reference verdict; scores vary
with the judge model).
