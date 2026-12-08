package competition

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strings"
	"unicode/utf8"

	"harness/internal/llm"
	"harness/internal/tools"
)

// maxReviewTurns bounds one tool-mediated review session: discovery, file
// reads, and synthesis. Exhaustion without a final report faults the
// participant, matching the arena's degrade-not-crash posture.
const maxReviewTurns = 24

// reviewToolsDirective extends the reviewer system prompt when the artifact
// is external and inspection tools are conferred.
const reviewToolsDirective = "\nYou are provided read-only inspection tools (fs_read, fs_search) confined to the artifact's workspace. Locate the relevant code and ground every claim in files you actually read. When your review is complete, stop calling tools and emit your report as plain prose."

// reviewToolsEnv builds the read-only tool environment for one external
// artifact: inspection tools only, confined to the artifact root.
func reviewToolsEnv(root string) tools.Env {
	return tools.Env{Workspace: root, AllowWrite: false}
}

// reviewToolSpecs renders the model-facing declarations of one registry.
func reviewToolSpecs(reg *tools.Registry) []llm.ToolSpec {
	var out []llm.ToolSpec
	for _, name := range reg.Names() {
		t, _ := reg.Get(name)
		out = append(out, llm.ToolSpec{
			Name:        t.Name(),
			Description: t.Description(),
			Parameters:  t.Schema(),
		})
	}
	return out
}

// reviewWithTools runs one bounded, tool-mediated review exchange for one
// participant: the model drives fs inspection within its confined workspace
// until it emits its final report, or the turn bound exhausts (a fault).
// Every call and result is surfaced to the runtime sink; faults outside the
// model's control degrade to soft observations, never panics.
func (rt *Runtime) reviewWithTools(ctx context.Context, c Client, purpose, user string, specs []llm.ToolSpec, reg *tools.Registry, env tools.Env) (*llm.Usage, string, error) {
	var acc llm.Usage
	req := llm.Request{
		Model:       c.Model,
		System:      securityReviewerSystem + reviewToolsDirective,
		Messages:    []llm.Message{{Role: llm.RoleUser, Text: user}},
		Tools:       specs,
		Temperature: rt.Temperature,
	}
	for turn := 0; turn < maxReviewTurns; turn++ {
		if err := ctx.Err(); err != nil {
			return &acc, "", err
		}
		var (
			resp *llm.Response
			err  error
		)
		pprof.Do(ctx, pprof.Labels("component", "competition", "purpose", purpose), func(lctx context.Context) {
			var e error
			resp, e = llm.Complete(lctx, c.Provider, req)
			err = e
		})
		if err != nil {
			return &acc, "", fmt.Errorf("competition: review %q turn %d: %w", purpose, turn+1, err)
		}
		addUsage(&acc, resp.Usage)
		if len(resp.ToolCalls) == 0 {
			return &acc, resp.Text, nil
		}
		req.Messages = append(req.Messages, llm.Message{
			Role:      llm.RoleAssistant,
			Text:      resp.Text,
			ToolCalls: resp.ToolCalls,
		})
		var results []llm.ToolResult
		for _, call := range resp.ToolCalls {
			if rt.Sink != nil {
				rt.Sink.OnToolCall(call.Name, call.Arguments)
			}
			res := rt.executeReviewTool(ctx, reg, env, call)
			if rt.Sink != nil {
				rt.Sink.OnToolResult(call.Name, res.Content, res.IsError)
			}
			results = append(results, llm.ToolResult{
				ToolCallID: call.ID,
				Content:    res.Content,
				IsError:    res.IsError,
			})
		}
		req.Messages = append(req.Messages, llm.Message{Role: llm.RoleUser, ToolResults: results})
	}
	return &acc, "", fmt.Errorf("competition: review %q exceeded %d turns without a final report", purpose, maxReviewTurns)
}

// executeReviewTool executes one model-issued inspection call. Unknown tools
// and faults outside the tool's control degrade to soft observations.
func (rt *Runtime) executeReviewTool(ctx context.Context, reg *tools.Registry, env tools.Env, call llm.ToolCall) tools.Result {
	tool, ok := reg.Get(call.Name)
	if !ok {
		return tools.Result{IsError: true, Content: fmt.Sprintf("unknown tool %q", call.Name)}
	}
	res, err := tool.Call(ctx, env, call.Arguments)
	if err != nil {
		return tools.Result{IsError: true, Content: fmt.Sprintf("tool fault: %v", err)}
	}
	return *res
}

// canceledContext reports a context termination that ends the run rather
// than faulting one participant.
func canceledContext(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// Materialization bounds: one file's inline contribution and one judge
// input's total. Excess is named in a trailer, never silently dropped.
const (
	materializeFileCap = 64 << 10
	materializeBudget  = 256 << 10
)

// MaterializeArtifact renders an external artifact's textual source for judge
// verification: regular text files in lexical path order, per-file and
// overall size-bounded. Binary and oversize files are excluded and named in
// a trailer; budget exhaustion truncates with a trailer. The judges' prose
// interface receives this rendering; reviewers explore via tools.
func MaterializeArtifact(root string) (string, error) {
	var (
		sb        strings.Builder
		omitted   []string
		budget    = materializeBudget
		truncated bool
	)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			rel = path
		}
		if truncated {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil || !info.Mode().IsRegular() {
			return nil
		}
		if info.Size() > materializeFileCap {
			omitted = append(omitted, fmt.Sprintf("%s (oversize)", rel))
			return nil
		}
		b, rerr := os.ReadFile(path)
		if rerr != nil || !utf8.Valid(b) {
			omitted = append(omitted, rel)
			return nil
		}
		if len(b) > materializeFileCap {
			b = b[:materializeFileCap]
		}
		entry := "\n=== " + rel + " ===\n" + string(b)
		if len(entry) > budget {
			truncated = true
			omitted = append(omitted, fmt.Sprintf("%s (budget)", rel))
			return nil
		}
		sb.WriteString(entry)
		budget -= len(entry)
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("competition: materialize %s: %w", root, err)
	}
	if len(omitted) > 0 {
		fmt.Fprintf(&sb, "\n[materialization note: %d file(s) omitted: %s]", len(omitted), strings.Join(omitted, ", "))
	}
	return sb.String(), nil
}
