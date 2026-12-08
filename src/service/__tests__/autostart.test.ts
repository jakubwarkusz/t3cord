import { describe, expect, it } from "vitest";
import { renderLaunchdPlist, renderSystemdUnit, renderWindowsLauncherVbs } from "../autostart.ts";

describe("autostart service renderers", () => {
	it("renders launchd plist with node, cli, and config paths", () => {
		const plist = renderLaunchdPlist("/usr/local/bin/node", "/app/cli.js", "/cfg/config.json");
		expect(plist).toContain("<string>dev.t3cord.agent</string>");
		expect(plist).toContain("<string>/usr/local/bin/node</string>");
		expect(plist).toContain("<string>/app/cli.js</string>");
		expect(plist).toContain("<string>/cfg/config.json</string>");
	});

	it("renders systemd unit with ExecStart", () => {
		const unit = renderSystemdUnit("/usr/bin/node", "/app/cli.js", "/cfg/config.json");
		expect(unit).toContain(
			"ExecStart=/usr/bin/node /app/cli.js start --config /cfg/config.json",
		);
	});

	it("renders Windows hidden VBScript launcher", () => {
		const vbs = renderWindowsLauncherVbs(
			"C:\\Program Files\\nodejs\\node.exe",
			"C:\\t3cord\\cli.js",
			"C:\\Users\\test\\.config\\t3cord\\config.json",
		);
		expect(vbs).toContain('CreateObject("WScript.Shell")');
		expect(vbs).toContain("start --config");
		expect(vbs).toContain(", 0, False");
	});
});
