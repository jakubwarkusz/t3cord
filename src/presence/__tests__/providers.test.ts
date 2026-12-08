import { describe, expect, it } from "vitest";
import { resolveProviderMeta } from "../providers.ts";

describe("resolveProviderMeta", () => {
	it("maps all T3 Code providers to their labels and asset keys", () => {
		expect(resolveProviderMeta("codex")).toEqual({
			id: "codex",
			label: "Codex",
			assetKey: "provider-codex",
		});
		expect(resolveProviderMeta("claudeAgent")).toEqual({
			id: "claude",
			label: "Claude",
			assetKey: "provider-claude",
		});
		expect(resolveProviderMeta("cursor")).toEqual({
			id: "cursor",
			label: "Cursor",
			assetKey: "provider-cursor",
		});
		expect(resolveProviderMeta("grok")).toEqual({
			id: "grok",
			label: "Grok",
			assetKey: "provider-grok",
		});
		expect(resolveProviderMeta("opencode")).toEqual({
			id: "opencode",
			label: "OpenCode",
			assetKey: "provider-opencode",
		});
		expect(resolveProviderMeta("antigravity")).toEqual({
			id: "antigravity",
			label: "Antigravity",
			assetKey: "provider-antigravity",
		});
		expect(resolveProviderMeta("muse-code")).toEqual({
			id: "muse",
			label: "Muse Code",
			assetKey: "provider-muse",
		});
		expect(resolveProviderMeta("pi")).toEqual({
			id: "pi",
			label: "Pi",
			assetKey: "provider-pi",
		});
	});

	it("does not misclassify unrelated provider names containing 'pi'", () => {
		expect(resolveProviderMeta("copilot")).toEqual({
			id: "copilot",
			label: "copilot",
			assetKey: "provider-agent",
		});
	});
});
