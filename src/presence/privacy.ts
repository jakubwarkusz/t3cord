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

/** Returns `true` when the given project should be masked according to privacy rules. */
export function isProjectHidden(project: T3ProjectInfo | null, privacy: PrivacyConfig): boolean {
	if (!project) {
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

/** Returns the display name for a project, substituting `privateProjectLabel` when hidden. */
export function sanitizeProjectName(project: T3ProjectInfo | null, privacy: PrivacyConfig): string {
	if (!project) {
		return "T3 Code";
	}
	if (isProjectHidden(project, privacy)) {
		return privacy.privateProjectLabel;
	}
	return project.title;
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
