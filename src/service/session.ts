/** Configuration for tracking active presence sessions across idle periods and OS sleep. */
export type SessionTrackerOptions = {
	/** Polling interval in milliseconds used to derive the sleep-gap threshold. */
	readonly pollIntervalMs: number;
	/** Initial timestamp in Unix milliseconds. Defaults to `Date.now()`. */
	readonly initialNowMs?: number | undefined;
};

/** Tracks the active presence session start time, resetting on idle, stop, or OS sleep/wake gaps. */
export class SessionTracker {
	readonly #sleepGapThresholdMs: number;
	#sessionStartMs: number;
	#lastTickMs: number;
	#active = false;

	constructor(options: SessionTrackerOptions) {
		const nowMs = options.initialNowMs ?? Date.now();
		this.#sleepGapThresholdMs = Math.max(options.pollIntervalMs * 4, 60_000);
		this.#sessionStartMs = nowMs;
		this.#lastTickMs = nowMs;
	}

	/** Whether a presence session is currently active. */
	public get isActive(): boolean {
		return this.#active;
	}

	/**
	 * Records a sync tick and returns `true` when the wall-clock jump exceeds the sleep threshold.
	 * On a detected sleep gap, the active session is marked inactive so the next activity starts fresh.
	 */
	public tick(nowMs: number): boolean {
		const gapMs = nowMs - this.#lastTickMs;
		this.#lastTickMs = nowMs;

		if (gapMs > this.#sleepGapThresholdMs) {
			this.#active = false;
			this.#sessionStartMs = nowMs;
			return true;
		}
		return false;
	}

	/** Returns the effective session start timestamp for the current tick without mutating state. */
	public getSessionStartMs(nowMs: number): number {
		return this.#active ? this.#sessionStartMs : nowMs;
	}

	/** Commits whether presence is active on the current tick, resetting the timer on resume. */
	public setActive(active: boolean, nowMs: number): void {
		if (!active) {
			this.#active = false;
			return;
		}
		if (!this.#active) {
			this.#sessionStartMs = nowMs;
			this.#active = true;
		}
	}
}
