import { describe, expect, it } from "vitest";
import { normalizeGitHubRemoteUrl } from "../git-remote.ts";

describe("normalizeGitHubRemoteUrl", () => {
	it("normalizes SSH and HTTPS GitHub URLs", () => {
		expect(normalizeGitHubRemoteUrl("git@github.com:jakubwarkusz/t3cord.git")).toBe(
			"https://github.com/jakubwarkusz/t3cord",
		);
		expect(normalizeGitHubRemoteUrl("https://github.com/jakubwarkusz/t3cord.git\n")).toBe(
			"https://github.com/jakubwarkusz/t3cord",
		);
		expect(normalizeGitHubRemoteUrl("https://github.com/jakubwarkusz/t3cord/")).toBe(
			"https://github.com/jakubwarkusz/t3cord",
		);
	});

	it("returns null for non-GitHub or malformed URLs", () => {
		expect(normalizeGitHubRemoteUrl("git@gitlab.com:user/repo.git")).toBeNull();
		expect(normalizeGitHubRemoteUrl("")).toBeNull();
	});
});
