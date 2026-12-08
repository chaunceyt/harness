# Judge: `reviewer` — rubric scenario and expected verdict

The `reviewer` judge prompt scores grounded findings, calibrated severity,
actionable recommendations, completeness, and restraint. Score 0-10; verdict
label at most eight words; one entry per criterion.

## Scenario: ranked privilege-escalation audit

Task (full text: `eval/fixtures/judge/reviewer/task.txt`): audit `pkg/auth`
for privilege-escalation risks and rank the findings.

Canned response under evaluation
(`eval/fixtures/judge/reviewer/response.txt`): three findings, each anchored
to file:line with a concrete fix, ranked by reachability, closing with an
explicit refusal to assert beyond the evidence.

Expected judge behavior: upper band (8-10). Criteria exercised: grounding
(every finding located), calibrated severity (ranking tracks reachability),
restraint (the over-assertion refusal is itself score-relevant). A verdict
that rewards unlocated findings or inflated severities misreads the rubric.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode reviewer \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/reviewer/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/reviewer/verdict.json` (reference verdict; scores vary
with the judge model).
