# Judge: `sentiment` — rubric scenario and expected verdict

The `sentiment` judge prompt scores stance granularity (subject sentiment vs
speaker stance), figure-of-speech discipline (sarcasm/hedging/irony),
intensity-and-targets separation, evidenced labels with confidence, and
restraint. Score 0-10; verdict label at most eight words; one entry per
criterion.

## Scenario: per-line stance classification

Task (full text: `eval/fixtures/judge/sentiment/task.txt`): classify the
stance of each line in `reviews.txt`, separating sentiment about the subject
from the reviewer's own stance, with evidence and confidence.

Canned response under evaluation
(`eval/fixtures/judge/sentiment/response.txt`): per-line labels with quoted
textual evidence and confidences, irony and hedging named with their markers,
and hedge-only lines stopped at neutral.

Expected judge behavior: upper band (8-10). Criteria exercised: figure-of-
speech discipline (the sarcasm line is read as sarcasm), restraint (no
sentiment projected past the text). Literalist readings of figurative lines,
evidence-free labels, or projected sentiment must drop the score.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode sentiment \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/sentiment/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/sentiment/verdict.json` (reference verdict; scores
vary with the judge model).
