package judge

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"harness/internal/agent"
	"harness/internal/llm"
)

const cannedVerdict = `{"score": 8.5, "verdict": "sound", "reason": "meets the rubric", "criteria": [{"name": "task completion", "score": 9, "note": "done"}]}`

// judgeClient builds a fast-retry OpenAI client against one URL.
func judgeClient(t *testing.T, baseURL string) llm.Provider {
	t.Helper()
	c, err := llm.NewOpenAI(baseURL, "", "", llm.RetryConfig{
		Attempts:  3,
		BaseDelay: time.Millisecond,
		MaxDelay:  3 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// verdictBody streams one content payload as a single SSE completion.
func verdictBody(w http.ResponseWriter, content string) {
	w.Header().Set("Content-Type", "text/event-stream")
	chunk, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{{
			"delta":         map[string]any{"content": content},
			"finish_reason": "stop",
		}},
	})
	_, _ = fmt.Fprintf(w, "data: %s\r\n\r\ndata: [DONE]\r\n\r\n", chunk)
}

func TestEvaluateSendsSchemaAndDecodes(t *testing.T) {
	var (
		reqs   int32
		bodies []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&reqs, 1) == 1 {
			b, _ := io.ReadAll(r.Body)
			bodies = append(bodies, string(b))
		}
		verdictBody(w, cannedVerdict)
	}))
	defer srv.Close()

	v, err := Evaluate(context.Background(), Config{Provider: judgeClient(t, srv.URL), Model: "judge-model"},
		Input{Mode: agent.ModeQA, Task: "What is X?", Response: "X is Y."})
	if err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&reqs); got != 1 {
		t.Fatalf("server saw %d attempts, want 1", got)
	}
	if len(bodies) != 1 {
		t.Fatalf("captured %d request bodies, want 1", len(bodies))
	}
	body := bodies[0]
	for _, want := range []string{`"response_format"`, `"json_schema"`, `"verdict"`, `"judge-model"`} {
		if !strings.Contains(body, want) {
			t.Errorf("request body missing %s", want)
		}
	}
	if v.Score != 8.5 || v.Verdict != "sound" || v.Reason != "meets the rubric" {
		t.Fatalf("verdict = %+v", v)
	}
	if len(v.Criteria) != 1 || v.Criteria[0].Name != "task completion" || v.Criteria[0].Score != 9 {
		t.Fatalf("criteria = %+v", v.Criteria)
	}
}

func TestEvaluateTolerantDecode(t *testing.T) {
	var reqs int32
	verbose := "Here is my assessment.\n\n```json\n" + cannedVerdict + "\n```\n\nEnd of assessment."
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&reqs, 1)
		verdictBody(w, verbose)
	}))
	defer srv.Close()

	v, err := Evaluate(context.Background(), Config{Provider: judgeClient(t, srv.URL), Model: "m"},
		Input{Mode: agent.ModeCoder, Response: "some answer"})
	if err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&reqs); got != 1 {
		t.Fatalf("server saw %d attempts, want 1 (fenced JSON decodes directly)", got)
	}
	if v.Score != 8.5 {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestEvaluateStrictnessRetry(t *testing.T) {
	var (
		reqs   int32
		bodies []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&reqs, 1)
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if n == 1 {
			verdictBody(w, "The answer is thorough and well organized.")
			return
		}
		verdictBody(w, cannedVerdict)
	}))
	defer srv.Close()

	v, err := Evaluate(context.Background(), Config{Provider: judgeClient(t, srv.URL), Model: "m"},
		Input{Mode: agent.ModeDebug, Response: "some answer"})
	if err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&reqs); got != 2 {
		t.Fatalf("server saw %d attempts, want 2", got)
	}
	if len(bodies) != 2 {
		t.Fatalf("captured %d request bodies, want 2", len(bodies))
	}
	if !strings.Contains(bodies[1], "Output ONLY the JSON object") {
		t.Errorf("retry request missing strictness reminder")
	}
	if v.Score != 8.5 {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestEvaluateFailureSurfaces(t *testing.T) {
	var reqs int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&reqs, 1)
		verdictBody(w, "no structured output at all")
	}))
	defer srv.Close()

	_, err := Evaluate(context.Background(), Config{Provider: judgeClient(t, srv.URL), Model: "m"},
		Input{Mode: agent.ModeQA, Response: "some answer"})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "no verdict JSON object") {
		t.Fatalf("error = %v", err)
	}
	if got := atomic.LoadInt32(&reqs); got != 2 {
		t.Fatalf("server saw %d attempts, want 2 (one decode retry)", got)
	}
}

func TestEvaluateInputGuards(t *testing.T) {
	if _, err := Evaluate(context.Background(), Config{}, Input{Mode: agent.ModeQA, Response: "x"}); err == nil {
		t.Fatal("nil provider: expected an error")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		verdictBody(w, cannedVerdict)
	}))
	defer srv.Close()
	if _, err := Evaluate(context.Background(), Config{Provider: judgeClient(t, srv.URL)}, Input{Mode: agent.ModeQA}); err == nil {
		t.Fatal("empty response: expected an error")
	}
}

func TestPromptsCoverEveryMode(t *testing.T) {
	modes := []agent.Mode{
		agent.ModeCoder, agent.ModeReviewer, agent.ModeAutomator, agent.ModeMath,
		agent.ModeCreative, agent.ModeExtraction, agent.ModeFactCheck, agent.ModeDebug,
		agent.ModeQA, agent.ModeSummarize, agent.ModeMedical, agent.ModeData,
		agent.ModeSupport, agent.ModeResearch, agent.ModeDocument,
		agent.ModeInstructions, agent.ModeSentiment,
	}
	if len(modes) != len(rubrics) {
		t.Fatalf("test lists %d modes, rubric table holds %d", len(modes), len(rubrics))
	}
	seen := make(map[string]agent.Mode, len(modes))
	for _, m := range modes {
		p := PromptFor(m)
		if p == "" {
			t.Fatalf("mode %s: empty prompt", m)
		}
		for _, want := range []string{"Rubric —", "0-10", "criteria"} {
			if !strings.Contains(p, want) {
				t.Errorf("mode %s: prompt missing %q", m, want)
			}
		}
		if prev, dup := seen[p]; dup {
			t.Errorf("mode %s: prompt identical to %s", m, prev)
		}
		seen[p] = m
	}
	if PromptFor(agent.Mode("")) == "" {
		t.Fatal("unknown mode: expected non-empty fallback prompt")
	}
}
