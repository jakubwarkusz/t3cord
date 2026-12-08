import { stripVTControlCharacters, styleText } from "node:util";

const useColor = Boolean(process.stdout.isTTY) && process.env.NO_COLOR === undefined;

function paint(format: Parameters<typeof styleText>[0], text: string): string {
	return useColor ? styleText(format, text) : text;
}

/** Public GitHub repository URL for `t3cord`. */
export const REPO_URL = "https://github.com/jakubwarkusz/t3cord";

/** Public GitHub issues URL for `t3cord`. */
export const ISSUES_URL = "https://github.com/jakubwarkusz/t3cord/issues";

/** Terminal styling helpers backed by Node's built-in `node:util` `styleText`. */
export const ui: {
	readonly bold: (text: string) => string;
	readonly dim: (text: string) => string;
	readonly green: (text: string) => string;
	readonly yellow: (text: string) => string;
	readonly red: (text: string) => string;
	readonly cyan: (text: string) => string;
	readonly link: (label: string, url: string) => string;
	readonly ok: (text: string) => string;
	readonly warn: (text: string) => string;
	readonly fail: (text: string) => string;
} = {
	bold: (text) => paint("bold", text),
	dim: (text) => paint("dim", text),
	green: (text) => paint("green", text),
	yellow: (text) => paint("yellow", text),
	red: (text) => paint("red", text),
	cyan: (text) => paint("cyan", text),
	link: (label, url) =>
		useColor ? `\u001B]8;;${url}\u0007${paint("dim", label)}\u001B]8;;\u0007` : url,
	ok: (text) => `${paint("green", "✓")} ${text}`,
	warn: (text) => `${paint("yellow", "!")} ${text}`,
	fail: (text) => `${paint("red", "×")} ${text}`,
};

function visibleLength(text: string): number {
	return stripVTControlCharacters(text).length;
}

/** Renders a clean rounded Unicode box around styled lines. */
export function renderBox(title: string, lines: readonly string[]): string {
	const cleanTitle = stripVTControlCharacters(title);
	const contentWidth = Math.max(
		cleanTitle.length + 4,
		...lines.map((line) => visibleLength(line)),
		36,
	);
	const innerWidth = contentWidth + 2;
	const topFill = Math.max(0, innerWidth - cleanTitle.length - 3);
	const top = `${ui.dim("╭─")} ${ui.bold(title)} ${ui.dim(`${"─".repeat(topFill)}╮`)}`;
	const bottom = ui.dim(`╰${"─".repeat(innerWidth)}╯`);

	const body = lines.map((line) => {
		const pad = Math.max(0, contentWidth - visibleLength(line));
		return `${ui.dim("│")} ${line}${" ".repeat(pad)} ${ui.dim("│")}`;
	});

	return [top, ...body, bottom].join("\n");
}

/** Formats a compact key-value row with right-padded dim label. */
export function formatRow(label: string, value: string, width = 16): string {
	const padded = label.padEnd(width, " ");
	return `  ${ui.dim(padded)} ${value}`;
}
