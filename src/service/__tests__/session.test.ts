import { describe, expect, it } from "vitest";
import { SessionTracker } from "../session.ts";

describe("SessionTracker", () => {
	it("keeps the same session start across normal polling ticks while active", () => {
		const start = 1_700_000_000_000;
		const tracker = new SessionTracker({ pollIntervalMs: 5_000, initialNowMs: start });

		expect(tracker.tick(start)).toBe(false);
		expect(tracker.getSessionStartMs(start)).toBe(start);
		tracker.setActive(true, start);

		const later = start + 5_000;
		expect(tracker.tick(later)).toBe(false);
		expect(tracker.getSessionStartMs(later)).toBe(start);
		tracker.setActive(true, later);
		expect(tracker.isActive).toBe(true);
	});

	it("resets the session start after an OS sleep gap", () => {
		const start = 1_700_000_000_000;
		const tracker = new SessionTracker({ pollIntervalMs: 5_000, initialNowMs: start });

		tracker.setActive(true, start);
		expect(tracker.getSessionStartMs(start + 10_000)).toBe(start);

		const afterEightHoursSleep = start + 8 * 60 * 60 * 1_000;
		expect(tracker.tick(afterEightHoursSleep)).toBe(true);
		expect(tracker.isActive).toBe(false);
		expect(tracker.getSessionStartMs(afterEightHoursSleep)).toBe(afterEightHoursSleep);

		tracker.setActive(true, afterEightHoursSleep);
		expect(tracker.getSessionStartMs(afterEightHoursSleep + 5_000)).toBe(afterEightHoursSleep);
	});

	it("resets the session start when resuming after an idle or closed period", () => {
		const start = 1_700_000_000_000;
		const tracker = new SessionTracker({ pollIntervalMs: 5_000, initialNowMs: start });

		tracker.setActive(true, start);
		tracker.tick(start + 5_000);
		tracker.setActive(false, start + 5_000);
		expect(tracker.isActive).toBe(false);

		const resumeAt = start + 25_000;
		expect(tracker.tick(resumeAt)).toBe(false);
		expect(tracker.getSessionStartMs(resumeAt)).toBe(resumeAt);
		tracker.setActive(true, resumeAt);
		expect(tracker.getSessionStartMs(resumeAt + 5_000)).toBe(resumeAt);
	});
});
