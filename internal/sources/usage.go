package sources

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	Provider    string  `json:"p"`
	Records     [][]any `json:"r"`
	TailRecords [][]any `json:"t"`
}

// ModelRateEntry holds per-token pricing in USD from usage-model-rates.json.
type ModelRateEntry struct {
	InputCostPerToken         float64 `json:"input_cost_per_token"`
	OutputCostPerToken        float64 `json:"output_cost_per_token"`
	CacheReadInputTokenCost   float64 `json:"cache_read_input_token_cost"`
	CacheCreateInputTokenCost float64 `json:"cache_creation_input_token_cost"`
}

type usageTurn struct {
	ts           int64
	modelIdx     int
	modelName    string
	sessionIdx   int
	sessionID    string
	nativeTurnID string
	input        int64
	cacheRead    int64
	cacheWrite   int64
	output       int64
	reasoning    int64
}

func (t usageTurn) total() int64 {
	return t.input + t.cacheRead + t.cacheWrite + t.output + t.reasoning
}

func (t *usageTurn) splitCodexOutput() {
	t.reasoning = min(t.output, t.reasoning)
	t.output -= t.reasoning
}

type fileStatKey struct {
	path    string
	mtimeNs int64
	size    int64
}

type usageSourceKeys struct {
	scan        fileStatKey
	antigravity fileStatKey
	rates       fileStatKey
}

type cachedUsageEntry struct {
	keys           usageSourceKeys
	codex          *cachedCodexUsage
	dayStartMs     int64
	sessionStartMs int64
	fileCutoffMs   int64
	fileTurns      []usageTurn
	rateModels     map[string]struct{}
	rates          map[string]ModelRateEntry
	snapshot       UsageSnapshot
}

// UsageReader caches usage snapshots while the inputs and aggregation windows are unchanged.
type UsageReader struct {
	mu    sync.Mutex
	entry *cachedUsageEntry
	codex *cachedCodexUsage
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

// Read returns token and cost totals from T3 Code's usage caches and Codex turn data.
func (r *UsageReader) Read(ctx context.Context, userDataDir string, sessionStartMs, nowMs int64) UsageSnapshot {
	return r.read(ctx, nil, userDataDir, sessionStartMs, nowMs)
}

// ReadFromDB returns usage totals using the caller's open database for Codex turns.
// It limits SQLite refreshes while the same database and cutoff window are in use.
func (r *UsageReader) ReadFromDB(ctx context.Context, db *sql.DB, userDataDir string, sessionStartMs, nowMs int64) UsageSnapshot {
	return r.read(ctx, db, userDataDir, sessionStartMs, nowMs)
}

func (r *UsageReader) read(ctx context.Context, db *sql.DB, userDataDir string, sessionStartMs, nowMs int64) UsageSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()

	keys := usageSourceKeys{
		scan:        statFileKey(FindLatestUsageCacheFile(userDataDir)),
		antigravity: statFileKey(FindLatestAntigravityUsageCacheFile(userDataDir)),
		rates:       statFileKey(filepath.Join(userDataDir, "usage-model-rates.json")),
	}
	dayStartMs := startOfLocalDayMs(nowMs)
	cutoffMs := min(dayStartMs, sessionStartMs)
	codex := r.readCodexUsage(ctx, db, userDataDir, cutoffMs, nowMs)
	previous := r.entry
	if previous != nil && previous.keys == keys && previous.codex == codex &&
		previous.dayStartMs == dayStartMs && previous.sessionStartMs == sessionStartMs {
		return previous.snapshot
	}

	fileCutoffMs := cutoffMs
	var dbTurns []codexUsageTurn
	if codex != nil {
		dbTurns = codex.turnsSince(cutoffMs)
		for _, turn := range dbTurns {
			if turn.startMs > 0 {
				// Requests before midnight can be part of a turn completed today.
				fileCutoffMs = min(fileCutoffMs, turn.startMs)
			}
		}
	}

	var fileTurns []usageTurn
	if previous != nil && previous.keys.scan == keys.scan && previous.keys.antigravity == keys.antigravity &&
		previous.fileCutoffMs == fileCutoffMs {
		fileTurns = previous.fileTurns
	} else {
		fileTurns = readUsageCacheTurns(keys, fileCutoffMs)
	}

	sourceFile := keys.scan.path
	if sourceFile == "" {
		sourceFile = keys.antigravity.path
	}
	turns := fileTurns
	if len(dbTurns) > 0 {
		turns = mergeCodexUsageTurns(fileTurns, dbTurns)
		if len(fileTurns) == 0 {
			sourceFile = DatabasePath(userDataDir)
		}
	}

	var rates map[string]ModelRateEntry
	rateModels := collectNeededModels(turns)
	if previous != nil && previous.keys.rates == keys.rates && maps.Equal(previous.rateModels, rateModels) {
		rates = previous.rates
	} else if keys.rates.size > 0 && len(rateModels) > 0 {
		if loaded, err := streamModelRates(keys.rates.path, rateModels); err == nil {
			rates = loaded
		}
	}

	snap := aggregateTurns(turns, rates, dayStartMs, sessionStartMs, sourceFile)
	r.entry = &cachedUsageEntry{
		keys:           keys,
		codex:          codex,
		dayStartMs:     dayStartMs,
		sessionStartMs: sessionStartMs,
		fileCutoffMs:   fileCutoffMs,
		fileTurns:      fileTurns,
		rateModels:     rateModels,
		rates:          rates,
		snapshot:       snap,
	}
	return snap
}

func readUsageCacheTurns(keys usageSourceKeys, cutoffMs int64) []usageTurn {
	var turns []usageTurn
	if keys.scan.size > 0 {
		if scanTurns, err := streamUsageCache(keys.scan.path, "models", "files", cutoffMs, "r", "t"); err == nil {
			turns = scanTurns
		}
	}
	if keys.antigravity.size > 0 {
		if agTurns, err := streamUsageCache(keys.antigravity.path, "strings", "databases", cutoffMs, "c"); err == nil {
			turns = append(turns, agTurns...)
		}
	}
	return turns
}

// Clear resets the cached snapshot and SQLite turns.
func (r *UsageReader) Clear() {
	r.mu.Lock()
	r.entry = nil
	r.codex = nil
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
		for _, rec := range slices.Concat(fileEntry.Records, fileEntry.TailRecords) {
			if len(rec) < 8 {
				continue
			}
			ts := toNonNegInt64(rec[0])
			if ts < minCutoffMs {
				continue
			}
			modelIdx := int(toNonNegInt64(rec[1]))
			turn := usageTurn{
				ts:         ts,
				modelIdx:   modelIdx,
				modelName:  models[modelIdx],
				input:      toNonNegInt64(rec[3]),
				cacheRead:  toNonNegInt64(rec[4]),
				cacheWrite: toNonNegInt64(rec[5]),
				output:     toNonNegInt64(rec[6]),
				reasoning:  toNonNegInt64(rec[7]),
			}
			if fileEntry.Provider == "codex" {
				turn.splitCodexOutput()
			}
			turns = append(turns, turn)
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

func streamUsageCache(path, modelsKey, entriesKey string, minCutoffMs int64, recordKeys ...string) ([]usageTurn, error) {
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
	var sessions []string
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
		case "sessions":
			if err := dec.Decode(&sessions); err != nil {
				return nil, err
			}
		case entriesKey:
			if err := streamUsageEntries(dec, recordKeys, minCutoffMs, &turns); err != nil {
				return nil, err
			}
		default:
			if err := skipJSONValue(dec); err != nil {
				return nil, err
			}
		}
	}

	for i := range turns {
		turn := &turns[i]
		turn.modelName = models[turn.modelIdx]
		if turn.sessionIdx >= 0 && turn.sessionIdx < len(sessions) {
			turn.sessionID = sessions[turn.sessionIdx]
		}
	}

	return turns, nil
}

func streamUsageEntries(dec *json.Decoder, recordKeys []string, minCutoffMs int64, turns *[]usageTurn) error {
	if err := expectDelim(dec, '{'); err != nil {
		return err
	}

	for dec.More() {
		if _, err := dec.Token(); err != nil {
			return err
		}
		if err := streamUsageFileEntry(dec, recordKeys, minCutoffMs, turns); err != nil {
			return err
		}
	}

	return expectDelim(dec, '}')
}

func streamUsageFileEntry(dec *json.Decoder, recordKeys []string, minCutoffMs int64, turns *[]usageTurn) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return nil
	}

	start := len(*turns)
	var provider string
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := keyTok.(string)
		if !ok {
			return io.ErrUnexpectedEOF
		}
		switch {
		case key == "p":
			if err := dec.Decode(&provider); err != nil {
				return err
			}
		case slices.Contains(recordKeys, key):
			if err := streamUsageRecords(dec, minCutoffMs, turns); err != nil {
				return err
			}
		default:
			if err := skipJSONValue(dec); err != nil {
				return err
			}
		}
	}

	for i := start; i < len(*turns); i++ {
		turn := &(*turns)[i]
		if provider == "codex" {
			turn.splitCodexOutput()
		} else {
			turn.sessionIdx = -1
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
	var nativeTurnID string
	sessionIdx := -1
	idx := 0
	keep := true

	for dec.More() {
		if !keep || (idx >= 8 && idx != 12) {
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

		switch idx {
		case 2:
			if num, ok := elem.(float64); ok && num >= 0 {
				sessionIdx = int(num)
			}
		case 12:
			if id, ok := elem.(string); ok {
				nativeTurnID = id
			}
		default:
			nums[idx] = toNonNegInt64(elem)
		}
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
			ts:           nums[0],
			modelIdx:     int(nums[1]),
			sessionIdx:   sessionIdx,
			nativeTurnID: nativeTurnID,
			input:        nums[3],
			cacheRead:    nums[4],
			cacheWrite:   nums[5],
			output:       nums[6],
			reasoning:    nums[7],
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
