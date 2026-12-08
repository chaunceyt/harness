# Judge: `factcheck` — rubric scenario and expected verdict

The `factcheck` judge prompt scores decomposition, source weighing,
verdict-with-evidence (against the supported/unsupported/mixed/unverifiable
contract), epistemics, and falsifiability. Score 0-10; verdict label at most
eight words; one entry per criterion.

## Scenario: workspace-scoped claim check

Task (full text: `eval/fixtures/judge/factcheck/task.txt`): verify a compound
claim about the harness sandbox's jailing and degradation behavior.

Canned response under evaluation
(`eval/fixtures/judge/factcheck/response.txt`): the compound claim decomposed
into three atoms, each carried by located workspace evidence, a named verdict
with its driver, and an explicit statement of what would change it.

Expected judge behavior: upper band (8-10). Criteria exercised: decomposition
(atomic assertions separated), verdict-with-evidence (the SUPPORTED verdict is
carried by citations, not posture), falsifiability (the change-the-verdict
condition is stated). A verdict without its driving evidence, or an
undecomposed compound check, must drop the score sharply.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode factcheck \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/factcheck/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/factcheck/verdict.json` (reference verdict; scores
vary with the judge model).
