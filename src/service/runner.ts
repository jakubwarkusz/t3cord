import { existsSync, watch, type FSWatcher } from "node:fs";
import { DiscordIpcClient } from "../discord/client.ts";
import { buildDiscordActivity } from "../presence/builder.ts";
import { resolveGitHubRepositoryUrl } from "../sources/git-remote.ts";
import { isT3CodeRunning } from "../sources/t3-process.ts";
import { getT3DatabasePath, readT3State } from "../sources/t3-state.ts";
import { readT3Usage } from "../sources/t3-usage.ts";
import type { T3CordConfig } from "../types/config.ts";
import type { DiscordActivity } from "../types/discord.ts";

/** Options for constructing a `T3CordRunner` daemon instance. */
export type RunnerOptions = {
	/** Loaded `t3cord` configuration. */
	readonly config: T3CordConfig;
	/** Optional logger callback for connection and sync messages. */
	readonly onLog?: ((message: string) => void) | undefined;
	/** Optional hook invoked after each presence sync cycle. */
	readonly onActivity?: ((activity: DiscordActivity | null) => void) | undefined;
};

/** Background sync loop that watches T3 Code's SQLite WAL and updates Discord Rich Presence. */
export class T3CordRunner {
	readonly #config: T3CordConfig;
	readonly #onLog: ((message: string) => void) | undefined;
	readonly #onActivity: ((activity: DiscordActivity | null) => void) | undefined;
	readonly #client: DiscordIpcClient;
	readonly #sessionStartMs: number;
	#timer: NodeJS.Timeout | null = null;
	#debounceTimer: NodeJS.Timeout | null = null;
	#watcher: FSWatcher | null = null;
	#stopped = false;
	#syncInFlight = false;

	constructor(options: RunnerOptions) {
		this.#config = options.config;
		this.#onLog = options.onLog;
		this.#onActivity = options.onActivity;
		this.#sessionStartMs = Date.now();
		this.#client = new DiscordIpcClient({
			clientId: options.config.clientId,
			onLog: options.onLog,
		});
	}

	/** Starts polling and watching T3 Code state and publishing updates to Discord IPC. */
	public async start(): Promise<void> {
		if (this.#config.clientId.trim().length === 0) {
			throw new Error(
				"Missing Discord clientId. Run `t3cord init --client-id <YOUR_APP_ID>` first.",
			);
		}

		this.#stopped = false;
		await this.#syncOnce();

		this.#timer = setInterval(() => {
			void this.#syncOnce();
		}, this.#config.pollIntervalMs);

		this.#watchDatabaseWal();
	}

	/** Stops watchers and timers, clears the Discord status, and closes the IPC socket. */
	public stop(): void {
		this.#stopped = true;

		if (this.#timer) {
			clearInterval(this.#timer);
			this.#timer = null;
		}
		if (this.#debounceTimer) {
			clearTimeout(this.#debounceTimer);
			this.#debounceTimer = null;
		}
		if (this.#watcher) {
			this.#watcher.close();
			this.#watcher = null;
		}

		this.#client.clearActivity();
		this.#client.disconnect();
	}

	#watchDatabaseWal(): void {
		const walPath = `${getT3DatabasePath(this.#config.t3UserDataDir)}-wal`;
		const target = existsSync(walPath) ? walPath : this.#config.t3UserDataDir;
		if (!existsSync(target)) {
			return;
		}

		try {
			this.#watcher = watch(target, () => {
				if (this.#stopped) {
					return;
				}
				if (this.#debounceTimer) {
					clearTimeout(this.#debounceTimer);
				}
				this.#debounceTimer = setTimeout(() => {
					void this.#syncOnce();
				}, 500);
			});
		} catch {
			// Fallback to interval polling
		}
	}

	async #syncOnce(): Promise<void> {
		if (this.#stopped || this.#syncInFlight) {
			return;
		}

		this.#syncInFlight = true;
		try {
			if (this.#config.requireT3Process && !isT3CodeRunning()) {
				this.#client.clearActivity();
				this.#onActivity?.(null);
				return;
			}

			const state = readT3State(this.#config.t3UserDataDir);
			if (!state) {
				this.#client.clearActivity();
				this.#onActivity?.(null);
				return;
			}

			const usage = readT3Usage(this.#config.t3UserDataDir, this.#sessionStartMs);
			const repositoryUrl = this.#config.templates.showRepositoryButton
				? resolveGitHubRepositoryUrl(state.activeProject?.workspaceRoot ?? null)
				: null;
			const activity = buildDiscordActivity({
				state,
				usage,
				config: this.#config,
				sessionStartMs: this.#sessionStartMs,
				repositoryUrl,
			});

			if (!this.#client.isConnected) {
				const connected = await this.#client.connect();
				if (!connected) {
					this.#onLog?.("Waiting for Discord desktop client...");
					return;
				}
			}

			this.#client.setActivity(activity);
			this.#onActivity?.(activity);
		} finally {
			this.#syncInFlight = false;
		}
	}
}
