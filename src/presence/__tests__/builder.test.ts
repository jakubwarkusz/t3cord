import { describe, expect, it } from "vitest";
import { createDefaultConfig } from "../../config/defaults.ts";
import { buildDiscordActivity } from "../builder.ts";
import { clampDiscordText, formatCompactNumber, formatUsd } from "../template.ts";

describe("buildDiscordActivity", () => {
	const nowMs = new Date("2026-12-08T19:00:00.000Z").getTime();

	it("builds a rich activity payload with tokens and provider badge", () => {
		const config = createDefaultConfig();
		const activity = buildDiscordActivity({
			config,
			sessionStartMs: nowMs - 120_000,
			nowMs,
			state: {
				activeProject: {
					id: "p1",
					title: "t3cord",
					workspaceRoot: "/Users/jakub/projekty/t3cord",
				},
				activeThread: {
					id: "t1",
					projectId: "p1",
					title: "Secret prompt",
					provider: "claude",
					model: "claude-opus-4-6",
					branch: "main",
					interactionMode: "default",
					updatedAt: nowMs,
					lastVisitedAt: nowMs,
				},
				activity: "running",
				runningAgents: 2,
				waitingRequests: 0,
				activeSubagents: 1,
				lastActivityAt: nowMs,
			},
			usage: {
				todayTokens: {
					input: 500_000,
					output: 250_000,
					cacheRead: 750_000,
					cacheWrite: 0,
					reasoning: 0,
					total: 1_500_000,
				},
				todayCostUsd: 4.25,
				sessionTokens: {
					input: 100_000,
					output: 50_000,
					cacheRead: 0,
					cacheWrite: 0,
					reasoning: 0,
					total: 150_000,
				},
				sessionCostUsd: 0.85,
				sourceFile: null,
			},
		});

		expect(activity?.details).toBe("Working on t3cord (main)");
		expect(activity?.state).toBe("2 agents running • claude-opus-4-6 • 1.5M tok");
		expect(activity?.assets?.small_image).toBe("provider-claude");
	});

	it("returns null when idle past idleTimeoutMs", () => {
		const config = createDefaultConfig();
		const activity = buildDiscordActivity({
			config,
			sessionStartMs: nowMs - 3_600_000,
			nowMs,
			state: {
				activeProject: null,
				activeThread: null,
				activity: "idle",
				runningAgents: 0,
				waitingRequests: 0,
				activeSubagents: 0,
				lastActivityAt: nowMs - config.idleTimeoutMs - 1_000,
			},
			usage: {
				todayTokens: {
					input: 0,
					output: 0,
					cacheRead: 0,
					cacheWrite: 0,
					reasoning: 0,
					total: 0,
				},
				todayCostUsd: 0,
				sessionTokens: {
					input: 0,
					output: 0,
					cacheRead: 0,
					cacheWrite: 0,
					reasoning: 0,
					total: 0,
				},
				sessionCostUsd: 0,
				sourceFile: null,
			},
		});

		expect(activity).toBeNull();
	});

	it("formats compact numbers, USD, and clamps long Discord strings", () => {
		expect(formatCompactNumber(950)).toBe("950");
		expect(formatCompactNumber(12_400)).toBe("12.4K");
		expect(formatCompactNumber(2_000_000)).toBe("2M");
		expect(formatUsd(0.002)).toBe("<$0.01");
		expect(formatUsd(1.5)).toBe("$1.50");
		expect(clampDiscordText("a".repeat(200))).toHaveLength(128);
	});

	it("attaches repository and custom buttons respecting privacy and max 2 limit", () => {
		const base = createDefaultConfig();
		const activity = buildDiscordActivity({
			config: {
				...base,
				templates: {
					...base.templates,
					showRepositoryButton: true,
					buttons: [
						{ label: "Website", url: "https://wrksz.dev" },
						{ label: "Ignored third", url: "https://example.com" },
					],
				},
			},
			sessionStartMs: nowMs,
			nowMs,
			repositoryUrl: "https://github.com/jakubwarkusz/t3cord",
			state: {
				activeProject: {
					id: "p1",
					title: "t3cord",
					workspaceRoot: "/Users/jakub/projekty/t3cord",
				},
				activeThread: null,
				activity: "running",
				runningAgents: 1,
				waitingRequests: 0,
				activeSubagents: 0,
				lastActivityAt: nowMs,
			},
			usage: {
				todayTokens: {
					input: 0,
					output: 0,
					cacheRead: 0,
					cacheWrite: 0,
					reasoning: 0,
					total: 0,
				},
				todayCostUsd: 0,
				sessionTokens: {
					input: 0,
					output: 0,
					cacheRead: 0,
					cacheWrite: 0,
					reasoning: 0,
					total: 0,
				},
				sessionCostUsd: 0,
				sourceFile: null,
			},
		});

		expect(activity?.buttons).toEqual([
			{ label: "View repository", url: "https://github.com/jakubwarkusz/t3cord" },
			{ label: "Website", url: "https://wrksz.dev" },
		]);
	});
});
