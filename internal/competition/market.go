package competition

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// round2 rounds one payoff figure to two decimals for accounting display.
func round2(f float64) float64 { return math.Round(f*100) / 100 }

// allocationItem is one named segment allocation within an agent's move.
type allocationItem struct {
	Segment string `json:"segment"`
	Units   int    `json:"units"`
}

// allocationDecoded is one structured allocation exchange output.
type allocationDecoded struct {
	Allocations []allocationItem `json:"allocations"`
	Note        string           `json:"note,omitempty"`
}

// allocationSchema bounds one allocation exchange to the allocation object.
var allocationSchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "allocations": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "segment": { "type": "string" },
          "units": { "type": "integer", "minimum": 0 }
        },
        "required": [ "segment", "units" ]
      }
    },
    "note": { "type": "string" }
  },
  "required": [ "allocations" ]
}`)

// runMarket executes the deterministic resource competition. Each round
// collects both agents' allocations simultaneously — no context includes the
// opponent's current-round move — then resolves contested demand with
// round-alternating priority and accounts payoffs by harness arithmetic.
func runMarket(ctx context.Context, rt Runtime, plan Plan, rep *Report, audit func(string, map[string]any)) (string, string) {
	segNames := make([]string, len(plan.Segments))
	remaining := make([]int, len(plan.Segments))
	values := make([]float64, len(plan.Segments))
	known := make(map[string]bool, len(plan.Segments))
	for i, s := range plan.Segments {
		segNames[i] = s.Name
		remaining[i] = s.Demand
		values[i] = s.Value
		known[s.Name] = true
	}

	budgetRem := [2]int{plan.Budget, plan.Budget}
	servedCum := [2]int{}
	payoffCum := [2]float64{}
	var sharedTexts []string

	for r := 1; r <= plan.Rounds; r++ {
		if canceled(ctx) {
			return "canceled", ""
		}
		rep.Rounds = r

		// Simultaneous collection: each context excludes the opponent's
		// current-round move.
		var allocs [2]map[string]int
		faulted := 0
		for p := 0; p < 2; p++ {
			if canceled(ctx) {
				return "canceled", ""
			}
			c := rt.Participants[p]
			user := marketUserMessage(segNames, remaining, values, budgetRem[p], sharedTexts)
			var dec allocationDecoded
			usage, err := rt.exchange(ctx, c, fmt.Sprintf("market allocation round %d", r), marketAgentSystem, user, allocationSchema, &dec)
			addUsage(&rep.Usage, usage)
			addUsage(&rep.Participants[p].Usage, usage)
			if err != nil {
				faulted++
				rep.Participants[p].Status = "faulted"
				audit("competition.fault", map[string]any{
					"round": r, "participant": c.ID, "error": err.Error(),
				})
				continue
			}
			clamped, note := clampAllocation(dec.Allocations, known, budgetRem[p])
			allocs[p] = clamped
			record := fmt.Sprintf("Round %d allocation (remaining budget: %d):", r, budgetRem[p])
			for _, name := range segNames {
				if u := clamped[name]; u > 0 {
					record += fmt.Sprintf("\n- %s: %d units", name, u)
				}
			}
			if len(clamped) == 0 {
				record += "\n(no allocations)"
			}
			if note != "" {
				record += "\n[clamp] " + note
			}
			rep.Participants[p].Status = "ok"
			rep.Participants[p].Contributions = append(rep.Participants[p].Contributions, Contribution{Round: r, Text: record, Note: note})
			rep.Turns = append(rep.Turns, Turn{Round: r, Participant: c.ID, Role: RoleAgent, Text: record})
			audit("competition.turn", map[string]any{
				"round": r, "participant": c.ID, "role": RoleAgent, "excerpt": excerpt(record, 200),
			})
		}
		if faulted == 2 {
			return "aborted", fmt.Sprintf("round %d: both participants faulted", r)
		}

		// Deterministic resolution with round-alternating priority.
		served := resolveRound(r, allocs, segNames, remaining, values)
		var shared strings.Builder
		fmt.Fprintf(&shared, "Round %d resolution:\n", r)
		for p := 0; p < 2; p++ {
			if allocs[p] == nil {
				continue
			}
			roundPayoff := 0.0
			for i := range segNames {
				roundPayoff += float64(served[p][i]) * values[i]
			}
			servedCum[p] += sumSlice(served[p])
			payoffCum[p] += roundPayoff
			budgetRem[p] -= sumMap(allocs[p])
			audit("competition.score", map[string]any{
				"round": r, "participant": rt.Participants[p].ID,
				"round_payoff": round2(roundPayoff), "cumulative_payoff": round2(payoffCum[p]),
			})
		}
		for i, name := range segNames {
			fmt.Fprintf(&shared, "- %s: served %s=%d, %s=%d; remaining %d\n",
				name, rt.Participants[0].ID, served[0][i], rt.Participants[1].ID, served[1][i], remaining[i])
		}
		sharedTexts = append(sharedTexts, strings.TrimRight(shared.String(), "\n"))
	}

	for p := 0; p < 2; p++ {
		rep.Scores[rt.Participants[p].ID] = round2(payoffCum[p])
		rep.Participants[p].Score = round2(payoffCum[p])
	}
	switch {
	case payoffCum[0] > payoffCum[1]:
		rep.Winner = rt.Participants[0].ID
	case payoffCum[1] > payoffCum[0]:
		rep.Winner = rt.Participants[1].ID
	}
	var sb strings.Builder
	sb.WriteString("Final scoreboard (cumulative payoff):\n")
	for p := 0; p < 2; p++ {
		fmt.Fprintf(&sb, "- %s (%s): %.2f — %d units served\n",
			rt.Participants[p].ID, rep.Participants[p].Role, payoffCum[p], servedCum[p])
	}
	if rep.Winner != "" {
		sb.WriteString("Winner: " + rep.Winner + "\n")
	} else {
		sb.WriteString("Result: tie\n")
	}
	return "completed", strings.TrimRight(sb.String(), "\n")
}

// resolveRound resolves one round's simultaneous allocations against shared
// remaining demand. Contested segments are resolved with round-alternating
// priority (round r favors participant index (r-1)%2); uncontested demand is
// served in full. remaining is decremented in place. It returns the served
// units per participant per segment, parallel to segNames.
func resolveRound(r int, allocs [2]map[string]int, segNames []string, remaining []int, values []float64) [2][]int {
	served := [2][]int{make([]int, len(segNames)), make([]int, len(segNames))}
	priority := (r - 1) % 2
	for i, name := range segNames {
		a, b := allocUnits(allocs[0], name), allocUnits(allocs[1], name)
		var sa, sb int
		if a+b <= remaining[i] {
			sa, sb = a, b
		} else {
			// Contested: the priority agent serves up to the remaining
			// demand; the other agent serves no more than what is left.
			pri, non := a, b
			if priority == 1 {
				pri, non = b, a
			}
			sp := pri
			if sp > remaining[i] {
				sp = remaining[i]
			}
			sn := non
			if sn > remaining[i]-sp {
				sn = remaining[i] - sp
			}
			if priority == 1 {
				sa, sb = sn, sp
			} else {
				sa, sb = sp, sn
			}
		}
		served[0][i], served[1][i] = sa, sb
		remaining[i] -= sa + sb
	}
	return served
}

// clampAllocation reduces one returned allocation to bounds: unknown segments
// dropped, negative items zeroed, duplicates accumulated, and the budget
// enforced in first-seen order. It returns the clamped allocation and a note
// describing what was dropped.
func clampAllocation(items []allocationItem, known map[string]bool, budget int) (map[string]int, string) {
	out := map[string]int{}
	var order []string
	var droppedUnknown, droppedBudget, zeroed int
	for _, it := range items {
		if it.Units < 0 {
			zeroed++
			continue
		}
		if !known[it.Segment] {
			droppedUnknown += it.Units
			continue
		}
		if _, ok := out[it.Segment]; !ok {
			order = append(order, it.Segment)
		}
		out[it.Segment] += it.Units
	}
	for _, name := range order {
		if out[name] > budget {
			droppedBudget += out[name] - budget
			out[name] = budget
		}
		budget -= out[name]
	}
	var notes []string
	if droppedUnknown > 0 {
		notes = append(notes, fmt.Sprintf("%d unit(s) in unknown segments dropped", droppedUnknown))
	}
	if droppedBudget > 0 {
		notes = append(notes, fmt.Sprintf("%d unit(s) dropped beyond budget", droppedBudget))
	}
	if zeroed > 0 {
		notes = append(notes, fmt.Sprintf("%d negative item(s) zeroed", zeroed))
	}
	return out, strings.Join(notes, "; ")
}

// allocUnits returns the units named for one segment in one allocation.
func allocUnits(alloc map[string]int, name string) int {
	if alloc == nil {
		return 0
	}
	return alloc[name]
}

func sumMap(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

func sumSlice(s []int) int {
	n := 0
	for _, v := range s {
		n += v
	}
	return n
}

// marketUserMessage assembles one agent's allocation context: the segments
// with remaining demand and per-unit payoff, the agent's remaining budget,
// and the shared state after previous rounds. It excludes the opponent's
// current-round move by construction.
func marketUserMessage(segNames []string, remaining []int, values []float64, budget int, sharedTexts []string) string {
	var sb strings.Builder
	sb.WriteString("Market segments (name: remaining demand, payoff per unit):\n")
	for i, name := range segNames {
		fmt.Fprintf(&sb, "- %s: %d remaining, %.2f per unit\n", name, remaining[i], values[i])
	}
	sb.WriteString("\n")
	fmt.Fprintf(&sb, "Your remaining budget: %d unit(s).\n", budget)
	if len(sharedTexts) > 0 {
		sb.WriteString("\nShared state after previous rounds:\n")
		sb.WriteString(strings.Join(sharedTexts, "\n\n"))
		sb.WriteString("\n\n")
	}
	sb.WriteString("Allocate your units now.")
	return sb.String()
}
