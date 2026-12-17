package sources

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TokenTotals holds aggregated token counts broken down by billing category.
type TokenTotals struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
	Reasoning  int64 `json:"reasoning"`
	Total      int64 `json:"total"`
}

// UsageSnapshot holds daily and session token counts and estimated USD costs.
type UsageSnapshot struct {
	TodayTokens    TokenTotals `json:"todayTokens"`
	TodayCostUSD   float64     `json:"todayCostUsd"`
	SessionTokens  TokenTotals `json:"sessionTokens"`
	SessionCostUSD float64     `json:"sessionCostUsd"`
	SourceFile     string      `json:"sourceFile,omitempty"`
}

// UsageCacheDocument matches the subset of T3 Code's usage-scan-cache-v*.json used for aggregation.
type UsageCacheDocument struct {
	Models json.RawMessage                `json:"models"`
	Files  map[string]UsageCacheFileEntry `json:"files"`
}

// UsageCacheFileEntry holds compact per-turn token tuples inside a usage cache file.
type UsageCacheFileEntry struct {
	Records [][]any `json:"r"`
}

// ModelRateEntry holds per-token pricing in USD from usage-model-rates.json.
type ModelRateEntry struct {
	InputCostPerToken         float64 `json:"input_cost_per_token"`
	OutputCostPerToken        float64 `json:"output_cost_per_token"`
	CacheReadInputTokenCost   float64 `json:"cache_read_input_token_cost"`
	CacheCreateInputTokenCost float64 `json:"cache_creation_input_token_cost"`
}

type modelRatesFile struct {
	Document map[string]ModelRateEntry `json:"document"`
}

type cachedUsageEntry struct {
	path           string
	mtimeNs        int64
	size           int64
	ratesMtimeNs   int64
	dayKey         int
	sessionStartMs int64
	snapshot       UsageSnapshot
}

// UsageReader caches aggregated usage snapshots by file mtime, size, local day, and session start.
type UsageReader struct {
	mu    sync.Mutex
	entry *cachedUsageEntry
}

var usageCacheFilenameRe = regexp.MustCompile(`^usage-scan-cache-v(\d+)\.json$`)

// FindLatestUsageCacheFile returns the highest-versioned usage-scan-cache-v*.json in userDataDir.
func FindLatestUsageCacheFile(userDataDir string) string {
	entries, err := os.ReadDir(userDataDir)
	if err != nil {
		return ""
	}

	latestVersion := -1
	latestFile := ""
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		matches := usageCacheFilenameRe.FindStringSubmatch(entry.Name())
		if len(matches) != 2 {
			continue
		}
		version, err := strconv.Atoi(matches[1])
		if err != nil || version <= latestVersion {
			continue
		}
		latestVersion = version
		latestFile = filepath.Join(userDataDir, entry.Name())
	}
	return latestFile
}

// Read returns token and cost totals from T3 Code's local usage cache, reusing cached aggregates when unchanged.
func (r *UsageReader) Read(userDataDir string, sessionStartMs, nowMs int64) UsageSnapshot {
	cachePath := FindLatestUsageCacheFile(userDataDir)
	if cachePath == "" {
		return UsageSnapshot{}
	}

	info, err := os.Stat(cachePath)
	if err != nil {
		return UsageSnapshot{SourceFile: cachePath}
	}

	ratesPath := filepath.Join(userDataDir, "usage-model-rates.json")
	var ratesMtimeNs int64 = -1
	if ratesInfo, statErr := os.Stat(ratesPath); statErr == nil {
		ratesMtimeNs = ratesInfo.ModTime().UnixNano()
	}

	dayKey := localDayKey(nowMs)

	r.mu.Lock()
	if r.entry != nil &&
		r.entry.path == cachePath &&
		r.entry.mtimeNs == info.ModTime().UnixNano() &&
		r.entry.size == info.Size() &&
		r.entry.ratesMtimeNs == ratesMtimeNs &&
		r.entry.dayKey == dayKey &&
		r.entry.sessionStartMs == sessionStartMs {
		snap := r.entry.snapshot
		r.mu.Unlock()
		return snap
	}
	r.mu.Unlock()

	rawCache, err := os.ReadFile(cachePath) //nolint:gosec // local T3 userdata cache path
	if err != nil {
		return UsageSnapshot{SourceFile: cachePath}
	}

	var cacheDoc UsageCacheDocument
	if err := json.Unmarshal(rawCache, &cacheDoc); err != nil {
		return UsageSnapshot{SourceFile: cachePath}
	}

	rates := make(map[string]ModelRateEntry)
	if ratesMtimeNs >= 0 {
		if rawRates, err := os.ReadFile(ratesPath); err == nil { //nolint:gosec // local T3 userdata rates path
			var parsed modelRatesFile
			if json.Unmarshal(rawRates, &parsed) == nil && parsed.Document != nil {
				rates = parsed.Document
			}
		}
	}

	snap := AggregateUsageDocument(cacheDoc, rates, nowMs, sessionStartMs, cachePath)

	r.mu.Lock()
	r.entry = &cachedUsageEntry{
		path:           cachePath,
		mtimeNs:        info.ModTime().UnixNano(),
		size:           info.Size(),
		ratesMtimeNs:   ratesMtimeNs,
		dayKey:         dayKey,
		sessionStartMs: sessionStartMs,
		snapshot:       snap,
	}
	r.mu.Unlock()

	return snap
}

// Clear resets the cached snapshot.
func (r *UsageReader) Clear() {
	r.mu.Lock()
	r.entry = nil
	r.mu.Unlock()
}

// AggregateUsageDocument sums today's and session token counts and USD costs from parsed documents.
func AggregateUsageDocument(
	cacheDoc UsageCacheDocument,
	rates map[string]ModelRateEntry,
	nowMs int64,
	sessionStartMs int64,
	sourceFile string,
) UsageSnapshot {
	now := time.UnixMilli(nowMs)
	startOfDayMs := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()

	models := parseModelsMap(cacheDoc.Models)
	rateCache := make(map[string]*ModelRateEntry)

	var today, session TokenTotals
	var todayCost, sessionCost float64

	for _, fileEntry := range cacheDoc.Files {
		for _, rec := range fileEntry.Records {
			if len(rec) < 8 {
				continue
			}

			ts := toNonNegInt64(rec[0])
			if ts < startOfDayMs && ts < sessionStartMs {
				continue
			}

			modelIdx := int(toNonNegInt64(rec[1]))
			input := toNonNegInt64(rec[3])
			cacheRead := toNonNegInt64(rec[4])
			cacheWrite := toNonNegInt64(rec[5])
			output := toNonNegInt64(rec[6])
			reasoning := toNonNegInt64(rec[7])

			var rate *ModelRateEntry
			if modelName := models[modelIdx]; modelName != "" {
				if cached, ok := rateCache[modelName]; ok {
					rate = cached
				} else {
					rate = lookupModelRate(rates, modelName)
					rateCache[modelName] = rate
				}
			}

			cost := computeTurnCost(rate, input, cacheRead, cacheWrite, output, reasoning)

			if ts >= startOfDayMs {
				today.Input += input
				today.Output += output
				today.CacheRead += cacheRead
				today.CacheWrite += cacheWrite
				today.Reasoning += reasoning
				todayCost += cost
			}

			if ts >= sessionStartMs {
				session.Input += input
				session.Output += output
				session.CacheRead += cacheRead
				session.CacheWrite += cacheWrite
				session.Reasoning += reasoning
				sessionCost += cost
			}
		}
	}

	today.Total = today.Input + today.Output + today.CacheRead + today.CacheWrite + today.Reasoning
	session.Total = session.Input + session.Output + session.CacheRead + session.CacheWrite + session.Reasoning

	return UsageSnapshot{
		TodayTokens:    today,
		TodayCostUSD:   todayCost,
		SessionTokens:  session,
		SessionCostUSD: sessionCost,
		SourceFile:     sourceFile,
	}
}

func parseModelsMap(raw json.RawMessage) map[int]string {
	out := make(map[int]string)
	if len(raw) == 0 {
		return out
	}

	var asSlice []string
	if json.Unmarshal(raw, &asSlice) == nil {
		for i, name := range asSlice {
			out[i] = name
		}
		return out
	}

	var asMap map[string]string
	if json.Unmarshal(raw, &asMap) == nil {
		for k, name := range asMap {
			if idx, err := strconv.Atoi(k); err == nil {
				out[idx] = name
			}
		}
	}
	return out
}

func lookupModelRate(rates map[string]ModelRateEntry, modelName string) *ModelRateEntry {
	if direct, ok := rates[modelName]; ok {
		return &direct
	}
	lower := strings.ToLower(modelName)
	suffix := "/" + lower
	for k, v := range rates {
		kl := strings.ToLower(k)
		if kl == lower || strings.HasSuffix(kl, suffix) {
			entry := v
			return &entry
		}
	}
	return nil
}

func computeTurnCost(rate *ModelRateEntry, input, cacheRead, cacheWrite, output, reasoning int64) float64 {
	if rate == nil {
		return 0
	}
	return float64(input)*safeRate(rate.InputCostPerToken) +
		float64(output+reasoning)*safeRate(rate.OutputCostPerToken) +
		float64(cacheRead)*safeRate(rate.CacheReadInputTokenCost) +
		float64(cacheWrite)*safeRate(rate.CacheCreateInputTokenCost)
}

func safeRate(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return v
}

func toNonNegInt64(v any) int64 {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
			return 0
		}
		return int64(n)
	case int64:
		if n < 0 {
			return 0
		}
		return n
	case int:
		if n < 0 {
			return 0
		}
		return int64(n)
	default:
		return 0
	}
}

func localDayKey(nowMs int64) int {
	t := time.UnixMilli(nowMs)
	return t.Year()*10_000 + int(t.Month())*100 + t.Day()
}
