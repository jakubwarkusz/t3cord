package sources_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jakubwarkusz/t3cord/internal/sources"
)

func TestUsageReaderReadsCodexTurnsFromWAL(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	db := openCodexUsageTestDB(t, dir)
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.Local)
	sessionStart := now.Add(-time.Minute).UnixMilli()
	addCodexUsageTestTurn(t, db, "earlier", now.Add(-2*time.Minute), 200)

	var reader sources.UsageReader
	initial := reader.Read(t.Context(), dir, sessionStart, now.UnixMilli())
	if initial.TodayTokens.Total != 230 || initial.SessionTokens.Total != 0 ||
		initial.SourceFile != sources.DatabasePath(dir) {
		t.Fatalf("initial snapshot = %+v", initial)
	}

	addCodexUsageTestTurn(t, db, "current", now.Add(-time.Second), 100)
	updated := reader.Read(t.Context(), dir, sessionStart, now.UnixMilli())
	want := sources.TokenTotals{Input: 30, Output: 20, CacheRead: 60, CacheWrite: 10, Reasoning: 10, Total: 130}
	if updated.SessionTokens != want || updated.TodayTokens.Total != 360 {
		t.Fatalf("updated snapshot = %+v, want session %+v and daily total 360", updated, want)
	}
}

func TestUsageReaderRefreshesLiveCodexUsageAfterCooldown(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writer := openCodexUsageTestDB(t, dir)
	db := openCodexUsageReadOnlyTestDB(t, dir)
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.Local)
	sessionStart := now.Add(-time.Minute).UnixMilli()
	previousDay := time.Date(2026, 12, 16, 23, 59, 0, 0, time.Local)
	addCodexUsageTestTurn(t, writer, "yesterday", previousDay, 50)
	addCodexUsageTestTurn(t, writer, "first", now.Add(-time.Second), 100)

	var reader sources.UsageReader
	initial := reader.ReadFromDB(t.Context(), db, dir, sessionStart, now.UnixMilli())
	if initial.TodayTokens.Total != 130 || db.Stats().OpenConnections != 1 {
		t.Fatalf("initial snapshot = %+v, database stats = %+v", initial, db.Stats())
	}

	addCodexUsageTestTurn(t, writer, "second", now, 200)
	writeCodexUsageTestCache(t, dir, map[string]any{
		"files": map[string]any{"claude.jsonl": map[string]any{
			"p": "claude",
			"r": [][]any{{now.UnixMilli(), 0, 0, 25, 0, 0, 0, 0}},
		}},
	})
	deferred := reader.ReadFromDB(t.Context(), db, dir, sessionStart, now.Add(time.Second).UnixMilli())
	if deferred.TodayTokens.Total != 155 {
		t.Fatalf("snapshot during cooldown = %+v, want total 155", deferred)
	}
	updated := reader.ReadFromDB(t.Context(), db, dir, sessionStart, now.Add(2*time.Second).UnixMilli())
	if updated.TodayTokens.Total != 385 {
		t.Fatalf("snapshot after cooldown = %+v, want total 385", updated)
	}
	extended := reader.ReadFromDB(t.Context(), db, dir, previousDay.UnixMilli(), now.Add(3*time.Second).UnixMilli())
	if extended.TodayTokens.Total != 385 || extended.SessionTokens.Total != 465 {
		t.Fatalf("snapshot after extending the window = %+v, want daily total 385 and session total 465", extended)
	}
}

func TestUsageReaderCachesMissingCodexSchema(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writer := openCodexUsageTestDB(t, dir)
	if _, err := writer.ExecContext(t.Context(), `DROP TABLE orchestration_v2_projection_provider_turns`); err != nil {
		t.Fatalf("drop provider turns table: %v", err)
	}
	db := openCodexUsageReadOnlyTestDB(t, dir)
	// Each database operation releases its connection, so the pool reports repeated queries.
	db.SetMaxIdleConns(0)
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.Local)
	sessionStart := now.Add(-time.Minute).UnixMilli()

	var reader sources.UsageReader
	initial := reader.ReadFromDB(t.Context(), db, dir, sessionStart, now.UnixMilli())
	closed := db.Stats().MaxIdleClosed
	if initial.TodayTokens.Total != 0 || closed == 0 {
		t.Fatalf("initial snapshot = %+v, database stats = %+v", initial, db.Stats())
	}
	cached := reader.ReadFromDB(t.Context(), db, dir, sessionStart, now.Add(3*time.Second).UnixMilli())
	if cached != initial || db.Stats().MaxIdleClosed != closed {
		t.Fatalf("read with unchanged schema = %+v, database stats = %+v", cached, db.Stats())
	}

	if _, err := writer.ExecContext(t.Context(), codexUsageTestTurnsSchema); err != nil {
		t.Fatalf("restore provider turns table: %v", err)
	}
	addCodexUsageTestTurn(t, writer, "first", now, 100)
	updated := reader.ReadFromDB(t.Context(), db, dir, sessionStart, now.Add(4*time.Second).UnixMilli())
	if updated.TodayTokens.Total != 130 {
		t.Fatalf("snapshot after schema creation = %+v, want total 130", updated)
	}
}

func TestUsageReaderRetriesLiveCodexUsageAfterReadFailure(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writer := openCodexUsageTestDB(t, dir)
	db := openCodexUsageReadOnlyTestDB(t, dir)
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.Local)
	sessionStart := now.Add(-time.Minute).UnixMilli()
	addCodexUsageTestTurn(t, writer, "first", now.Add(-time.Second), 100)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var reader sources.UsageReader
	failed := reader.ReadFromDB(ctx, db, dir, sessionStart, now.UnixMilli())
	if failed.TodayTokens.Total != 0 {
		t.Fatalf("snapshot after canceled read = %+v, want total 0", failed)
	}
	deferred := reader.ReadFromDB(t.Context(), db, dir, sessionStart, now.Add(time.Second).UnixMilli())
	if deferred != failed {
		t.Fatalf("snapshot before retry = %+v, want %+v", deferred, failed)
	}
	updated := reader.ReadFromDB(t.Context(), db, dir, sessionStart, now.Add(2*time.Second).UnixMilli())
	if updated.TodayTokens.Total != 130 {
		t.Fatalf("snapshot after retry = %+v, want total 130", updated)
	}
}

func TestUsageReaderMergesCodexCacheAndDatabase(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	db := openCodexUsageTestDB(t, dir)
	complete := time.Date(2026, 12, 17, 0, 0, 1, 0, time.Local)
	incomplete := complete.Add(time.Minute)
	dbOnly := incomplete.Add(time.Minute)
	now := dbOnly.Add(time.Minute)
	addCodexUsageTestTurn(t, db, "complete", complete, 100)
	addCodexUsageTestTurn(t, db, "incomplete", incomplete, 200)
	addCodexUsageTestTurn(t, db, "db-only", dbOnly, 300)

	// The first turn has two model requests, with one on each side of midnight.
	// The last request is later than completed_at and within tokenUsage.updatedAt.
	scan := map[string]any{
		"models":   []string{"gpt-6.2-sol"},
		"sessions": []string{"native-thread", "other-thread"},
		"files": map[string]any{
			"codex.jsonl": map[string]any{
				"p": "codex",
				"r": [][]any{
					{complete.Add(-2 * time.Second).UnixMilli(), 0, 0, 20, 35, 5, 15, 5, nil, nil, 0, nil, "complete"},
					{incomplete.Add(-time.Second).UnixMilli(), 0, 0, 20, 30, 0, 10, 0},
				},
				"t": [][]any{{complete.Add(400 * time.Millisecond).UnixMilli(), 0, 0, 10, 25, 5, 15, 5}},
			},
			"other.jsonl": map[string]any{
				"p": "codex",
				"r": [][]any{{incomplete.Add(-time.Second).UnixMilli(), 0, 1, 25, 0, 0, 0, 0}},
			},
		},
	}
	writeCodexUsageTestCache(t, dir, scan)

	var reader sources.UsageReader
	snapshot := reader.Read(t.Context(), dir, complete.Add(-500*time.Millisecond).UnixMilli(), now.UnixMilli())
	// 55 from today's request in the complete cache turn, 230 and 330 from SQLite, 25 from the other session.
	if snapshot.TodayTokens.Total != 640 || snapshot.SessionTokens.Total != 640 {
		t.Fatalf("merged snapshot = %+v, want daily and session totals 640", snapshot)
	}
}

const codexUsageTestTurnsSchema = `
	CREATE TABLE orchestration_v2_projection_provider_turns (
		provider_turn_id TEXT PRIMARY KEY, provider_thread_id TEXT NOT NULL,
		started_at TEXT, completed_at TEXT, payload_json TEXT NOT NULL
	);
`

func openCodexUsageTestDB(t *testing.T, dir string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", sources.DatabasePath(dir))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	closeCodexUsageTestDB(t, db)
	_, err = db.ExecContext(t.Context(), `
		PRAGMA journal_mode = WAL;
		CREATE TABLE orchestration_v2_projection_provider_threads (
			provider_thread_id TEXT PRIMARY KEY, driver TEXT, payload_json TEXT NOT NULL
		);
		INSERT INTO orchestration_v2_projection_provider_threads VALUES
			('thread', 'codex', '{"nativeThreadRef":{"nativeId":"native-thread"}}');
	`+codexUsageTestTurnsSchema)
	if err != nil {
		t.Fatalf("create usage schema: %v", err)
	}
	return db
}

func openCodexUsageReadOnlyTestDB(t *testing.T, dir string) *sql.DB {
	t.Helper()
	db, err := sources.OpenReadOnly(dir)
	if err != nil {
		t.Fatalf("open read-only database: %v", err)
	}
	closeCodexUsageTestDB(t, db)
	return db
}

func closeCodexUsageTestDB(t *testing.T, db *sql.DB) {
	t.Helper()
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
}

func writeCodexUsageTestCache(t *testing.T, dir string, scan map[string]any) {
	t.Helper()
	raw, err := json.Marshal(scan)
	if err != nil {
		t.Fatalf("marshal scan cache: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "usage-scan-cache-v18.json"), raw, 0o600); err != nil {
		t.Fatalf("write scan cache: %v", err)
	}
}

func addCodexUsageTestTurn(t *testing.T, db *sql.DB, turnID string, completed time.Time, input int) {
	t.Helper()
	const isoMillis = "2006-01-02T15:04:05.000Z"
	raw, err := json.Marshal(map[string]any{
		"nativeTurnRef": map[string]any{"driver": "codex", "nativeId": turnID},
		"tokenUsage": map[string]any{
			"inputTokens": 999, "updatedAt": completed.Add(500 * time.Millisecond).UTC().Format(isoMillis),
		},
		"turnTokenUsage": map[string]any{
			"usageStatus": "complete", "inputTokens": input, "cachedInputTokens": 60,
			"cacheCreationTokens": 10, "outputTokens": 30, "reasoningTokens": 10,
			"models": []string{"gpt-6.2-sol"},
		},
	})
	if err != nil {
		t.Fatalf("marshal turn: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), `INSERT INTO orchestration_v2_projection_provider_turns
		VALUES (?, 'thread', ?, ?, ?)`, turnID, completed.Add(-5*time.Second).UTC().Format(isoMillis),
		completed.UTC().Format(isoMillis), string(raw)); err != nil {
		t.Fatalf("insert turn: %v", err)
	}
}
