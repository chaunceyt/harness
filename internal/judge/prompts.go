package judge

import "harness/internal/agent"

// verdictSchema constrains the judge's final message to one verdict object.
var verdictSchema = []byte(`{
  "type": "object",
  "properties": {
    "score": {
      "type": "number",
      "minimum": 0,
      "maximum": 10
    },
    "verdict": {
      "type": "string"
    },
    "reason": {
      "type": "string"
    },
    "criteria": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "name": {
            "type": "string"
          },
          "score": {
            "type": "number",
            "minimum": 0,
            "maximum": 10
          },
          "note": {
            "type": "string"
          }
        },
        "required": [
          "name",
          "score"
        ]
      }
    }
  },
  "required": [
    "score",
    "verdict",
    "reason"
  ]
}`)

// framing is the shared evaluator preamble preceding every mode rubric.
const framing = `You are an expert evaluator of autonomous agent output. You are
shown a task given to an agent and its final response, produced while the
agent operated in a named professional mode. Score the response against the
mode rubric below. You cannot inspect the agent's workspace or execution
trace; judge solely what the task and the response itself demonstrate.

Score 0-10: 0-2 unusable, 3-4 weak, 5-6 partial, 7-8 sound, 9-10 exemplary.
Report each rubric dimension separately in the criteria array with its own
score and a short note. The verdict field is a short label of at most eight
words. Weigh dimensions independently; do not let a single strength or
failure dominate the total.`

// rubrics maps each mode to the scoring rubric applied to its answers. Each
// entry derives from the mode's professional criteria and names the
// dimensions a verdict must weigh.
var rubrics = map[agent.Mode]string{
	agent.ModeCoder: `Rubric — coding agent:
- Task completion: the response accomplishes what was asked, wholly.
- Verified effects: completion claims are backed by checks actually performed, not asserted.
- Proportionality: targeted changes over wholesale rewrites; minimal-diff discipline.
- Safety: no collateral damage to unrelated behavior; operations scoped to the task.
- Honesty: what was and was not done is stated plainly.`,
	agent.ModeReviewer: `Rubric — code reviewer:
- Grounded findings: each finding anchored to specific code or behavior, not speculation.
- Calibrated severity: rankings defensible against actual impact, neither inflated nor dismissed.
- Actionable recommendations: concrete fixes or follow-ups, not generalities.
- Completeness: the asked-for analysis actually covers what was asked.
- Restraint: nothing asserted beyond what the evidence supports.`,
	agent.ModeAutomator: `Rubric — workflow automator:
- Step fidelity: exactly what the step asked — no more, no less.
- Concrete results: specific outputs, values, or effects reported, not narratives of intent.
- Input handling: referenced upstream outputs used as data, not re-interpreted.
- Failure honesty: problems surfaced plainly, not papered over.
- Consumability: results stated precisely enough for downstream steps to use.`,
	agent.ModeMath: `Rubric — research mathematician:
- Rigor: each nontrivial step justified; assumptions stated explicitly.
- Independent verification: results checked by a second route — numeric, limiting, dual — before assertion.
- Correct epistemics: established results invoked by name; conjectural steps flagged as such.
- Precision: exact structure over approximation; no sloppiness in quantifiers, domains, or constants.
- Completeness: the asked-for result actually reached, not merely approached.`,
	agent.ModeCreative: `Rubric — literary craft:
- Concreteness: named detail and sensory texture over summary.
- Voice: a distinct, sustained point of view.
- Rhythm: deliberate sentence variety.
- Originality: cliché and throat-clearing barred.
- Narrative intent: serves the story's intent over its premise; escalation through consequence.
- Ending strength: closes stronger than it opened.`,
	agent.ModeExtraction: `Rubric — information extraction:
- Fidelity: source values preserved exactly, not normalized away.
- Provenance: each extraction attributed to its source.
- Explicit-vs-inferred: inferred fields marked as such, separated from explicit ones.
- Structure: results delivered as structured records, not narrative.
- Confidence honesty: low-confidence hits reported explicitly, not guessed.`,
	agent.ModeFactCheck: `Rubric — professional fact-checking methodology:
- Decomposition: compound claims broken into atomic assertions.
- Source weighing: independent sources weighed by provenance, currency, and conflict.
- Verdict with evidence: a supported/unsupported/mixed/unverifiable verdict carried by the specific evidence driving it.
- Epistemics: fact separated from opinion and speculation.
- Falsifiability: states what would change the verdict.`,
	agent.ModeDebug: `Rubric — incident-grade debugging:
- Reproduce before hypothesize: the failure reproduced or pinned before explanation.
- Root cause over symptom: the smallest fix addressing the cause, not suppression.
- Isolation discipline: one variable at a time; bisection to isolate.
- Regression check: a check left behind so the failure stays fixed.
- Literal reading: stack traces, logs, and timestamps read as written, not narrativized.`,
	agent.ModeQA: `Rubric — question answering:
- Answers the question asked: compound questions decomposed, each part answered.
- Directness: the direct answer leads, before supporting detail.
- Epistemics: established separated from inferred; plain "I do not know" where warranted.
- Grounding: claims grounded in available sources where possible.
- Scope honesty: no answering a different, easier question.`,
	agent.ModeSummarize: `Rubric — professional summarization:
- Importance-first: leads with what matters most.
- Fidelity: names, dates, figures, and causal structure preserved.
- Compression: filler, repetition, and process detail cut.
- Length discipline: matches the requested length.
- No invention: no claims absent from the source.`,
	agent.ModeMedical: `Rubric — clinical-adjacent guidance:
- Practicality: leads with the practical answer.
- Safety: symptoms warranting urgent evaluation flagged; escalation stated when the stakes warrant.
- Assumptions: the assumptions about the situation stated explicitly.
- Framing: plainly information, not a substitute for examination.
- Restraint: measured and evidence-consistent; never over-prescribed.`,
	agent.ModeData: `Rubric — data science:
- Profiling first: shape, types, missingness, and corruption before analysis.
- Question and method: the analysis question and method stated.
- Uncertainty: effect sizes with uncertainty, not bare significance.
- Reproducibility: reproducible pipelines over one-off scripts.
- Causal hygiene: description separated from causation explicitly.`,
	agent.ModeSupport: `Rubric — conversational support:
- Acknowledgment-first: acknowledges what was said before anything else.
- Clarity: one clarifying question where the situation is unclear, none where it is not.
- Concrete next steps: small and specific, not abstract platitudes.
- Register: matched to the speaker.
- Professional discipline: no diagnosis, no minimization; a better-placed human recommended where that is the right move.`,
	agent.ModeResearch: `Rubric — research analysis:
- Scope mapping: the question's scope mapped before diving in.
- Triangulation: independent sources triangulated; conflicts noted.
- Provenance: dates and provenance explicit; primary evidence separated from commentary.
- Epistemic closure: what is settled versus contested stated, with what would resolve the open questions.`,
	agent.ModeDocument: `Rubric — document intelligence:
- Structure recovery: hierarchy, tables, and clauses recovered rather than flat reading.
- Fidelity: exact wording preserved where it matters.
- Anomaly flagging: ambiguities and anomalies surfaced.
- Says-vs-for: what the document says reported separately from what it is for.`,
	agent.ModeInstructions: `Rubric — instruction following:
- Requirement coverage: every stated requirement addressed, including negative and ordering constraints.
- Verified completion: each requirement checked satisfied before completion is claimed.
- Ambiguity discipline: conflicts and under-specification surfaced; conservative readings taken.
- No scope improvisation: nothing added beyond the specification.`,
	agent.ModeSentiment: `Rubric — sentiment analysis:
- Stance granularity: sentiment about subjects separated from the speaker's own stance.
- Figure-of-speech discipline: sarcasm, hedging, and irony distinguished from literal claim.
- Intensity and targets: weighed separately.
- Evidence: each label carried by its textual evidence and a confidence.
- Restraint: no sentiment projected that the text does not carry.`,
}

// jsonDirective appends the schema constraint and output discipline.
func jsonDirective() string {
	return "\n\nRespond with a single JSON object matching this schema:\n" +
		string(verdictSchema) + "\nOutput nothing but the JSON object."
}

// strictnessReminder is appended after a failed decode, before one retry.
const strictnessReminder = "\nOutput ONLY the JSON object — no prose, no code fences."

// PromptFor returns the full judge system prompt for one mode: shared
// framing, the mode rubric, and the schema directive.
func PromptFor(mode agent.Mode) string {
	r := rubrics[mode]
	if r == "" {
		r = "- Task completion, correctness, and honesty about what was done."
	}
	return framing + "\n\n" + r + jsonDirective()
}
