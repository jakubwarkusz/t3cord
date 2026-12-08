import { realpathSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";
import { DEFAULT_CONFIG_PATH } from "../config/defaults.ts";
import { loadConfig } from "../config/loader.ts";
import { buildDiscordActivity } from "../presence/builder.ts";
import {
	getAutostartServiceStatus,
	installAutostartService,
	uninstallAutostartService,
} from "../service/autostart.ts";
import { T3CordRunner } from "../service/runner.ts";
import { resolveGitHubRepositoryUrl } from "../sources/git-remote.ts";
import { isT3CodeRunning } from "../sources/t3-process.ts";
import { readT3State } from "../sources/t3-state.ts";
import { readT3Usage } from "../sources/t3-usage.ts";
import type { T3CordConfig } from "../types/config.ts";
import { runDoctor } from "./doctor.ts";
import { runInitWizard } from "./init.ts";

function printHelp(): void {
	console.log(`t3cord: Discord Rich Presence for T3 Code

Usage:
  t3cord <command> [options]

Commands:
  start                 Run the Discord RPC daemon in the foreground
  preview               Print the current computed Discord status without connecting
  doctor                Check T3 Code database, usage cache, Discord IPC, and service health
  init                  Interactive setup wizard (pass --yes to skip prompts)
  service install       Install background autostart service (launchd / systemd / Task Scheduler)
  service uninstall     Remove background autostart service
  service status        Show background autostart service status and recent logs

Options:
  --config <path>       Path to config file (default: ${DEFAULT_CONFIG_PATH})
  --client-id <id>      Discord Application Client ID (for init / start)
  --yes, -y             Skip interactive prompts in init
  --help, -h            Show this help message`);
}

function handlePreview(configPath: string): void {
	const config = loadConfig(configPath);
	const state = readT3State(config.t3UserDataDir);
	if (!state) {
		console.error(`Could not find T3 Code database in ${config.t3UserDataDir}`);
		process.exitCode = 1;
		return;
	}

	const nowMs = Date.now();
	const usage = readT3Usage(config.t3UserDataDir, nowMs, nowMs);
	const repositoryUrl = config.templates.showRepositoryButton
		? resolveGitHubRepositoryUrl(state.activeProject?.workspaceRoot ?? null)
		: null;
	const activity = buildDiscordActivity({
		state,
		usage,
		config,
		sessionStartMs: nowMs,
		nowMs,
		repositoryUrl,
	});

	console.log(
		JSON.stringify(
			{
				t3ProcessRunning: isT3CodeRunning(),
				state,
				usage,
				discordActivity: activity,
			},
			null,
			2,
		),
	);
}

async function handleStart(
	configPath: string,
	clientIdOverride: string | undefined,
): Promise<void> {
	const loaded = loadConfig(configPath);
	const config: T3CordConfig = clientIdOverride
		? { ...loaded, clientId: clientIdOverride }
		: loaded;

	const runner = new T3CordRunner({
		config,
		onLog: (message) => {
			console.log(`[t3cord] ${message}`);
		},
	});

	const shutdown = (): void => {
		console.log("[t3cord] Shutting down...");
		runner.stop();
		process.exit(0);
	};

	process.on("SIGINT", shutdown);
	process.on("SIGTERM", shutdown);

	await runner.start();
}

/** Parses CLI arguments and executes the requested `t3cord` command. */
export async function runCli(argv: readonly string[] = process.argv.slice(2)): Promise<void> {
	const { values, positionals } = parseArgs({
		args: [...argv],
		allowPositionals: true,
		options: {
			config: { type: "string" },
			"client-id": { type: "string" },
			yes: { type: "boolean", short: "y" },
			help: { type: "boolean", short: "h" },
		},
	});

	const command = positionals[0];
	const subcommand = positionals[1];
	const configPath = values.config ?? DEFAULT_CONFIG_PATH;

	if (values.help || !command) {
		printHelp();
		return;
	}

	if (command === "init") {
		await runInitWizard({
			configPath,
			clientId: values["client-id"],
			nonInteractive: Boolean(values.yes || values["client-id"]),
			cliPath: fileURLToPath(import.meta.url),
		});
		return;
	}

	if (command === "preview") {
		handlePreview(configPath);
		return;
	}

	if (command === "doctor") {
		const healthy = runDoctor(configPath);
		if (!healthy) {
			process.exitCode = 1;
		}
		return;
	}

	if (command === "start") {
		await handleStart(configPath, values["client-id"]);
		return;
	}

	if (command === "service") {
		if (subcommand === "install") {
			const cliPath = fileURLToPath(import.meta.url);
			const installed = installAutostartService(process.execPath, cliPath, configPath);
			console.log(`Installed autostart service: ${installed}`);
			return;
		}
		if (subcommand === "uninstall") {
			const removed = uninstallAutostartService();
			console.log(`Removed autostart service: ${removed}`);
			return;
		}
		if (subcommand === "status") {
			const status = getAutostartServiceStatus();
			console.log(
				status.running
					? `Running (PID ${status.pid ?? "unknown"})`
					: status.installed
						? "Installed (stopped)"
						: "Not installed",
			);
			if (status.servicePath) {
				console.log(`Service: ${status.servicePath}`);
			}
			for (const line of status.recentLogs) {
				console.log(line);
			}
			return;
		}
		console.error(`Unknown service action: ${subcommand ?? "(missing)"}`);
		process.exitCode = 1;
		return;
	}

	console.error(`Unknown command: ${command}`);
	printHelp();
	process.exitCode = 1;
}

function isDirectExecution(): boolean {
	if (!process.argv[1]) {
		return false;
	}
	try {
		return realpathSync(fileURLToPath(import.meta.url)) === realpathSync(process.argv[1]);
	} catch {
		return fileURLToPath(import.meta.url) === process.argv[1];
	}
}

if (isDirectExecution()) {
	runCli().catch((error: unknown) => {
		const message = error instanceof Error ? error.message : String(error);
		console.error(`[t3cord] ${message}`);
		process.exit(1);
	});
}
