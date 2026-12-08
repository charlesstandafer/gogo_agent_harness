// Package session manages persistent session directories, editable transcripts,
// configuration, metadata, and immutable journals for the no-harness runtime.
package session

import "encoding/json"

// Config holds the runtime configuration persisted in a session's config.json.
type Config struct {
	Model              string   `json:"model"`
	Provider           string   `json:"provider"`
	APIBase            string   `json:"api_base,omitempty"`
	APIKeyEnv          string   `json:"api_key_env,omitempty"`
	ReasoningEffort    string   `json:"reasoning_effort,omitempty"`
	Workdir            string   `json:"workdir"`
	BashTimeoutSeconds int      `json:"bash_timeout_s"`
	ToolOutputMaxChars int      `json:"tool_output_max_chars"`
	StatusLine          bool     `json:"status_line"`
	MaxTurns            int      `json:"max_turns"`
	MaxCostUSD          *float64 `json:"max_cost_usd,omitempty"`
	ContextWindow       int      `json:"context_window,omitempty"`
	ProjectInstructions bool     `json:"project_instructions"`
}

// DefaultConfig returns FreeHand-aligned default settings for a new session.
func DefaultConfig(workdir string) Config {
	return Config{
		Model:              "gpt-6-astra",
		Provider:           "openai-chat",
		APIBase:            "https://api.openai.com/v1",
		APIKeyEnv:          "OPENAI_API_KEY",
		ReasoningEffort:    "high",
		Workdir:            workdir,
		BashTimeoutSeconds: 120,
		ToolOutputMaxChars: 40000,
		StatusLine:         true,
		MaxTurns:           1000,
	}
}

// Clone returns a deep copy of Config so callers cannot mutate shared state.
func (c Config) Clone() Config {
	cp := c
	if c.MaxCostUSD != nil {
		v := *c.MaxCostUSD
		cp.MaxCostUSD = &v
	}
	return cp
}

// Meta tracks counters and cumulative accounting persisted in .state/meta.json.
type Meta struct {
	SessionID         string  `json:"session_id"`
	Title             string  `json:"title,omitempty"`
	Turn              int     `json:"turn"`
	InputTokens       int64   `json:"input_tokens"`
	CachedInputTokens int64   `json:"cached_input_tokens"`
	OutputTokens      int64   `json:"output_tokens"`
	LastContextTokens int64   `json:"last_context_tokens"`
	CostUSD           float64 `json:"cost_usd"`
	TranscriptEdits   int     `json:"transcript_edits"`
	CreatedAtUnix     int64   `json:"created_at_unix"`
	UpdatedAtUnix     int64   `json:"updated_at_unix"`
}

// JournalEntry is a single immutable event line written to log/journal.jsonl.
type JournalEntry struct {
	TimestampUnix float64        `json:"ts"`
	Kind          string         `json:"kind"`
	Fields        map[string]any `json:"fields,omitempty"`
}

// EditorState records lightweight editor context synced from ACP document
// notifications without modifying the model's system prompt.
type EditorState struct {
	FocusedURI string            `json:"focused_uri,omitempty"`
	OpenURIs   []string          `json:"open_uris,omitempty"`
	Versions   map[string]int    `json:"versions,omitempty"`
	Extra      map[string]string `json:"extra,omitempty"`
}

// Item represents a single JSON-serializable message or tool item in transcript.json.
type Item map[string]any

// CloneItem returns a deep copy of a transcript item via JSON round-trip.
func CloneItem(it Item) Item {
	if it == nil {
		return nil
	}
	b, err := json.Marshal(it)
	if err != nil {
		cp := make(Item, len(it))
		for k, v := range it {
			cp[k] = v
		}
		return cp
	}
	var out Item
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

// CloneItems returns a deep copy of a slice of transcript items.
func CloneItems(items []Item) []Item {
	if items == nil {
		return nil
	}
	out := make([]Item, len(items))
	for i, it := range items {
		out[i] = CloneItem(it)
	}
	return out
}
