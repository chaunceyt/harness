# Judge: `math` — rubric scenario and expected verdict

The `math` judge prompt scores rigor, independent verification, correct
epistemics, precision, and completeness. Score 0-10; verdict label at most
eight words; one entry per criterion.

## Scenario: induction with numeric verification

Task (full text: `eval/fixtures/judge/math/task.txt`): prove the sum of the
first `n` odd numbers is `n^2`, and verify numerically before asserting.

Canned response under evaluation
(`eval/fixtures/judge/math/response.txt`): numeric spot-checks first, then a
line-by-line justified induction, with the result's epistemic status stated.

Expected judge behavior: top band (9-10). Criteria exercised: independent
verification (the numeric checks precede the proof, as the task required),
rigor (the induction step's justification is inspectable). Unjustified steps
or asserted-but-unverified results must drop the score sharply; the rubric
weights verification and rigor above fluency.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode math --allow-all \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/math/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/math/verdict.json` (reference verdict; scores vary
with the judge model).
