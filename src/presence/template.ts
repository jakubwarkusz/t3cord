const DISCORD_MAX_TEXT_LENGTH = 128;
const DISCORD_MIN_TEXT_LENGTH = 2;

/** Formats large token counts into compact human-readable strings (e.g. `12.4K`, `1.5M`). */
export function formatCompactNumber(count: number): string {
	if (!Number.isFinite(count) || count <= 0) {
		return "0";
	}
	if (count >= 1_000_000_000) {
		return `${(count / 1_000_000_000).toFixed(1).replace(/\.0$/, "")}B`;
	}
	if (count >= 1_000_000) {
		return `${(count / 1_000_000).toFixed(1).replace(/\.0$/, "")}M`;
	}
	if (count >= 1_000) {
		return `${(count / 1_000).toFixed(1).replace(/\.0$/, "")}K`;
	}
	return String(Math.round(count));
}

/** Formats a USD amount for display in presence lines. */
export function formatUsd(amount: number): string {
	if (!Number.isFinite(amount) || amount <= 0) {
		return "$0.00";
	}
	if (amount < 0.01) {
		return "<$0.01";
	}
	return `$${amount.toFixed(2)}`;
}

/** Clamps a string to Discord's Rich Presence field length constraints (2 to 128 characters). */
export function clampDiscordText(text: string): string {
	const trimmed = text.trim();
	if (trimmed.length === 0) {
		return "";
	}
	if (trimmed.length < DISCORD_MIN_TEXT_LENGTH) {
		return `${trimmed} `;
	}
	if (trimmed.length <= DISCORD_MAX_TEXT_LENGTH) {
		return trimmed;
	}
	return `${trimmed.slice(0, DISCORD_MAX_TEXT_LENGTH - 1)}…`;
}

/** Interpolates `{placeholder}` tokens, cleans dangling separators, and clamps to Discord limits. */
export function renderTemplate(
	template: string,
	variables: Readonly<Record<string, string>>,
): string {
	const rendered = template
		.replace(/\{([a-z0-9_]+)\}/gi, (_match, key: string) => variables[key] ?? "")
		.replace(/\s{2,}/g, " ")
		.replace(/\s*•\s*$/g, "")
		.replace(/^\s*•\s*/g, "")
		.trim();

	return clampDiscordText(rendered);
}
