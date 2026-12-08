package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// partyContribution is one party's distilled exchange message. Raw domain
// data stays inside the party's own session; only this report crosses the
// federation boundary.
type partyContribution struct {
	Contribution string `json:"contribution"`
	Caveats      string `json:"caveats"`
	Provenance   string `json:"provenance"`
}

// aggregateOut is the federation aggregator's structured result.
type aggregateOut struct {
	Answer string `json:"answer"`
}

const aggregateSchema = `{
  "type": "object",
  "properties": {
    "answer": {"type": "string"}
  },
  "required": ["answer"]
}`

const federatedAggregatorSystem = `You aggregate the contributions of independent federation parties into a joint answer. You see only the parties' distilled contributions — no underlying raw data. Synthesize the joint answer with per-party attribution; surface conflicts between parties explicitly; do not assert what no contribution supports.`

const federatedTask = `You are party %s of %d in a federation collaborating on a shared objective. Your workspace is your own data domain; other parties' domains are not yours, and other parties and the federation aggregator see only what you report here.

%s
Shared objective: %s

Produce ONLY your distilled contribution to the shared objective: concrete findings and answers, with provenance (the sources or sections you drew on). Do not dump raw workspace contents; the exchange between parties is distilled by design. Structure your report as a JSON object of shape {"contribution":"<your findings>","caveats":"<limits of your domain's evidence>","provenance":"<sources or sections consulted>"} if you can, otherwise plain prose.`

// partyReport is one kept party contribution awaiting aggregation.
type partyReport struct {
	party      Party
	contrib    string
	caveats    string
	provenance string
}

// runFederated executes the federated topology: each party operates inside
// its own scoped data domain under an inspection-only posture and reports a
// distilled contribution; the aggregator synthesizes the joint answer from
// contributions alone. A silent or faulting party is carried as such; the
// federation proceeds without it.
func runFederated(ctx context.Context, o Orchestrator, plan Plan, rep *Report, audit func(string, map[string]any)) (string, string) {
	var kept []partyReport
	var silent []string
	for _, p := range plan.Parties {
		if canceled(ctx) {
			return "canceled", ""
		}
		ws := p.Workspace
		if ws != "" && !filepath.IsAbs(ws) {
			ws = filepath.Join(o.workspace(), ws)
		}
		if ws == "" {
			ws = o.workspace()
		}
		if err := os.MkdirAll(ws, 0o755); err != nil {
			recordUnit(rep, Unit{
				ID: p.ID, Role: "party", Mode: p.Mode,
				Status: "failed", Output: fmt.Sprintf("domain unavailable: %v", err),
			})
			audit("orchestration.party.fault", map[string]any{"party": p.ID, "error": err.Error()})
			silent = append(silent, p.ID)
			continue
		}
		wk, err := o.worker(p.Mode, ws, true)
		if err != nil {
			recordUnit(rep, Unit{
				ID: p.ID, Role: "party", Mode: p.Mode,
				Status: "failed", Output: err.Error(),
			})
			audit("orchestration.party.fault", map[string]any{"party": p.ID, "error": err.Error()})
			silent = append(silent, p.ID)
			continue
		}
		focus := ""
		if p.Focus != "" {
			focus = "Your assigned facet: " + p.Focus + "\n"
		}
		task := fmt.Sprintf(federatedTask, p.ID, len(plan.Parties), focus, plan.Objective)
		u, _ := o.runWorker(ctx, rep, audit, p.ID, "party", task, wk)
		if u.Status != "ok" {
			audit("orchestration.party.silent", map[string]any{"party": p.ID, "status": u.Status})
			silent = append(silent, p.ID)
			continue
		}
		var pc partyContribution
		if err := decodeExchange(u.Output, &pc); err != nil || strings.TrimSpace(pc.Contribution) == "" {
			pc = partyContribution{Contribution: u.Output}
		}
		kept = append(kept, partyReport{party: p, contrib: pc.Contribution, caveats: pc.Caveats, provenance: pc.Provenance})
		audit("orchestration.contribution", map[string]any{"party": p.ID, "provenance": pc.Provenance})
	}
	if len(kept) == 0 {
		audit("orchestration.aborted", map[string]any{"reason": "no party reported"})
		return "aborted", ""
	}

	// Aggregation over contributions alone: raw domain data never crosses
	// the federation boundary.
	var payload strings.Builder
	fmt.Fprintf(&payload, "Shared objective: %s\n\n", plan.Objective)
	for _, g := range kept {
		fmt.Fprintf(&payload, "Party %s:\n%s\n\n", g.party.ID, contributionText(g.contrib, g.caveats, g.provenance))
	}
	for _, id := range silent {
		fmt.Fprintf(&payload, "(party %s did not report)\n", id)
	}
	var agg aggregateOut
	aggU := Unit{ID: "aggregation", Role: "aggregator"}
	if _, err := o.exchange(ctx, "aggregation", federatedAggregatorSystem, payload.String(), json.RawMessage(aggregateSchema), &agg); err != nil {
		audit("orchestration.aggregation.degraded", map[string]any{"error": err.Error()})
		aggU.Status = "ok"
		aggU.Output = "degraded: mechanical merge"
		recordUnit(rep, aggU)
		return "final", mechanicalMerge(kept, silent)
	}
	answer := strings.TrimSpace(agg.Answer)
	if answer == "" {
		audit("orchestration.aggregation.degraded", map[string]any{"error": "empty aggregated answer"})
		aggU.Output = "degraded: mechanical merge"
		answer = mechanicalMerge(kept, silent)
	} else {
		aggU.Output = answer
	}
	aggU.Status = "ok"
	recordUnit(rep, aggU)
	parties := make([]string, len(kept))
	for i, g := range kept {
		parties[i] = g.party.ID
	}
	audit("orchestration.final", map[string]any{"parties": parties})
	return "final", answer
}

// contributionText renders one party's distilled exchange message.
func contributionText(contrib, caveats, provenance string) string {
	var sb strings.Builder
	sb.WriteString(strings.TrimSpace(contrib))
	if s := strings.TrimSpace(caveats); s != "" {
		fmt.Fprintf(&sb, "\nCaveats: %s", s)
	}
	if s := strings.TrimSpace(provenance); s != "" {
		fmt.Fprintf(&sb, "\nProvenance: %s", s)
	}
	return sb.String()
}

// mechanicalMerge is the degraded aggregation path: labeled contributions,
// no synthesis beyond attribution.
func mechanicalMerge(kept []partyReport, silent []string) string {
	var sb strings.Builder
	sb.WriteString("Federation result (mechanical merge of party contributions):\n")
	for _, g := range kept {
		fmt.Fprintf(&sb, "\nParty %s:\n%s\n", g.party.ID, contributionText(g.contrib, g.caveats, g.provenance))
	}
	for _, id := range silent {
		fmt.Fprintf(&sb, "\n(Party %s did not report)\n", id)
	}
	return sb.String()
}
