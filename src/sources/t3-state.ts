import { existsSync } from "node:fs";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import type { T3AgentActivity, T3ProjectInfo, T3StateSnapshot, T3ThreadInfo } from "../types/t3.ts";

type ProjectRow = {
	readonly project_id: string;
	readonly title: string;
	readonly workspace_root: string;
};

type ThreadRow = {
	readonly thread_id: string;
	readonly project_id: string;
	readonly title: string;
	readonly default_provider: string;
	readonly interaction_mode: string;
	readonly updated_at: string;
	readonly payload_json: string;
};

type RunRow = {
	readonly thread_id: string;
	readonly provider: string;
	readonly status: string;
	readonly requested_at: string;
	readonly payload_json: string;
};

type CountRow = {
	readonly count: number;
};

type ParsedThreadPayload = {
	readonly branch?: unknown;
	readonly lastVisitedAt?: unknown;
	readonly modelSelection?: {
		readonly provider?: unknown;
		readonly model?: unknown;
	};
	readonly lineage?: {
		readonly relationshipToParent?: unknown;
	};
};

type ParsedRunPayload = {
	readonly modelSelection?: {
		readonly provider?: unknown;
		readonly model?: unknown;
	};
};

const ACTIVE_RUN_STATUSES = new Set(["queued", "preparing", "starting", "running", "waiting"]);

function parseJsonObject<T>(raw: string): T | null {
	try {
		const parsed: unknown = JSON.parse(raw);
		if (parsed !== null && typeof parsed === "object") {
			return parsed as T;
		}
		return null;
	} catch {
		return null;
	}
}

function parseTimestamp(value: unknown): number | null {
	if (typeof value === "number" && Number.isFinite(value)) {
		return value;
	}
	if (typeof value === "string" && value.length > 0) {
		const ms = Date.parse(value);
		return Number.isFinite(ms) ? ms : null;
	}
	return null;
}

function readString(value: unknown): string | null {
	return typeof value === "string" && value.trim().length > 0 ? value.trim() : null;
}

/** Returns the expected path to T3 Code's SQLite state database. */
export function getT3DatabasePath(userDataDir: string): string {
	return join(userDataDir, "statev2.sqlite");
}

/** Reads the current T3 Code activity snapshot from an open read-only SQLite connection. */
export function readT3StateFromDatabase(db: DatabaseSync): T3StateSnapshot {
	const activeRuns = db
		.prepare(
			`SELECT thread_id, provider, status, requested_at, payload_json
			 FROM orchestration_v2_projection_runs
			 WHERE status IN ('queued', 'preparing', 'starting', 'running', 'waiting')
			 ORDER BY requested_at DESC`,
		)
		.all() as unknown as RunRow[];

	const runningAgents = activeRuns.filter((run) => ACTIVE_RUN_STATUSES.has(run.status)).length;

	const pendingRow = db
		.prepare(
			`SELECT COUNT(*) AS count
			 FROM orchestration_v2_projection_runtime_requests
			 WHERE status = 'pending'`,
		)
		.get() as unknown as CountRow | undefined;
	const waitingRequests = pendingRow?.count ?? 0;

	let activeSubagents = 0;
	try {
		const subagentRow = db
			.prepare(
				`SELECT COUNT(*) AS count
				 FROM orchestration_v2_projection_subagents
				 WHERE status IN ('starting', 'running', 'waiting')`,
			)
			.get() as unknown as CountRow | undefined;
		activeSubagents = subagentRow?.count ?? 0;
	} catch {
		activeSubagents = 0;
	}

	const recentThreads = db
		.prepare(
			`SELECT thread_id, project_id, title, default_provider, interaction_mode, updated_at, payload_json
			 FROM orchestration_v2_projection_threads
			 WHERE deleted_at IS NULL AND archived_at IS NULL
			 ORDER BY updated_at DESC
			 LIMIT 25`,
		)
		.all() as unknown as ThreadRow[];

	const topLevelThreads = recentThreads.filter((row) => {
		const payload = parseJsonObject<ParsedThreadPayload>(row.payload_json);
		return payload?.lineage?.relationshipToParent !== "subagent";
	});

	const candidateThreads = topLevelThreads.length > 0 ? topLevelThreads : recentThreads;

	const activeRunThreadId = activeRuns[0]?.thread_id ?? null;
	let chosenThreadRow: ThreadRow | undefined;

	if (activeRunThreadId !== null) {
		chosenThreadRow = candidateThreads.find((row) => row.thread_id === activeRunThreadId);
	}

	if (!chosenThreadRow) {
		chosenThreadRow = candidateThreads.toSorted((a, b) => {
			const payloadA = parseJsonObject<ParsedThreadPayload>(a.payload_json);
			const payloadB = parseJsonObject<ParsedThreadPayload>(b.payload_json);
			const visitA =
				parseTimestamp(payloadA?.lastVisitedAt) ?? parseTimestamp(a.updated_at) ?? 0;
			const visitB =
				parseTimestamp(payloadB?.lastVisitedAt) ?? parseTimestamp(b.updated_at) ?? 0;
			return visitB - visitA;
		})[0];
	}

	let activeThread: T3ThreadInfo | null = null;
	let activeProject: T3ProjectInfo | null = null;

	if (chosenThreadRow) {
		const threadPayload = parseJsonObject<ParsedThreadPayload>(chosenThreadRow.payload_json);
		const matchingRun = activeRuns.find((run) => run.thread_id === chosenThreadRow.thread_id);
		const runPayload = matchingRun
			? parseJsonObject<ParsedRunPayload>(matchingRun.payload_json)
			: null;

		const provider =
			readString(runPayload?.modelSelection?.provider) ??
			readString(matchingRun?.provider) ??
			readString(threadPayload?.modelSelection?.provider) ??
			chosenThreadRow.default_provider;

		const model =
			readString(runPayload?.modelSelection?.model) ??
			readString(threadPayload?.modelSelection?.model);

		activeThread = {
			id: chosenThreadRow.thread_id,
			projectId: chosenThreadRow.project_id,
			title: chosenThreadRow.title,
			provider,
			model,
			branch: readString(threadPayload?.branch),
			interactionMode: chosenThreadRow.interaction_mode,
			updatedAt: parseTimestamp(chosenThreadRow.updated_at) ?? Date.now(),
			lastVisitedAt: parseTimestamp(threadPayload?.lastVisitedAt),
		};

		const projectRow = db
			.prepare(
				`SELECT project_id, title, workspace_root
				 FROM projection_projects
				 WHERE project_id = ? AND deleted_at IS NULL
				 LIMIT 1`,
			)
			.get(chosenThreadRow.project_id) as unknown as ProjectRow | undefined;

		if (projectRow) {
			activeProject = {
				id: projectRow.project_id,
				title: projectRow.title,
				workspaceRoot: projectRow.workspace_root,
			};
		}
	}

	let activity: T3AgentActivity = "idle";
	if (waitingRequests > 0) {
		activity = "waiting";
	} else if (runningAgents > 0) {
		activity = "running";
	}

	const lastActivityAt =
		parseTimestamp(activeRuns[0]?.requested_at) ??
		activeThread?.lastVisitedAt ??
		activeThread?.updatedAt ??
		null;

	return {
		activeProject,
		activeThread,
		activity,
		runningAgents,
		waitingRequests,
		activeSubagents,
		lastActivityAt,
	};
}

/** Opens `statev2.sqlite` in read-only mode and returns a state snapshot, or `null` if missing. */
export function readT3State(userDataDir: string): T3StateSnapshot | null {
	const dbPath = getT3DatabasePath(userDataDir);
	if (!existsSync(dbPath)) {
		return null;
	}

	const db = new DatabaseSync(dbPath, { readOnly: true });
	try {
		return readT3StateFromDatabase(db);
	} finally {
		db.close();
	}
}
