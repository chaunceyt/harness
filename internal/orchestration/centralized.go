package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"harness/internal/agent"
)

// centralDelegation is one task assignment issued by the orchestrator.
type centralDelegation struct {
	Worker string `json:"worker"`
	Task   string `json:"task"`
}

// centralPlan is one orchestrator decision: task assignments to execute, or
// (with empty delegations) the final decision.
type centralPlan struct {
	Delegations []centralDelegation `json:"delegations"`
	Final       string              `json:"final"`
}

const centralSchema = `{
  "type": "object",
  "properties": {
    "delegations": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "worker": {"type": "string"},
          "task": {"type": "string"}
        },
        "required": ["worker", "task"]
      }
    },
    "final": {"type": "string"}
  },
  "required": ["delegations", "final"]
}`

const centralSystem = `You are the central orchestrator of a multi-agent system. You are the single directing authority: you assign tasks to specialist workers and you make the final decision. No other agent concludes the task; consistency and control sit with you.

Shared objective: %s

Workers available to you:
%s

Respond with a single JSON object of shape {"delegations":[{"worker":"<id>","task":"<specific task>"}],"final":"<your decision>"}.
- While work remains: fill "delegations" with task assignments and leave "final" empty. Worker outcomes are reported back to you; assign follow-ups as needed.
- When the objective is met, or no further delegation can advance it: leave "delegations" empty and place your final decision in "final".
Your instruments are delegation and synthesis; do not attempt the work yourself.`

// runCentralized executes the centralized topology: an orchestrator exchange
// loop delegating to workers until it renders a final decision or the
// planning budget exhausts. Worker faults and refusals are reported back to
// the orchestrator, which adapts.
func runCentralized(ctx context.Context, o Orchestrator, plan Plan, rep *Report, audit func(string, map[string]any)) (string, string) {
	roster := make(map[string]*agent.Agent, len(plan.Workers))
	var rosterLines []string
	for _, wk := range plan.Workers {
		w, err := o.worker(wk.Mode, "", false)
		if err != nil {
			audit("orchestration.aborted", map[string]any{"reason": err.Error()})
			return "aborted", "" // unreachable: validated
		}
		roster[wk.ID] = w
		line := fmt.Sprintf("- %s (%s)", wk.ID, wk.Mode)
		if wk.Task != "" {
			line += fmt.Sprintf(": %s", wk.Task)
		}
		rosterLines = append(rosterLines, line)
	}
	maxRounds := plan.MaxRounds
	if maxRounds <= 0 {
		maxRounds = defaultCentralRounds
	}
	schema := json.RawMessage(centralSchema)
	system := fmt.Sprintf(centralSystem, plan.Objective, strings.Join(rosterLines, "\n"))

	var situation strings.Builder
	fmt.Fprintf(&situation, "Objective: %s\n", plan.Objective)

	for round := 1; round <= maxRounds; round++ {
		if canceled(ctx) {
			return "canceled", ""
		}
		var cp centralPlan
		if _, err := o.exchange(ctx, fmt.Sprintf("orchestrator round %d", round), system, situation.String(), schema, &cp); err != nil {
			audit("orchestration.aborted", map[string]any{"reason": "orchestrator exchange failed", "error": err.Error(), "round": round})
			return "aborted", ""
		}
		rep.Rounds = round
		if len(cp.Delegations) == 0 {
			answer := strings.TrimSpace(cp.Final)
			if answer == "" {
				// Neither work nor decision: correct once within budget.
				situation.WriteString("You returned neither task assignments nor a final decision. Provide task assignments, or a final decision.\n")
				continue
			}
			audit("orchestration.final", map[string]any{"round": round})
			return "final", answer
		}
		workerIDs := make([]string, len(cp.Delegations))
		for i, d := range cp.Delegations {
			workerIDs[i] = d.Worker
		}
		audit("orchestration.delegation", map[string]any{"round": round, "workers": workerIDs})
		var obs strings.Builder
		for i, d := range cp.Delegations {
			if canceled(ctx) {
				return "canceled", ""
			}
			unitID := fmt.Sprintf("%s/round%d/%d", d.Worker, round, i+1)
			var out string
			switch {
			case !isWorker(roster, d.Worker):
				out = fmt.Sprintf("[unknown worker %q] delegation refused", d.Worker)
				audit("orchestration.delegation.refused", map[string]any{"round": round, "worker": d.Worker, "reason": "unknown worker"})
			case d.Task == "":
				out = fmt.Sprintf("[worker %s] delegation with an empty task refused", d.Worker)
				audit("orchestration.delegation.refused", map[string]any{"round": round, "worker": d.Worker, "reason": "empty task"})
			default:
				_, out = o.runWorker(ctx, rep, audit, unitID, d.Worker, d.Task, roster[d.Worker])
			}
			fmt.Fprintf(&obs, "Delegation %d (%s):\n%s\n\n", i+1, d.Worker, out)
		}
		fmt.Fprintf(&situation, "Round %d delegation outcomes:\n%s\n", round, obs.String())
	}
	audit("orchestration.aborted", map[string]any{"reason": "planning budget exhausted"})
	return "aborted", ""
}

func isWorker(roster map[string]*agent.Agent, id string) bool {
	_, ok := roster[id]
	return ok
}
