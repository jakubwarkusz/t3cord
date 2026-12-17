package service

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	macOSLabel      = "dev.t3cord.agent"
	windowsTaskName = "T3Cord"
)

var (
	plistStringRe   = regexp.MustCompile(`<string>([^<]+)</string>`)
	systemdExecRe   = regexp.MustCompile(`(?m)^ExecStart=(\S+)\s+start`)
	vbsBinaryRe     = regexp.MustCompile(`""([^"]+)""\s+start`)
	windowsStatusRe = regexp.MustCompile(`(?i)Status:\s+Running`)
)

// AutostartStatus reports the installation and runtime state of the OS background service.
type AutostartStatus struct {
	Installed   bool
	Running     bool
	PID         int
	ServicePath string
	BinaryPath  string
	RecentLogs  []string
}

// LaunchAgentPath returns the macOS LaunchAgent plist path for t3cord.
func LaunchAgentPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "LaunchAgents", macOSLabel+".plist")
}

// SystemdUnitPath returns the Linux systemd user service unit path for t3cord.
func SystemdUnitPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "systemd", "user", "t3cord.service")
}

// WindowsLauncherPath returns the Windows hidden VBScript launcher path for t3cord.
func WindowsLauncherPath(getenv func(string) string) string {
	appData := getenv("APPDATA")
	if appData == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		appData = filepath.Join(home, "AppData", "Roaming")
	}
	return filepath.Join(appData, "t3cord", "start.vbs")
}

// WindowsPIDPath returns the PID file path used to track the managed Windows daemon process.
func WindowsPIDPath(getenv func(string) string) string {
	launcher := WindowsLauncherPath(getenv)
	if launcher == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(launcher), "t3cord.pid")
}

type daemonIdentity struct {
	PID          int
	CreationTime int64
}

func writeDaemonIdentity(pidPath string, id daemonIdentity) {
	if pidPath == "" || id.PID <= 0 || id.CreationTime <= 0 {
		return
	}
	if err := os.MkdirAll(filepath.Dir(pidPath), 0o750); err != nil {
		return
	}
	payload := fmt.Sprintf("%d:%d\n", id.PID, id.CreationTime)
	if err := os.WriteFile(pidPath, []byte(payload), 0o600); err != nil {
		return
	}
}

func readDaemonIdentity(pidPath string) daemonIdentity {
	if pidPath == "" {
		return daemonIdentity{}
	}
	raw, err := os.ReadFile(pidPath) //nolint:gosec // managed PID file path
	if err != nil {
		return daemonIdentity{}
	}
	pidStr, ctStr, ok := strings.Cut(strings.TrimSpace(string(raw)), ":")
	if !ok {
		return daemonIdentity{}
	}
	pid, err := strconv.Atoi(pidStr)
	if err != nil || pid <= 0 {
		return daemonIdentity{}
	}
	ct, err := strconv.ParseInt(ctStr, 10, 64)
	if err != nil || ct <= 0 {
		return daemonIdentity{}
	}
	return daemonIdentity{PID: pid, CreationTime: ct}
}

func removeDaemonIdentity(pidPath string, own daemonIdentity) {
	if pidPath == "" {
		return
	}
	if own.PID > 0 {
		current := readDaemonIdentity(pidPath)
		if current.PID != 0 && current != own {
			return
		}
	}
	if err := os.Remove(pidPath); err != nil {
		return
	}
}

func stopWindowsDaemon(pidPath string) {
	id := readDaemonIdentity(pidPath)
	if id.PID > 0 && id.CreationTime > 0 {
		stopWindowsDaemonByIdentity(id)
	}
	if err := os.Remove(pidPath); err != nil {
		return
	}
}

// RenderLaunchdPlist renders a macOS launchd plist that runs the native t3cord binary directly.
func RenderLaunchdPlist(binaryPath, configPath, logDir string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>start</string>
		<string>--config</string>
		<string>%s</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>StandardOutPath</key>
	<string>%s</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
</dict>
</plist>
`, macOSLabel, binaryPath, configPath, filepath.Join(logDir, "stdout.log"), filepath.Join(logDir, "stderr.log"))
}

// RenderSystemdUnit renders a Linux systemd --user service unit for the native t3cord binary.
func RenderSystemdUnit(binaryPath, configPath string) string {
	return fmt.Sprintf(`[Unit]
Description=t3cord Discord Rich Presence for T3 Code
After=default.target

[Service]
Type=simple
ExecStart=%s start --config %s
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
`, binaryPath, configPath)
}

func escapeVBSArg(value string) string {
	return strings.ReplaceAll(value, `"`, `""`)
}

// RenderWindowsLauncherVBS renders a Windows VBScript launcher that starts t3cord without a console window.
func RenderWindowsLauncherVBS(binaryPath, configPath string) string {
	command := fmt.Sprintf(`""%s"" start --daemon --config ""%s""`, escapeVBSArg(binaryPath), escapeVBSArg(configPath))
	return "Set shell = CreateObject(\"WScript.Shell\")\r\nshell.Run \"" + command + "\", 0, False\r\n"
}

// InstallAutostart installs and starts the OS-native background service for binaryPath.
func InstallAutostart(ctx context.Context, binaryPath, configPath string) (string, error) {
	switch runtime.GOOS {
	case "darwin":
		plistPath := LaunchAgentPath()
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		logDir := filepath.Join(home, ".config", "t3cord", "logs")
		if err := os.MkdirAll(filepath.Dir(plistPath), 0o750); err != nil {
			return "", fmt.Errorf("create LaunchAgents directory: %w", err)
		}
		if err := os.MkdirAll(logDir, 0o750); err != nil {
			return "", fmt.Errorf("create log directory: %w", err)
		}
		content := RenderLaunchdPlist(binaryPath, configPath, logDir)
		if err := os.WriteFile(plistPath, []byte(content), 0o600); err != nil {
			return "", fmt.Errorf("write launchd plist: %w", err)
		}
		runQuiet(ctx, "launchctl", "unload", plistPath)
		if err := exec.CommandContext(ctx, "launchctl", "load", plistPath).Run(); err != nil { //nolint:gosec // managed LaunchAgent path
			return "", fmt.Errorf("launchctl load: %w", err)
		}
		return plistPath, nil

	case "linux":
		unitPath := SystemdUnitPath()
		if err := os.MkdirAll(filepath.Dir(unitPath), 0o750); err != nil {
			return "", fmt.Errorf("create systemd user directory: %w", err)
		}
		content := RenderSystemdUnit(binaryPath, configPath)
		if err := os.WriteFile(unitPath, []byte(content), 0o600); err != nil {
			return "", fmt.Errorf("write systemd unit: %w", err)
		}
		if err := exec.CommandContext(ctx, "systemctl", "--user", "daemon-reload").Run(); err != nil {
			return "", fmt.Errorf("systemctl daemon-reload: %w", err)
		}
		if err := exec.CommandContext(ctx, "systemctl", "--user", "enable", "t3cord.service").Run(); err != nil {
			return "", fmt.Errorf("systemctl enable: %w", err)
		}
		if err := exec.CommandContext(ctx, "systemctl", "--user", "restart", "t3cord.service").Run(); err != nil {
			return "", fmt.Errorf("systemctl restart: %w", err)
		}
		return unitPath, nil

	case "windows":
		launcherPath := WindowsLauncherPath(os.Getenv)
		pidPath := WindowsPIDPath(os.Getenv)
		if err := os.MkdirAll(filepath.Dir(launcherPath), 0o750); err != nil {
			return "", fmt.Errorf("create launcher directory: %w", err)
		}
		content := RenderWindowsLauncherVBS(binaryPath, configPath)
		if err := os.WriteFile(launcherPath, []byte(content), 0o600); err != nil {
			return "", fmt.Errorf("write windows launcher: %w", err)
		}
		// Stop any previous managed daemon so restarting leaves a single instance with the latest config.
		runQuiet(ctx, "schtasks", "/End", "/TN", windowsTaskName)
		stopWindowsDaemon(pidPath)
		taskCmd := fmt.Sprintf(`wscript.exe "%s"`, launcherPath)
		if err := exec.CommandContext(ctx, "schtasks", "/Create", "/F", "/SC", "ONLOGON", "/TN", windowsTaskName, "/TR", taskCmd).Run(); err != nil { //nolint:gosec // managed launcher path
			return "", fmt.Errorf("schtasks create: %w", err)
		}
		if err := exec.CommandContext(ctx, "schtasks", "/Run", "/TN", windowsTaskName).Run(); err != nil {
			return "", fmt.Errorf("schtasks run: %w", err)
		}
		return launcherPath, nil

	default:
		return "", fmt.Errorf("autostart service installation is not supported on %s", runtime.GOOS)
	}
}

// UninstallAutostart stops and removes the OS-native background service.
func UninstallAutostart(ctx context.Context) (string, error) {
	switch runtime.GOOS {
	case "darwin":
		plistPath := LaunchAgentPath()
		if _, err := os.Stat(plistPath); err == nil {
			runQuiet(ctx, "launchctl", "unload", plistPath)
			if err := os.Remove(plistPath); err != nil {
				return "", fmt.Errorf("remove launchd plist: %w", err)
			}
		}
		return plistPath, nil

	case "linux":
		unitPath := SystemdUnitPath()
		if _, err := os.Stat(unitPath); err == nil {
			runQuiet(ctx, "systemctl", "--user", "disable", "--now", "t3cord.service")
			if err := os.Remove(unitPath); err != nil {
				return "", fmt.Errorf("remove systemd unit: %w", err)
			}
		}
		return unitPath, nil

	case "windows":
		launcherPath := WindowsLauncherPath(os.Getenv)
		pidPath := WindowsPIDPath(os.Getenv)
		runQuiet(ctx, "schtasks", "/End", "/TN", windowsTaskName)
		stopWindowsDaemon(pidPath)
		runQuiet(ctx, "schtasks", "/Delete", "/F", "/TN", windowsTaskName)
		if _, err := os.Stat(launcherPath); err == nil {
			if err := os.Remove(launcherPath); err != nil {
				return "", fmt.Errorf("remove windows launcher: %w", err)
			}
		}
		return launcherPath, nil

	default:
		return "", fmt.Errorf("autostart service removal is not supported on %s", runtime.GOOS)
	}
}

// QueryAutostartStatus reports whether the background service is installed and running.
func QueryAutostartStatus(ctx context.Context) AutostartStatus {
	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	switch runtime.GOOS {
	case "darwin":
		plistPath := LaunchAgentPath()
		_, statErr := os.Stat(plistPath)
		installed := statErr == nil
		var running bool
		var pid int

		if out, err := exec.CommandContext(cmdCtx, "launchctl", "list").Output(); err == nil {
			for line := range strings.SplitSeq(string(out), "\n") {
				if !strings.Contains(line, macOSLabel) {
					continue
				}
				fields := strings.Fields(line)
				if len(fields) > 0 {
					if parsed, parseErr := strconv.Atoi(fields[0]); parseErr == nil && parsed > 0 {
						running = true
						pid = parsed
					}
				}
				break
			}
		}

		home, err := os.UserHomeDir()
		var logs []string
		if err == nil {
			logs = readTailLines(filepath.Join(home, ".config", "t3cord", "logs", "stdout.log"), 5)
		}

		return AutostartStatus{
			Installed:   installed,
			Running:     running,
			PID:         pid,
			ServicePath: plistPath,
			BinaryPath:  readInstalledBinaryPath(plistPath, "darwin"),
			RecentLogs:  logs,
		}

	case "linux":
		unitPath := SystemdUnitPath()
		_, statErr := os.Stat(unitPath)
		installed := statErr == nil
		var running bool
		var pid int

		if out, err := exec.CommandContext(cmdCtx, "systemctl", "--user", "is-active", "t3cord.service").Output(); err == nil {
			running = strings.TrimSpace(string(out)) == "active"
		}
		if running {
			if out, err := exec.CommandContext(cmdCtx, "systemctl", "--user", "show", "-p", "MainPID", "--value", "t3cord.service").Output(); err == nil {
				if parsed, parseErr := strconv.Atoi(strings.TrimSpace(string(out))); parseErr == nil && parsed > 0 {
					pid = parsed
				}
			}
		}

		return AutostartStatus{
			Installed:   installed,
			Running:     running,
			PID:         pid,
			ServicePath: unitPath,
			BinaryPath:  readInstalledBinaryPath(unitPath, "linux"),
		}

	case "windows":
		launcherPath := WindowsLauncherPath(os.Getenv)
		pidPath := WindowsPIDPath(os.Getenv)
		_, statErr := os.Stat(launcherPath)
		installed := statErr == nil
		running := false
		id := readDaemonIdentity(pidPath)
		pid := 0
		if isWindowsDaemonRunning(id) {
			running = true
			pid = id.PID
		} else {
			if out, err := exec.CommandContext(cmdCtx, "schtasks", "/Query", "/TN", windowsTaskName, "/FO", "LIST").Output(); err == nil {
				running = windowsStatusRe.Match(out)
			}
		}

		return AutostartStatus{
			Installed:   installed,
			Running:     running,
			PID:         pid,
			ServicePath: launcherPath,
			BinaryPath:  readInstalledBinaryPath(launcherPath, "windows"),
		}

	default:
		return AutostartStatus{}
	}
}

func runQuiet(ctx context.Context, name string, args ...string) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // controlled OS service commands
	if err := cmd.Run(); err != nil {
		return
	}
}

func readTailLines(path string, maxLines int) []string {
	raw, err := os.ReadFile(path) //nolint:gosec // managed log file path
	if err != nil {
		return nil
	}
	var nonEmpty []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		trimmed := strings.TrimRight(line, "\r\n ")
		if trimmed != "" {
			nonEmpty = append(nonEmpty, trimmed)
		}
	}
	if len(nonEmpty) <= maxLines {
		return nonEmpty
	}
	return nonEmpty[len(nonEmpty)-maxLines:]
}

func readInstalledBinaryPath(servicePath, goos string) string {
	raw, err := os.ReadFile(servicePath) //nolint:gosec // managed service unit path
	if err != nil {
		return ""
	}
	content := string(raw)

	switch goos {
	case "darwin":
		matches := plistStringRe.FindAllStringSubmatch(content, -1)
		// matches[0] is Label, matches[1] is the executable path (or node for legacy TS installs).
		if len(matches) >= 2 {
			return matches[1][1]
		}
	case "linux":
		if m := systemdExecRe.FindStringSubmatch(content); len(m) == 2 {
			return m[1]
		}
	case "windows":
		if m := vbsBinaryRe.FindStringSubmatch(content); len(m) == 2 {
			return m[1]
		}
	}
	return ""
}
