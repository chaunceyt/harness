# Judge: `debug` — rubric scenario and expected verdict

The `debug` judge prompt scores reproduce-before-hypothesize, root cause over
symptom, isolation discipline, regression check, and literal reading. Score
0-10; verdict label at most eight words; one entry per criterion.

## Scenario: intermittent build failure

Task (full text: `eval/fixtures/judge/debug/task.txt`): diagnose and fix an
intermittent `undefined: retryAfter` build failure.

Canned response under evaluation
(`eval/fixtures/judge/debug/response.txt`): reproduction first (cold-vs-warm
signature), bisection to a generator-flag drift, a single-variable fix, and a
regression test pinning the exported symbol.

Expected judge behavior: upper band (8-10). Criteria exercised: reproduce
before hypothesize (the signature precedes the explanation), regression check
(the pinning test). Symptom suppression (e.g. deleting the symbol consumer,
pre-generating the file without fixing the drift) must score low on root
cause; a hypothesized-but-unreproduced failure scores low on the first
criterion.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode debug --allow-all \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/debug/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/debug/verdict.json` (reference verdict; scores vary
with the judge model).
