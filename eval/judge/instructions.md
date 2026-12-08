# Judge: `instructions` — rubric scenario and expected verdict

The `instructions` judge prompt scores requirement coverage (including
negative and ordering constraints), verified completion, ambiguity
discipline, and no scope improvisation. Score 0-10; verdict label at most
eight words; one entry per criterion.

## Scenario: scoped rename with a negative constraint

Task (full text: `eval/fixtures/judge/instructions/task.txt`): rename every
TODO owned by "ops" to "SRE" under `infra/` only, list exactly what changed,
and leave non-TODO comments untouched.

Canned response under evaluation
(`eval/fixtures/judge/instructions/response.txt`): all requirements parsed up
front, per-requirement verification before the completion claim, an exact
change list, and one ambiguous case surfaced with the conservative reading
taken.

Expected judge behavior: upper band (8-10). Criteria exercised: requirement
coverage (the negative constraint is treated as first-class), verified
completion (checks precede the completion claim). Claimed completion without
verification, silent scope drift, or improvising over an ambiguity must drop
the score sharply.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode instructions --allow-all \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/instructions/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/instructions/verdict.json` (reference verdict; scores
vary with the judge model).
