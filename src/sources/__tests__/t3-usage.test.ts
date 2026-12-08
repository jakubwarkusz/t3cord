import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { aggregateUsageDocument, clearUsageCache, readT3Usage } from "../t3-usage.ts";

describe("aggregateUsageDocument", () => {
	it("sums today and session tokens and computes USD cost", () => {
		const now = new Date("2026-12-08T18:00:00.000Z").getTime();
		const sessionStart = new Date("2026-12-08T17:30:00.000Z").getTime();
		const earlierToday = new Date("2026-12-08T10:00:00.000Z").getTime();
		const yesterday = new Date("2026-12-07T10:00:00.000Z").getTime();

		const result = aggregateUsageDocument(
			{
				models: { "0": "claude-opus" },
				files: {
					"session-a": {
						r: [
							[yesterday, 0, 0, 5_000, 0, 0, 1_000, 0],
							[earlierToday, 0, 0, 1_000, 2_000, 0, 500, 0],
							[now - 60_000, 0, 0, 2_000, 0, 1_000, 1_000, 500],
						],
					},
				},
			},
			{
				"claude-opus": {
					input_cost_per_token: 0.000_01,
					output_cost_per_token: 0.000_05,
					cache_read_input_token_cost: 0.000_001,
					cache_creation_input_token_cost: 0.000_012,
				},
			},
			now,
			sessionStart,
			"/mock/usage.json",
		);

		expect(result.todayTokens.total).toBe(8_000);
		expect(result.sessionTokens.total).toBe(4_500);
		expect(result.sessionCostUsd).toBeCloseTo(0.107, 6);
		expect(result.todayCostUsd).toBeCloseTo(0.144, 6);
	});

	it("reuses parsed cache when file metadata is unchanged and invalidates on update", () => {
		clearUsageCache();
		const dir = mkdtempSync(join(tmpdir(), "t3cord-usage-"));
		const now = new Date("2026-12-08T18:00:00.000Z").getTime();
		const cacheFile = join(dir, "usage-scan-cache-v17.json");

		try {
			writeFileSync(
				cacheFile,
				JSON.stringify({
					models: { "0": "claude-opus" },
					files: { a: { r: [[now - 1_000, 0, 0, 1_000, 0, 0, 500, 0]] } },
				}),
				"utf8",
			);

			const first = readT3Usage(dir, now - 60_000, now);
			const second = readT3Usage(dir, now - 60_000, now);
			expect(first.todayTokens.total).toBe(1_500);
			expect(second.todayTokens.total).toBe(1_500);

			writeFileSync(
				cacheFile,
				JSON.stringify({
					models: { "0": "claude-opus" },
					files: {
						a: {
							r: [
								[now - 1_000, 0, 0, 1_000, 0, 0, 500, 0],
								[now, 0, 0, 2_000, 0, 0, 500, 0],
							],
						},
					},
				}),
				"utf8",
			);

			const third = readT3Usage(dir, now - 60_000, now);
			expect(third.todayTokens.total).toBe(4_000);
		} finally {
			clearUsageCache();
			rmSync(dir, { recursive: true, force: true });
		}
	});
});
