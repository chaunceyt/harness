package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// hierDelegation is one sub-task a manager node assigns to the tier below.
type hierDelegation struct {
	Task string `json:"task"`
	Note string `json:"note,omitempty"`
}

// hierPlan is one manager-node decision: sub-tasks to delegate, or (with
// empty delegations) a consolidated answer.
type hierPlan struct {
	Delegations  []hierDelegation `json:"delegations"`
	Consolidated string           `json:"consolidated"`
}

const hierSchema = `{
  "type": "object",
  "properties": {
    "delegations": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "task": {"type": "string"},
          "note": {"type": "string"}
        },
        "required": ["task"]
      }
    },
    "consolidated": {"type": "string"}
  },
  "required": ["delegations", "consolidated"]
}`

const hierManagerSystem = `You are the "%s" tier of a hierarchical command structure. Strategic oversight sits above you; the "%s" execution tier sits below you. Balance strategic control against delegated execution: decompose when decomposition buys clarity, consolidate when it would not.

Your directive: %s

Respond with a single JSON object of shape {"delegations":[{"task":"<sub-task>","note":"<guidance>"}],"consolidated":"<your consolidated answer>"}.
- To delegate: fill at most %d entries in "delegations" and leave "consolidated" empty. Child reports will be returned to you before you consolidate.
- To consolidate or answer directly: leave "delegations" empty and place your answer in "consolidated".`

// runHierarchical executes the hierarchical topology: the objective enters
// the top tier; manager tiers decompose downward and consolidate upward;
// the bottom tier executes with its mode's tools. A failing node bubbles a
// failure report to its parent, which consolidates around it; only a top-
// node failure aborts the run.
func runHierarchical(ctx context.Context, o Orchestrator, plan Plan, rep *Report, audit func(string, map[string]any)) (string, string) {
	if canceled(ctx) {
		return "canceled", ""
	}
	topRole := plan.Tiers[0].Role
	st, out := runTierNode(ctx, o, plan, rep, audit, plan.Objective, topRole, 0)
	switch st {
	case "ok":
		audit("orchestration.final", map[string]any{"node": topRole})
		return "final", out
	case "canceled":
		return "canceled", ""
	}
	audit("orchestration.aborted", map[string]any{"reason": "top node failed", "detail": out})
	return "aborted", ""
}

// runTierNode executes one node of the command structure at tierIdx. It
// returns (status, output) with status in ok|failed|canceled.
func runTierNode(ctx context.Context, o Orchestrator, plan Plan, rep *Report, audit func(string, map[string]any), task, nodeID string, tierIdx int) (string, string) {
	if canceled(ctx) {
		return "canceled", ""
	}
	tier := plan.Tiers[tierIdx]
	fail := func(detail string) (string, string) {
		recordUnit(rep, Unit{
			ID: nodeID, Role: tier.Role, Mode: tier.Mode,
			Status: "failed", Output: detail,
		})
		audit("orchestration.node.fault", map[string]any{"node": nodeID, "detail": detail})
		return "failed", detail
	}

	if tierIdx == len(plan.Tiers)-1 {
		// Bottom tier: task-specific execution.
		wk, err := o.worker(tier.Mode, "", false)
		if err != nil {
			return fail(fmt.Sprintf("worker construction failed: %v", err))
		}
		u, out := o.runWorker(ctx, rep, audit, nodeID, tier.Role, task, wk)
		switch u.Status {
		case "ok":
			return "ok", out
		case "canceled":
			return "canceled", ""
		}
		return "failed", out
	}

	// Manager tier: decompose downward, consolidate upward.
	maxTasks := tier.MaxTasks
	if maxTasks <= 0 {
		maxTasks = defaultMaxTasks
	}
	schema := json.RawMessage(hierSchema)
	system := fmt.Sprintf(hierManagerSystem, tier.Role, plan.Tiers[tierIdx+1].Role, task, maxTasks)

	var hp hierPlan
	if _, err := o.exchange(ctx, nodeID+" plan", system, task, schema, &hp); err != nil {
		return fail(fmt.Sprintf("plan exchange failed: %v", err))
	}
	if len(hp.Delegations) > maxTasks {
		return fail(fmt.Sprintf("delegated %d sub-tasks, bound %d", len(hp.Delegations), maxTasks))
	}
	recordUnit(rep, Unit{
		ID: nodeID + ":plan", Role: tier.Role, Mode: tier.Mode,
		Status: "ok", Output: fmt.Sprintf("delegations=%d", len(hp.Delegations)),
	})
	audit("orchestration.node.plan", map[string]any{"node": nodeID, "delegations": len(hp.Delegations)})

	if len(hp.Delegations) == 0 && strings.TrimSpace(hp.Consolidated) != "" {
		// Direct answer: no decomposition, no further passes.
		answer := strings.TrimSpace(hp.Consolidated)
		recordUnit(rep, Unit{
			ID: nodeID + ":consolidate", Role: tier.Role, Mode: tier.Mode,
			Status: "ok", Output: answer,
		})
		return "ok", answer
	}

	var childReports []string
	for i, d := range hp.Delegations {
		if canceled(ctx) {
			return "canceled", ""
		}
		subID := fmt.Sprintf("%s/%d", nodeID, i+1)
		childTask := d.Task
		if d.Note != "" {
			childTask = "Guidance from the tier above: " + d.Note + "\n\n" + childTask
		}
		st, out := runTierNode(ctx, o, plan, rep, audit, childTask, subID, tierIdx+1)
		if st == "canceled" {
			return "canceled", ""
		}
		childReports = append(childReports, fmt.Sprintf("Sub-task %d [%s] (%s):\n%s\n", i+1, subID, st, out))
	}

	user := fmt.Sprintf("Your directive: %s\n\nChild reports:\n%s\nConsolidate now: weigh the child reports against your directive and respond with the JSON object carrying empty delegations and your consolidated answer.\n",
		task, strings.Join(childReports, "\n"))
	var hc hierPlan
	if _, err := o.exchange(ctx, nodeID+" consolidate", system, user, schema, &hc); err != nil {
		if len(childReports) == 0 {
			return fail(fmt.Sprintf("consolidation failed with no child reports: %v", err))
		}
		// Degraded consolidation: the merged child reports stand in, and
		// the parent tier consolidates around them.
		audit("orchestration.node.degraded_consolidation", map[string]any{"node": nodeID, "error": err.Error()})
		recordUnit(rep, Unit{
			ID: nodeID + ":consolidate", Role: tier.Role, Mode: tier.Mode,
			Status: "ok", Output: "degraded: merged child reports",
		})
		return "ok", strings.Join(childReports, "\n")
	}
	answer := strings.TrimSpace(hc.Consolidated)
	if answer == "" {
		if len(childReports) == 0 {
			return fail("consolidation returned an empty answer with no child reports")
		}
		audit("orchestration.node.degraded_consolidation", map[string]any{"node": nodeID, "error": "empty consolidated answer"})
		recordUnit(rep, Unit{
			ID: nodeID + ":consolidate", Role: tier.Role, Mode: tier.Mode,
			Status: "ok", Output: "degraded: merged child reports",
		})
		return "ok", strings.Join(childReports, "\n")
	}
	recordUnit(rep, Unit{
		ID: nodeID + ":consolidate", Role: tier.Role, Mode: tier.Mode,
		Status: "ok", Output: answer,
	})
	return "ok", answer
}
