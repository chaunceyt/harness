// Package judge implements the harness's LLM-as-a-judge evaluation path:
// one stored agent answer, scored post-execution against the rubric of the
// mode that produced it. Judge prompts live in code; the operator supplies
// only the judge endpoint, key, and provider.
package judge

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"harness/internal/agent"
	"harness/internal/llm"
)

// Config is one configured judge client.
type Config struct {
	Provider llm.Provider
	Model    string
}

// Input is one answer under evaluation: the task given to the agent, the
// response stored by the runtime, and the mode that produced it. Task may be
// empty when no task text is available for the answer.
type Input struct {
	Mode     agent.Mode
	Task     string
	Response string
}

// Criterion is one scored rubric dimension within a verdict.
type Criterion struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
	Note  string  `json:"note,omitempty"`
}

// Verdict is one judge determination over an agent answer.
type Verdict struct {
	Score    float64     `json:"score"`
	Verdict  string      `json:"verdict"`
	Reason   string      `json:"reason"`
	Criteria []Criterion `json:"criteria,omitempty"`
}

// Evaluate scores one stored agent answer under its mode rubric and returns
// the verdict. A decode failure retries once with a strictness reminder; a
// provider fault is returned wrapped.
func Evaluate(ctx context.Context, cfg Config, in Input) (*Verdict, error) {
	if cfg.Provider == nil {
		return nil, fmt.Errorf("judge: provider is required")
	}
	if in.Response == "" {
		return nil, fmt.Errorf("judge: empty response")
	}
	req := llm.Request{
		Model:          cfg.Model,
		System:         PromptFor(in.Mode),
		Messages:       []llm.Message{{Role: llm.RoleUser, Text: userMessage(in)}},
		ResponseSchema: verdictSchema,
	}
	resp, err := llm.Complete(ctx, cfg.Provider, req)
	if err != nil {
		return nil, err
	}
	var v Verdict
	if err := decodeVerdict(resp.Text, &v); err != nil {
		req.System += strictnessReminder
		resp, err = llm.Complete(ctx, cfg.Provider, req)
		if err != nil {
			return nil, err
		}
		if err := decodeVerdict(resp.Text, &v); err != nil {
			return nil, fmt.Errorf("judge: %v", err)
		}
	}
	return &v, nil
}

// userMessage frames the task context and the response under evaluation.
func userMessage(in Input) string {
	var sb strings.Builder
	if in.Task != "" {
		sb.WriteString("Task given to the agent:\n\")\"\n")
		sb.WriteString(in.Task)
		sb.WriteString("\n\")\"\n\n")
	}
	fmt.Fprintf(&sb, "Response under evaluation (produced while operating in %q mode):\n\")\"\n%s\n\")\"\n",
		string(in.Mode), in.Response)
	return sb.String()
}

// decodeVerdict leniently extracts the verdict JSON object: strict first,
// then the outermost brace span.
func decodeVerdict(text string, out *Verdict) error {
	cands := []string{strings.TrimSpace(text)}
	if i := strings.IndexByte(text, '{'); i >= 0 {
		if j := strings.LastIndexByte(text, '}'); j > i {
			cands = append(cands, text[i:j+1])
		}
	}
	for _, c := range cands {
		if json.Unmarshal([]byte(c), out) == nil {
			return nil
		}
	}
	return fmt.Errorf("no verdict JSON object in judge output")
}
