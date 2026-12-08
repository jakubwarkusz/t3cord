import { readFileSync, realpathSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";
import { DEFAULT_CONFIG_PATH } from "../config/defaults.ts";
import { loadConfig } from "../config/loader.ts";
import { buildDiscordActivity } from "../presence/builder.ts";
import { resolveProviderMeta } from "../presence/providers.ts";
import { formatCompactNumber, formatUsd } from "../presence/template.ts";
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
import { StartDashboard } from "./start-view.ts";
import { formatRow, ISSUES_URL, renderBox, REPO_URL, ui } from "./ui.ts";

function readPackageVersion(): string {
	try {
		const pkgPath = join(dirname(fileURLToPath(import.meta.url)), "..", "package.json");
		const parsed = JSON.parse(readFileSync(pkgPath, "utf8")) as { readonly version?: unknown };
		return typeof parsed.version === "string" ? parsed.version : "0.0.0";
	} catch {
		return "0.0.0";
	}
}

function formatHelpRow(name: string, desc: string): string {
	return `  ${ui.cyan(name.padEnd(22, " "))} ${ui.dim(desc)}`;
}

function printHelp(): void {
	const version = readPackageVersion();
	console.log(
		[
			"",
			`${ui.bold("t3cord")} ${ui.dim(`v${version}`)} ${ui.dim("Discord Rich Presence for T3 Code")}`,
			"",
			ui.bold("Usage"),
			`  t3cord ${ui.cyan("<command>")} ${ui.dim("[options]")}`,
			"",
			ui.bold("Commands"),
			formatHelpRow("start", "Run the Discord RPC daemon in the foreground"),
			formatHelpRow("preview", "Preview the current Discord Rich Presence card"),
			formatHelpRow("doctor", "Check T3 Code DB, usage cache, Discord IPC, and service"),
			formatHelpRow("init", "Interactive setup wizard (pass --yes to skip prompts)"),
			formatHelpRow("service install", "Install background autostart service"),
			formatHelpRow(
				"service restart",
				"Reload background autostart service with current binary",
			),
			formatHelpRow("service uninstall", "Remove background autostart service"),
			formatHelpRow("service status", "Show background autostart status, version, and logs"),
			"",
			ui.bold("Options"),
			formatHelpRow("--config <path>", `Config path (default: ${DEFAULT_CONFIG_PATH})`),
			formatHelpRow("--client-id <id>", "Override Discord Application Client ID"),
			formatHelpRow("--json", "Output raw JSON (for preview)"),
			formatHelpRow("--yes, -y", "Skip interactive prompts in init"),
			formatHelpRow("--version, -v", "Print t3cord version"),
			formatHelpRow("--help, -h", "Show this help message"),
			"",
			ui.bold("Links"),
			formatRow("GitHub", ui.link("github.com/jakubwarkusz/t3cord", REPO_URL), 10),
			formatRow("Issues", ui.link("github.com/jakubwarkusz/t3cord/issues", ISSUES_URL), 10),
			"",
		].join("\n"),
	);
}

function handlePreview(configPath: string, asJson: boolean): void {
	const config = loadConfig(configPath);
	const state = readT3State(config.t3UserDataDir);
	if (!state) {
		console.error(ui.fail(`Could not find T3 Code database in ${config.t3UserDataDir}`));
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
	const t3Running = isT3CodeRunning();

	if (asJson) {
		console.log(
			JSON.stringify(
				{
					t3ProcessRunning: t3Running,
					state,
					usage,
					discordActivity: activity,
				},
				null,
				2,
			),
		);
		return;
	}

	const statusBadge =
		state.activity === "running"
			? ui.green("● running")
			: state.activity === "waiting"
				? ui.yellow("● waiting")
				: ui.dim("○ idle");

	const providerMeta = resolveProviderMeta(state.activeThread?.provider ?? null);

	console.log("");
	if (activity) {
		const cardLines: string[] = [
			`${ui.bold("T3 Code")}  ${statusBadge}`,
			...(activity.details ? [activity.details] : []),
			...(activity.state ? [ui.dim(activity.state)] : []),
		];
		if (activity.buttons && activity.buttons.length > 0) {
			cardLines.push("", activity.buttons.map((b) => ui.cyan(`[ ${b.label} ]`)).join("  "));
		}
		console.log(renderBox("Discord Presence", cardLines));
	} else {
		console.log(renderBox("Discord Presence", [ui.dim("Hidden (idle timeout exceeded)")]));
	}

	console.log("");
	console.log(formatRow("Project", state.activeProject?.title ?? ui.dim("none")));
	console.log(
		formatRow(
			"Model",
			state.activeThread?.model
				? `${state.activeThread.model} ${ui.dim(`(${providerMeta?.label ?? state.activeThread.provider})`)}`
				: ui.dim("none"),
		),
	);
	console.log(
		formatRow(
			"Today",
			`${formatCompactNumber(usage.todayTokens.total)} tok ${ui.dim(`(${formatUsd(usage.todayCostUsd)})`)}`,
		),
	);
	console.log(formatRow("T3 Code", t3Running ? ui.green("running") : ui.yellow("not detected")));
	console.log("");
}

async function handleStart(
	configPath: string,
	clientIdOverride: string | undefined,
): Promise<void> {
	const loaded = loadConfig(configPath);
	const config: T3CordConfig = clientIdOverride
		? { ...loaded, clientId: clientIdOverride }
		: loaded;

	const interactive = Boolean(process.stdout.isTTY);
	const dashboard = interactive
		? new StartDashboard({
				configPath,
				pollIntervalMs: config.pollIntervalMs,
			})
		: null;

	if (dashboard) {
		dashboard.render();
	} else {
		console.log(`[t3cord] v${readPackageVersion()} started`);
	}

	const runner = new T3CordRunner({
		config,
		onLog: (message) => {
			if (dashboard) {
				dashboard.setLog(message);
			} else {
				console.log(`[t3cord] ${message}`);
			}
		},
		onActivity: (activity) => {
			dashboard?.setActivity(activity);
		},
	});

	const shutdown = (): void => {
		if (dashboard) {
			console.log(`\n${ui.dim("[t3cord]")} Stopped.`);
		} else {
			console.log("[t3cord] Shutting down...");
		}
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
			json: { type: "boolean" },
			yes: { type: "boolean", short: "y" },
			version: { type: "boolean", short: "v" },
			help: { type: "boolean", short: "h" },
		},
	});

	const command = positionals[0];
	const subcommand = positionals[1];
	const configPath = values.config ?? DEFAULT_CONFIG_PATH;

	if (values.version) {
		console.log(`t3cord v${readPackageVersion()}`);
		return;
	}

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
		handlePreview(configPath, Boolean(values.json));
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
		if (subcommand === "install" || subcommand === "restart") {
			const cliPath = fileURLToPath(import.meta.url);
			const installed = installAutostartService(process.execPath, cliPath, configPath);
			const verb = subcommand === "restart" ? "Restarted" : "Installed";
			console.log(ui.ok(`${verb} autostart service: ${ui.cyan(installed)}`));
			return;
		}
		if (subcommand === "uninstall") {
			const removed = uninstallAutostartService();
			console.log(ui.ok(`Removed autostart service: ${ui.dim(removed)}`));
			return;
		}
		if (subcommand === "status") {
			const status = getAutostartServiceStatus();
			const version = readPackageVersion();
			console.log(`\n${ui.bold("t3cord")} ${ui.dim(`service (v${version})`)}\n`);
			console.log(
				formatRow(
					"Status",
					status.running
						? ui.green(`● running (PID ${status.pid ?? "unknown"})`)
						: status.installed
							? ui.yellow("○ installed (stopped)")
							: ui.dim("○ not installed"),
				),
			);
			console.log(formatRow("CLI version", `v${version}`));
			if (status.binaryPath) {
				console.log(formatRow("Binary", ui.dim(status.binaryPath)));
			}
			if (status.servicePath) {
				console.log(formatRow("Service", ui.dim(status.servicePath)));
			}
			if (status.recentLogs.length > 0) {
				console.log(`\n  ${ui.dim("Recent logs")}`);
				for (const line of status.recentLogs) {
					console.log(`  ${ui.dim(line)}`);
				}
			}
			console.log("");
			return;
		}
		console.error(ui.fail(`Unknown service action: ${subcommand ?? "(missing)"}`));
		process.exitCode = 1;
		return;
	}

	console.error(ui.fail(`Unknown command: ${command}`));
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
		console.error(ui.fail(message));
		process.exit(1);
	});
}
