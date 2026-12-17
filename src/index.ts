export {
	createDefaultConfig,
	DEFAULT_CONFIG_DIR,
	DEFAULT_CONFIG_PATH,
	DEFAULT_DISCORD_CLIENT_ID,
	DEFAULT_T3_USER_DATA_DIR,
} from "./config/defaults.ts";
export { loadConfig, mergeConfig, saveConfig } from "./config/loader.ts";
export { DiscordIpcClient, getDiscordIpcPaths } from "./discord/client.ts";
export type { DiscordIpcClientOptions } from "./discord/client.ts";
export { decodeIpcFrames, encodeIpcFrame } from "./discord/protocol.ts";
export type { DecodeFramesResult } from "./discord/protocol.ts";
export { buildDiscordActivity } from "./presence/builder.ts";
export type { BuildPresenceInput } from "./presence/builder.ts";
export {
	isProjectHidden,
	isScratchProject,
	sanitizeProjectName,
	sanitizeThreadTitle,
} from "./presence/privacy.ts";
export { resolveProviderMeta } from "./presence/providers.ts";
export type { T3ProviderMeta } from "./presence/providers.ts";
export {
	clampDiscordText,
	formatCompactNumber,
	formatUsd,
	renderTemplate,
} from "./presence/template.ts";
export {
	getAutostartServiceStatus,
	getLaunchAgentPath,
	getSystemdUnitPath,
	getWindowsLauncherPath,
	installAutostartService,
	renderLaunchdPlist,
	renderSystemdUnit,
	renderWindowsLauncherVbs,
	uninstallAutostartService,
} from "./service/autostart.ts";
export type { AutostartServiceStatus } from "./service/autostart.ts";
export { T3CordRunner } from "./service/runner.ts";
export type { RunnerOptions } from "./service/runner.ts";
export { SessionTracker } from "./service/session.ts";
export type { SessionTrackerOptions } from "./service/session.ts";
export {
	clearGitRemoteCache,
	normalizeGitHubRemoteUrl,
	resolveGitHubRepositoryUrl,
} from "./sources/git-remote.ts";
export { isT3CodeRunning } from "./sources/t3-process.ts";
export { getT3DatabasePath, readT3State, readT3StateFromDatabase } from "./sources/t3-state.ts";
export {
	aggregateUsageDocument,
	findLatestUsageCacheFile,
	readT3Usage,
} from "./sources/t3-usage.ts";
export type { PrivacyConfig, T3CordConfig, TemplateConfig } from "./types/config.ts";
export { DISCORD_IPC_OPCODE } from "./types/discord.ts";
export type {
	DiscordActivity,
	DiscordActivityAssets,
	DiscordActivityButton,
	DiscordActivityTimestamps,
	DiscordIpcFrame,
	DiscordIpcOpcode,
} from "./types/discord.ts";
export type {
	T3AgentActivity,
	T3ModelSelection,
	T3ProjectInfo,
	T3StateSnapshot,
	T3ThreadInfo,
} from "./types/t3.ts";
export type { TokenTotals, UsageSnapshot } from "./types/usage.ts";
