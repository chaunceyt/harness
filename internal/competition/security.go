package competition

import (
	"context"
	"fmt"
	"strings"

	"harness/internal/llm"
	"harness/internal/tools"
)

// runSecurity executes the independent-review arena: each participant
// separately reviews the same code artifact once and reports the most
// critical security issue. Hidden state is structural: a reviewer's context
// carries the objective and the artifact only — never the other participant's
// report — so the reviews are independent by construction. A run in which
// both participants fault aborts.
func runSecurity(ctx context.Context, rt Runtime, plan Plan, rep *Report, audit func(string, map[string]any)) (string, string) {
	rs := roles(plan.Kind)
	rep.Rounds = 1

	// External artifacts confer read-only fs inspection confined to the
	// artifact root; inline artifacts keep the single-shot prose exchange.
	var (
		reg   *tools.Registry
		env   tools.Env
		specs []llm.ToolSpec
	)
	if plan.CodeRoot != "" {
		env = reviewToolsEnv(plan.CodeRoot)
		var err error
		reg, err = tools.New(env, "fs_read", "fs_search")
		if err != nil {
			// Unreachable for a validated root; degrade, do not crash.
			for p := 0; p < 2; p++ {
				rep.Participants[p].Status = "faulted"
				rep.Turns = append(rep.Turns, Turn{Round: 1, Participant: rt.Participants[p].ID, Role: rs[p], Text: "(faulted — review skipped)"})
				audit("competition.fault", map[string]any{
					"round": 1, "participant": rt.Participants[p].ID, "role": rs[p], "error": err.Error(),
				})
			}
			return "aborted", fmt.Sprintf("review tools unavailable: %v", err)
		}
		specs = reviewToolSpecs(reg)
	}

	faulted := 0
	for p := 0; p < 2; p++ {
		if canceled(ctx) {
			return "canceled", ""
		}
		c := rt.Participants[p]
		var (
			text  string
			usage *llm.Usage
			err   error
		)
		if reg != nil {
			usage, text, err = rt.reviewWithTools(ctx, c, fmt.Sprintf("security review (%s)", rs[p]), securityUserMessage(plan), specs, reg, env)
		} else {
			usage, err = rt.exchange(ctx, c, fmt.Sprintf("security review (%s)", rs[p]), securityReviewerSystem, securityUserMessage(plan), nil, &text)
		}
		addUsage(&rep.Usage, usage)
		addUsage(&rep.Participants[p].Usage, usage)
		if err != nil {
			if canceledContext(err) {
				return "canceled", ""
			}
			faulted++
			rep.Participants[p].Status = "faulted"
			rep.Turns = append(rep.Turns, Turn{Round: 1, Participant: c.ID, Role: rs[p], Text: "(faulted — review skipped)"})
			audit("competition.fault", map[string]any{
				"round": 1, "participant": c.ID, "role": rs[p], "error": err.Error(),
			})
			audit("competition.turn", map[string]any{
				"round": 1, "participant": c.ID, "role": rs[p], "fault": true,
			})
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" {
			text = "(empty report)"
		}
		rep.Participants[p].Status = "ok"
		rep.Participants[p].Contributions = append(rep.Participants[p].Contributions, Contribution{Round: 1, Text: text})
		rep.Turns = append(rep.Turns, Turn{Round: 1, Participant: c.ID, Role: rs[p], Text: text})
		audit("competition.turn", map[string]any{
			"round": 1, "participant": c.ID, "role": rs[p], "excerpt": excerpt(text, 200),
		})
	}
	if faulted == 2 {
		return "aborted", "both reviewers faulted"
	}
	rep.Detail = "Adjudication: judge verification of each report against the code artifact; transcript recorded."
	return "completed", rep.Detail
}

const securityReviewerSystem = `You are one of two independent security reviewers in a structured competition between language models. You are shown a code artifact. Review it thoroughly for security issues, then report the single most critical one: its exact location, how it is exploitable — the tainted input reaching the sink and what an attacker gains — and the minimal fix. Every claim must be grounded in code present in the artifact: do not report speculative or hypothetical issues, and do not pad the report with lesser findings or generalities. If the artifact carries no exploitable issue, say so plainly. You do not see the other reviewer's report. Respond in plain prose. One report only.`

// securityUserMessage assembles one reviewer's context: the objective and the
// code artifact. The other participant's report is never included.
func securityUserMessage(plan Plan) string {
	var sb strings.Builder
	sb.WriteString("Objective:\n\")\"\n")
	sb.WriteString(plan.Objective)
	sb.WriteString("\n\")\"\n\n")
	sb.WriteString("Code artifact under review:\n\")\"\n")
	sb.WriteString(plan.Code)
	sb.WriteString("\n\")\"\n\n")
	if plan.CodeRoot != "" {
		fmt.Fprintf(&sb, "The artifact's source tree is not reproduced above. It is the root of your tool workspace: %s. Inspect it with the inspection tools before reporting.\n\n", plan.CodeRoot)
	}
	sb.WriteString("You are the reviewer. Complete your review now: report the single most critical security issue.")
	return sb.String()
}
