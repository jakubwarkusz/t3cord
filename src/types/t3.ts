/** High-level execution state derived from active T3 Code runs and pending requests. */
export type T3AgentActivity = "running" | "waiting" | "idle";

/** Provider and model selected for a thread or run. */
export type T3ModelSelection = {
	/** Provider identifier (e.g. `claude`, `codex`, `antigravity`). */
	readonly provider: string;
	/** Model identifier (e.g. `claude-opus-4-6`). */
	readonly model: string;
};

/** Local workspace project registered in T3 Code. */
export type T3ProjectInfo = {
	/** Unique T3 Code project identifier. */
	readonly id: string;
	/** Display title shown in T3 Code. */
	readonly title: string;
	/** Absolute path to the project workspace root. */
	readonly workspaceRoot: string;
};

/** Active or most recently visited T3 Code thread. */
export type T3ThreadInfo = {
	/** Unique thread identifier. */
	readonly id: string;
	/** Identifier of the parent project. */
	readonly projectId: string;
	/** Thread title shown in T3 Code. */
	readonly title: string;
	/** Active provider for the thread or its current run. */
	readonly provider: string;
	/** Active model name, or `null` when unset. */
	readonly model: string | null;
	/** Git branch bound to the thread, or `null` when unavailable. */
	readonly branch: string | null;
	/** Thread interaction mode (e.g. `default`, `plan`). */
	readonly interactionMode: string;
	/** Last update timestamp in Unix milliseconds. */
	readonly updatedAt: number;
	/** Last time the user opened the thread in Unix milliseconds, or `null`. */
	readonly lastVisitedAt: number | null;
};

/** Point-in-time snapshot read from T3 Code's local SQLite projection tables. */
export type T3StateSnapshot = {
	/** Project associated with `activeThread`, or `null`. */
	readonly activeProject: T3ProjectInfo | null;
	/** Most relevant active or recently visited thread, or `null`. */
	readonly activeThread: T3ThreadInfo | null;
	/** Overall activity state across active runs and pending requests. */
	readonly activity: T3AgentActivity;
	/** Count of currently queued, starting, running, or waiting runs. */
	readonly runningAgents: number;
	/** Count of unresolved runtime approval or input requests. */
	readonly waitingRequests: number;
	/** Count of active subagents. */
	readonly activeSubagents: number;
	/** Most recent activity timestamp in Unix milliseconds, or `null`. */
	readonly lastActivityAt: number | null;
};
