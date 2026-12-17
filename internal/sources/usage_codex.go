package sources

import (
	"context"
	"encoding/json"
	"time"
)

type codexUsageTurn struct {
	usageTurn
	startMs    int64
	lastCallMs int64
}

type codexTurnPayload struct {
	Model         string `json:"model"`
	NativeTurnRef struct {
		NativeID string `json:"nativeId"`
	} `json:"nativeTurnRef"`
	TokenUsage struct {
		UpdatedAt string `json:"updatedAt"`
	} `json:"tokenUsage"`
	TurnTokenUsage struct {
		Input       int64    `json:"inputTokens"`
		CacheRead   int64    `json:"cachedInputTokens"`
		CacheWrite  int64    `json:"cacheCreationTokens"`
		Output      int64    `json:"outputTokens"`
		Reasoning   int64    `json:"reasoningTokens"`
		Models      []string `json:"models"`
		UsageStatus string   `json:"usageStatus"`
	} `json:"turnTokenUsage"`
}

func readCodexUsageTurns(ctx context.Context, userDataDir string, cutoffMs int64) ([]codexUsageTurn, error) {
	db, err := OpenReadOnly(userDataDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()

	// T3 Code stores UTC ISO timestamps. Query from the start of the cutoff second,
	// then check the exact millisecond after parsing.
	cutoff := time.UnixMilli(cutoffMs).UTC().Truncate(time.Second)
	rows, err := db.QueryContext(ctx, `
		SELECT COALESCE(t.started_at, ''), t.completed_at, t.payload_json,
		       COALESCE(json_extract(p.payload_json, '$.nativeThreadRef.nativeId'), '')
		FROM orchestration_v2_projection_provider_turns AS t
		LEFT JOIN orchestration_v2_projection_provider_threads AS p ON p.provider_thread_id = t.provider_thread_id
		WHERE t.completed_at >= ?
		  AND (p.driver = 'codex' OR json_extract(t.payload_json, '$.nativeTurnRef.driver') = 'codex')
		  AND json_type(t.payload_json, '$.turnTokenUsage') = 'object'
		ORDER BY t.started_at DESC
	`, cutoff.Format("2006-01-02T15:04:05.000Z"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var turns []codexUsageTurn
	for rows.Next() {
		var startedAt, completedAt, rawPayload, sessionID string
		if err := rows.Scan(&startedAt, &completedAt, &rawPayload, &sessionID); err != nil {
			return nil, err
		}
		completedMs := parseTimestampMs(completedAt)
		if completedMs == 0 || completedMs < cutoffMs {
			continue
		}
		var payload codexTurnPayload
		if json.Unmarshal([]byte(rawPayload), &payload) != nil || payload.TurnTokenUsage.UsageStatus == "unavailable" {
			continue
		}
		turn := payload.usageTurn(sessionID, completedMs)
		if turn.total() == 0 {
			continue
		}

		// Codex can round completed_at to seconds. The final usage notification
		// can arrive in that same second with a more precise timestamp.
		turns = append(turns, codexUsageTurn{
			usageTurn:  turn,
			startMs:    parseTimestampMs(startedAt),
			lastCallMs: max(completedMs, parseTimestampMs(payload.TokenUsage.UpdatedAt)),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return turns, nil
}

func (p codexTurnPayload) usageTurn(sessionID string, completedMs int64) usageTurn {
	usage := p.TurnTokenUsage
	input := max(0, usage.Input)
	cacheRead := min(input, max(0, usage.CacheRead))
	cacheWrite := min(input-cacheRead, max(0, usage.CacheWrite))
	model := p.Model
	if model == "" && len(usage.Models) > 0 {
		model = usage.Models[0]
	}
	turn := usageTurn{
		ts:           completedMs,
		modelName:    model,
		sessionID:    sessionID,
		nativeTurnID: p.NativeTurnRef.NativeID,
		input:        input - cacheRead - cacheWrite,
		cacheRead:    cacheRead,
		cacheWrite:   cacheWrite,
		output:       max(0, usage.Output),
		reasoning:    max(0, usage.Reasoning),
	}
	turn.splitCodexOutput()
	return turn
}

func mergeCodexUsageTurns(cached []usageTurn, fromDB []codexUsageTurn) []usageTurn {
	bySession := make(map[string][]int)
	for idx, turn := range fromDB {
		if turn.sessionID != "" {
			bySession[turn.sessionID] = append(bySession[turn.sessionID], idx)
		}
	}

	// Cache tuples are per request. Keep their timestamps and pricing when they
	// cover the full turn. Replace incomplete sets with the aggregate from SQLite.
	matches := make([]int, len(cached))
	cachedTotals := make([]int64, len(fromDB))
	for i, record := range cached {
		for _, idx := range bySession[record.sessionID] {
			turn := fromDB[idx]
			if turn.matches(record) {
				matches[i] = idx + 1
				cachedTotals[idx] += record.total()
				break
			}
		}
	}

	turns := make([]usageTurn, 0, len(cached)+len(fromDB))
	for i, record := range cached {
		idx := matches[i] - 1
		if idx < 0 || cachedTotals[idx] >= fromDB[idx].total() {
			turns = append(turns, record)
		}
	}
	for idx, turn := range fromDB {
		if cachedTotals[idx] < turn.total() {
			turns = append(turns, turn.usageTurn)
		}
	}
	return turns
}

func (t codexUsageTurn) matches(record usageTurn) bool {
	if record.nativeTurnID != "" && t.nativeTurnID != "" {
		return t.nativeTurnID == record.nativeTurnID
	}
	// The cache omits the native turn ID for many records. Codex serializes
	// turns on a native thread, so match those requests within its turn window.
	return t.startMs != 0 && record.ts >= t.startMs && record.ts <= t.lastCallMs
}
