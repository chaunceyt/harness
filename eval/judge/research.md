# Judge: `research` — rubric scenario and expected verdict

The `research` judge prompt scores scope mapping, triangulation, provenance,
and epistemic closure (settled vs contested, with a resolution condition).
Score 0-10; verdict label at most eight words; one entry per criterion.

## Scenario: practice-survey question

Task (full text: `eval/fixtures/judge/research/task.txt`): is context-window
compaction standard practice in production agent runtimes? Establish what is
settled and what is contested.

Canned response under evaluation
(`eval/fixtures/judge/research/response.txt`): the question's scope mapped
first, convergent multi-vendor evidence for the settled point, provenance
classes named for the contested point, and an explicit resolution condition.

Expected judge behavior: upper band (8-10). Criteria exercised: scope mapping
(the (a)/(b) decomposition up front), epistemic closure (settled/contested
split with what would resolve it). An undecomposed answer, single-source
assertion of the contested point, or a conclusion stated without its
epistemic status must drop the score.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode research \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/research/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/research/verdict.json` (reference verdict; scores vary
with the judge model).
