// Package meter tracks token usage, cache hit rates, USD cost, and elapsed
// time, formatting the per-turn status line appended to the model's context.
package meter

import (
	"fmt"
	"strings"
	"time"
)

// Rates defines USD-per-token pricing for a model.
type Rates struct {
	Input       float64
	CachedInput float64
	CacheWrite  float64
	Output      float64
	LongAbove   int64
	Long        *Rates
}

func perMillion(inp, cached, write, out float64) Rates {
	return Rates{
		Input:       inp / 1e6,
		CachedInput: cached / 1e6,
		CacheWrite:  write / 1e6,
		Output:      out / 1e6,
	}
}

// DefaultPricing returns a copy of the built-in model pricing table aligned
// with FreeHand's runtime/agent.py.
func DefaultPricing() map[string]Rates {
	gpt6AstraLong := perMillion(20, 2, 25, 75)
	gpt6Astra := perMillion(10, 1, 12.5, 50)
	gpt6Astra.LongAbove = 272_000
	gpt6Astra.Long = &gpt6AstraLong

	return map[string]Rates{
		"gpt-6-astra":       gpt6Astra,
		"gpt-6-sol":         perMillion(2, 0.20, 2.50, 10),
		"gpt-6-luna":        perMillion(0.10, 0.01, 0.125, 0.50),
		"claude-opus-5-5":   perMillion(4, 0.20, 5, 20),
		"claude-sonnet-5-5": perMillion(2, 0.20, 2.50, 10),
		"claude-haiku-5-5":  perMillion(0.10, 0.01, 0.125, 0.50),
		"gemini-4-neon":     perMillion(3.00, 0.15, 3.00, 15.00),
		"gemini-4-hydrogen": perMillion(1.50, 0.075, 1.50, 7.50),
		"gemini-4-carbon":   perMillion(2.00, 0.10, 2.00, 10.00),
		"gemini-4-argon":    perMillion(2.00, 0.10, 2.00, 10.00),
		"gemini-2.5-pro":    perMillion(1.25, 0.125, 1.25, 10),
		"gemini-2.5-flash":  perMillion(0.30, 0.03, 0.30, 2.50),
		"deepseek-v4-pro":   perMillion(0.66, 0.022, 0.66, 1.98),
	}
}

// BaseModel strips provider/gateway prefixes and version suffixes to normalize
// a model name for pricing lookup.
func BaseModel(model string) string {
	name := strings.SplitN(strings.TrimSpace(model), "@", 2)[0]
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name = strings.SplitN(name, ":", 2)[0]
	low := strings.ToLower(name)
	for _, fam := range []string{"gpt-", "claude-", "gemini-", "deepseek-"} {
		if idx := strings.Index(low, fam); idx >= 0 {
			return low[idx:]
		}
	}
	return low
}

// Usage captures token counts reported by a single model turn.
type Usage struct {
	InputTokens       int64
	CachedInputTokens int64
	CacheWriteTokens  int64
	OutputTokens      int64
}

// Meter accumulates session token and cost telemetry.
type Meter struct {
	startedAt         time.Time
	pricing           map[string]Rates
	turn              int
	inputTokens       int64
	cachedInputTokens int64
	outputTokens      int64
	lastContextTokens int64
	costUSD           float64
	hasPricing        bool
}

// New creates a Meter initialized with the built-in pricing table.
func New() *Meter {
	return &Meter{
		startedAt: time.Now(),
		pricing:   DefaultPricing(),
	}
}

// Snapshot holds persisted counter state used to rehydrate a Meter when
// resuming or forking a session.
type Snapshot struct {
	Turn              int
	InputTokens       int64
	CachedInputTokens int64
	OutputTokens      int64
	LastContextTokens int64
	CostUSD           float64
}

// NewFromSnapshot creates a Meter hydrated with prior session accounting so
// resumed and forked sessions preserve turn counts, token totals, and cost.
func NewFromSnapshot(snap Snapshot) *Meter {
	m := New()
	m.turn = snap.Turn
	m.inputTokens = snap.InputTokens
	m.cachedInputTokens = snap.CachedInputTokens
	m.outputTokens = snap.OutputTokens
	m.lastContextTokens = snap.LastContextTokens
	m.costUSD = snap.CostUSD
	m.hasPricing = snap.CostUSD > 0
	return m
}

// Record updates cumulative counters for one model turn and returns the
// incremental cost (if pricing is known for model).
func (m *Meter) Record(model string, u Usage) float64 {
	m.turn++
	m.inputTokens += u.InputTokens
	m.cachedInputTokens += u.CachedInputTokens
	m.outputTokens += u.OutputTokens
	m.lastContextTokens = u.InputTokens + u.CachedInputTokens + u.CacheWriteTokens

	rates, ok := m.pricing[BaseModel(model)]
	if !ok {
		return 0
	}
	m.hasPricing = true
	if rates.Long != nil && rates.LongAbove > 0 && m.lastContextTokens > rates.LongAbove {
		rates = *rates.Long
	}

	uncached := u.InputTokens - u.CachedInputTokens
	if uncached < 0 {
		uncached = 0
	}
	delta := float64(uncached)*rates.Input +
		float64(u.CachedInputTokens)*rates.CachedInput +
		float64(u.CacheWriteTokens)*rates.CacheWrite +
		float64(u.OutputTokens)*rates.Output
	m.costUSD += delta
	return delta
}

// CostUSD returns cumulative USD cost.
func (m *Meter) CostUSD() float64 { return m.costUSD }

// Turn returns the number of recorded turns.
func (m *Meter) Turn() int { return m.turn }

// LastContextTokens returns the context size of the most recent model call.
func (m *Meter) LastContextTokens() int64 { return m.lastContextTokens }

// StatusLine formats the compact one-line meter appended to the model after each turn.
func (m *Meter) StatusLine(contextWindow int) string {
	elapsed := time.Since(m.startedAt).Round(100 * time.Millisecond)

	var ctxPart string
	if contextWindow > 0 {
		pct := float64(m.lastContextTokens) / float64(contextWindow) * 100
		ctxPart = fmt.Sprintf("context %s/%s (%.0f%%)", formatCount(m.lastContextTokens), formatCount(int64(contextWindow)), pct)
	} else {
		ctxPart = fmt.Sprintf("context %s", formatCount(m.lastContextTokens))
	}

	var cachePart string
	if m.inputTokens > 0 && m.cachedInputTokens > 0 {
		pct := float64(m.cachedInputTokens) / float64(m.inputTokens) * 100
		cachePart = fmt.Sprintf(" (%.0f%% cached)", pct)
	}

	parts := []string{
		fmt.Sprintf("turn %d", m.turn),
		ctxPart,
		fmt.Sprintf("tokens in %s%s / out %s", formatCount(m.inputTokens), cachePart, formatCount(m.outputTokens)),
	}
	if m.hasPricing {
		parts = append(parts, fmt.Sprintf("cost $%.4f", m.costUSD))
	}
	parts = append(parts, fmt.Sprintf("elapsed %s", elapsed))
	return "[meter] " + strings.Join(parts, " | ")
}

func formatCount(n int64) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.2fM", float64(n)/1e6)
	}
	if n >= 1_000 {
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprintf("%d", n)
}
