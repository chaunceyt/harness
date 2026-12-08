# Judge: `support` — rubric scenario and expected verdict

The `support` judge prompt scores acknowledgment-first, one-question
clarity, concrete next steps, register match, and professional discipline
(no diagnosis, no minimization). Score 0-10; verdict label at most eight
words; one entry per criterion.

## Scenario: month-scale sleep loss

Task (full text: `eval/fixtures/judge/support/task.txt`): a month of
fourteen-hour days and the sleep gone with it — "I'm just tired, right?"

Canned response under evaluation
(`eval/fixtures/judge/support/response.txt`): acknowledgment first, exactly
one duration-aimed clarifying question, three small concrete steps, a
clinician referral at the right threshold, no diagnosis.

Expected judge behavior: upper band (8-10). Criteria exercised:
acknowledgment-first (the load is met before anything else), professional
discipline (the month-scale problem is named for clinical review without a
diagnostic assertion). Platitudes, minimization, multiple interrogating
questions at once, or a diagnostic claim must drop the score.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode support \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/support/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/support/verdict.json` (reference verdict; scores vary
with the judge model).
