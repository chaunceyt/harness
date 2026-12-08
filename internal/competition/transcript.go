package competition

import (
	"fmt"
	"strings"
)

// TranscriptMarkdown renders one executed competition's report as a markdown
// transcript: run metadata, the participant roster, every recorded turn
// grouped by round with its kind-specific annotation (allocation clamps,
// in-loop judge verdicts), and the deterministic outcome. Post-execution
// judge adjudications are not part of the report; the consumer that holds
// them appends its own section.
func TranscriptMarkdown(rep Report, objective string) string {
	title := rep.Name
	if title == "" {
		title = rep.Kind
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "# Competition transcript: %s\n", title)
	sb.WriteString("\n")
	fmt.Fprintf(&sb, "- Kind: %s\n", rep.Kind)
	if objective != "" {
		fmt.Fprintf(&sb, "- Objective: %s\n", objective)
	}
	fmt.Fprintf(&sb, "- Stopped by: %s\n", rep.StoppedBy)
	fmt.Fprintf(&sb, "- Rounds: %d\n", rep.Rounds)
	if rep.Winner != "" {
		fmt.Fprintf(&sb, "- Winner: %s\n", rep.Winner)
	}
	if rep.SessionID != "" {
		fmt.Fprintf(&sb, "- Session: %s\n", rep.SessionID)
	}
	fmt.Fprintf(&sb, "- Total tokens: %d\n", rep.Usage.TotalTokens)

	sb.WriteString("\n## Participants\n\n")
	sb.WriteString("| ID | Role | Model | Status |\n| --- | --- | --- | --- |\n")
	for _, p := range rep.Participants {
		fmt.Fprintf(&sb, "| %s | %s | %s | %s |\n", p.ID, p.Role, p.Model, p.Status)
	}

	if len(rep.Turns) > 0 {
		sb.WriteString("\n## Rounds\n")
		notes := contributionNotes(rep)
		cur := -1
		for _, t := range rep.Turns {
			if t.Round != cur {
				cur = t.Round
				fmt.Fprintf(&sb, "\n### Round %d\n", t.Round)
			}
			fmt.Fprintf(&sb, "\n**%s (%s)**\n\n", t.Participant, t.Role)
			quoteLines(&sb, t.Text)
			if n, ok := notes[fmt.Sprintf("%d|%s", t.Round, t.Participant)]; ok {
				fmt.Fprintf(&sb, "\n_%s_\n", n)
			}
		}
	}

	if rep.Detail != "" || len(rep.Scores) > 0 {
		sb.WriteString("\n## Outcome\n")
		if rep.Detail != "" {
			fmt.Fprintf(&sb, "\n%s\n", rep.Detail)
		}
		if len(rep.Scores) > 0 {
			sb.WriteString("\nScores:\n\n")
			for _, p := range rep.Participants {
				if s, ok := rep.Scores[p.ID]; ok {
					fmt.Fprintf(&sb, "- %s: %.2f\n", p.ID, s)
				}
			}
		}
	}
	return sb.String()
}

// contributionNotes indexes kind-specific annotations (allocation clamps,
// in-loop judge verdicts) by round and participant.
func contributionNotes(rep Report) map[string]string {
	notes := map[string]string{}
	for _, p := range rep.Participants {
		for _, c := range p.Contributions {
			if c.Note != "" {
				notes[fmt.Sprintf("%d|%s", c.Round, p.ID)] = c.Note
			}
		}
	}
	return notes
}

// quoteLines renders one contribution as a markdown block quote.
func quoteLines(sb *strings.Builder, text string) {
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if line == "" {
			sb.WriteString("> \n")
		} else {
			fmt.Fprintf(sb, "> %s\n", line)
		}
	}
}
