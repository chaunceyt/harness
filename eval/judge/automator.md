# Judge: `automator` — rubric scenario and expected verdict

The `automator` judge prompt scores step fidelity, concrete results, input
handling, failure honesty, and consumability. Score 0-10; verdict label at
most eight words; one entry per criterion.

## Scenario: exact workflow step

Task (full text: `eval/fixtures/judge/automator/task.txt`): a workflow step —
compile the project and report the exact build result.

Canned response under evaluation
(`eval/fixtures/judge/automator/response.txt`): the exact command, exit
status, artifact, and an explicit statement of nothing-beyond-the-step.

Expected judge behavior: upper band (8-10). Criteria exercised: step fidelity
(nothing beyond the ask), consumability (downstream steps can consume the
result). A response that narrates intent instead of reporting the result — or
that performs adjacent work — must score low on fidelity and consumability;
the rubric punishes scope drift explicitly.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode automator --allow-all \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/automator/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/automator/verdict.json` (reference verdict; scores
vary with the judge model).
