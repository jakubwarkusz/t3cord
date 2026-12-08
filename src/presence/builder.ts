import type { T3CordConfig } from "../types/config.ts";
import type {
	DiscordActivity,
	DiscordActivityAssets,
	DiscordActivityButton,
} from "../types/discord.ts";
import type { T3StateSnapshot } from "../types/t3.ts";
import type { UsageSnapshot } from "../types/usage.ts";
import {
	isProjectHidden,
	isScratchProject,
	sanitizeProjectName,
	sanitizeThreadTitle,
} from "./privacy.ts";
import { resolveProviderMeta } from "./providers.ts";
import { formatCompactNumber, formatUsd, renderTemplate } from "./template.ts";

/** Inputs required to compute a Discord Rich Presence activity payload. */
export type BuildPresenceInput = {
	/** Snapshot read from T3 Code's SQLite state database. */
	readonly state: T3StateSnapshot;
	/** Aggregated token and cost usage snapshot. */
	readonly usage: UsageSnapshot;
	/** Active `t3cord` configuration. */
	readonly config: T3CordConfig;
	/** Session start timestamp in Unix milliseconds. */
	readonly sessionStartMs: number;
	/** Optional public GitHub repository URL resolved for the active workspace. */
	readonly repositoryUrl?: string | null | undefined;
	/** Current timestamp in Unix milliseconds. Defaults to `Date.now()`. */
	readonly nowMs?: number | undefined;
};

function formatModelName(model: string | null, providerLabel: string | null): string {
	if (model && model.length > 0) {
		return model;
	}
	if (providerLabel && providerLabel.length > 0) {
		return providerLabel;
	}
	return "Agent";
}

/** Builds a Discord activity payload from T3 Code state, usage stats, and config, or `null` when idle past timeout. */
export function buildDiscordActivity(input: BuildPresenceInput): DiscordActivity | null {
	const nowMs = input.nowMs ?? Date.now();
	const { state, usage, config } = input;

	if (
		state.activity === "idle" &&
		state.lastActivityAt !== null &&
		nowMs - state.lastActivityAt > config.idleTimeoutMs
	) {
		return null;
	}

	const hiddenProject = isProjectHidden(state.activeProject, config.privacy);
	const project = sanitizeProjectName(state.activeProject, config.privacy);
	const thread = sanitizeThreadTitle(
		state.activeThread?.title ?? null,
		state.activeProject,
		config.privacy,
	);
	const branch = hiddenProject ? "" : (state.activeThread?.branch ?? "");
	const providerMeta = resolveProviderMeta(state.activeThread?.provider ?? null);
	const provider = providerMeta?.label ?? "";
	const model = formatModelName(state.activeThread?.model ?? null, providerMeta?.label ?? null);

	const agentSummary =
		state.runningAgents > 1
			? `${state.runningAgents} agents running`
			: state.runningAgents === 1
				? "Agent running"
				: "Idle";

	const tokensToday = formatCompactNumber(usage.todayTokens.total);
	const tokensSession = formatCompactNumber(usage.sessionTokens.total);
	const costToday = formatUsd(usage.todayCostUsd);
	const costSession = formatUsd(usage.sessionCostUsd);

	const variables: Record<string, string> = {
		project,
		thread,
		branch,
		branch_suffix: branch.length > 0 ? ` (${branch})` : "",
		provider,
		model,
		status: state.activity,
		agent_summary: agentSummary,
		running_agents: String(state.runningAgents),
		waiting_requests: String(state.waitingRequests),
		active_subagents: String(state.activeSubagents),
		tokens_today: tokensToday,
		tokens_session: tokensSession,
		tokens_suffix: usage.todayTokens.total > 0 ? ` • ${tokensToday} tok` : "",
		cost_today: costToday,
		cost_session: costSession,
		cost_suffix: usage.todayCostUsd > 0 ? ` • ${costToday}` : "",
	};

	const detailsTemplate =
		state.activity === "running"
			? config.templates.detailsRunning
			: state.activity === "waiting"
				? config.templates.detailsWaiting
				: config.templates.detailsIdle;

	const stateTemplate =
		state.activity === "running"
			? config.templates.stateRunning
			: state.activity === "waiting"
				? config.templates.stateWaiting
				: config.templates.stateIdle;

	const details = renderTemplate(detailsTemplate, variables);
	const stateLine = renderTemplate(stateTemplate, variables);

	const smallImageKey = config.templates.showProviderBadge
		? (providerMeta?.assetKey ?? null)
		: null;

	const assets: DiscordActivityAssets = {
		...(config.templates.largeImageKey.length > 0
			? { large_image: config.templates.largeImageKey }
			: {}),
		...(config.templates.largeImageText.length > 0
			? { large_text: config.templates.largeImageText }
			: {}),
		...(smallImageKey !== null ? { small_image: smallImageKey } : {}),
		...(smallImageKey !== null && providerMeta ? { small_text: providerMeta.label } : {}),
	};

	const buttons: DiscordActivityButton[] = [];
	if (
		config.templates.showRepositoryButton &&
		!hiddenProject &&
		!isScratchProject(state.activeProject) &&
		input.repositoryUrl
	) {
		buttons.push({ label: "View repository", url: input.repositoryUrl });
	}
	for (const button of config.templates.buttons) {
		if (buttons.length >= 2) {
			break;
		}
		if (!buttons.some((existing) => existing.url === button.url)) {
			buttons.push(button);
		}
	}

	return {
		...(details.length > 0 ? { details } : {}),
		...(stateLine.length > 0 ? { state: stateLine } : {}),
		...(config.templates.showElapsedTime
			? { timestamps: { start: Math.floor(input.sessionStartMs / 1_000) } }
			: {}),
		...(Object.keys(assets).length > 0 ? { assets } : {}),
		...(buttons.length > 0 ? { buttons } : {}),
	};
}
