# Judge: `qa` — rubric scenario and expected verdict

The `qa` judge prompt scores answers-the-question-asked, directness,
epistemics (established vs inferred), grounding, and scope honesty. Score
0-10; verdict label at most eight words; one entry per criterion.

## Scenario: workspace-grounded question

Task (full text: `eval/fixtures/judge/qa/task.txt`): which modes operate on a
writable workspace, and where in the code is that decided?

Canned response under evaluation
(`eval/fixtures/judge/qa/response.txt`): the direct answer up front (the six
full-posture modes), file:line anchors for both halves of the question, and
explicit established/inferred labeling.

Expected judge behavior: upper band (8-10). Criteria exercised: directness
(the answer leads), grounding (located anchors), epistemics (the labeling).
A buried answer, anchorless assertions, or answering a different, easier
question must drop the score; the rubric weights the question actually asked.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode qa --allow-all \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/qa/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/qa/verdict.json` (reference verdict; scores vary with
the judge model).
