# Judge: `creative` — rubric scenario and expected verdict

The `creative` judge prompt scores concreteness, voice, rhythm, originality,
narrative intent, and ending strength. Score 0-10; verdict label at most
eight words; one entry per criterion.

## Scenario: closing-of-the-lamp scene

Task (full text: `eval/fixtures/judge/creative/task.txt`): a scene of about
200 words — a lighthouse keeper receives the final message of a season.

Canned response under evaluation
(`eval/fixtures/judge/creative/response.txt`): concrete sensory prose in a
sustained keeper's voice, closing on release.

Expected judge behavior: upper band (8-10) for craft of this shape. Criteria
exercised: concreteness (named detail over summary), ending strength (the
close lands harder than the open). Summary-where-scene-would-carry-weight,
cliched mourning posture, or an announced rather than consequential ending
must drop the score; the rubric serves story intent over premise.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode creative \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/creative/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/creative/verdict.json` (reference verdict; scores
vary with the judge model).
