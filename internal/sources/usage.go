package sources

import (
	"bufio"
	"encoding/json"
	"io"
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

type usageTurn struct {
	ts         int64
	modelIdx   int
	modelName  string
	input      int64
	cacheRead  int64
	cacheWrite int64
	output     int64
	reasoning  int64
}

type fileStatKey struct {
	path    string
	mtimeNs int64
	size    int64
}

type cachedUsageEntry struct {
	scan           fileStatKey
	antigravity    fileStatKey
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

var (
	usageCacheFilenameRe            = regexp.MustCompile(`^usage-scan-cache-v(\d+)\.json$`)
	antigravityUsageCacheFilenameRe = regexp.MustCompile(`^usage-antigravity-cache-v(\d+)\.json$`)
)

// FindLatestUsageCacheFile returns the highest-versioned usage-scan-cache-v*.json in userDataDir.
func FindLatestUsageCacheFile(userDataDir string) string {
	return findLatestVersionedFile(userDataDir, usageCacheFilenameRe)
}

// FindLatestAntigravityUsageCacheFile returns the highest-versioned usage-antigravity-cache-v*.json in userDataDir.
func FindLatestAntigravityUsageCacheFile(userDataDir string) string {
	return findLatestVersionedFile(userDataDir, antigravityUsageCacheFilenameRe)
}

func findLatestVersionedFile(userDataDir string, pattern *regexp.Regexp) string {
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
		matches := pattern.FindStringSubmatch(entry.Name())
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

func statFileKey(path string) fileStatKey {
	if path == "" {
		return fileStatKey{}
	}
	info, err := os.Stat(path)
	if err != nil {
		return fileStatKey{path: path}
	}
	return fileStatKey{
		path:    path,
		mtimeNs: info.ModTime().UnixNano(),
		size:    info.Size(),
	}
}

// Read returns token and cost totals from T3 Code's local usage caches, reusing cached aggregates when unchanged.
func (r *UsageReader) Read(userDataDir string, sessionStartMs, nowMs int64) UsageSnapshot {
	scanKey := statFileKey(FindLatestUsageCacheFile(userDataDir))
	agKey := statFileKey(FindLatestAntigravityUsageCacheFile(userDataDir))

	sourceFile := scanKey.path
	if sourceFile == "" {
		sourceFile = agKey.path
	}
	if sourceFile == "" {
		return UsageSnapshot{}
	}

	ratesPath := filepath.Join(userDataDir, "usage-model-rates.json")
	var ratesMtimeNs int64 = -1
	if ratesInfo, statErr := os.Stat(ratesPath); statErr == nil {
		ratesMtimeNs = ratesInfo.ModTime().UnixNano()
	}

	dayKey := localDayKey(nowMs)

	r.mu.Lock()
	if r.entry != nil &&
		r.entry.scan == scanKey &&
		r.entry.antigravity == agKey &&
		r.entry.ratesMtimeNs == ratesMtimeNs &&
		r.entry.dayKey == dayKey &&
		r.entry.sessionStartMs == sessionStartMs {
		snap := r.entry.snapshot
		r.mu.Unlock()
		return snap
	}
	r.mu.Unlock()

	startOfDayMs := startOfLocalDayMs(nowMs)
	minCutoffMs := min(startOfDayMs, sessionStartMs)

	var turns []usageTurn
	if scanKey.path != "" && scanKey.size > 0 {
		if scanTurns, err := streamUsageCache(scanKey.path, "models", "files", "r", minCutoffMs); err == nil {
			turns = append(turns, scanTurns...)
		}
	}
	if agKey.path != "" && agKey.size > 0 {
		if agTurns, err := streamUsageCache(agKey.path, "strings", "databases", "c", minCutoffMs); err == nil {
			turns = append(turns, agTurns...)
		}
	}

	var rates map[string]ModelRateEntry
	if ratesMtimeNs >= 0 && len(turns) > 0 {
		needed := collectNeededModels(turns)
		if len(needed) > 0 {
			if loaded, loadErr := streamModelRates(ratesPath, needed); loadErr == nil {
				rates = loaded
			}
		}
	}

	snap := aggregateTurns(turns, rates, startOfDayMs, sessionStartMs, sourceFile)

	r.mu.Lock()
	r.entry = &cachedUsageEntry{
		scan:           scanKey,
		antigravity:    agKey,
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
	startOfDayMs := startOfLocalDayMs(nowMs)
	minCutoffMs := min(startOfDayMs, sessionStartMs)
	models := parseModelsMap(cacheDoc.Models)

	var turns []usageTurn
	for _, fileEntry := range cacheDoc.Files {
		for _, rec := range fileEntry.Records {
			if len(rec) < 8 {
				continue
			}
			ts := toNonNegInt64(rec[0])
			if ts < minCutoffMs {
				continue
			}
			modelIdx := int(toNonNegInt64(rec[1]))
			turns = append(turns, usageTurn{
				ts:         ts,
				modelIdx:   modelIdx,
				modelName:  models[modelIdx],
				input:      toNonNegInt64(rec[3]),
				cacheRead:  toNonNegInt64(rec[4]),
				cacheWrite: toNonNegInt64(rec[5]),
				output:     toNonNegInt64(rec[6]),
				reasoning:  toNonNegInt64(rec[7]),
			})
		}
	}

	return aggregateTurns(turns, rates, startOfDayMs, sessionStartMs, sourceFile)
}

func aggregateTurns(
	turns []usageTurn,
	rates map[string]ModelRateEntry,
	startOfDayMs int64,
	sessionStartMs int64,
	sourceFile string,
) UsageSnapshot {
	rateCache := make(map[string]*ModelRateEntry)

	var today, session TokenTotals
	var todayCost, sessionCost float64

	for _, t := range turns {
		var rate *ModelRateEntry
		if t.modelName != "" {
			if cached, ok := rateCache[t.modelName]; ok {
				rate = cached
			} else {
				rate = lookupModelRate(rates, t.modelName)
				rateCache[t.modelName] = rate
			}
		}

		cost := computeTurnCost(rate, t.input, t.cacheRead, t.cacheWrite, t.output, t.reasoning)

		if t.ts >= startOfDayMs {
			today.Input += t.input
			today.Output += t.output
			today.CacheRead += t.cacheRead
			today.CacheWrite += t.cacheWrite
			today.Reasoning += t.reasoning
			todayCost += cost
		}

		if t.ts >= sessionStartMs {
			session.Input += t.input
			session.Output += t.output
			session.CacheRead += t.cacheRead
			session.CacheWrite += t.cacheWrite
			session.Reasoning += t.reasoning
			sessionCost += cost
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

func streamUsageCache(path, modelsKey, entriesKey, recordsKey string, minCutoffMs int64) ([]usageTurn, error) {
	f, err := os.Open(path) //nolint:gosec // local T3 userdata cache path
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil {
			return
		}
	}()

	dec := json.NewDecoder(bufio.NewReaderSize(f, 32*1024))
	if err := expectDelim(dec, '{'); err != nil {
		return nil, err
	}

	models := make(map[int]string)
	var turns []usageTurn

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, io.ErrUnexpectedEOF
		}

		switch key {
		case modelsKey:
			var raw json.RawMessage
			if err := dec.Decode(&raw); err != nil {
				return nil, err
			}
			models = parseModelsMap(raw)
		case entriesKey:
			if err := streamUsageEntries(dec, recordsKey, minCutoffMs, &turns); err != nil {
				return nil, err
			}
		default:
			if err := skipJSONValue(dec); err != nil {
				return nil, err
			}
		}
	}

	for i := range turns {
		turns[i].modelName = models[turns[i].modelIdx]
	}

	return turns, nil
}

func streamUsageEntries(dec *json.Decoder, recordsKey string, minCutoffMs int64, turns *[]usageTurn) error {
	if err := expectDelim(dec, '{'); err != nil {
		return err
	}

	for dec.More() {
		if _, err := dec.Token(); err != nil {
			return err
		}
		if err := streamUsageFileEntry(dec, recordsKey, minCutoffMs, turns); err != nil {
			return err
		}
	}

	return expectDelim(dec, '}')
}

func streamUsageFileEntry(dec *json.Decoder, recordsKey string, minCutoffMs int64, turns *[]usageTurn) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return nil
	}

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := keyTok.(string)
		if !ok {
			return io.ErrUnexpectedEOF
		}
		if key == recordsKey {
			if err := streamUsageRecords(dec, minCutoffMs, turns); err != nil {
				return err
			}
		} else {
			if err := skipJSONValue(dec); err != nil {
				return err
			}
		}
	}

	return expectDelim(dec, '}')
}

func streamUsageRecords(dec *json.Decoder, minCutoffMs int64, turns *[]usageTurn) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '[' {
		return nil
	}

	for dec.More() {
		if err := streamSingleRecord(dec, minCutoffMs, turns); err != nil {
			return err
		}
	}

	return expectDelim(dec, ']')
}

func streamSingleRecord(dec *json.Decoder, minCutoffMs int64, turns *[]usageTurn) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '[' {
		return nil
	}

	var nums [8]int64
	idx := 0
	keep := true

	for dec.More() {
		if !keep || idx >= 8 {
			if err := skipJSONValue(dec); err != nil {
				return err
			}
			idx++
			continue
		}

		elem, err := dec.Token()
		if err != nil {
			return err
		}
		if d, isDelim := elem.(json.Delim); isDelim {
			if err := skipRemainingContainer(dec, d); err != nil {
				return err
			}
			idx++
			continue
		}

		nums[idx] = toNonNegInt64(elem)
		if idx == 0 && nums[0] < minCutoffMs {
			keep = false
		}
		idx++
	}

	if err := expectDelim(dec, ']'); err != nil {
		return err
	}

	if keep && idx >= 8 {
		*turns = append(*turns, usageTurn{
			ts:         nums[0],
			modelIdx:   int(nums[1]),
			input:      nums[3],
			cacheRead:  nums[4],
			cacheWrite: nums[5],
			output:     nums[6],
			reasoning:  nums[7],
		})
	}
	return nil
}

func streamModelRates(path string, neededLower map[string]struct{}) (map[string]ModelRateEntry, error) {
	f, err := os.Open(path) //nolint:gosec // local T3 userdata rates path
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil {
			return
		}
	}()

	dec := json.NewDecoder(bufio.NewReaderSize(f, 32*1024))
	if err := expectDelim(dec, '{'); err != nil {
		return nil, err
	}

	rates := make(map[string]ModelRateEntry, len(neededLower))

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, io.ErrUnexpectedEOF
		}
		if key != "document" {
			if err := skipJSONValue(dec); err != nil {
				return nil, err
			}
			continue
		}

		if err := expectDelim(dec, '{'); err != nil {
			return nil, err
		}
		for dec.More() {
			modelKeyTok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			modelKey, ok := modelKeyTok.(string)
			if !ok {
				return nil, io.ErrUnexpectedEOF
			}
			if matchesNeededModel(modelKey, neededLower) {
				var entry ModelRateEntry
				if err := dec.Decode(&entry); err != nil {
					return nil, err
				}
				rates[modelKey] = entry
			} else {
				if err := skipJSONValue(dec); err != nil {
					return nil, err
				}
			}
		}
		if err := expectDelim(dec, '}'); err != nil {
			return nil, err
		}
	}

	return rates, nil
}

func collectNeededModels(turns []usageTurn) map[string]struct{} {
	needed := make(map[string]struct{})
	for _, t := range turns {
		if t.modelName != "" {
			needed[strings.ToLower(t.modelName)] = struct{}{}
		}
	}
	return needed
}

func matchesNeededModel(rateKey string, neededLower map[string]struct{}) bool {
	kl := strings.ToLower(rateKey)
	if _, ok := neededLower[kl]; ok {
		return true
	}
	for target := range neededLower {
		if strings.HasSuffix(kl, "/"+target) {
			return true
		}
	}
	return false
}

func expectDelim(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != want {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func skipJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	return skipRemainingContainer(dec, d)
}

func skipRemainingContainer(dec *json.Decoder, openDelim json.Delim) error {
	if openDelim != '{' && openDelim != '[' {
		return nil
	}
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		if d, ok := tok.(json.Delim); ok {
			switch d {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
		}
	}
	return nil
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

func startOfLocalDayMs(nowMs int64) int64 {
	now := time.UnixMilli(nowMs)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
}

func localDayKey(nowMs int64) int {
	t := time.UnixMilli(nowMs)
	return t.Year()*10_000 + int(t.Month())*100 + t.Day()
}
