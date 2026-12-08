# Judge: `document` — rubric scenario and expected verdict

The `document` judge prompt scores structure recovery, fidelity (exact
wording where it matters), anomaly flagging, and says-vs-for separation.
Score 0-10; verdict label at most eight words; one entry per criterion.

## Scenario: filing-structure description

Task (full text: `eval/fixtures/judge/document/task.txt`): describe the
structure of `merger-filing.md` and what the document is for, separating
what it says from what it is for.

Canned response under evaluation
(`eval/fixtures/judge/document/response.txt`): the document's architecture
recovered (articles, tables, schedules, load-bearing terms quoted exactly),
operative content separated from instrument purpose, and a numbering anomaly
flagged.

Expected judge behavior: upper band (8-10). Criteria exercised: structure
recovery (architecture, not flat summary), says-vs-for (the split the task
demanded). A flat narrative description, paraphrased load-bearing language,
or an unflagged structural anomaly must drop the score.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode document \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/document/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/document/verdict.json` (reference verdict; scores vary
with the judge model).
