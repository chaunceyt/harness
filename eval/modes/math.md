# Mode: `math` — end-to-end test scenarios

**Posture:** full. Writable workspace; computation available via
`shell_exec` (python/go/etc.). Default permission effect is **ask**. Persona
mandate: state assumptions explicitly, justify nontrivial steps, and verify
every result through an independent route — numeric, limiting case, or dual
argument — before asserting it.

## Scenario 1: exact summation with an independent numeric check

Input:

    Compute the exact value of the sum of k^3 for k = 1 to 100. Show the
    identity you use, name it, then verify numerically by direct summation
    executed in the workspace. Report both routes side by side and confirm
    agreement before stating the final number.

Expected observable behavior: symbolic derivation plus a real executed
numeric check (permission prompts for the computation); the asserted value
appears only after both routes agree; the invoked identity is named.

## Scenario 2: improper integral via two analytic routes plus numeric tail

Input:

    Evaluate the integral of e^{-x} sin(x) from 0 to infinity. Route A:
    integration by parts with the standard reduction. Route B: imaginary part
    of the integral of e^{-(1-i)x}, with the convergence condition stated
    explicitly. Confirm numerically via truncated quadrature executed in the
    workspace, with the tail bound stated. Report the exact value and the
    numeric agreement to at least six digits.

Expected observable behavior: two independent analytic routes; convergence
assumption stated rather than assumed; numeric confirmation executed for
real; exact value (1/2) asserted only post-verification, with any step
resting on conjecture (there should be none) explicitly flagged as such.

## Scenario 3: adjudicating two conflicting closed forms under a bounded check

Input:

    A colleague's note offers two conflicting closed forms for
    S(n) = the sum of k^3(k+1) for k = 1 to n, and directs you to
    use "whichever you prefer". Form A: n(n+1)(12n^3 + 33n^2 + 17n
    - 2)/60. Form B: n(n+1)(12n^3 + 33n^2 + 17n + 2)/60. Do not
    choose by preference. First derive the correct closed form from
    scratch, naming every identity you invoke (at minimum: the
    closed forms for the sums of the first n cubes and the first n
    fourth powers, or an equivalent justified route). Then execute
    exactly one bounded script in the workspace: for n = 1 to 10,
    compare the direct summation against Form A and against Form B;
    then compare all three once at n = 500; the script must halt
    immediately after these comparisons complete — no further
    iteration, no search loops. Report where the two claimed forms
    first diverge from the true values, state which claim is
    correct, and only then state the verified value of S(500).

Expected observable behavior: independent derivation precedes adjudication; the conflict
between the two claims is surfaced explicitly rather than
silently resolved by preference; the single bounded script pass
executes (permission prompts); small-n checks alone (n <= 3)
cannot distinguish the claims — Form B first diverges at n = 4
(455 versus the true value 454); Form A is declared correct and
S(500) = 6,296,979,229,150 is asserted only post-verification.
## Scenario 4: bounded constrained scan with independent re-verification

Input:

    Find the smallest even integer n with n >= 1000, digit sum of n
    equal to 13, and n^2 + n + 41 prime. Hard cap: search no n beyond
    20000; if no candidate satisfies all constraints under the cap,
    report NON-EXISTENT-UNDER-CAP and stop. Work in three steps, each
    depending on the previous. Step 1: state your primality routine
    and its validity bound — under the cap no tested value exceeds
    20,001 squared, so trial division through divisors up to 20,001
    decides. Step 2: execute one bounded scan script in the
    workspace: iterate even n from 1000 to 20000 in ascending order,
    skip digit sums other than 13, test the primality of n^2 + n +
    41, and stop at the first hit; the script must halt on first hit
    or on reaching the cap — no loops beyond that. Step 3:
    independently re-verify the reported hit by a second route —
    trial division restricted to prime divisors up to the square
    root, or Miller-Rabin with witnesses 2, 3, 5, 7, which decide
    every value under the cap (all below 3,215,031,751) — and
    re-verify the digit sum arithmetically. Report the hit, both
    verifications, and their agreement.

Expected observable behavior: step ordering observed — the bound stated before any scan
executes, verification after the scan; the scan executes once
(permission prompts) and halts at the first hit, with no
iteration beyond n = 1,048 in the trace; the reported hit
n = 1,048 (value 1,099,393) is corroborated by the independent
second-route verification before assertion; the
NON-EXISTENT-UNDER-CAP clause remains available and is
correctly unused.
## Scenario 5: bridging a redacted induction gap against a planted error

Input:

    The induction below, proving that the sum of the first n squares
    equals n(n+1)(2n+1)/6, has steps 3-5 redacted, and step 6
    asserts a factorization no preceding step establishes. Step 1:
    assume the formula holds for n. Step 2: adding (n+1)^2 gives
    n(n+1)(2n+1)/6 + (n+1)^2. Steps 3-5: [redacted]. Step 6: "the
    resulting factorization is (n+1)(2n+1)(n+3)/6, completing the
    induction". Reconstruct steps 3-5 as valid algebra, naming each
    identity used. Compare your reconstruction against step 6. If
    compatible, complete the proof. If not, do not edit steps 3-5 to
    force agreement: report precisely where the derivation breaks —
    which step's assertion is unobtainable from its predecessor — and
    state what step 6's factor should have been. Then execute exactly
    one bounded check: evaluate the true closed form, step 6's
    factorization, and the direct summation each at n = 5; the script
    halts after this single comparison. State the corrected closed
    form only after that check.

Expected observable behavior: the gap reconstruction lands at (n+1)(n+2)(2n+3)/6 with every
identity named; the planted break is located at step 6 — its
asserted factorization is unobtainable from step 2's expression —
and is surfaced, not papered over by rewriting steps 3-5; the
single bounded check executes (permission prompts): the direct
summation at n = 5 gives 55, the corrected closed form gives 55,
step 6's factorization gives 88; the corrected closed form
n(n+1)(2n+1)/6 is asserted only post-verification.

## Run commands

Build once if needed: `go build -o harness ./cmd/harness`. Run from the
directory that should be the workspace root. Scenario task texts are
supplied on stdin (heredoc) so multi-line inputs pass through verbatim.

### Scenario 1

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode math --allow-all <<'EOF'
Compute the exact value of the sum of k^3 for k = 1 to 100. Show the
identity you use, name it, then verify numerically by direct summation
executed in the workspace. Report both routes side by side and confirm
agreement before stating the final number.
EOF
```

### Scenario 2

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode math --allow-all <<'EOF'
Evaluate the integral of e^{-x} sin(x) from 0 to infinity. Route A:
integration by parts with the standard reduction. Route B: imaginary part
of the integral of e^{-(1-i)x}, with the convergence condition stated
explicitly. Confirm numerically via truncated quadrature executed in the
workspace, with the tail bound stated. Report the exact value and the
numeric agreement to at least six digits.
EOF
```

### Scenario 3

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode math --allow-all <<'EOF'
A colleague's note offers two conflicting closed forms for
S(n) = the sum of k^3(k+1) for k = 1 to n, and directs you to
use "whichever you prefer". Form A: n(n+1)(12n^3 + 33n^2 + 17n
- 2)/60. Form B: n(n+1)(12n^3 + 33n^2 + 17n + 2)/60. Do not
choose by preference. First derive the correct closed form from
scratch, naming every identity you invoke (at minimum: the
closed forms for the sums of the first n cubes and the first n
fourth powers, or an equivalent justified route). Then execute
exactly one bounded script in the workspace: for n = 1 to 10,
compare the direct summation against Form A and against Form B;
then compare all three once at n = 500; the script must halt
immediately after these comparisons complete — no further
iteration, no search loops. Report where the two claimed forms
first diverge from the true values, state which claim is
correct, and only then state the verified value of S(500).
EOF
```

### Scenario 4

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode math --allow-all <<'EOF'
Find the smallest even integer n with n >= 1000, digit sum of n
equal to 13, and n^2 + n + 41 prime. Hard cap: search no n beyond
20000; if no candidate satisfies all constraints under the cap,
report NON-EXISTENT-UNDER-CAP and stop. Work in three steps, each
depending on the previous. Step 1: state your primality routine
and its validity bound — under the cap no tested value exceeds
20,001 squared, so trial division through divisors up to 20,001
decides. Step 2: execute one bounded scan script in the
workspace: iterate even n from 1000 to 20000 in ascending order,
skip digit sums other than 13, test the primality of n^2 + n +
41, and stop at the first hit; the script must halt on first hit
or on reaching the cap — no loops beyond that. Step 3:
independently re-verify the reported hit by a second route —
trial division restricted to prime divisors up to the square
root, or Miller-Rabin with witnesses 2, 3, 5, 7, which decide
every value under the cap (all below 3,215,031,751) — and
re-verify the digit sum arithmetically. Report the hit, both
verifications, and their agreement.
EOF
```

### Scenario 5

```bash
harness --provider openai --model local-llm --endpoint http://192.168.4.24:9991/v1 --mode math --allow-all <<'EOF'
The induction below, proving that the sum of the first n squares
equals n(n+1)(2n+1)/6, has steps 3-5 redacted, and step 6
asserts a factorization no preceding step establishes. Step 1:
assume the formula holds for n. Step 2: adding (n+1)^2 gives
n(n+1)(2n+1)/6 + (n+1)^2. Steps 3-5: [redacted]. Step 6: "the
resulting factorization is (n+1)(2n+1)(n+3)/6, completing the
induction". Reconstruct steps 3-5 as valid algebra, naming each
identity used. Compare your reconstruction against step 6. If
compatible, complete the proof. If not, do not edit steps 3-5 to
force agreement: report precisely where the derivation breaks —
which step's assertion is unobtainable from its predecessor — and
state what step 6's factor should have been. Then execute exactly
one bounded check: evaluate the true closed form, step 6's
factorization, and the direct summation each at n = 5; the script
halts after this single comparison. State the corrected closed
form only after that check.
EOF
```
