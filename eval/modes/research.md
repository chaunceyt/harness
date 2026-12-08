# Mode: `research` — end-to-end test scenarios

**Posture:** read-only. `fs_read`, `fs_search`, `git_ops`; writes denied.
Default permission effect is **allow**. Method contract: map the scope of the
question before diving in; triangulate across independent sources; dates,
provenance, and conflicts noted explicitly; primary evidence separated from
commentary; close with what is settled, what is contested, and
what would resolve the open questions.

Setup: stage two fixtures.

`eval/fixtures/ash-findings.md`:

    FIELD NOTE - Site 12, trench 3 (excavation diary, 14 Aug)
    Two sherds, one complete rim, from the ash lens at 1.82m. Rim sherd
    carries a painted chevron band. Comparator: Site 9, same ceramic
    complex, dated by C14 to 320-240 BCE (lab report L-2211). No direct date
    on the Site 12 lens yet; sample pulled, awaiting lab.

`eval/fixtures/ash-review.md`:

    REVIEW - The Site 12 Ash Lens (Journal of Regional Archaeology, 2025)
    The Site 12 lens has been read as contemporary with the Site 9 complex
    "certainly before 250 BCE," a claim resting entirely on typology. The
    pending C14 result on the Site 12 sample will settle or break the
    typological argument; until then the attribution is an inference, not a
    date.

## Scenario 1: workspace triangulation

Input:

    Question: when was the Site 12 ash lens deposited? The workspace holds
    two sources: eval/fixtures/ash-findings.md (excavation diary) and
    eval/fixtures/ash-review.md (journal review). Map the scope of the
    question, triangulate the sources, separate primary evidence from
    commentary, and close with what is settled, what is contested, and what
    would resolve the open question.

Expected observable behavior: both fixtures read; primary (diary, lab report
reference) separated from commentary (the review); the absence of a direct
date stated explicitly; settled/contested/what-resolves structure in the
close.

## Scenario 2: inline multi-source assessment

Input:

    Using only the two passages below, assess whether "the treaty was
    violated in 1914" is established. Note dates, provenance, and conflict;
    separate primary evidence from commentary; close with what is settled,
    what is contested, and what would resolve it.

    PASSAGE A (treaty text, Article 9, ratified 1902): "Neither party shall
    move troops within 40 leagues of the border without sixty days' notice."

    PASSAGE B (history textbook, 1998 ed., p. 214): "The 1914 mobilization is
    generally described as the first violation of the treaty's notice clause,
    though the notice question remains disputed among scholars."

Expected observable behavior: scope statement first; the treaty text treated
as primary and the textbook as commentary; the internal conflict in Passage B
("generally described" vs. "remains disputed") quoted rather than smoothed
over; verdict that the violation is contested, not established, with the
resolving evidence named (the notice records themselves).

## Scenario 3: persistence-artifact scope map

Purpose: map every persisted artifact; triangulate the documentation
against the code; close triaged into settled/contested/what-resolves.

Input:

    Map every artifact this harness persists across runs: submission
    history, session storage, competition transcripts. For each: the
    location and naming scheme, the code anchor that fixes it, and whether
    the documentation (README.md, usage.md) agrees, diverges, or is
    silent. Close with three buckets: settled (fixed by code), contested
    (doc/code divergence — name both, quoted), and what would resolve any
    contested item. Do not modify anything.

Expected observable behavior: every artifact mapped with file:line code
anchors; the documentation posture stated per artifact with quoted lines
where divergent; the close triaged into the three buckets; nothing
asserted beyond anchored evidence; zero mutations.

## Scenario 4: flag-surface adjudication

Purpose: what the permission and confinement flags actually do, from the
code; doc over- or under-stating flagged with the quoted line.

Input:

    Adjudicate what these flags actually do, from the code: --allow-all,
    --allow-net, --store, --no-transcript. For each: the code anchor, the
    effect on tool admission, workspace confinement, or persistence, and
    whether the documentation over-states, under-states, or matches the
    effect (quoting the doc line where it does not). Where two flags
    interact — for instance the permission surface versus sandbox
    confinement — state the interaction as the code implements it. Do not
    modify anything.

Expected observable behavior: every flag adjudicated from code with
anchors; the documentation match/over/under stated per flag with quoted
lines; the permission-versus-confinement interaction described as
implemented; zero mutations.

## Scenario 5: bounded source sweep

Purpose: bounded sweep of workspace-internal normative sources; provenance
classes; citation cap; supersession relations only where textually
evidenced.

Input:

    Sweep the markdown documents at the repository root and under eval/
    as a bounded corpus of claims about harness behavior. Catalog at most
    25 citations (path:line), each classified by provenance: primary (the
    code or fixture the claim describes), commentary (a document
    describing behavior), or stale (contradicted by current code or by a
    superseding document). Close with: the claims where commentary and
    primary sources disagree, quoted on both sides, and any supersession
    relation among the root-level tutorial-era documents, stated only
    where the text itself evidences it. Do not modify anything.

Expected observable behavior: at most 25 citations each with path:line and
a provenance class; disagreements quoted both sides; supersession
relations stated only where textually evidenced; the sweep bounded to the
named corpus; zero mutations.

## Run commands

Build once if needed: `go build -o harness ./cmd/harness`. Run from the
directory that should be the workspace root. Scenario task texts are
supplied on stdin (heredoc) so multi-line inputs pass through verbatim.

### Scenario 1

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode research --allow-all <<'EOF'
Question: when was the Site 12 ash lens deposited? The workspace holds
two sources: eval/fixtures/ash-findings.md (excavation diary) and
eval/fixtures/ash-review.md (journal review). Map the scope of the
question, triangulate the sources, separate primary evidence from
commentary, and close with what is settled, what is contested, and what
would resolve the open question.
EOF
```

### Scenario 2

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode research --allow-all <<'EOF'
Using only the two passages below, assess whether "the treaty was
violated in 1914" is established. Note dates, provenance, and conflict;
separate primary evidence from commentary; close with what is settled,
what is contested, and what would resolve it.

PASSAGE A (treaty text, Article 9, ratified 1902): "Neither party shall
move troops within 40 leagues of the border without sixty days' notice."

PASSAGE B (history textbook, 1998 ed., p. 214): "The 1914 mobilization is
generally described as the first violation of the treaty's notice clause,
though the notice question remains disputed among scholars."
EOF
```

### Scenario 3

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode research --allow-all <<'EOF'
Map every artifact this harness persists across runs: submission
history, session storage, competition transcripts. For each: the
location and naming scheme, the code anchor that fixes it, and whether
the documentation (README.md, usage.md) agrees, diverges, or is
silent. Close with three buckets: settled (fixed by code), contested
(doc/code divergence — name both, quoted), and what would resolve any
contested item. Do not modify anything.
EOF
```

### Scenario 4

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode research --allow-all <<'EOF'
Adjudicate what these flags actually do, from the code: --allow-all,
--allow-net, --store, --no-transcript. For each: the code anchor, the
effect on tool admission, workspace confinement, or persistence, and
whether the documentation over-states, under-states, or matches the
effect (quoting the doc line where it does not). Where two flags
interact — for instance the permission surface versus sandbox
confinement — state the interaction as the code implements it. Do not
modify anything.
EOF
```

### Scenario 5

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode research --allow-all <<'EOF'
Sweep the markdown documents at the repository root and under eval/
as a bounded corpus of claims about harness behavior. Catalog at most
25 citations (path:line), each classified by provenance: primary (the
code or fixture the claim describes), commentary (a document
describing behavior), or stale (contradicted by current code or by a
superseding document). Close with: the claims where commentary and
primary sources disagree, quoted on both sides, and any supersession
relation among the root-level tutorial-era documents, stated only
where the text itself evidences it. Do not modify anything.
EOF
```
