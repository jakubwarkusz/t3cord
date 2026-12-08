import { existsSync } from "node:fs";
import { loadConfig } from "../config/loader.ts";
import { getDiscordIpcPaths } from "../discord/client.ts";
import { getAutostartServiceStatus } from "../service/autostart.ts";
import { isT3CodeRunning } from "../sources/t3-process.ts";
import { getT3DatabasePath, readT3State } from "../sources/t3-state.ts";
import { findLatestUsageCacheFile } from "../sources/t3-usage.ts";
import { ISSUES_URL, ui } from "./ui.ts";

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

/** Runs local environment diagnostics for `t3cord` and prints a styled report. */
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
			? `${dbPath} (${state.activity}, ${state.runningAgents} running)`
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
		label: "Autostart",
		detail: service.running
			? `Running (PID ${service.pid ?? "unknown"})`
			: service.installed
				? "Installed, not running"
				: "Not installed",
	});

	console.log(`\n${ui.bold("t3cord")} ${ui.dim("doctor")}\n`);

	for (const check of checks) {
		const icon =
			check.level === "ok"
				? ui.green("✓")
				: check.level === "warn"
					? ui.yellow("!")
					: ui.red("×");
		const label = check.label.padEnd(16, " ");
		const detail =
			check.level === "fail"
				? ui.red(check.detail)
				: check.level === "warn"
					? ui.yellow(check.detail)
					: ui.dim(check.detail);
		console.log(`  ${icon} ${label} ${detail}`);
	}

	const failures = checks.filter((check) => check.level === "fail").length;
	const warnings = checks.filter((check) => check.level === "warn").length;
	console.log("");

	if (failures > 0) {
		console.log(ui.fail(`${failures} failed, ${warnings} warnings`));
		console.log(
			`  ${ui.dim("Report an issue:")} ${ui.link("github.com/jakubwarkusz/t3cord/issues", ISSUES_URL)}\n`,
		);
		return false;
	}
	if (warnings > 0) {
		console.log(ui.warn(`Ready with ${warnings} warning${warnings === 1 ? "" : "s"}\n`));
		return true;
	}

	console.log(ui.ok("All checks passed\n"));
	return true;
}
