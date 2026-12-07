package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/meter"
)

// OpenAIChatClient implements Provider against any OpenAI-compatible
// `/chat/completions` endpoint with SSE streaming.
type OpenAIChatClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

var _ Provider = (*OpenAIChatClient)(nil)

// OpenAIOption configures OpenAIChatClient.
type OpenAIOption func(*OpenAIChatClient)

// WithHTTPClient overrides the default HTTP client.
func WithHTTPClient(c *http.Client) OpenAIOption {
	return func(o *OpenAIChatClient) {
		if c != nil {
			o.httpClient = c
		}
	}
}

// NewOpenAIChatClient creates an OpenAI-compatible chat completions provider.
func NewOpenAIChatClient(baseURL, apiKey string, opts ...OpenAIOption) *OpenAIChatClient {
	c := &OpenAIChatClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Generate sends one streaming chat completion request and collects text,
// reasoning, tool calls, and usage.
func (c *OpenAIChatClient) Generate(ctx context.Context, req Request, onDelta func(Delta)) (*Response, error) {
	messages := make([]any, 0, len(req.Items)+1)
	if req.SystemPrompt != "" {
		messages = append(messages, map[string]any{
			"role":    "system",
			"content": req.SystemPrompt,
		})
	}
	for _, it := range req.Items {
		messages = append(messages, it)
	}

	payload := map[string]any{
		"model":          req.Model,
		"messages":       messages,
		"tools":          req.Tools,
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
	}
	if req.ReasoningEffort != "" {
		payload["reasoning_effort"] = req.ReasoningEffort
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal provider request: %w", err)
	}

	endpoint := c.baseURL + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("create provider request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("send provider request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		rawErr, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		code := ""
		var envelope struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if json.Unmarshal(rawErr, &envelope) == nil {
			code = envelope.Error.Code
		}
		return nil, &APIError{
			StatusCode: resp.StatusCode,
			Code:       code,
			Body:       string(rawErr),
		}
	}

	return parseOpenAISSE(resp.Body, onDelta)
}

type sseChunk struct {
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			Refusal          string `json:"refusal"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens        int64 `json:"prompt_tokens"`
		CompletionTokens    int64 `json:"completion_tokens"`
		PromptTokensDetails struct {
			CachedTokens int64 `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	} `json:"usage"`
}

func parseOpenAISSE(r io.Reader, onDelta func(Delta)) (*Response, error) {
	var (
		textBuf    strings.Builder
		thoughtBuf strings.Builder
		refusalBuf strings.Builder
		usage      meter.Usage
	)
	type partialTool struct {
		id   string
		name string
		args strings.Builder
	}
	tools := map[int]*partialTool{}
	maxIdx := -1

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var chunk sseChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Usage != nil {
			usage.InputTokens = chunk.Usage.PromptTokens
			usage.CachedInputTokens = chunk.Usage.PromptTokensDetails.CachedTokens
			usage.OutputTokens = chunk.Usage.CompletionTokens
		}
		for _, ch := range chunk.Choices {
			if ch.Delta.ReasoningContent != "" {
				thoughtBuf.WriteString(ch.Delta.ReasoningContent)
				if onDelta != nil {
					onDelta(Delta{Kind: DeltaThought, Text: ch.Delta.ReasoningContent})
				}
			}
			if ch.Delta.Content != "" {
				textBuf.WriteString(ch.Delta.Content)
				if onDelta != nil {
					onDelta(Delta{Kind: DeltaText, Text: ch.Delta.Content})
				}
			}
			if ch.Delta.Refusal != "" {
				refusalBuf.WriteString(ch.Delta.Refusal)
			}
			for _, tc := range ch.Delta.ToolCalls {
				pt, ok := tools[tc.Index]
				if !ok {
					pt = &partialTool{}
					tools[tc.Index] = pt
				}
				if tc.Index > maxIdx {
					maxIdx = tc.Index
				}
				if tc.ID != "" {
					pt.id = tc.ID
				}
				if tc.Function.Name != "" {
					pt.name += tc.Function.Name
				}
				if tc.Function.Arguments != "" {
					pt.args.WriteString(tc.Function.Arguments)
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read sse stream: %w", err)
	}

	outTools := make([]ToolCall, 0, len(tools))
	for i := 0; i <= maxIdx; i++ {
		if pt, ok := tools[i]; ok {
			outTools = append(outTools, ToolCall{
				ID:        pt.id,
				Name:      pt.name,
				Arguments: json.RawMessage(pt.args.String()),
			})
		}
	}
	return &Response{
		Text:      textBuf.String(),
		Thought:   thoughtBuf.String(),
		Refusal:   refusalBuf.String(),
		ToolCalls: outTools,
		Usage:     usage,
	}, nil
}
