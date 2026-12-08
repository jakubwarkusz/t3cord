import { existsSync } from "node:fs";
import { loadConfig } from "../config/loader.ts";
import { getDiscordIpcPaths } from "../discord/client.ts";
import { getAutostartServiceStatus } from "../service/autostart.ts";
import { isT3CodeRunning } from "../sources/t3-process.ts";
import { getT3DatabasePath, readT3State } from "../sources/t3-state.ts";
import { findLatestUsageCacheFile } from "../sources/t3-usage.ts";

type CheckLevel = "ok" | "warn" | "fail";

type DoctorCheck = {
	readonly level: CheckLevel;
	readonly label: string;
	readonly detail: string;
};

function findExistingDiscordSocket(): string | null {
	for (const candidate of getDiscordIpcPaths()) {
		if (candidate.startsWith("\\\\?\\pipe\\")) {
			continue;
		}
		if (existsSync(candidate)) {
			return candidate;
		}
	}
	return null;
}

/** Runs local environment diagnostics for `t3cord` and prints a concise report. */
export function runDoctor(configPath: string): boolean {
	const config = loadConfig(configPath);
	const checks: DoctorCheck[] = [];

	checks.push({
		level: "ok",
		label: "Node.js",
		detail: process.version,
	});

	checks.push({
		level: existsSync(configPath) ? "ok" : "warn",
		label: "Config",
		detail: existsSync(configPath) ? configPath : `Using defaults (${configPath} not created)`,
	});

	const dbPath = getT3DatabasePath(config.t3UserDataDir);
	const state = readT3State(config.t3UserDataDir);
	checks.push({
		level: state ? "ok" : "fail",
		label: "T3 Code DB",
		detail: state
			? `${dbPath} (activity: ${state.activity}, running: ${state.runningAgents})`
			: `Not found at ${dbPath}`,
	});

	const usageFile = findLatestUsageCacheFile(config.t3UserDataDir);
	checks.push({
		level: usageFile ? "ok" : "warn",
		label: "Usage cache",
		detail: usageFile ?? `No usage-scan-cache-v*.json in ${config.t3UserDataDir}`,
	});

	const t3Running = isT3CodeRunning();
	checks.push({
		level: t3Running ? "ok" : "warn",
		label: "T3 Code process",
		detail: t3Running ? "Running" : "Not detected",
	});

	const discordSocket = findExistingDiscordSocket();
	checks.push({
		level: discordSocket ? "ok" : "warn",
		label: "Discord IPC",
		detail:
			discordSocket ??
			(process.platform === "win32"
				? "Named pipe checked on connect"
				: "No active discord-ipc socket found (is Discord open?)"),
	});

	const service = getAutostartServiceStatus();
	checks.push({
		level: service.running ? "ok" : "warn",
		label: "Autostart service",
		detail: service.running
			? `Running (PID ${service.pid ?? "unknown"})`
			: service.installed
				? "Installed, not running"
				: "Not installed",
	});

	for (const check of checks) {
		const tag = check.level === "ok" ? "[ok]  " : check.level === "warn" ? "[warn]" : "[fail]";
		console.log(`${tag} ${check.label}: ${check.detail}`);
	}

	return checks.every((check) => check.level !== "fail");
}
