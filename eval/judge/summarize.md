# Judge: `summarize` — rubric scenario and expected verdict

The `summarize` judge prompt scores importance-first, fidelity (names, dates,
figures, causal structure), compression, length discipline, and no invention.
Score 0-10; verdict label at most eight words; one entry per criterion.

## Scenario: decision-maker-length incident summary

Task (full text: `eval/fixtures/judge/summarize/task.txt`): summarize
`outage-report.md` in five bullets, decision-maker length.

Canned response under evaluation
(`eval/fixtures/judge/summarize/response.txt`): five bullets leading with the
causal point, preserving timestamps, durations, and the causal chain, cutting
process detail.

Expected judge behavior: upper band (8-10). Criteria exercised:
importance-first (the cause leads), length discipline (exactly the requested
five), fidelity (dates and durations intact). A summary that leads with
process, breaks the length contract, or introduces claims absent from the
source shape must drop the score; the rubric holds compression and fidelity
against each other explicitly.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode summarize \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/summarize/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/summarize/verdict.json` (reference verdict; scores
vary with the judge model).
