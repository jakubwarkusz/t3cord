import type { DiscordActivityButton } from "./discord.ts";

/** Rules controlling what workspace details may be published to Discord. */
export type PrivacyConfig = {
	/** Mask every project name regardless of allowlist or blocklist entries. */
	readonly hideAllProjects: boolean;
	/** Suppress thread titles in rendered templates. */
	readonly hideThreadTitle: boolean;
	/** Replacement label used when a project is hidden by privacy rules. */
	readonly privateProjectLabel: string;
	/** Display label used for T3 Code scratch threads (`No project`). */
	readonly scratchProjectLabel: string;
	/** Project titles, paths, globs, or `/regex/` patterns that must be masked. */
	readonly hiddenProjects: readonly string[];
	/** Optional allowlist. When non-empty, all non-matching projects are masked. */
	readonly allowedProjects: readonly string[];
};

/** Formatting templates and visual options for Discord Rich Presence payloads. */
export type TemplateConfig = {
	/** Primary line template when at least one agent is running. */
	readonly detailsRunning: string;
	/** Primary line template when waiting on user approval or input. */
	readonly detailsWaiting: string;
	/** Primary line template when idle. */
	readonly detailsIdle: string;
	/** Secondary line template when at least one agent is running. */
	readonly stateRunning: string;
	/** Secondary line template when waiting on user approval or input. */
	readonly stateWaiting: string;
	/** Secondary line template when idle. */
	readonly stateIdle: string;
	/** Discord art asset key for the large image. */
	readonly largeImageKey: string;
	/** Tooltip text for the large image. */
	readonly largeImageText: string;
	/** Show a provider badge as the small image when available. */
	readonly showProviderBadge: boolean;
	/** Include an elapsed session timer in the activity payload. */
	readonly showElapsedTime: boolean;
	/** Automatically add a `View repository` button from `git remote origin` for visible projects. */
	readonly showRepositoryButton: boolean;
	/** Static Discord Rich Presence buttons (up to two total). */
	readonly buttons: readonly DiscordActivityButton[];
};

/** Root configuration schema for `t3cord`. */
export type T3CordConfig = {
	/** Discord Application Client ID used for IPC handshake. */
	readonly clientId: string;
	/** Path to T3 Code's `userdata` directory containing `statev2.sqlite`. */
	readonly t3UserDataDir: string;
	/** Polling interval in milliseconds for syncing state and usage. */
	readonly pollIntervalMs: number;
	/** Idle duration in milliseconds after which presence is cleared. */
	readonly idleTimeoutMs: number;
	/** Clear presence automatically when the T3 Code desktop process is not running. */
	readonly requireT3Process: boolean;
	/** Privacy filtering rules. */
	readonly privacy: PrivacyConfig;
	/** Presence text templates and asset settings. */
	readonly templates: TemplateConfig;
};
