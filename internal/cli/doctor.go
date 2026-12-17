package cli

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/jakubwarkusz/t3cord/internal/config"
	"github.com/jakubwarkusz/t3cord/internal/discord"
	"github.com/jakubwarkusz/t3cord/internal/service"
	"github.com/jakubwarkusz/t3cord/internal/sources"
)

type checkLevel int

const (
	checkOK checkLevel = iota
	checkWarn
	checkFail
)

type doctorCheck struct {
	level  checkLevel
	label  string
	detail string
}

func findExistingDiscordSocket(ctx context.Context) string {
	for _, candidate := range discord.IPCPaths(ctx, runtime.GOOS, os.Getenv) {
		if strings.HasPrefix(candidate, `\\?\pipe\`) {
			continue
		}
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func runDoctor(ctx context.Context, ui styler, version, configPath string) bool {
	cfg, cfgErr := config.Load(configPath)
	checks := make([]doctorCheck, 0, 7)

	checks = append(checks, doctorCheck{
		level:  checkOK,
		label:  "t3cord",
		detail: fmt.Sprintf("v%s (%s/%s, %s)", version, runtime.GOOS, runtime.GOARCH, runtime.Version()),
	})

	if cfgErr != nil {
		checks = append(checks, doctorCheck{
			level:  checkFail,
			label:  "Config",
			detail: cfgErr.Error(),
		})
	} else if _, err := os.Stat(configPath); err == nil {
		checks = append(checks, doctorCheck{
			level:  checkOK,
			label:  "Config",
			detail: configPath,
		})
	} else {
		checks = append(checks, doctorCheck{
			level:  checkWarn,
			label:  "Config",
			detail: fmt.Sprintf("Using defaults (%s not created)", configPath),
		})
	}

	dbPath := sources.DatabasePath(cfg.T3UserDataDir)
	state, stateErr := sources.ReadState(ctx, cfg.T3UserDataDir)
	switch {
	case stateErr != nil:
		checks = append(checks, doctorCheck{
			level:  checkFail,
			label:  "T3 Code DB",
			detail: stateErr.Error(),
		})
	case state == nil:
		checks = append(checks, doctorCheck{
			level:  checkFail,
			label:  "T3 Code DB",
			detail: "Not found at " + dbPath,
		})
	default:
		checks = append(checks, doctorCheck{
			level:  checkOK,
			label:  "T3 Code DB",
			detail: fmt.Sprintf("%s (%s, %d running)", dbPath, state.Activity, state.RunningAgents),
		})
	}

	if usageFile := sources.FindLatestUsageCacheFile(cfg.T3UserDataDir); usageFile != "" {
		checks = append(checks, doctorCheck{
			level:  checkOK,
			label:  "Usage cache",
			detail: usageFile,
		})
	} else {
		checks = append(checks, doctorCheck{
			level:  checkWarn,
			label:  "Usage cache",
			detail: "No usage-scan-cache-v*.json in " + cfg.T3UserDataDir,
		})
	}

	if sources.IsT3CodeRunning(ctx) {
		checks = append(checks, doctorCheck{level: checkOK, label: "T3 Code process", detail: "Running"})
	} else {
		checks = append(checks, doctorCheck{level: checkWarn, label: "T3 Code process", detail: "Not detected"})
	}

	if sock := findExistingDiscordSocket(ctx); sock != "" {
		checks = append(checks, doctorCheck{level: checkOK, label: "Discord IPC", detail: sock})
	} else {
		detail := "No active discord-ipc socket found (is Discord open?)"
		if runtime.GOOS == "windows" {
			detail = "Named pipe checked on connect"
		}
		checks = append(checks, doctorCheck{level: checkWarn, label: "Discord IPC", detail: detail})
	}

	svc := service.QueryAutostartStatus(ctx)
	switch {
	case svc.Running:
		checks = append(checks, doctorCheck{
			level:  checkOK,
			label:  "Autostart",
			detail: fmt.Sprintf("Running (PID %d)", svc.PID),
		})
	case svc.Installed:
		checks = append(checks, doctorCheck{
			level:  checkWarn,
			label:  "Autostart",
			detail: "Installed, not running",
		})
	default:
		checks = append(checks, doctorCheck{
			level:  checkWarn,
			label:  "Autostart",
			detail: "Not installed",
		})
	}

	fmt.Printf("\n%s %s\n\n", ui.bold("t3cord"), ui.dim("doctor"))

	failures := 0
	warnings := 0
	for _, check := range checks {
		var icon, detail string
		switch check.level {
		case checkOK:
			icon = ui.green("✓")
			detail = ui.dim(check.detail)
		case checkWarn:
			warnings++
			icon = ui.yellow("!")
			detail = ui.yellow(check.detail)
		case checkFail:
			failures++
			icon = ui.red("×")
			detail = ui.red(check.detail)
		}
		fmt.Printf("  %s %-16s %s\n", icon, check.label, detail)
	}
	fmt.Println()

	if failures > 0 {
		fmt.Println(ui.fail(fmt.Sprintf("%d failed, %d warnings", failures, warnings)))
		fmt.Printf("  %s %s\n\n", ui.dim("Report an issue:"), ui.link("github.com/jakubwarkusz/t3cord/issues", IssuesURL))
		return false
	}
	if warnings > 0 {
		suffix := "s"
		if warnings == 1 {
			suffix = ""
		}
		fmt.Printf("%s\n\n", ui.warn(fmt.Sprintf("Ready with %d warning%s", warnings, suffix)))
		return true
	}

	fmt.Printf("%s\n\n", ui.ok("All checks passed"))
	return true
}
