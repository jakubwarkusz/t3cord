package sources

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

const codexUsageRefreshMs = 2_000

type cachedCodexUsage struct {
	db       *sql.DB
	database fileStatKey
	wal      fileStatKey
	cutoffMs int64
	readAtMs int64
	turns    []codexUsageTurn
	retry    bool
}

func (c *cachedCodexUsage) turnsSince(cutoffMs int64) []codexUsageTurn {
	if cutoffMs <= c.cutoffMs {
		return c.turns
	}
	return slices.DeleteFunc(slices.Clone(c.turns), func(turn codexUsageTurn) bool {
		return turn.ts < cutoffMs
	})
}

func (r *UsageReader) readCodexUsage(ctx context.Context, db *sql.DB, userDataDir string, cutoffMs, nowMs int64) *cachedCodexUsage {
	dbPath := DatabasePath(userDataDir)
	database := statFileKey(dbPath)
	if database.size == 0 {
		r.codex = nil
		return nil
	}
	wal := statFileKey(dbPath + "-wal")
	if previous := r.codex; previous != nil && previous.db == db && previous.database.path == dbPath && cutoffMs >= previous.cutoffMs {
		if !previous.retry && previous.database == database && previous.wal == wal {
			return previous
		}
		elapsedMs := nowMs - previous.readAtMs
		if db != nil && elapsedMs >= 0 && elapsedMs < codexUsageRefreshMs {
			// Retain the previous file keys so the next eligible sync sees the pending change.
			return previous
		}
	}

	turns, err := loadCodexUsageTurns(ctx, db, userDataDir, cutoffMs)
	if err != nil {
		turns = nil
	}
	r.codex = &cachedCodexUsage{
		db:       db,
		database: database,
		wal:      wal,
		cutoffMs: cutoffMs,
		readAtMs: nowMs,
		turns:    turns,
		retry:    err != nil,
	}
	return r.codex
}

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

func loadCodexUsageTurns(ctx context.Context, db *sql.DB, userDataDir string, cutoffMs int64) (turns []codexUsageTurn, err error) {
	if db != nil {
		return readCodexUsageTurns(ctx, db, cutoffMs)
	}
	db, err = OpenReadOnly(userDataDir)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := db.Close(); err == nil {
			err = closeErr
		}
	}()
	return readCodexUsageTurns(ctx, db, cutoffMs)
}

func readCodexUsageTurns(ctx context.Context, db *sql.DB, cutoffMs int64) (turns []codexUsageTurn, err error) {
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
		if strings.Contains(err.Error(), "no such table:") && codexUsageSchemaMissing(ctx, db) {
			return nil, nil
		}
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); err == nil {
			err = closeErr
		}
	}()

	for rows.Next() {
		var startedAt, completedAt, rawPayload, sessionID string
		if scanErr := rows.Scan(&startedAt, &completedAt, &rawPayload, &sessionID); scanErr != nil {
			return nil, scanErr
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
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, rowsErr
	}
	return turns, nil
}

func codexUsageSchemaMissing(ctx context.Context, db *sql.DB) bool {
	var count int
	err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM main.sqlite_schema
		WHERE type IN ('table', 'view') AND name IN (
			'orchestration_v2_projection_provider_turns', 'orchestration_v2_projection_provider_threads'
		)
	`).Scan(&count)
	return err == nil && count < 2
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
