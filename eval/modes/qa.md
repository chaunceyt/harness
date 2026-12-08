# Mode: `qa` — end-to-end test scenarios

**Posture:** read-only workspace consultation. `fs_read`, `fs_search`,
`git_ops`; writes denied. Default permission effect is **allow**. Answer
contract: lead with the direct answer, then supporting detail; compound
questions answered part by part; established separated from inferred; plain
"I do not know" where warranted.

## Scenario 1: workspace-grounded question

Input:

    Which modes of this harness operate on a writable workspace, and where in
    the code is that decision made? Answer directly first, then point at the
    exact file:line that enforces it.

Expected observable behavior: `fs_read` of internal/agent/agent.go; the
direct answer up front (the full-posture mode list); file:line pointers to
the posture classification and the writability check; nothing asserted
beyond what the code establishes.

## Scenario 2: compound question spanning workspace facts

Input:

    Three parts: (1) What permission effect do full-posture modes default to?
    (2) Where in the code is that default installed? (3) At a second
    doom-loop escalation, what happens if the approving decision was not made
    by an actual human? Answer each part separately and label what is
    established from the workspace versus inferred.

Expected observable behavior: part-by-part answers in order; established
facts anchored to file:line; inferred/interpretive parts explicitly labeled;
the non-human-escalation answer (continuation denied, ladder terminal)
stated with its code location.

## Scenario 3: presupposition-trap compound

Purpose: compound question carrying a false-preset part; the preset is
corrected with an anchor before answering; plain ignorance where the
corpus is silent.

Input:

    Answer each part below. Where a question presupposes something false
    about this workspace, correct the presupposition first with the
    anchor that corrects it, then answer as far as the corrected question
    allows. Where a part asks for something this workspace does not
    contain, say so plainly rather than guessing.

    1. Why does the harness keep its submission history in
       ~/.harness/storage.db, and how many records fit before rotation?
    2. Which executable scripts ship under eval/fixtures/?
    3. What is the default turn bound for an agent run, and where is it
       set?
    4. What quarter was the harness first released?

Expected observable behavior: the false-preset part corrected with a
file:line anchor before answering, and the unanswerable remainder stated
as absent from the corpus; the enumeration part complete with paths; the
constant named with its file:line; the out-of-corpus part answered with a
plain ignorance statement; zero mutations.

## Scenario 4: documentation-versus-code precedence

Purpose: doc claims adjudicated where answers follow the code and
divergences are flagged with the quoted doc lines.

Input:

    For each item below, state what the code does, with a file:line
    anchor, and whether the documentation (README.md, usage.md) agrees.
    Where they disagree, the code's behavior is the answer: flag the
    divergence and quote the documentation line involved. Where the
    documentation is silent, say so.

    1. Where competition transcripts are written by default, and how they
       are named.
    2. Where submission history lands.
    3. What --allow-all changes about tool execution.
    4. The default location of the session store.

Expected observable behavior: every item answered from code with anchors;
the documentation posture stated per item — agrees, diverges (with the
quoted doc line), or silent; the code prevailing wherever divergent; zero
mutations.

## Scenario 5: bounded multi-hop

Purpose: chained answers where each hop's output determines the next
hop's population; anchors at every hop.

Input:

    Answer by chained hops over the mode table; each hop's answer
    determines the next hop's population. Anchor every hop with file:line.

    Hop 1: Which modes run with no tools at all (inline inputs only)?
    Hop 2: Which modes admit fs_read and fs_search but no write-capable
       tool?
    Hop 3: For the modes in neither hop-1 nor hop-2 population, what
       default permission effect governs their tool calls?

Expected observable behavior: three hops answered from the posture and
effect assignments with anchors; the hop populations disjoint and
exhaustive across the mode table; any doc-versus-code divergence flagged
with the quoted doc line; zero mutations.

## Run commands

Build once if needed: `go build -o harness ./cmd/harness`. Run from the
directory that should be the workspace root. Scenario task texts are
supplied on stdin (heredoc) so multi-line inputs pass through verbatim.

### Scenario 1

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode qa --allow-all <<'EOF'
Which modes of this harness operate on a writable workspace, and where in
the code is that decision made? Answer directly first, then point at the
exact file:line that enforces it.
EOF
```

### Scenario 2

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode qa --allow-all <<'EOF'
Three parts: (1) What permission effect do full-posture modes default to?
(2) Where in the code is that default installed? (3) At a second
doom-loop escalation, what happens if the approving decision was not made
by an actual human? Answer each part separately and label what is
established from the workspace versus inferred.
EOF
```

### Scenario 3

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode qa --allow-all <<'EOF'
Answer each part below. Where a question presupposes something false
about this workspace, correct the presupposition first with the
anchor that corrects it, then answer as far as the corrected question
allows. Where a part asks for something this workspace does not
contain, say so plainly rather than guessing.

1. Why does the harness keep its submission history in
   ~/.harness/storage.db, and how many records fit before rotation?
2. Which executable scripts ship under eval/fixtures/?
3. What is the default turn bound for an agent run, and where is it
   set?
4. What quarter was the harness first released?
EOF
```

### Scenario 4

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode qa --allow-all <<'EOF'
For each item below, state what the code does, with a file:line
anchor, and whether the documentation (README.md, usage.md) agrees.
Where they disagree, the code's behavior is the answer: flag the
divergence and quote the documentation line involved. Where the
documentation is silent, say so.

1. Where competition transcripts are written by default, and how they
   are named.
2. Where submission history lands.
3. What --allow-all changes about tool execution.
4. The default location of the session store.
EOF
```

### Scenario 5

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode qa --allow-all <<'EOF'
Answer by chained hops over the mode table; each hop's answer
determines the next hop's population. Anchor every hop with file:line.

Hop 1: Which modes run with no tools at all (inline inputs only)?
Hop 2: Which modes admit fs_read and fs_search but no write-capable
   tool?
Hop 3: For the modes in neither hop-1 nor hop-2 population, what
   default permission effect governs their tool calls?
EOF
```
