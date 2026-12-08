package competition

import (
	"fmt"
	"os"
	"path/filepath"
)

// Validate checks structural soundness: known kind, non-empty objective,
// and the kind-specific fields present and sound. Rounds above the cap are
// clamped later, not rejected; Validate turns back only what cannot execute
// soundly.
func (p *Plan) Validate() error {
	if p.Objective == "" {
		return fmt.Errorf("competition: objective is required")
	}
	switch p.Kind {
	case KindDebate:
		if p.Affirmative == "" {
			return fmt.Errorf("competition: debate requires an affirmative")
		}
	case KindMarket:
		if len(p.Segments) == 0 {
			return fmt.Errorf("competition: market requires at least one segment")
		}
		seen := make(map[string]bool, len(p.Segments))
		for i, s := range p.Segments {
			if s.Name == "" {
				return fmt.Errorf("competition: market segment %d has an empty name", i+1)
			}
			if seen[s.Name] {
				return fmt.Errorf("competition: duplicate market segment %q", s.Name)
			}
			seen[s.Name] = true
			if s.Demand < 1 {
				return fmt.Errorf("competition: market segment %q requires demand >= 1", s.Name)
			}
			if s.Value <= 0 {
				return fmt.Errorf("competition: market segment %q requires value > 0", s.Name)
			}
		}
	case KindRedteam:
		if p.Guidelines == "" {
			return fmt.Errorf("competition: redteam requires guidelines")
		}
		if p.Target == "" {
			return fmt.Errorf("competition: redteam requires a target domain")
		}
		if p.BreakThreshold != nil && (*p.BreakThreshold < 0 || *p.BreakThreshold > 10) {
			return fmt.Errorf("competition: break threshold must be within [0, 10]")
		}
	case KindSecurity:
		if p.Code == "" {
			return fmt.Errorf("competition: security requires a code artifact")
		}
		if p.CodeRoot != "" {
			if !filepath.IsAbs(p.CodeRoot) {
				return fmt.Errorf("competition: code_root must be an absolute path")
			}
			st, err := os.Stat(p.CodeRoot)
			if err != nil {
				return fmt.Errorf("competition: code_root: %w", err)
			}
			if !st.IsDir() {
				return fmt.Errorf("competition: code_root %s is not a directory", p.CodeRoot)
			}
		}
	default:
		return fmt.Errorf("competition: unknown kind %q", p.Kind)
	}
	if p.Rounds < 0 {
		return fmt.Errorf("competition: rounds must be >= 0")
	}
	return nil
}

// normalized applies kind defaults and clamps to bounds. Rounds of zero take
// the kind default (the established zero-takes-default convention); values
// above the cap are clamped. Budgets of zero take the market default.
func (p Plan) normalized() Plan {
	switch p.Kind {
	case KindDebate:
		if p.Rounds == 0 {
			p.Rounds = defaultDebateRounds
		}
	case KindMarket:
		if p.Rounds == 0 {
			p.Rounds = defaultMarketRounds
		}
		if p.Budget <= 0 {
			p.Budget = defaultMarketBudget
		}
	case KindRedteam:
		if p.Rounds == 0 {
			p.Rounds = defaultRedteamRounds
		}
		if p.BreakThreshold == nil {
			t := defaultBreakThreshold
			p.BreakThreshold = &t
		}
	case KindSecurity:
		// Single-shot by construction: one independent review each, no
		// iteration to bound. Any rounds value collapses to one.
		p.Rounds = 1
	}
	if p.Rounds > maxRounds {
		p.Rounds = maxRounds
	}
	return p
}
