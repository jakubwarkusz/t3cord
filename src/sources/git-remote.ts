import { execFileSync } from "node:child_process";

const remoteUrlCache = new Map<string, string | null>();

/** Normalizes a GitHub SSH or HTTPS remote URL into a public `https://github.com/owner/repo` link. */
export function normalizeGitHubRemoteUrl(raw: string): string | null {
	const trimmed = raw.trim();
	if (trimmed.length === 0) {
		return null;
	}

	const sshMatch = /^git@github\.com:([^/]+)\/([^/\s]+?)(?:\.git)?$/i.exec(trimmed);
	if (sshMatch?.[1] && sshMatch[2]) {
		return `https://github.com/${sshMatch[1]}/${sshMatch[2]}`;
	}

	const httpsMatch = /^https?:\/\/github\.com\/([^/]+)\/([^/\s]+?)(?:\.git)?\/?$/i.exec(trimmed);
	if (httpsMatch?.[1] && httpsMatch[2]) {
		return `https://github.com/${httpsMatch[1]}/${httpsMatch[2]}`;
	}

	return null;
}

/** Clears the in-memory workspace remote URL cache. */
export function clearGitRemoteCache(): void {
	remoteUrlCache.clear();
}

/** Resolves the normalized GitHub repository URL for a local workspace root, or `null` when unavailable. */
export function resolveGitHubRepositoryUrl(workspaceRoot: string | null): string | null {
	if (!workspaceRoot || workspaceRoot.trim().length === 0) {
		return null;
	}

	if (remoteUrlCache.has(workspaceRoot)) {
		return remoteUrlCache.get(workspaceRoot) ?? null;
	}

	let resolved: string | null = null;
	try {
		const raw = execFileSync("git", ["-C", workspaceRoot, "remote", "get-url", "origin"], {
			encoding: "utf8",
			timeout: 1_500,
			stdio: ["ignore", "pipe", "ignore"],
		});
		resolved = normalizeGitHubRemoteUrl(raw);
	} catch {
		resolved = null;
	}

	remoteUrlCache.set(workspaceRoot, resolved);
	return resolved;
}
