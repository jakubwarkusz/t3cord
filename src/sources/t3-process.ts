import { execFileSync } from "node:child_process";

/** Checks whether a T3 Code process is currently running on the local machine. */
export function isT3CodeRunning(platform: NodeJS.Platform = process.platform): boolean {
	try {
		if (platform === "win32") {
			const output = execFileSync("tasklist", ["/FO", "CSV", "/NH"], {
				encoding: "utf8",
				timeout: 2_000,
			});
			return /t3\s*code|t3code/i.test(output);
		}

		const output = execFileSync("ps", ["-ax", "-o", "comm="], {
			encoding: "utf8",
			timeout: 2_000,
		});
		return /t3\s*code|t3code/i.test(output);
	} catch {
		return true;
	}
}
