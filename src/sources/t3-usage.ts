import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import type { TokenTotals, UsageSnapshot } from "../types/usage.ts";

type UsageCacheFileEntry = {
	readonly r?: readonly (readonly unknown[])[];
};

type UsageCacheDocument = {
	readonly models?: Record<string, string> | readonly string[];
	readonly files?: Record<string, UsageCacheFileEntry>;
};

type ModelRateEntry = {
	readonly input_cost_per_token?: number;
	readonly output_cost_per_token?: number;
	readonly cache_read_input_token_cost?: number;
	readonly cache_creation_input_token_cost?: number;
};

type ModelRatesFile = {
	readonly document?: Record<string, ModelRateEntry>;
};

const EMPTY_TOKENS: TokenTotals = {
	input: 0,
	output: 0,
	cacheRead: 0,
	cacheWrite: 0,
	reasoning: 0,
	total: 0,
};

function toSafeNumber(value: unknown): number {
	return typeof value === "number" && Number.isFinite(value) && value >= 0 ? value : 0;
}

function getModelName(models: UsageCacheDocument["models"], index: number): string | null {
	if (!models) {
		return null;
	}
	if (Array.isArray(models)) {
		const item = models[index];
		return typeof item === "string" ? item : null;
	}
	const record = models as Record<string, string>;
	const item = record[String(index)];
	return typeof item === "string" ? item : null;
}

function lookupModelRate(
	rates: Record<string, ModelRateEntry>,
	modelName: string | null,
): ModelRateEntry | null {
	if (!modelName) {
		return null;
	}
	const direct = rates[modelName];
	if (direct) {
		return direct;
	}
	const lower = modelName.toLowerCase();
	for (const [key, value] of Object.entries(rates)) {
		if (key.toLowerCase() === lower || key.toLowerCase().endsWith(`/${lower}`)) {
			return value;
		}
	}
	return null;
}

function computeTurnCost(
	rate: ModelRateEntry | null,
	input: number,
	cacheRead: number,
	cacheWrite: number,
	output: number,
	reasoning: number,
): number {
	if (!rate) {
		return 0;
	}
	const inputCost = input * toSafeNumber(rate.input_cost_per_token);
	const outputCost = (output + reasoning) * toSafeNumber(rate.output_cost_per_token);
	const cacheReadCost = cacheRead * toSafeNumber(rate.cache_read_input_token_cost);
	const cacheWriteCost = cacheWrite * toSafeNumber(rate.cache_creation_input_token_cost);
	return inputCost + outputCost + cacheReadCost + cacheWriteCost;
}

/** Finds the highest-versioned `usage-scan-cache-v*.json` file in T3 Code's userdata directory. */
export function findLatestUsageCacheFile(userDataDir: string): string | null {
	if (!existsSync(userDataDir)) {
		return null;
	}

	const entries = readdirSync(userDataDir);
	let latestVersion = -1;
	let latestFile: string | null = null;

	for (const entry of entries) {
		const match = /^usage-scan-cache-v(\d+)\.json$/.exec(entry);
		if (!match) {
			continue;
		}
		const version = Number(match[1]);
		if (Number.isFinite(version) && version > latestVersion) {
			latestVersion = version;
			latestFile = join(userDataDir, entry);
		}
	}

	return latestFile;
}

/** Aggregates today's and session token totals and USD cost from parsed cache documents. */
export function aggregateUsageDocument(
	cacheDoc: UsageCacheDocument,
	ratesDoc: Record<string, ModelRateEntry>,
	nowMs: number,
	sessionStartMs: number,
	sourceFile: string | null,
): UsageSnapshot {
	const startOfDay = new Date(nowMs);
	startOfDay.setHours(0, 0, 0, 0);
	const startOfDayMs = startOfDay.getTime();

	let todayInput = 0;
	let todayOutput = 0;
	let todayCacheRead = 0;
	let todayCacheWrite = 0;
	let todayReasoning = 0;
	let todayCostUsd = 0;

	let sessionInput = 0;
	let sessionOutput = 0;
	let sessionCacheRead = 0;
	let sessionCacheWrite = 0;
	let sessionReasoning = 0;
	let sessionCostUsd = 0;

	const rateCache = new Map<string, ModelRateEntry | null>();

	for (const entry of Object.values(cacheDoc.files ?? {})) {
		if (!Array.isArray(entry.r)) {
			continue;
		}

		for (const record of entry.r) {
			if (!Array.isArray(record) || record.length < 8) {
				continue;
			}

			const timestamp = toSafeNumber(record[0]);
			if (timestamp < startOfDayMs && timestamp < sessionStartMs) {
				continue;
			}

			const modelIndex = toSafeNumber(record[1]);
			const input = toSafeNumber(record[3]);
			const cacheRead = toSafeNumber(record[4]);
			const cacheWrite = toSafeNumber(record[5]);
			const output = toSafeNumber(record[6]);
			const reasoning = toSafeNumber(record[7]);

			const modelName = getModelName(cacheDoc.models, modelIndex);
			let rate: ModelRateEntry | null = null;
			if (modelName !== null) {
				if (rateCache.has(modelName)) {
					rate = rateCache.get(modelName) ?? null;
				} else {
					rate = lookupModelRate(ratesDoc, modelName);
					rateCache.set(modelName, rate);
				}
			}

			const cost = computeTurnCost(rate, input, cacheRead, cacheWrite, output, reasoning);

			if (timestamp >= startOfDayMs) {
				todayInput += input;
				todayOutput += output;
				todayCacheRead += cacheRead;
				todayCacheWrite += cacheWrite;
				todayReasoning += reasoning;
				todayCostUsd += cost;
			}

			if (timestamp >= sessionStartMs) {
				sessionInput += input;
				sessionOutput += output;
				sessionCacheRead += cacheRead;
				sessionCacheWrite += cacheWrite;
				sessionReasoning += reasoning;
				sessionCostUsd += cost;
			}
		}
	}

	return {
		todayTokens: {
			input: todayInput,
			output: todayOutput,
			cacheRead: todayCacheRead,
			cacheWrite: todayCacheWrite,
			reasoning: todayReasoning,
			total: todayInput + todayOutput + todayCacheRead + todayCacheWrite + todayReasoning,
		},
		todayCostUsd,
		sessionTokens: {
			input: sessionInput,
			output: sessionOutput,
			cacheRead: sessionCacheRead,
			cacheWrite: sessionCacheWrite,
			reasoning: sessionReasoning,
			total:
				sessionInput +
				sessionOutput +
				sessionCacheRead +
				sessionCacheWrite +
				sessionReasoning,
		},
		sessionCostUsd,
		sourceFile,
	};
}

type CachedUsageSnapshotEntry = {
	readonly path: string;
	readonly mtimeMs: number;
	readonly size: number;
	readonly ratesMtimeMs: number;
	readonly dayKey: number;
	readonly sessionStartMs: number;
	readonly snapshot: UsageSnapshot;
};

let cachedUsageSnapshot: CachedUsageSnapshotEntry | null = null;

function getLocalDayKey(nowMs: number): number {
	const d = new Date(nowMs);
	return d.getFullYear() * 10_000 + (d.getMonth() + 1) * 100 + d.getDate();
}

/** Clears the in-memory aggregated usage snapshot cache. */
export function clearUsageCache(): void {
	cachedUsageSnapshot = null;
}

/** Reads T3 Code's local usage cache and returns token and cost totals. */
export function readT3Usage(
	userDataDir: string,
	sessionStartMs: number,
	nowMs: number = Date.now(),
): UsageSnapshot {
	const cachePath = findLatestUsageCacheFile(userDataDir);
	if (!cachePath) {
		return {
			todayTokens: EMPTY_TOKENS,
			todayCostUsd: 0,
			sessionTokens: EMPTY_TOKENS,
			sessionCostUsd: 0,
			sourceFile: null,
		};
	}

	try {
		const stats = statSync(cachePath);
		const ratesPath = join(userDataDir, "usage-model-rates.json");
		const ratesMtimeMs = existsSync(ratesPath) ? statSync(ratesPath).mtimeMs : -1;
		const dayKey = getLocalDayKey(nowMs);

		if (
			cachedUsageSnapshot &&
			cachedUsageSnapshot.path === cachePath &&
			cachedUsageSnapshot.mtimeMs === stats.mtimeMs &&
			cachedUsageSnapshot.size === stats.size &&
			cachedUsageSnapshot.ratesMtimeMs === ratesMtimeMs &&
			cachedUsageSnapshot.dayKey === dayKey &&
			cachedUsageSnapshot.sessionStartMs === sessionStartMs
		) {
			return cachedUsageSnapshot.snapshot;
		}

		const cacheDoc = JSON.parse(readFileSync(cachePath, "utf8")) as UsageCacheDocument;
		let ratesDoc: Record<string, ModelRateEntry> = {};

		if (ratesMtimeMs >= 0) {
			try {
				const parsedRates = JSON.parse(readFileSync(ratesPath, "utf8")) as ModelRatesFile;
				ratesDoc = parsedRates.document ?? {};
			} catch {
				ratesDoc = {};
			}
		}

		const snapshot = aggregateUsageDocument(
			cacheDoc,
			ratesDoc,
			nowMs,
			sessionStartMs,
			cachePath,
		);

		cachedUsageSnapshot = {
			path: cachePath,
			mtimeMs: stats.mtimeMs,
			size: stats.size,
			ratesMtimeMs,
			dayKey,
			sessionStartMs,
			snapshot,
		};

		return snapshot;
	} catch {
		return {
			todayTokens: EMPTY_TOKENS,
			todayCostUsd: 0,
			sessionTokens: EMPTY_TOKENS,
			sessionCostUsd: 0,
			sourceFile: cachePath,
		};
	}
}
