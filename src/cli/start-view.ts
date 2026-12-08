import type { DiscordActivity } from "../types/discord.ts";
import { formatRow, renderBox, REPO_URL, ui } from "./ui.ts";

const BANNER_LINES: readonly string[] = [
	" ▀█▀  ▀▀█  █▀▀  █▀▀█  █▀▀█  █▀▀▄",
	"  █    ▀█  █    █  █  █▄▄▀  █  █",
	"  ▀   ▀▀▀  ▀▀▀  ▀▀▀▀  ▀  ▀  ▀▀▀ ",
];

/** Options for rendering the interactive foreground `t3cord start` terminal view. */
export type StartDashboardOptions = {
	/** Path to the active config file. */
	readonly configPath: string;
	/** Configured polling interval in milliseconds. */
	readonly pollIntervalMs: number;
};

/** Interactive TTY dashboard for `t3cord start`; stays silent in non-TTY daemon mode. */
export class StartDashboard {
	readonly #configPath: string;
	readonly #pollIntervalMs: number;
	#connectionText: string = ui.yellow("○ waiting for Discord");
	#lastActivity: DiscordActivity | null | undefined;
	#lastUpdatedAt: Date | null = null;
	#lastRenderHash: string | null = null;

	constructor(options: StartDashboardOptions) {
		this.#configPath = options.configPath;
		this.#pollIntervalMs = options.pollIntervalMs;
	}

	/** Updates the displayed connection message and redraws if changed. */
	public setLog(message: string): void {
		if (message.startsWith("Connected to Discord IPC")) {
			this.#connectionText = ui.green("● Connected to Discord");
		} else if (message.startsWith("Waiting for Discord")) {
			this.#connectionText = ui.yellow("○ Waiting for Discord");
		} else {
			this.#connectionText = ui.dim(message);
		}
		this.render();
	}

	/** Updates the displayed Discord activity snapshot and redraws if changed. */
	public setActivity(activity: DiscordActivity | null): void {
		this.#lastActivity = activity;
		this.#lastUpdatedAt = new Date();
		this.render();
	}

	/** Clears the screen and renders the current dashboard frame when state changes. */
	public render(): void {
		const cardLines: string[] = [];

		if (this.#lastActivity === undefined) {
			cardLines.push(ui.dim("Syncing T3 Code state..."));
		} else if (this.#lastActivity === null) {
			cardLines.push(ui.dim("No active presence (idle or T3 Code closed)"));
		} else {
			cardLines.push(ui.bold("T3 Code"));
			if (this.#lastActivity.details) {
				cardLines.push(this.#lastActivity.details);
			}
			if (this.#lastActivity.state) {
				cardLines.push(ui.dim(this.#lastActivity.state));
			}
			if (this.#lastActivity.buttons && this.#lastActivity.buttons.length > 0) {
				cardLines.push(
					"",
					this.#lastActivity.buttons.map((b) => ui.cyan(`[ ${b.label} ]`)).join("  "),
				);
			}
		}

		const updatedLabel = this.#lastUpdatedAt
			? this.#lastUpdatedAt.toLocaleTimeString([], {
					hour: "2-digit",
					minute: "2-digit",
					second: "2-digit",
				})
			: "pending";

		const frame = [
			"",
			...BANNER_LINES.map((line) => ui.bold(line)),
			"",
			renderBox("Live Presence", cardLines),
			"",
			formatRow("Discord", this.#connectionText, 12),
			formatRow("Config", ui.dim(this.#configPath), 12),
			formatRow(
				"Sync",
				ui.dim(
					`every ${Math.round(this.#pollIntervalMs / 1_000)}s + WAL watch (last: ${updatedLabel})`,
				),
				12,
			),
			formatRow("GitHub", ui.link("github.com/jakubwarkusz/t3cord", REPO_URL), 12),
			"",
			`  ${ui.dim("Press Ctrl+C to stop")}`,
			"",
		].join("\n");

		if (frame === this.#lastRenderHash) {
			return;
		}
		this.#lastRenderHash = frame;

		process.stdout.write(`\x1b[2J\x1b[H${frame}`);
	}
}
