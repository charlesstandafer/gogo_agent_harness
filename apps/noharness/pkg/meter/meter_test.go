package meter_test

import (
	"strings"
	"testing"

	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/meter"
)

func TestMeterRecordAndStatusLine(t *testing.T) {
	t.Parallel()

	m := meter.New()
	cost := m.Record("google/gemini-4-hydrogen:latest", meter.Usage{
		InputTokens:       10_000,
		CachedInputTokens: 6_000,
		OutputTokens:      1_000,
	})
	if cost <= 0 {
		t.Fatalf("expected positive cost, got %f", cost)
	}
	line := m.StatusLine(200_000)
	for _, want := range []string{"[meter]", "turn 1", "context", "60% cached", "cost $", "elapsed"} {
		if !strings.Contains(line, want) {
			t.Fatalf("status line %q missing %q", line, want)
		}
	}
}
