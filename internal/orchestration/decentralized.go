package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// peerPosition is one peer's structured stance in one deliberation round.
type peerPosition struct {
	Stance     string  `json:"stance"`
	Reasoning  string  `json:"reasoning"`
	Confidence float64 `json:"confidence"`
	Consensus  bool    `json:"consensus"`
}

const decentralizedSchema = `{
  "type": "object",
  "properties": {
    "stance": {"type": "string"},
    "reasoning": {"type": "string"},
    "confidence": {"type": "number"},
    "consensus": {"type": "boolean"}
  },
  "required": ["stance", "reasoning", "confidence", "consensus"]
}`

const decentralizedSystem = `You are peer %s of %d in a decentralized multi-agent deliberation. There is no central controller: peers exchange positions directly with each other, and the group decides by consensus. You operate in the %s role.

Respond with a single JSON object of shape {"stance":"<short label of your position>","reasoning":"<your case, concrete and evidence-driven>","confidence":<0..1>,"consensus":<true if you believe the group has converged>}.
Deliberate independently; weigh peer positions honestly; converge where the evidence compels it, and hold your position — saying so plainly — where it does not.`

type roundEntry struct {
	peerID string
	pos    peerPosition
}

// runDecentralized executes the decentralized topology: rounds of direct
// peer-to-peer deliberation. Convergence is decided mechanically by stance
// unanimity across surviving peers; a faulting peer is dropped from the
// round rather than taking the group down. Rounds exhausted without
// convergence yield the majority position with dissent surfaced.
func runDecentralized(ctx context.Context, o Orchestrator, plan Plan, rep *Report, audit func(string, map[string]any)) (string, string) {
	peers := plan.Workers
	maxRounds := plan.MaxRounds
	if maxRounds <= 0 {
		maxRounds = defaultDecentralRounds
	}
	schema := json.RawMessage(decentralizedSchema)

	var positions []roundEntry // previous round's surviving positions
	for round := 1; round <= maxRounds; round++ {
		if canceled(ctx) {
			return "canceled", ""
		}
		rep.Rounds = round
		var digest string
		if round > 1 {
			digest = peerDigest(positions)
		}
		var cur []roundEntry
		for i, p := range peers {
			if canceled(ctx) {
				return "canceled", ""
			}
			system := fmt.Sprintf(decentralizedSystem, p.ID, len(peers), p.Mode)
			user := fmt.Sprintf("Shared objective: %s\n", plan.Objective)
			if digest != "" {
				user += "\nPrevious-round positions, direct from the peers:\n" + digest + "\n"
			}
			var pos peerPosition
			_, err := o.exchange(ctx, fmt.Sprintf("peer %s round %d", p.ID, round), system, user, schema, &pos)
			u := Unit{ID: fmt.Sprintf("%s/round%d", p.ID, round), Role: "peer", Mode: p.Mode}
			if err != nil {
				// Peer dropped for this round: no single failure sinks the group.
				u.Status = "failed"
				u.Output = err.Error()
				recordUnit(rep, u)
				audit("orchestration.peer.fault", map[string]any{"peer": p.ID, "round": round, "error": err.Error()})
				continue
			}
			pos.Confidence = clamp01(pos.Confidence)
			cur = append(cur, roundEntry{peerID: peers[i].ID, pos: pos})
			u.Status = "ok"
			u.Output = pos.Stance
			recordUnit(rep, u)
			audit("orchestration.peer.position", map[string]any{
				"peer": p.ID, "round": round, "stance": pos.Stance, "self_reported_consensus": pos.Consensus,
			})
		}
		if len(cur) == 0 {
			audit("orchestration.aborted", map[string]any{"reason": "all peers faulted", "round": round})
			return "aborted", ""
		}
		if unanimous(cur) {
			answer := consensusAnswer(cur)
			audit("orchestration.consensus", map[string]any{"round": round, "stance": cur[0].pos.Stance})
			return "consensus", answer
		}
		positions = cur
	}
	answer := majorityAnswer(positions)
	audit("orchestration.unresolved", map[string]any{
		"rounds": maxRounds,
		"stance": majorityStance(positions),
	})
	return "unresolved", answer
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// unanimous reports whether every surviving peer holds one stance. A single
// surviving peer cannot establish group consensus; the run proceeds and the
// exhausted-rounds majority reports that lone position with its deficit
// named.
func unanimous(entries []roundEntry) bool {
	if len(entries) < 2 {
		return false
	}
	first := foldStance(entries[0].pos.Stance)
	for _, e := range entries[1:] {
		if foldStance(e.pos.Stance) != first {
			return false
		}
	}
	return true
}

func foldStance(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// consensusAnswer merges the converged positions into the group answer.
func consensusAnswer(entries []roundEntry) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Position (consensus): %s\n\nPeer reasonings:\n", entries[0].pos.Stance)
	for _, e := range entries {
		fmt.Fprintf(&sb, "- %s: %s\n", e.peerID, strings.TrimSpace(e.pos.Reasoning))
	}
	return sb.String()
}

// majorityAnswer merges the final round's positions by majority stance,
// surfacing dissent explicitly.
func majorityAnswer(entries []roundEntry) string {
	if len(entries) == 0 {
		return ""
	}
	win := majorityStance(entries)
	var majority, dissent []roundEntry
	for _, e := range entries {
		if foldStance(e.pos.Stance) == foldStance(win) {
			majority = append(majority, e)
		} else {
			dissent = append(dissent, e)
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Position (majority, %d of %d peers): %s\n", len(majority), len(entries), win)
	if len(majority) > 0 {
		sb.WriteString("\nMajority reasonings:\n")
		for _, e := range majority {
			fmt.Fprintf(&sb, "- %s: %s\n", e.peerID, strings.TrimSpace(e.pos.Reasoning))
		}
	}
	if len(dissent) > 0 {
		sb.WriteString("\nDissent:\n")
		for _, e := range dissent {
			fmt.Fprintf(&sb, "- %s (stance=%s): %s\n", e.peerID, e.pos.Stance, strings.TrimSpace(e.pos.Reasoning))
		}
	}
	return sb.String()
}

// majorityStance selects the majority stance: count descending, mean
// confidence descending, roster order ascending.
func majorityStance(entries []roundEntry) string {
	type tally struct {
		count  int
		conf   float64
		first  int
		stance string
	}
	tallies := make(map[string]*tally)
	var order []string
	for i, e := range entries {
		k := foldStance(e.pos.Stance)
		t := tallies[k]
		if t == nil {
			t = &tally{stance: e.pos.Stance, first: i}
			tallies[k] = t
			order = append(order, k)
		}
		t.count++
		t.conf += e.pos.Confidence
	}
	best := order[0]
	for _, k := range order[1:] {
		a, b := tallies[best], tallies[k]
		switch {
		case b.count != a.count:
			if b.count > a.count {
				best = k
			}
		case b.conf/float64(b.count) != a.conf/float64(a.count):
			if b.conf/float64(b.count) > a.conf/float64(a.count) {
				best = k
			}
		default:
			// ties keep the earlier roster position: best already does
		}
	}
	return tallies[best].stance
}

// peerDigest renders one round's positions as the direct-communication
// payload of the next round.
func peerDigest(entries []roundEntry) string {
	var sb strings.Builder
	for _, e := range entries {
		fmt.Fprintf(&sb, "peer-%s: stance=%s (confidence=%.2f)\n", e.peerID, e.pos.Stance, e.pos.Confidence)
	}
	return sb.String()
}
