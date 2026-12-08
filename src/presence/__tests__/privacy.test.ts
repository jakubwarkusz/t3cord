import { describe, expect, it } from "vitest";
import { createDefaultConfig } from "../../config/defaults.ts";
import { isProjectHidden, sanitizeProjectName, sanitizeThreadTitle } from "../privacy.ts";

describe("privacy helpers", () => {
	const project = {
		id: "p1",
		title: "secret-client-app",
		workspaceRoot: "/Users/jakub/work/secret-client-app",
	};

	it("masks hidden projects by glob and regex", () => {
		const base = createDefaultConfig().privacy;

		expect(
			isProjectHidden(project, {
				...base,
				hiddenProjects: ["secret-*"],
			}),
		).toBe(true);

		expect(
			sanitizeProjectName(project, {
				...base,
				hiddenProjects: ["/^secret-/"],
				privateProjectLabel: "Stealth Mode",
			}),
		).toBe("Stealth Mode");
	});

	it("enforces allowlist when configured", () => {
		const base = createDefaultConfig().privacy;

		expect(
			isProjectHidden(project, {
				...base,
				allowedProjects: ["t3cord"],
			}),
		).toBe(true);

		expect(
			isProjectHidden(project, {
				...base,
				allowedProjects: ["secret-client-app"],
			}),
		).toBe(false);
	});

	it("hides thread titles by default", () => {
		const base = createDefaultConfig().privacy;
		expect(sanitizeThreadTitle("Fix billing bug", project, base)).toBe("");
		expect(
			sanitizeThreadTitle("Fix billing bug", project, {
				...base,
				hideThreadTitle: false,
			}),
		).toBe("Fix billing bug");
	});
});
