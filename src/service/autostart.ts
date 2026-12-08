import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { dirname, join } from "node:path";

const MACOS_LABEL = "dev.t3cord.agent";
const WINDOWS_TASK_NAME = "T3Cord";

/** Runtime status of the OS-native background autostart service. */
export type AutostartServiceStatus = {
	/** Whether the service unit or LaunchAgent file exists on disk. */
	readonly installed: boolean;
	/** Whether the service is currently loaded and running. */
	readonly running: boolean;
	/** Running process ID when available, or `null`. */
	readonly pid: number | null;
	/** Path to the service unit or plist file, or `null` on unsupported platforms. */
	readonly servicePath: string | null;
	/** Path to the `cli.js` entry configured inside the installed service, or `null`. */
	readonly binaryPath: string | null;
	/** Last few lines of stdout/stderr logs when available. */
	readonly recentLogs: readonly string[];
};

/** Returns the macOS LaunchAgent plist path for `t3cord`. */
export function getLaunchAgentPath(): string {
	return join(homedir(), "Library", "LaunchAgents", `${MACOS_LABEL}.plist`);
}

/** Returns the Linux systemd user service unit path for `t3cord`. */
export function getSystemdUnitPath(): string {
	return join(homedir(), ".config", "systemd", "user", "t3cord.service");
}

/** Returns the Windows hidden launcher script path for `t3cord`. */
export function getWindowsLauncherPath(env: NodeJS.ProcessEnv = process.env): string {
	const appData = env.APPDATA ?? join(homedir(), "AppData", "Roaming");
	return join(appData, "t3cord", "start.vbs");
}

function escapeVbsArg(value: string): string {
	return value.replaceAll('"', '""');
}

/** Renders a Windows VBScript launcher that starts `t3cord` without a console window. */
export function renderWindowsLauncherVbs(
	nodePath: string,
	cliPath: string,
	configPath: string,
): string {
	const command = `""${escapeVbsArg(nodePath)}"" ""${escapeVbsArg(cliPath)}"" start --config ""${escapeVbsArg(configPath)}""`;
	return `Set shell = CreateObject("WScript.Shell")\r\nshell.Run "${command}", 0, False\r\n`;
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

	if (platform === "win32") {
		const launcherPath = getWindowsLauncherPath();
		mkdirSync(dirname(launcherPath), { recursive: true });
		writeFileSync(
			launcherPath,
			renderWindowsLauncherVbs(nodePath, cliPath, configPath),
			"utf8",
		);
		execFileSync(
			"schtasks",
			[
				"/Create",
				"/F",
				"/SC",
				"ONLOGON",
				"/TN",
				WINDOWS_TASK_NAME,
				"/TR",
				`wscript.exe "${launcherPath}"`,
			],
			{ stdio: "ignore" },
		);
		execFileSync("schtasks", ["/Run", "/TN", WINDOWS_TASK_NAME], { stdio: "ignore" });
		return launcherPath;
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

	if (platform === "win32") {
		const launcherPath = getWindowsLauncherPath();
		try {
			execFileSync("schtasks", ["/End", "/TN", WINDOWS_TASK_NAME], { stdio: "ignore" });
		} catch {
			// Ignore if not running
		}
		try {
			execFileSync("schtasks", ["/Delete", "/F", "/TN", WINDOWS_TASK_NAME], {
				stdio: "ignore",
			});
		} catch {
			// Ignore if task does not exist
		}
		if (existsSync(launcherPath)) {
			rmSync(launcherPath, { force: true });
		}
		return launcherPath;
	}

	throw new Error(`Autostart service removal is not supported on ${platform} yet.`);
}

function readTailLines(filePath: string, maxLines: number): readonly string[] {
	if (!existsSync(filePath)) {
		return [];
	}
	try {
		return readFileSync(filePath, "utf8")
			.split("\n")
			.map((line) => line.trimEnd())
			.filter((line) => line.length > 0)
			.slice(-maxLines);
	} catch {
		return [];
	}
}

function readInstalledBinaryPath(servicePath: string, platform: NodeJS.Platform): string | null {
	if (!existsSync(servicePath)) {
		return null;
	}
	try {
		const content = readFileSync(servicePath, "utf8");
		if (platform === "darwin") {
			const matches = [...content.matchAll(/<string>([^<]+)<\/string>/g)];
			return matches[2]?.[1] ?? null;
		}
		if (platform === "linux") {
			const match = /^ExecStart=\S+\s+(\S+)\s+start/m.exec(content);
			return match?.[1] ?? null;
		}
		if (platform === "win32") {
			const match = /""([^"]+)""\s+""([^"]+)""\s+start/.exec(content);
			return match?.[2] ?? null;
		}
	} catch {
		return null;
	}
	return null;
}

/** Reports whether the background autostart service is installed and running. */
export function getAutostartServiceStatus(
	platform: NodeJS.Platform = process.platform,
): AutostartServiceStatus {
	if (platform === "darwin") {
		const plistPath = getLaunchAgentPath();
		const installed = existsSync(plistPath);
		const logPath = join(homedir(), ".config", "t3cord", "logs", "stdout.log");
		let running = false;
		let pid: number | null = null;

		try {
			const output = execFileSync("launchctl", ["list"], {
				encoding: "utf8",
				timeout: 2_000,
			});
			const line = output.split("\n").find((entry) => entry.includes(MACOS_LABEL));
			if (line) {
				const firstToken = line.trim().split(/\s+/)[0];
				const parsed = firstToken ? Number(firstToken) : Number.NaN;
				if (Number.isInteger(parsed) && parsed > 0) {
					running = true;
					pid = parsed;
				}
			}
		} catch {
			// Ignore launchctl lookup errors
		}

		return {
			installed,
			running,
			pid,
			servicePath: plistPath,
			binaryPath: readInstalledBinaryPath(plistPath, "darwin"),
			recentLogs: readTailLines(logPath, 5),
		};
	}

	if (platform === "linux") {
		const unitPath = getSystemdUnitPath();
		const installed = existsSync(unitPath);
		let running = false;
		let pid: number | null = null;

		try {
			const state = execFileSync("systemctl", ["--user", "is-active", "t3cord.service"], {
				encoding: "utf8",
				timeout: 2_000,
			}).trim();
			running = state === "active";

			if (running) {
				const rawPid = execFileSync(
					"systemctl",
					["--user", "show", "-p", "MainPID", "--value", "t3cord.service"],
					{ encoding: "utf8", timeout: 2_000 },
				).trim();
				const parsed = Number(rawPid);
				if (Number.isInteger(parsed) && parsed > 0) {
					pid = parsed;
				}
			}
		} catch {
			// Service not active
		}

		return {
			installed,
			running,
			pid,
			servicePath: unitPath,
			binaryPath: readInstalledBinaryPath(unitPath, "linux"),
			recentLogs: [],
		};
	}

	if (platform === "win32") {
		const launcherPath = getWindowsLauncherPath();
		const installed = existsSync(launcherPath);
		let running = false;

		try {
			const output = execFileSync(
				"schtasks",
				["/Query", "/TN", WINDOWS_TASK_NAME, "/FO", "LIST"],
				{ encoding: "utf8", timeout: 2_000 },
			);
			running = /Status:\s+Running/i.test(output);
		} catch {
			// Task not found
		}

		return {
			installed,
			running,
			pid: null,
			servicePath: launcherPath,
			binaryPath: readInstalledBinaryPath(launcherPath, "win32"),
			recentLogs: [],
		};
	}

	return {
		installed: false,
		running: false,
		pid: null,
		servicePath: null,
		binaryPath: null,
		recentLogs: [],
	};
}
