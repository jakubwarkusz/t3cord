import { DatabaseSync } from "node:sqlite";
import { describe, expect, it } from "vitest";
import { readT3StateFromDatabase } from "../t3-state.ts";

function createTestDatabase(): DatabaseSync {
	const db = new DatabaseSync(":memory:");
	db.exec(`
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
	`);
	return db;
}

describe("readT3StateFromDatabase", () => {
	it("extracts active project, thread, running agents, and pending requests", () => {
		const db = createTestDatabase();

		db.prepare(
			"INSERT INTO projection_projects (project_id, title, workspace_root) VALUES (?, ?, ?)",
		).run("proj-1", "t3cord", "/Users/jakub/projekty/t3cord");

		db.prepare(
			`INSERT INTO orchestration_v2_projection_threads
			 (thread_id, project_id, title, default_provider, runtime_mode, interaction_mode, updated_at, payload_json)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		).run(
			"thread-1",
			"proj-1",
			"Implement Discord IPC",
			"claude",
			"auto",
			"default",
			"2026-12-08T19:00:00.000Z",
			JSON.stringify({
				branch: "feat/ipc",
				lastVisitedAt: "2026-12-08T19:05:00.000Z",
				modelSelection: { provider: "claude", model: "claude-opus-4-6" },
			}),
		);

		db.prepare(
			`INSERT INTO orchestration_v2_projection_runs
			 (run_id, thread_id, ordinal, provider, status, requested_at, payload_json)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		).run(
			"run-1",
			"thread-1",
			1,
			"claude",
			"running",
			"2026-12-08T19:06:00.000Z",
			JSON.stringify({
				modelSelection: { provider: "claude", model: "claude-opus-4-6" },
			}),
		);

		db.prepare(
			"INSERT INTO orchestration_v2_projection_subagents (subagent_id, thread_id, status) VALUES (?, ?, ?)",
		).run("sub-1", "thread-1", "running");

		const snapshot = readT3StateFromDatabase(db);
		expect(snapshot.activity).toBe("running");
		expect(snapshot.runningAgents).toBe(1);
		expect(snapshot.activeSubagents).toBe(1);
		expect(snapshot.activeProject?.title).toBe("t3cord");
		expect(snapshot.activeThread?.branch).toBe("feat/ipc");
		expect(snapshot.activeThread?.model).toBe("claude-opus-4-6");

		db.prepare(
			"INSERT INTO orchestration_v2_projection_runtime_requests (runtime_request_id, thread_id, status) VALUES (?, ?, ?)",
		).run("req-1", "thread-1", "pending");

		const waitingSnapshot = readT3StateFromDatabase(db);
		expect(waitingSnapshot.activity).toBe("waiting");
		expect(waitingSnapshot.waitingRequests).toBe(1);

		db.close();
	});
});
