import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { dirname, join } from "node:path";

const MACOS_LABEL = "dev.t3cord.agent";

/** Returns the macOS LaunchAgent plist path for `t3cord`. */
export function getLaunchAgentPath(): string {
	return join(homedir(), "Library", "LaunchAgents", `${MACOS_LABEL}.plist`);
}

/** Returns the Linux systemd user service unit path for `t3cord`. */
export function getSystemdUnitPath(): string {
	return join(homedir(), ".config", "systemd", "user", "t3cord.service");
}

/** Renders a macOS `launchd` plist that starts `t3cord` at login. */
export function renderLaunchdPlist(nodePath: string, cliPath: string, configPath: string): string {
	const logDir = join(homedir(), ".config", "t3cord", "logs");
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>${MACOS_LABEL}</string>
	<key>ProgramArguments</key>
	<array>
		<string>${nodePath}</string>
		<string>${cliPath}</string>
		<string>start</string>
		<string>--config</string>
		<string>${configPath}</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>StandardOutPath</key>
	<string>${join(logDir, "stdout.log")}</string>
	<key>StandardErrorPath</key>
	<string>${join(logDir, "stderr.log")}</string>
</dict>
</plist>
`;
}

/** Renders a Linux `systemd --user` service unit for `t3cord`. */
export function renderSystemdUnit(nodePath: string, cliPath: string, configPath: string): string {
	return `[Unit]
Description=t3cord Discord Rich Presence for T3 Code
After=default.target

[Service]
Type=simple
ExecStart=${nodePath} ${cliPath} start --config ${configPath}
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
`;
}

/** Installs and starts the OS-native background service for `t3cord`. */
export function installAutostartService(
	nodePath: string,
	cliPath: string,
	configPath: string,
	platform: NodeJS.Platform = process.platform,
): string {
	if (platform === "darwin") {
		const plistPath = getLaunchAgentPath();
		const logDir = join(homedir(), ".config", "t3cord", "logs");
		mkdirSync(dirname(plistPath), { recursive: true });
		mkdirSync(logDir, { recursive: true });
		writeFileSync(plistPath, renderLaunchdPlist(nodePath, cliPath, configPath), "utf8");
		try {
			execFileSync("launchctl", ["unload", plistPath], { stdio: "ignore" });
		} catch {
			// Ignore if not loaded yet
		}
		execFileSync("launchctl", ["load", plistPath], { stdio: "ignore" });
		return plistPath;
	}

	if (platform === "linux") {
		const unitPath = getSystemdUnitPath();
		mkdirSync(dirname(unitPath), { recursive: true });
		writeFileSync(unitPath, renderSystemdUnit(nodePath, cliPath, configPath), "utf8");
		execFileSync("systemctl", ["--user", "daemon-reload"], { stdio: "ignore" });
		execFileSync("systemctl", ["--user", "enable", "--now", "t3cord.service"], {
			stdio: "ignore",
		});
		return unitPath;
	}

	throw new Error(`Autostart service installation is not supported on ${platform} yet.`);
}

/** Stops and removes the OS-native background service for `t3cord`. */
export function uninstallAutostartService(platform: NodeJS.Platform = process.platform): string {
	if (platform === "darwin") {
		const plistPath = getLaunchAgentPath();
		if (existsSync(plistPath)) {
			try {
				execFileSync("launchctl", ["unload", plistPath], { stdio: "ignore" });
			} catch {
				// Ignore if not loaded
			}
			rmSync(plistPath, { force: true });
		}
		return plistPath;
	}

	if (platform === "linux") {
		const unitPath = getSystemdUnitPath();
		if (existsSync(unitPath)) {
			try {
				execFileSync("systemctl", ["--user", "disable", "--now", "t3cord.service"], {
					stdio: "ignore",
				});
			} catch {
				// Ignore if not active
			}
			rmSync(unitPath, { force: true });
		}
		return unitPath;
	}

	throw new Error(`Autostart service removal is not supported on ${platform} yet.`);
}
