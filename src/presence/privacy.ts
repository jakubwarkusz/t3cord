import type { PrivacyConfig } from "../types/config.ts";
import type { T3ProjectInfo } from "../types/t3.ts";

function matchesPattern(value: string, pattern: string): boolean {
	const normalizedValue = value.toLowerCase();
	const normalizedPattern = pattern.toLowerCase();

	if (
		normalizedPattern.startsWith("/") &&
		normalizedPattern.endsWith("/") &&
		normalizedPattern.length > 2
	) {
		try {
			const regex = new RegExp(pattern.slice(1, -1), "i");
			return regex.test(value);
		} catch {
			return false;
		}
	}

	if (normalizedPattern.includes("*")) {
		const escaped = normalizedPattern
			.replace(/[.+?^${}()|[\]\\]/g, "\\$&")
			.replace(/\*/g, ".*");
		return new RegExp(`^${escaped}$`, "i").test(value);
	}

	return normalizedValue === normalizedPattern;
}

/** Returns `true` when the project represents T3 Code's built-in scratch workspace. */
export function isScratchProject(project: T3ProjectInfo | null): boolean {
	if (!project) {
		return true;
	}
	if (project.title.trim().toLowerCase() === "no project") {
		return true;
	}
	const normalizedRoot = project.workspaceRoot.replaceAll("\\", "/").replace(/\/+$/, "");
	return normalizedRoot.endsWith("/.t3/scratch");
}

/** Returns `true` when the given project should be masked according to privacy rules. */
export function isProjectHidden(project: T3ProjectInfo | null, privacy: PrivacyConfig): boolean {
	if (privacy.hideAllProjects) {
		return true;
	}
	if (!project || isScratchProject(project)) {
		return false;
	}

	const targets = [project.title, project.workspaceRoot];

	if (privacy.allowedProjects.length > 0) {
		const isAllowed = privacy.allowedProjects.some((pattern) =>
			targets.some((target) => matchesPattern(target, pattern)),
		);
		if (!isAllowed) {
			return true;
		}
	}

	return privacy.hiddenProjects.some((pattern) =>
		targets.some((target) => matchesPattern(target, pattern)),
	);
}

/** Returns the display name for a project, handling hidden and scratch workspaces. */
export function sanitizeProjectName(project: T3ProjectInfo | null, privacy: PrivacyConfig): string {
	if (isProjectHidden(project, privacy)) {
		return privacy.privateProjectLabel;
	}
	if (isScratchProject(project)) {
		return privacy.scratchProjectLabel;
	}
	return project?.title ?? privacy.scratchProjectLabel;
}

/** Returns the thread title when permitted by privacy rules, or an empty string otherwise. */
export function sanitizeThreadTitle(
	title: string | null,
	project: T3ProjectInfo | null,
	privacy: PrivacyConfig,
): string {
	if (privacy.hideThreadTitle || !title || isProjectHidden(project, privacy)) {
		return "";
	}
	return title;
}
