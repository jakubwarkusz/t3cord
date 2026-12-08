import { homedir } from "node:os";
import { join } from "node:path";
import type { T3CordConfig } from "../types/config.ts";

/** Default public Discord Application Client ID bundled with `t3cord`. */
export const DEFAULT_DISCORD_CLIENT_ID = "1579948406640738489";

/** Default directory where `t3cord` stores its configuration and service logs. */
export const DEFAULT_CONFIG_DIR: string = join(homedir(), ".config", "t3cord");

/** Default path to the `t3cord` JSON configuration file. */
export const DEFAULT_CONFIG_PATH: string = join(DEFAULT_CONFIG_DIR, "config.json");

/** Default path to T3 Code's local `userdata` directory. */
export const DEFAULT_T3_USER_DATA_DIR: string = join(homedir(), ".t3", "userdata");

/** Returns a fresh default `t3cord` configuration. */
export function createDefaultConfig(): T3CordConfig {
	return {
		clientId: DEFAULT_DISCORD_CLIENT_ID,
		t3UserDataDir: DEFAULT_T3_USER_DATA_DIR,
		pollIntervalMs: 5_000,
		idleTimeoutMs: 15 * 60 * 1_000,
		requireT3Process: true,
		privacy: {
			hideAllProjects: false,
			hideThreadTitle: true,
			privateProjectLabel: "Private Project",
			scratchProjectLabel: "Scratch",
			hiddenProjects: [],
			allowedProjects: [],
		},
		templates: {
			detailsRunning: "Working on {project}{branch_suffix}",
			detailsWaiting: "Reviewing {project}{branch_suffix}",
			detailsIdle: "In {project}{branch_suffix}",
			stateRunning: "{agent_summary} • {model}{tokens_suffix}",
			stateWaiting: "Waiting for approval • {model}{tokens_suffix}",
			stateIdle: "Idle • {model}{tokens_suffix}",
			largeImageKey: "t3code",
			largeImageText: "T3 Code",
			showProviderBadge: true,
			showElapsedTime: true,
			showRepositoryButton: false,
			buttons: [],
		},
	};
}
