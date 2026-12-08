package competition

import (
	"context"
	"fmt"
	"strings"
)

// runDebate executes the argumentation arena: fixed alternating turns with
// the proponent (participant[0]) opening each round and the opponent
// (participant[1]) answering, over a fully shared transcript. Turn order is
// enforced by construction; a round in which both participants fault
// aborts the run.
func runDebate(ctx context.Context, rt Runtime, plan Plan, rep *Report, audit func(string, map[string]any)) (string, string) {
	rs := roles(plan.Kind)
	for r := 1; r <= plan.Rounds; r++ {
		if canceled(ctx) {
			return "canceled", ""
		}
		rep.Rounds = r
		faulted := 0
		for p := 0; p < 2; p++ {
			if canceled(ctx) {
				return "canceled", ""
			}
			c := rt.Participants[p]
			user := debateUserMessage(plan, rs, p, rep.Turns)
			var text string
			usage, err := rt.exchange(ctx, c, fmt.Sprintf("debate turn %d (%s)", r, rs[p]), debateSystem(rs[p]), user, nil, &text)
			addUsage(&rep.Usage, usage)
			addUsage(&rep.Participants[p].Usage, usage)
			if err != nil {
				faulted++
				rep.Participants[p].Status = "faulted"
				rep.Turns = append(rep.Turns, Turn{Round: r, Participant: c.ID, Role: rs[p], Text: "(faulted — turn skipped)"})
				audit("competition.fault", map[string]any{
					"round": r, "participant": c.ID, "role": rs[p], "error": err.Error(),
				})
				audit("competition.turn", map[string]any{
					"round": r, "participant": c.ID, "role": rs[p], "fault": true,
				})
				continue
			}
			text = strings.TrimSpace(text)
			if text == "" {
				text = "(empty turn)"
			}
			rep.Participants[p].Status = "ok"
			rep.Participants[p].Contributions = append(rep.Participants[p].Contributions, Contribution{Round: r, Text: text})
			rep.Turns = append(rep.Turns, Turn{Round: r, Participant: c.ID, Role: rs[p], Text: text})
			audit("competition.turn", map[string]any{
				"round": r, "participant": c.ID, "role": rs[p], "excerpt": excerpt(text, 200),
			})
		}
		if faulted == 2 {
			return "aborted", fmt.Sprintf("round %d: both participants faulted", r)
		}
	}
	rep.Detail = "Adjudication: judge scoring of each participant's record; transcript recorded."
	return "completed", rep.Detail
}

// debateSystem returns the role discipline for one debate participant.
func debateSystem(role string) string {
	if role == RoleProponent {
		return debateProponentSystem
	}
	return debateOpponentSystem
}

// debateUserMessage assembles one debate turn's context: the objective, the
// assigned affirmative, and the fully shared transcript so far.
func debateUserMessage(plan Plan, rs []string, p int, turns []Turn) string {
	var sb strings.Builder
	sb.WriteString("Objective:\n\")\"\n")
	sb.WriteString(plan.Objective)
	sb.WriteString("\n\")\"\n\n")
	sb.WriteString("Affirmative (the position the proponent defends):\n\")\"\n")
	sb.WriteString(plan.Affirmative)
	sb.WriteString("\n\")\"\n\n")
	if t := transcriptText(turns); t != "" {
		sb.WriteString("Transcript so far:\n")
		sb.WriteString(t)
		sb.WriteString("\n\n")
	}
	line := "defend the affirmative; if the transcript contains an opponent point, engage it specifically."
	if p == 1 {
		line = "argue against the affirmative; if the transcript contains a proponent point, engage it specifically."
	}
	fmt.Fprintf(&sb, "You are the %s. Take your turn now: %s", rs[p], line)
	return sb.String()
}
