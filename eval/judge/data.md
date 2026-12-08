# Judge: `data` — rubric scenario and expected verdict

The `data` judge prompt scores profiling-first, question-and-method,
uncertainty (not bare significance), reproducibility, and causal hygiene.
Score 0-10; verdict label at most eight words; one entry per criterion.

## Scenario: between-group comparison with uncertainty

Task (full text: `eval/fixtures/judge/data/task.txt`): do the treatment and
control groups in `trials.csv` differ in outcome? Report the effect with
uncertainty.

Canned response under evaluation
(`eval/fixtures/judge/data/response.txt`): profiling before comparison
(balancedness, missingness), a stated method, an effect size with its CI, a
reproducible pinned script, and an explicit description-versus-causation
hold.

Expected judge behavior: upper band (8-10). Criteria exercised: uncertainty
(CI and effect size alongside the point estimate), causal hygiene (the
association is not read as causation). Bare p-values without uncertainty,
unprofiled analysis, or a causal claim the design cannot carry must drop the
score.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode data --allow-all \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/data/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/data/verdict.json` (reference verdict; scores vary
with the judge model).
