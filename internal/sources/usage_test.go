package sources_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jakubwarkusz/t3cord/internal/sources"
)

func TestAggregateUsageDocument(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC).UnixMilli()
	sessionStart := time.Date(2026, 12, 8, 17, 30, 0, 0, time.UTC).UnixMilli()
	earlierToday := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC).UnixMilli()
	yesterday := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC).UnixMilli()

	doc := sources.UsageCacheDocument{
		Models: json.RawMessage(`{"0":"claude-opus"}`),
		Files: map[string]sources.UsageCacheFileEntry{
			"session-a": {
				Records: [][]any{
					{float64(yesterday), float64(0), float64(0), float64(5_000), float64(0), float64(0), float64(1_000), float64(0)},
					{float64(earlierToday), float64(0), float64(0), float64(1_000), float64(2_000), float64(0), float64(500), float64(0)},
					{float64(now - 60_000), float64(0), float64(0), float64(2_000), float64(0), float64(1_000), float64(1_000), float64(500)},
				},
			},
		},
	}

	rates := map[string]sources.ModelRateEntry{
		"claude-opus": {
			InputCostPerToken:         0.000_01,
			OutputCostPerToken:        0.000_05,
			CacheReadInputTokenCost:   0.000_001,
			CacheCreateInputTokenCost: 0.000_012,
		},
	}

	snap := sources.AggregateUsageDocument(doc, rates, now, sessionStart, "/mock/usage.json")
	if snap.TodayTokens.Total != 8_000 {
		t.Fatalf("TodayTokens.Total = %d, want 8000", snap.TodayTokens.Total)
	}
	if snap.SessionTokens.Total != 4_500 {
		t.Fatalf("SessionTokens.Total = %d, want 4500", snap.SessionTokens.Total)
	}
	if math.Abs(snap.SessionCostUSD-0.107) > 1e-6 {
		t.Fatalf("SessionCostUSD = %f, want 0.107", snap.SessionCostUSD)
	}
	if math.Abs(snap.TodayCostUSD-0.144) > 1e-6 {
		t.Fatalf("TodayCostUSD = %f, want 0.144", snap.TodayCostUSD)
	}
}

func TestUsageReaderCachesAndInvalidates(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	now := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC).UnixMilli()
	cachePath := filepath.Join(dir, "usage-scan-cache-v17.json")

	writeCache := func(records [][]any) {
		t.Helper()
		payload, err := json.Marshal(map[string]any{
			"models": map[string]string{"0": "claude-opus"},
			"files":  map[string]any{"a": map[string]any{"r": records}},
		})
		if err != nil {
			t.Fatalf("marshal cache: %v", err)
		}
		if err := os.WriteFile(cachePath, payload, 0o600); err != nil {
			t.Fatalf("write cache: %v", err)
		}
	}

	writeCache([][]any{{now - 1_000, 0, 0, 1_000, 0, 0, 500, 0}})

	var reader sources.UsageReader
	first := reader.Read(t.Context(), dir, now-60_000, now)
	second := reader.Read(t.Context(), dir, now-60_000, now)
	if first.TodayTokens.Total != 1_500 || second.TodayTokens.Total != 1_500 {
		t.Fatalf("cached totals = (%d, %d), want (1500, 1500)", first.TodayTokens.Total, second.TodayTokens.Total)
	}

	writeCache([][]any{
		{now - 1_000, 0, 0, 1_000, 0, 0, 500, 0},
		{now, 0, 0, 2_000, 0, 0, 500, 0},
	})

	third := reader.Read(t.Context(), dir, now-60_000, now)
	if third.TodayTokens.Total != 4_000 {
		t.Fatalf("updated total = %d, want 4000", third.TodayTokens.Total)
	}
}

func TestUsageReaderCombinesAntigravityCache(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC).UnixMilli()

	scanPayload, err := json.Marshal(map[string]any{
		"models": []string{"claude-opus"},
		"files": map[string]any{
			"claude.jsonl": map[string]any{
				"r": [][]any{{now - 2_000, 0, 0, 1_000, 500, 0, 250, 0}},
				"t": [][]any{{now - 1_500, 0, 0, 100, 0, 0, 50, 0}},
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal scan cache: %v", err)
	}
	if writeErr := os.WriteFile(filepath.Join(dir, "usage-scan-cache-v19.json"), scanPayload, 0o600); writeErr != nil {
		t.Fatalf("write scan cache: %v", writeErr)
	}

	agPayload, err := json.Marshal(map[string]any{
		"version": 2,
		"strings": []string{"gemini-4-neon", "conv-1"},
		"databases": map[string]any{
			"conv-1.db": map[string]any{
				"c": [][]any{{now - 1_000, 0, 1, 2_000, 1_000, 0, 500, 250, "antigravity:1"}},
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal antigravity cache: %v", err)
	}
	if writeErr := os.WriteFile(filepath.Join(dir, "usage-antigravity-cache-v1.json"), agPayload, 0o600); writeErr != nil {
		t.Fatalf("write antigravity cache: %v", writeErr)
	}

	var reader sources.UsageReader
	snap := reader.Read(t.Context(), dir, now-60_000, now)
	if snap.TodayTokens.Total != 5_650 {
		t.Fatalf("combined TodayTokens.Total = %d, want 5650", snap.TodayTokens.Total)
	}
}
