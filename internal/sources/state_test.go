package sources_test

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/jakubwarkusz/t3cord/internal/sources"
)

func openTestStateDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	schema := `
		CREATE TABLE projection_projects (
			project_id TEXT PRIMARY KEY,
			title TEXT NOT NULL,
			workspace_root TEXT NOT NULL,
			deleted_at TEXT
		);
		CREATE TABLE orchestration_v2_projection_threads (
			thread_id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			title TEXT NOT NULL,
			default_provider TEXT NOT NULL,
			runtime_mode TEXT NOT NULL,
			interaction_mode TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			archived_at TEXT,
			deleted_at TEXT,
			payload_json TEXT NOT NULL
		);
		CREATE TABLE orchestration_v2_projection_runs (
			run_id TEXT PRIMARY KEY,
			thread_id TEXT NOT NULL,
			ordinal INTEGER NOT NULL,
			provider TEXT NOT NULL,
			status TEXT NOT NULL,
			requested_at TEXT NOT NULL,
			completed_at TEXT,
			payload_json TEXT NOT NULL
		);
		CREATE TABLE orchestration_v2_projection_runtime_requests (
			runtime_request_id TEXT PRIMARY KEY,
			thread_id TEXT NOT NULL,
			status TEXT NOT NULL
		);
		CREATE TABLE orchestration_v2_projection_subagents (
			subagent_id TEXT PRIMARY KEY,
			thread_id TEXT NOT NULL,
			status TEXT NOT NULL
		);
	`
	if _, err := db.ExecContext(context.Background(), schema); err != nil {
		t.Fatalf("create schema error = %v", err)
	}
	return db
}

func TestReadStateFromDB(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openTestStateDB(t)

	if _, err := db.ExecContext(ctx,
		`INSERT INTO projection_projects (project_id, title, workspace_root) VALUES (?, ?, ?)`,
		"proj-1", "t3cord", "/Users/jakub/projekty/t3cord",
	); err != nil {
		t.Fatalf("insert project: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO orchestration_v2_projection_threads
		(thread_id, project_id, title, default_provider, runtime_mode, interaction_mode, updated_at, payload_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"thread-1", "proj-1", "Implement Discord IPC", "claude", "auto", "default",
		"2026-12-08T19:00:00.000Z",
		`{"branch":"feat/ipc","lastVisitedAt":"2026-12-08T19:05:00.000Z","modelSelection":{"provider":"claude","model":"claude-opus-5-5"}}`,
	); err != nil {
		t.Fatalf("insert thread: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO orchestration_v2_projection_runs
		(run_id, thread_id, ordinal, provider, status, requested_at, payload_json)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"run-1", "thread-1", 1, "claude", "running", "2026-12-08T19:06:00.000Z",
		`{"modelSelection":{"provider":"claude","model":"claude-opus-5-5"}}`,
	); err != nil {
		t.Fatalf("insert run: %v", err)
	}

	if _, err := db.ExecContext(ctx,
		`INSERT INTO orchestration_v2_projection_subagents (subagent_id, thread_id, status) VALUES (?, ?, ?)`,
		"sub-1", "thread-1", "running",
	); err != nil {
		t.Fatalf("insert subagent: %v", err)
	}

	snap, err := sources.ReadStateFromDB(ctx, db)
	if err != nil {
		t.Fatalf("ReadStateFromDB() error = %v", err)
	}

	if snap.Activity != sources.ActivityRunning {
		t.Fatalf("Activity = %q, want %q", snap.Activity, sources.ActivityRunning)
	}
	if snap.RunningAgents != 1 || snap.ActiveSubagents != 1 {
		t.Fatalf("counts = (running=%d, subagents=%d), want (1, 1)", snap.RunningAgents, snap.ActiveSubagents)
	}
	if snap.ActiveProject == nil || snap.ActiveProject.Title != "t3cord" {
		t.Fatalf("ActiveProject = %+v, want t3cord", snap.ActiveProject)
	}
	if snap.ActiveThread == nil || snap.ActiveThread.Branch != "feat/ipc" || snap.ActiveThread.Model != "claude-opus-5-5" {
		t.Fatalf("ActiveThread = %+v", snap.ActiveThread)
	}

	if _, execErr := db.ExecContext(ctx,
		`INSERT INTO orchestration_v2_projection_runtime_requests (runtime_request_id, thread_id, status) VALUES (?, ?, ?)`,
		"req-1", "thread-1", "pending",
	); execErr != nil {
		t.Fatalf("insert request: %v", execErr)
	}

	waitingSnap, err := sources.ReadStateFromDB(ctx, db)
	if err != nil {
		t.Fatalf("ReadStateFromDB(waiting) error = %v", err)
	}
	if waitingSnap.Activity != sources.ActivityWaiting || waitingSnap.WaitingRequests != 1 {
		t.Fatalf("waiting snapshot = (activity=%q, waiting=%d)", waitingSnap.Activity, waitingSnap.WaitingRequests)
	}
}
