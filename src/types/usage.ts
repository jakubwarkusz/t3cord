/** Aggregated token counts broken down by billing category. */
export type TokenTotals = {
	/** Uncached input tokens. */
	readonly input: number;
	/** Generated output tokens. */
	readonly output: number;
	/** Prompt tokens served from cache. */
	readonly cacheRead: number;
	/** Prompt tokens written into cache. */
	readonly cacheWrite: number;
	/** Reasoning or thinking tokens, when reported separately. */
	readonly reasoning: number;
	/** Sum of all token categories. */
	readonly total: number;
};

/** Aggregated token and cost usage read from T3 Code's local usage cache. */
export type UsageSnapshot = {
	/** Token totals accumulated since local midnight. */
	readonly todayTokens: TokenTotals;
	/** Estimated USD cost accumulated since local midnight. */
	readonly todayCostUsd: number;
	/** Token totals accumulated since the current `t3cord` session started. */
	readonly sessionTokens: TokenTotals;
	/** Estimated USD cost accumulated since the current `t3cord` session started. */
	readonly sessionCostUsd: number;
	/** Path to the usage cache file used, or `null` when unavailable. */
	readonly sourceFile: string | null;
};
