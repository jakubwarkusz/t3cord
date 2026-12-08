import { describe, expect, it } from "vitest";
import { createDefaultConfig } from "../../config/defaults.ts";
import {
	isProjectHidden,
	isScratchProject,
	sanitizeProjectName,
	sanitizeThreadTitle,
} from "../privacy.ts";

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

	it("masks all projects when hideAllProjects is enabled", () => {
		const base = createDefaultConfig().privacy;
		const config = { ...base, hideAllProjects: true };
		expect(isProjectHidden(project, config)).toBe(true);
		expect(sanitizeProjectName(project, config)).toBe("Private Project");
	});

	it("replaces T3 Code scratch workspace with scratchProjectLabel", () => {
		const base = createDefaultConfig().privacy;
		const scratch = {
			id: "scratch",
			title: "No project",
			workspaceRoot: "/Users/jakub/.t3/scratch",
		};
		expect(isScratchProject(scratch)).toBe(true);
		expect(sanitizeProjectName(scratch, base)).toBe("Scratch");
		expect(sanitizeProjectName(scratch, { ...base, scratchProjectLabel: "Sandbox" })).toBe(
			"Sandbox",
		);
	});
});
