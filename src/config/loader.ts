import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";
import type { PrivacyConfig, T3CordConfig, TemplateConfig } from "../types/config.ts";
import type { DiscordActivityButton } from "../types/discord.ts";
import { createDefaultConfig, DEFAULT_CONFIG_PATH } from "./defaults.ts";

type DeepPartialConfig = {
	readonly clientId?: unknown;
	readonly t3UserDataDir?: unknown;
	readonly pollIntervalMs?: unknown;
	readonly idleTimeoutMs?: unknown;
	readonly requireT3Process?: unknown;
	readonly privacy?: Record<string, unknown>;
	readonly templates?: Record<string, unknown>;
};

function asObject(value: unknown): Record<string, unknown> {
	return typeof value === "object" && value !== null && !Array.isArray(value)
		? (value as Record<string, unknown>)
		: {};
}

function mergeSection<T extends Record<string, unknown>>(
	defaults: T,
	input: Record<string, unknown>,
): T {
	const result: Record<string, unknown> = { ...defaults };

	for (const key of Object.keys(defaults)) {
		const fallback = defaults[key];
		const candidate = input[key];

		if (typeof fallback === "string" && typeof candidate === "string") {
			result[key] = candidate;
		} else if (typeof fallback === "boolean" && typeof candidate === "boolean") {
			result[key] = candidate;
		} else if (Array.isArray(fallback) && Array.isArray(candidate)) {
			result[key] = candidate.filter(
				(item): item is string => typeof item === "string" && item.length > 0,
			);
		}
	}

	return result as T;
}

function parseButtons(value: unknown): readonly DiscordActivityButton[] {
	if (!Array.isArray(value)) {
		return [];
	}

	const buttons: DiscordActivityButton[] = [];
	for (const entry of value) {
		const record = asObject(entry);
		const label = typeof record.label === "string" ? record.label.trim() : "";
		const url = typeof record.url === "string" ? record.url.trim() : "";
		if (
			label.length >= 1 &&
			label.length <= 32 &&
			(url.startsWith("https://") || url.startsWith("http://"))
		) {
			buttons.push({ label, url });
		}
		if (buttons.length >= 2) {
			break;
		}
	}
	return buttons;
}

/** Merges a raw parsed config object with default values, ignoring invalid fields. */
export function mergeConfig(raw: unknown): T3CordConfig {
	const defaults = createDefaultConfig();
	const input = asObject(raw) as DeepPartialConfig;

	const pollIntervalMs =
		typeof input.pollIntervalMs === "number" &&
		Number.isFinite(input.pollIntervalMs) &&
		input.pollIntervalMs >= 1_000
			? input.pollIntervalMs
			: defaults.pollIntervalMs;

	const idleTimeoutMs =
		typeof input.idleTimeoutMs === "number" &&
		Number.isFinite(input.idleTimeoutMs) &&
		input.idleTimeoutMs >= 60_000
			? input.idleTimeoutMs
			: defaults.idleTimeoutMs;

	return {
		clientId: typeof input.clientId === "string" ? input.clientId : defaults.clientId,
		t3UserDataDir:
			typeof input.t3UserDataDir === "string" ? input.t3UserDataDir : defaults.t3UserDataDir,
		pollIntervalMs,
		idleTimeoutMs,
		requireT3Process:
			typeof input.requireT3Process === "boolean"
				? input.requireT3Process
				: defaults.requireT3Process,
		privacy: mergeSection<PrivacyConfig>(defaults.privacy, asObject(input.privacy)),
		templates: {
			...mergeSection<TemplateConfig>(defaults.templates, asObject(input.templates)),
			buttons: parseButtons(asObject(input.templates).buttons),
		},
	};
}

/** Loads configuration from disk, returning defaults when the file does not exist. */
export function loadConfig(configPath: string = DEFAULT_CONFIG_PATH): T3CordConfig {
	if (!existsSync(configPath)) {
		return createDefaultConfig();
	}
	return mergeConfig(JSON.parse(readFileSync(configPath, "utf8")));
}

/** Writes the configuration to disk as formatted JSON, creating parent directories if needed. */
export function saveConfig(config: T3CordConfig, configPath: string = DEFAULT_CONFIG_PATH): void {
	mkdirSync(dirname(configPath), { recursive: true });
	writeFileSync(configPath, `${JSON.stringify(config, null, "\t")}\n`, "utf8");
}
