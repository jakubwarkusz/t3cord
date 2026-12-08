import { createInterface } from "node:readline/promises";
import { createDefaultConfig } from "../config/defaults.ts";
import { loadConfig, saveConfig } from "../config/loader.ts";
import { installAutostartService } from "../service/autostart.ts";
import type { T3CordConfig } from "../types/config.ts";

/** Options for the `t3cord init` command. */
export type InitWizardOptions = {
	/** Destination config path. */
	readonly configPath: string;
	/** Optional Discord Application Client ID override. */
	readonly clientId?: string | undefined;
	/** Skip interactive prompts and write defaults immediately. */
	readonly nonInteractive: boolean;
	/** Absolute path to the compiled CLI entry used when installing autostart. */
	readonly cliPath: string;
};

function parseYesNo(answer: string, fallback: boolean): boolean {
	const normalized = answer.trim().toLowerCase();
	if (normalized === "y" || normalized === "yes") {
		return true;
	}
	if (normalized === "n" || normalized === "no") {
		return false;
	}
	return fallback;
}

/** Runs the interactive `t3cord init` setup wizard or writes defaults in non-interactive mode. */
export async function runInitWizard(options: InitWizardOptions): Promise<void> {
	const existing = loadConfig(options.configPath);
	let next: T3CordConfig = {
		...createDefaultConfig(),
		...existing,
		...(options.clientId ? { clientId: options.clientId } : {}),
	};

	if (options.nonInteractive || !process.stdin.isTTY) {
		saveConfig(next, options.configPath);
		console.log(`Saved config to ${options.configPath}`);
		return;
	}

	const rl = createInterface({
		input: process.stdin,
		output: process.stdout,
	});

	let shouldInstallService = false;
	try {
		const hideAllAnswer = await rl.question(
			`Hide all project names? (${next.privacy.hideAllProjects ? "Y/n" : "y/N"}): `,
		);
		const hideAllProjects = parseYesNo(hideAllAnswer, next.privacy.hideAllProjects);

		const scratchAnswer = await rl.question(
			`Label for scratch threads [${next.privacy.scratchProjectLabel}]: `,
		);
		const scratchProjectLabel =
			scratchAnswer.trim().length > 0
				? scratchAnswer.trim()
				: next.privacy.scratchProjectLabel;

		const repoButtonAnswer = await rl.question(
			`Show "View repository" button for visible GitHub repos? (${next.templates.showRepositoryButton ? "Y/n" : "y/N"}): `,
		);
		const showRepositoryButton = parseYesNo(
			repoButtonAnswer,
			next.templates.showRepositoryButton,
		);

		const serviceAnswer = await rl.question(
			"Install background autostart service now? (y/N): ",
		);
		shouldInstallService = parseYesNo(serviceAnswer, false);

		next = {
			...next,
			privacy: {
				...next.privacy,
				hideAllProjects,
				scratchProjectLabel,
			},
			templates: {
				...next.templates,
				showRepositoryButton,
			},
		};
	} finally {
		rl.close();
	}

	saveConfig(next, options.configPath);
	console.log(`Saved config to ${options.configPath}`);

	if (shouldInstallService) {
		const installed = installAutostartService(
			process.execPath,
			options.cliPath,
			options.configPath,
		);
		console.log(`Installed autostart service: ${installed}`);
	}
}
