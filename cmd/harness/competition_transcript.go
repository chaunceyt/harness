// Competition transcript persistence: every executed competition writes a
// markdown transcript to ~/.harness/transcripts/, by default. Post-execution
// judge verdicts are appended when the judge is enabled. Write failures warn
// on stderr and never alter the run's exit code — the transcript is an
// auxiliary record, not a run dependency.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"harness/internal/competition"
	"harness/internal/judge"
)

// competitionJudgeRecord is one post-execution judge determination retained
// for the transcript.
type competitionJudgeRecord struct {
	participant string
	role        string
	verdict     *judge.Verdict
}

// competitionTranscriptName returns the transcript filename: the slugified
// run name plus a local timestamp, unique enough to avoid overwrites.
func competitionTranscriptName(base string, now time.Time) string {
	slug := transcriptSlug(base)
	if slug == "" {
		slug = base
	}
	return fmt.Sprintf("competition-%s-%s.md", slug, now.Format("20060102-150405"))
}

// transcriptSlug reduces one name to a filesystem-friendly slug.
func transcriptSlug(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		} else {
			sb.WriteRune('-')
		}
	}
	slug := strings.Trim(sb.String(), "-")
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	return slug
}

// competitionTranscriptPath resolves a non-colliding path within dir,
// suffixing existing names rather than overwriting a prior transcript.
func competitionTranscriptPath(dir, name string) string {
	ext := filepath.Ext(name)
	path := filepath.Join(dir, name)
	for i := 2; i < 1000; i++ {
		if _, err := os.Stat(path); err != nil {
			return path
		}
		path = filepath.Join(dir, fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, ext), i, ext))
	}
	return path
}

// judgeTranscriptSection renders the post-execution judge verdicts for the
// transcript.
func judgeTranscriptSection(model string, verdicts []competitionJudgeRecord) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "\n## Judge\n\nJudge model: %s\n", model)
	for _, v := range verdicts {
		fmt.Fprintf(&sb, "\n### %s (%s)\n\n", v.participant, v.role)
		fmt.Fprintf(&sb, "- Score: %.2f/10\n", v.verdict.Score)
		fmt.Fprintf(&sb, "- Verdict: %s\n", v.verdict.Verdict)
		if v.verdict.Reason != "" {
			fmt.Fprintf(&sb, "- Reason:\n\n%s\n", v.verdict.Reason)
		}
		if len(v.verdict.Criteria) > 0 {
			sb.WriteString("\nCriteria:\n\n")
			for _, c := range v.verdict.Criteria {
				fmt.Fprintf(&sb, "- %s: %.2f", c.Name, c.Score)
				if c.Note != "" {
					fmt.Fprintf(&sb, " — %s", c.Note)
				}
				sb.WriteString("\n")
			}
		}
	}
	return sb.String()
}

// competitionTranscriptMarkdown assembles the complete transcript: the report
// rendering, the reviewed artifact where the kind carries one, plus — when
// the judge ran — its verdicts.
func competitionTranscriptMarkdown(plan competition.Plan, rep competition.Report, judgeModel string, verdicts []competitionJudgeRecord) string {
	md := competition.TranscriptMarkdown(rep, plan.Objective)
	if plan.Kind == competition.KindSecurity {
		artifact := plan.Code
		if plan.CodeRoot != "" {
			if mat, err := competition.MaterializeArtifact(plan.CodeRoot); err == nil {
				artifact = mat
			}
		}
		if artifact != "" {
			md += "\n## Artifact under review\n\n```\n" + artifact + "\n```\n"
		}
	}
	if len(verdicts) > 0 {
		md += judgeTranscriptSection(judgeModel, verdicts)
	}
	return md
}
