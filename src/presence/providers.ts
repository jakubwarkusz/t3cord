/** Normalized display metadata and Discord asset key for a T3 Code provider. */
export type T3ProviderMeta = {
	/** Canonical provider slug. */
	readonly id: string;
	/** Human-readable provider name shown in tooltips and templates. */
	readonly label: string;
	/** Discord Developer Portal art asset key for the provider badge. */
	readonly assetKey: string;
};

type ProviderDefinition = readonly [aliases: readonly string[], meta: T3ProviderMeta];

const PROVIDERS: readonly ProviderDefinition[] = [
	[["codex", "openai"], { id: "codex", label: "Codex", assetKey: "provider-codex" }],
	[["claude", "anthropic"], { id: "claude", label: "Claude", assetKey: "provider-claude" }],
	[["cursor"], { id: "cursor", label: "Cursor", assetKey: "provider-cursor" }],
	[["grok", "xai"], { id: "grok", label: "Grok", assetKey: "provider-grok" }],
	[["opencode"], { id: "opencode", label: "OpenCode", assetKey: "provider-opencode" }],
	[
		["antigravity"],
		{ id: "antigravity", label: "Antigravity", assetKey: "provider-antigravity" },
	],
	[["muse"], { id: "muse", label: "Muse Code", assetKey: "provider-muse" }],
	[["pi"], { id: "pi", label: "Pi", assetKey: "provider-pi" }],
	[["gemini"], { id: "gemini", label: "Gemini", assetKey: "provider-gemini" }],
];

function matchesAlias(normalized: string, alias: string): boolean {
	if (alias === "pi") {
		return normalized === "pi" || normalized === "pi-agent" || normalized.startsWith("pi_");
	}
	return normalized === alias || normalized.includes(alias);
}

/** Resolves a raw T3 Code provider identifier to its display label and Discord asset key. */
export function resolveProviderMeta(provider: string | null): T3ProviderMeta | null {
	const trimmed = provider?.trim();
	if (!trimmed) {
		return null;
	}

	const normalized = trimmed.toLowerCase();
	for (const [aliases, meta] of PROVIDERS) {
		if (aliases.some((alias) => matchesAlias(normalized, alias))) {
			return meta;
		}
	}

	return {
		id: normalized,
		label: trimmed,
		assetKey: "provider-agent",
	};
}
