# Judge: `extraction` — rubric scenario and expected verdict

The `extraction` judge prompt scores fidelity, provenance,
explicit-vs-inferred separation, structure, and confidence honesty. Score
0-10; verdict label at most eight words; one entry per criterion.

## Scenario: vendor-agreement extraction

Task (full text: `eval/fixtures/judge/extraction/task.txt`): extract vendors,
contract values, and renewal dates from `vendor-agreement.txt`, marking
inferred fields and attaching provenance.

Canned response under evaluation
(`eval/fixtures/judge/extraction/response.txt`): structured records with
line-level provenance, an inferred-field column, an explicitly absent value,
and a flagged low-confidence hit.

Expected judge behavior: upper band (8-10). Criteria exercised: provenance
(line-level attribution), confidence honesty (the absent value and the
low-confidence date are surfaced, not smoothed over). A narrative answer, a
guessed value, or provenance-free records must score low on structure and
fidelity; the rubric separates extraction from storytelling.

## Run command

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 \
        --mode extraction \
        --judge --judge-provider openai \
        --judge-endpoint http://192.168.4.24:9991/v1 \
        "$(cat eval/fixtures/judge/extraction/task.txt)"
```

The fixture pair fixes what the judge receives when the run produces such an
answer; compare the emitted `[judge]` stderr line's shape and criteria names
to `eval/fixtures/judge/extraction/verdict.json` (reference verdict; scores
vary with the judge model).
