package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"harness/internal/profiling"
)

// OpenAIClient speaks the OpenAI-compatible /v1/chat/completions dialect. It
// covers hosted OpenAI plus local servers that implement the same dialect,
// notably the llama.cpp server (llama-server), via BaseURL. Server-side
// knobs that differ between implementations (slot pinning, cache affinity,
// sampling overrides) are reachable through ExtraBody passthrough fields.
type OpenAIClient struct {
	BaseURL    string
	APIKey     string
	UserAgent  string
	Retry      RetryConfig
	HTTPClient *http.Client
	ExtraBody  map[string]any
	// ExtraHeaders are applied verbatim to every request.
	ExtraHeaders http.Header
}

// NewOpenAI validates and fills defaults for an OpenAIClient.
func NewOpenAI(baseURL, apiKey, userAgent string, retry RetryConfig) (*OpenAIClient, error) {
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if !strings.Contains(baseURL, "://") {
		return nil, fmt.Errorf("llm: openai base URL %q missing scheme", baseURL)
	}
	if userAgent == "" {
		userAgent = "harness/1.0"
	}
	hc := &http.Client{
		// No overall Timeout: streams are long-lived by design; lifetime is
		// governed exclusively by context.Context cancellation.
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			MaxIdleConns:          8,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   15 * time.Second,
			ExpectContinueTimeout: time.Second,
		},
	}
	return &OpenAIClient{
		BaseURL:    baseURL,
		APIKey:     apiKey,
		UserAgent:  userAgent,
		Retry:      retry.normalized(),
		HTTPClient: hc,
	}, nil
}

func (c *OpenAIClient) Name() string { return "openai" }

// --- wire shapes -----------------------------------------------------------

type oaMessage struct {
	Role       string       `json:"role"`
	Content    any          `json:"content,omitempty"`
	ToolCalls  []oaToolCall `json:"tool_calls,omitempty"`
	ToolCallID string       `json:"tool_call_id,omitempty"`
}

type oaToolCall struct {
	Type     string     `json:"type"`
	ID       string     `json:"id"`
	Function oaFunction `json:"function"`
}

type oaFunction struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type oaToolSpec struct {
	Type     string   `json:"type"`
	Function oaFnSpec `json:"function"`
}

type oaFnSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

type oaBody struct {
	Model          string         `json:"model"`
	Messages       []oaMessage    `json:"messages"`
	Tools          []oaToolSpec   `json:"tools,omitempty"`
	Stream         bool           `json:"stream"`
	StreamOptions  map[string]any `json:"stream_options,omitempty"`
	MaxTokens      int            `json:"max_tokens,omitempty"`
	Temperature    *float64       `json:"temperature,omitempty"`
	TopP           *float64       `json:"top_p,omitempty"`
	ResponseFormat map[string]any `json:"response_format,omitempty"`
}

type oaChunk struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Index int `json:"index"`
		Delta struct {
			Content   *string `json:"content"`
			Role      string  `json:"role"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens        int `json:"prompt_tokens"`
		CompletionTokens    int `json:"completion_tokens"`
		TotalTokens         int `json:"total_tokens"`
		PromptTokensDetails *struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

// --- normalization ---------------------------------------------------------

func (c *OpenAIClient) marshal(req Request) ([]byte, error) {
	if req.Model == "" {
		return nil, fmt.Errorf("llm: openai: empty model")
	}
	body := oaBody{
		Model:       req.Model,
		Stream:      true,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
		TopP:        req.TopP,
	}
	if len(req.System) > 0 {
		body.Messages = append(body.Messages, oaMessage{Role: "system", Content: req.System})
	}
	for _, m := range req.Messages {
		switch m.Role {
		case RoleSystem:
			body.Messages = append(body.Messages, oaMessage{Role: "system", Content: m.Text})
		case RoleAssistant:
			out := oaMessage{Role: "assistant"}
			if m.Text != "" {
				out.Content = m.Text
			}
			for _, tc := range m.ToolCalls {
				args := tc.Arguments
				if len(args) == 0 {
					args = json.RawMessage("{}")
				}
				out.ToolCalls = append(out.ToolCalls, oaToolCall{
					Type:     "function",
					ID:       tc.ID,
					Function: oaFunction{Name: tc.Name, Arguments: args},
				})
			}
			body.Messages = append(body.Messages, out)
		case RoleUser:
			if m.Text != "" {
				body.Messages = append(body.Messages, oaMessage{Role: "user", Content: m.Text})
			}
			for _, tr := range m.ToolResults {
				body.Messages = append(body.Messages, oaMessage{
					Role:       "tool",
					ToolCallID: tr.ToolCallID,
					Content:    tr.Content,
				})
			}
		default:
			return nil, fmt.Errorf("llm: openai: unsupported role %q", m.Role)
		}
	}
	if len(body.Messages) == 0 {
		return nil, fmt.Errorf("llm: openai: empty conversation")
	}
	for _, t := range req.Tools {
		params := t.Parameters
		if len(params) == 0 {
			params = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		body.Tools = append(body.Tools, oaToolSpec{
			Type:     "function",
			Function: oaFnSpec{Name: t.Name, Description: t.Description, Parameters: params},
		})
	}
	if len(req.ResponseSchema) > 0 {
		body.ResponseFormat = map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   "structured_output",
				"schema": json.RawMessage(req.ResponseSchema),
				"strict": false,
			},
		}
	}
	// Streaming usage accounting; unknown-field tolerant on llama.cpp.
	body.StreamOptions = map[string]any{"include_usage": true}

	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("llm: openai: marshal request: %w", err)
	}
	if len(c.ExtraBody) > 0 || len(req.ExtraBody) > 0 {
		merged := map[string]any{}
		if err := json.Unmarshal(raw, &merged); err != nil {
			return nil, fmt.Errorf("llm: openai: re-marshal: %w", err)
		}
		for k, v := range c.ExtraBody {
			merged[k] = v
		}
		for k, v := range req.ExtraBody {
			merged[k] = v
		}
		if raw, err = json.Marshal(merged); err != nil {
			return nil, fmt.Errorf("llm: openai: re-marshal with extras: %w", err)
		}
	}
	return raw, nil
}

// --- streaming -------------------------------------------------------------

// Stream opens a streaming completion. All retries share one budget from the
// client's Retry policy: transport, rate-limit, and transient stream
// failures before any observable content has been emitted are re-driven with
// backoff. Once observable content has been emitted, failures surface as
// EventError without re-driving a partially-consumed completion.
func (c *OpenAIClient) Stream(ctx context.Context, req Request) (<-chan Event, error) {
	raw, err := c.marshal(req)
	if err != nil {
		return nil, err
	}
	events := make(chan Event, 64)
	go c.supervisedStream(ctx, raw, events)
	return events, nil
}

// supervisedStream drives completion attempts into events under the retry
// policy and closes events once the completion settles.
func (c *OpenAIClient) supervisedStream(ctx context.Context, raw []byte, events chan Event) {
	profiling.StreamStarted()
	defer profiling.StreamStopped()
	defer close(events)
	cfg := c.Retry.normalized()
	for attempt := 0; attempt < cfg.Attempts; attempt++ {
		err, emitted := c.driveAttempt(ctx, raw, events)
		if err == nil {
			return
		}
		if !emitted && retryableErr(err) && attempt < cfg.Attempts-1 {
			delay := backoffDelay(cfg, attempt)
			var se *statusError
			if errors.As(err, &se) && se.RetryAfter > delay {
				delay = se.RetryAfter
			}
			if serr := sleepCtx(ctx, delay); serr != nil {
				events <- Event{Type: EventError, Err: fmt.Errorf("llm: openai: %w", serr)}
				return
			}
			continue
		}
		surf := err
		if !emitted && retryableErr(err) {
			surf = fmt.Errorf("llm: openai: failed after %d attempts: %w", cfg.Attempts, err)
		}
		events <- Event{Type: EventError, Err: surf}
		return
	}
}

// driveAttempt runs one HTTP round: request build, transport, status
// classification, and — on acceptance — the completion pump into events. It
// reports the attempt's error (nil on clean completion) and whether any
// observable content reached events during it.
func (c *OpenAIClient) driveAttempt(ctx context.Context, raw []byte, events chan Event) (error, bool) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("llm: openai: build request: %w", err), false
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("User-Agent", c.UserAgent)
	if c.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	for k, vs := range c.ExtraHeaders {
		for _, v := range vs {
			httpReq.Header.Add(k, v)
		}
	}
	resp, derr := c.HTTPClient.Do(httpReq)
	if derr != nil {
		return fmt.Errorf("llm: openai: transport: %w", derr), false
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return classifyResponse(resp), false
	}
	return c.pumpCompletion(ctx, resp, events)
}

// pumpCompletion pumps one accepted response's SSE body into events, ending
// with EventDone on clean completion. It reports the pump's error and whether
// any observable content was emitted, which gates retry eligibility upstream.
func (c *OpenAIClient) pumpCompletion(ctx context.Context, resp *http.Response, events chan Event) (error, bool) {
	defer resp.Body.Close()
	var (
		finish  FinishReason
		emitted bool
	)
	type oaSlot struct {
		id   string
		name string
	}
	slots := make(map[int]*oaSlot)
	pumpErr := pumpSSE(ctx, resp.Body, func(data string) error {
		var chunk oaChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return fmt.Errorf("llm: openai: decode chunk: %w", err)
		}
		if chunk.Error != nil {
			return fmt.Errorf("llm: openai: stream error (%s): %s", chunk.Error.Type, chunk.Error.Message)
		}
		if chunk.Usage != nil {
			u := &Usage{
				PromptTokens:     chunk.Usage.PromptTokens,
				CompletionTokens: chunk.Usage.CompletionTokens,
				TotalTokens:      chunk.Usage.TotalTokens,
			}
			if chunk.Usage.PromptTokensDetails != nil {
				u.CacheReadTokens = chunk.Usage.PromptTokensDetails.CachedTokens
			}
			emitted = true
			events <- Event{Type: EventUsage, Usage: u}
		}
		for _, ch := range chunk.Choices {
			if ch.Delta.Content != nil && *ch.Delta.Content != "" {
				emitted = true
				events <- Event{Type: EventTextDelta, Text: *ch.Delta.Content}
			}
			for _, tc := range ch.Delta.ToolCalls {
				s := slots[tc.Index]
				if s == nil {
					s = &oaSlot{}
					slots[tc.Index] = s
				}
				if tc.ID != "" {
					s.id = tc.ID
				}
				if tc.Function.Name != "" {
					s.name = tc.Function.Name
				}
				emitted = true
				events <- Event{
					Type: EventToolDelta,
					Tool: &ToolDelta{
						Index: tc.Index,
						ID:    tc.ID,
						Name:  tc.Function.Name,
						Args:  tc.Function.Arguments,
					},
				}
			}
			if ch.FinishReason != nil {
				switch *ch.FinishReason {
				case "tool_calls":
					finish = FinishToolCalls
				case "length":
					finish = FinishLength
				case "stop":
					finish = FinishStop
				default:
					finish = FinishOther
				}
			}
		}
		return nil
	})
	switch {
	case pumpErr == nil, pumpErr == errSSEDone:
		if finish == "" {
			finish = FinishStop
		}
		events <- Event{Type: EventDone, FinishReason: finish}
		return nil, emitted
	default:
		if ctx.Err() != nil {
			return fmt.Errorf("llm: openai: stream cancelled: %w", ctx.Err()), emitted
		}
		return fmt.Errorf("llm: openai: %w", pumpErr), emitted
	}
}
