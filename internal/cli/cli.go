package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jakubwarkusz/t3cord/internal/config"
	"github.com/jakubwarkusz/t3cord/internal/discord"
	"github.com/jakubwarkusz/t3cord/internal/presence"
	"github.com/jakubwarkusz/t3cord/internal/service"
	"github.com/jakubwarkusz/t3cord/internal/sources"
	"github.com/jakubwarkusz/t3cord/internal/tui"
)

type parsedArgs struct {
	command    string
	subcommand string
	configPath string
	clientID   string
	asJSON     bool
	yes        bool
	showHelp   bool
	showVer    bool
}

func parseCLIArgs(args []string) (parsedArgs, error) {
	parsed := parsedArgs{
		configPath: config.DefaultConfigPath(),
	}

	var positionals []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			parsed.showHelp = true
		case arg == "--version" || arg == "-v":
			parsed.showVer = true
		case arg == "--json":
			parsed.asJSON = true
		case arg == "--yes" || arg == "-y":
			parsed.yes = true
		case arg == "--config":
			if i+1 >= len(args) {
				return parsed, errors.New("--config requires a path value")
			}
			i++
			parsed.configPath = args[i]
		case strings.HasPrefix(arg, "--config="):
			parsed.configPath = strings.TrimPrefix(arg, "--config=")
		case arg == "--client-id":
			if i+1 >= len(args) {
				return parsed, errors.New("--client-id requires a value")
			}
			i++
			parsed.clientID = args[i]
		case strings.HasPrefix(arg, "--client-id="):
			parsed.clientID = strings.TrimPrefix(arg, "--client-id=")
		case strings.HasPrefix(arg, "-"):
			return parsed, fmt.Errorf("unknown flag: %s", arg)
		default:
			positionals = append(positionals, arg)
		}
	}

	if len(positionals) > 0 {
		parsed.command = positionals[0]
	}
	if len(positionals) > 1 {
		parsed.subcommand = positionals[1]
	}
	return parsed, nil
}

// Run executes the t3cord CLI with the given arguments and returns an exit code.
func Run(ctx context.Context, args []string, version string) int {
	ui := newStyler()
	parsed, err := parseCLIArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, ui.fail(err.Error()))
		return 1
	}

	if parsed.showVer {
		fmt.Printf("t3cord v%s\n", version)
		return 0
	}
	if parsed.showHelp || parsed.command == "" {
		printHelp(ui, version)
		return 0
	}

	switch parsed.command {
	case "init":
		if err := runInitWizard(ctx, ui, parsed.configPath, parsed.clientID, parsed.yes || parsed.clientID != ""); err != nil {
			fmt.Fprintln(os.Stderr, ui.fail(err.Error()))
			return 1
		}
		return 0

	case "config":
		if err := handleConfig(ctx, version, parsed.configPath); err != nil {
			fmt.Fprintln(os.Stderr, ui.fail(err.Error()))
			return 1
		}
		return 0

	case "preview":
		if err := handlePreview(ctx, ui, parsed.configPath, parsed.asJSON); err != nil {
			fmt.Fprintln(os.Stderr, ui.fail(err.Error()))
			return 1
		}
		return 0

	case "doctor":
		if !runDoctor(ctx, ui, version, parsed.configPath) {
			return 1
		}
		return 0

	case "start":
		if err := handleStart(ctx, ui, version, parsed.configPath, parsed.clientID); err != nil {
			fmt.Fprintln(os.Stderr, ui.fail(err.Error()))
			return 1
		}
		return 0

	case "service":
		if err := handleService(ctx, ui, version, parsed.subcommand, parsed.configPath); err != nil {
			fmt.Fprintln(os.Stderr, ui.fail(err.Error()))
			return 1
		}
		return 0

	default:
		fmt.Fprintln(os.Stderr, ui.fail("Unknown command: "+parsed.command))
		printHelp(ui, version)
		return 1
	}
}

func formatHelpRow(ui styler, name, desc string) string {
	return fmt.Sprintf("  %s %s", ui.cyan(fmt.Sprintf("%-22s", name)), ui.dim(desc))
}

func printHelp(ui styler, version string) {
	lines := []string{
		"",
		fmt.Sprintf("%s %s %s", ui.bold("t3cord"), ui.dim("v"+version), ui.dim("Discord Rich Presence for T3 Code")),
		"",
		ui.bold("Usage"),
		fmt.Sprintf("  t3cord %s %s", ui.cyan("<command>"), ui.dim("[options]")),
		"",
		ui.bold("Commands"),
		formatHelpRow(ui, "start", "Run the Discord RPC daemon in the foreground"),
		formatHelpRow(ui, "preview", "Preview the current Discord Rich Presence card"),
		formatHelpRow(ui, "doctor", "Check T3 Code DB, usage cache, Discord IPC, and service"),
		formatHelpRow(ui, "init", "Interactive setup wizard (pass --yes to skip prompts)"),
		formatHelpRow(ui, "config", "Interactive TUI config editor with live presence preview"),
		formatHelpRow(ui, "service install", "Install background autostart service"),
		formatHelpRow(ui, "service restart", "Reload background autostart service with current binary"),
		formatHelpRow(ui, "service uninstall", "Remove background autostart service"),
		formatHelpRow(ui, "service status", "Show background autostart status, version, and logs"),
		"",
		ui.bold("Options"),
		formatHelpRow(ui, "--config <path>", fmt.Sprintf("Config path (default: %s)", config.DefaultConfigPath())),
		formatHelpRow(ui, "--client-id <id>", "Override Discord Application Client ID"),
		formatHelpRow(ui, "--json", "Output raw JSON (for preview)"),
		formatHelpRow(ui, "--yes, -y", "Skip interactive prompts in init"),
		formatHelpRow(ui, "--version, -v", "Print t3cord version"),
		formatHelpRow(ui, "--help, -h", "Show this help message"),
		"",
		ui.bold("Links"),
		ui.formatRow("GitHub", ui.link("github.com/jakubwarkusz/t3cord", RepoURL), 10),
		ui.formatRow("Issues", ui.link("github.com/jakubwarkusz/t3cord/issues", IssuesURL), 10),
		"",
	}
	fmt.Println(strings.Join(lines, "\n"))
}

func handleConfig(ctx context.Context, version, configPath string) error {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		return errors.New("t3cord config requires an interactive terminal")
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	preview := tui.LoadPreviewData(ctx, cfg)

	return tui.Run(tui.Options{
		Config:     cfg,
		ConfigPath: configPath,
		Version:    version,
		Preview:    preview,
		OnSave: func(updated config.Config) (string, error) {
			if saveErr := config.Save(updated, configPath); saveErr != nil {
				return "", saveErr
			}
			st := service.QueryAutostartStatus(ctx)
			if st.Running {
				exePath, exeErr := resolveExecutablePath()
				if exeErr == nil {
					if _, restartErr := service.InstallAutostart(ctx, exePath, configPath); restartErr == nil {
						return "Saved config and restarted background service.", nil
					}
				}
			}
			return "Saved config to " + configPath, nil
		},
	})
}

func handlePreview(ctx context.Context, ui styler, configPath string, asJSON bool) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	state, err := sources.ReadState(ctx, cfg.T3UserDataDir)
	if err != nil {
		return err
	}
	if state == nil {
		return fmt.Errorf("could not find T3 Code database in %s", cfg.T3UserDataDir)
	}

	nowMs := time.Now().UnixMilli()
	var usageReader sources.UsageReader
	usageSnap := usageReader.Read(cfg.T3UserDataDir, nowMs, nowMs)

	var remotes sources.GitRemoteResolver
	repoURL := ""
	if cfg.Templates.ShowRepositoryButton && state.ActiveProject != nil {
		repoURL = remotes.Resolve(ctx, state.ActiveProject.WorkspaceRoot)
	}

	activity := presence.BuildActivity(presence.BuildInput{
		State:          state,
		Usage:          usageSnap,
		Config:         cfg,
		SessionStartMs: nowMs,
		RepositoryURL:  repoURL,
		NowMs:          nowMs,
	})
	t3Running := sources.IsT3CodeRunning(ctx)

	if asJSON {
		out, encErr := json.MarshalIndent(map[string]any{
			"t3ProcessRunning": t3Running,
			"state":            state,
			"usage":            usageSnap,
			"discordActivity":  activity,
		}, "", "  ")
		if encErr != nil {
			return encErr
		}
		fmt.Println(string(out))
		return nil
	}

	var statusBadge string
	switch state.Activity {
	case sources.ActivityRunning:
		statusBadge = ui.green("● running")
	case sources.ActivityWaiting:
		statusBadge = ui.yellow("● waiting")
	case sources.ActivityIdle:
		statusBadge = ui.dim("○ idle")
	}

	fmt.Println()
	if activity != nil {
		cardLines := []string{fmt.Sprintf("%s  %s", ui.bold("T3 Code"), statusBadge)}
		if activity.Details != "" {
			cardLines = append(cardLines, activity.Details)
		}
		if activity.State != "" {
			cardLines = append(cardLines, ui.dim(activity.State))
		}
		if len(activity.Buttons) > 0 {
			btns := make([]string, 0, len(activity.Buttons))
			for _, b := range activity.Buttons {
				btns = append(btns, ui.cyan("[ "+b.Label+" ]"))
			}
			cardLines = append(cardLines, "", strings.Join(btns, "  "))
		}
		fmt.Println(ui.renderBox("Discord Presence", cardLines))
	} else {
		fmt.Println(ui.renderBox("Discord Presence", []string{ui.dim("Hidden (idle timeout exceeded)")}))
	}

	projectLabel := ui.dim("none")
	if state.ActiveProject != nil {
		projectLabel = state.ActiveProject.Title
	}
	modelLabel := ui.dim("none")
	if state.ActiveThread != nil && state.ActiveThread.Model != "" {
		provLabel := state.ActiveThread.Provider
		if meta := presence.ResolveProviderMeta(state.ActiveThread.Provider); meta != nil {
			provLabel = meta.Label
		}
		modelLabel = fmt.Sprintf("%s %s", state.ActiveThread.Model, ui.dim("("+provLabel+")"))
	}
	procLabel := ui.yellow("not detected")
	if t3Running {
		procLabel = ui.green("running")
	}

	fmt.Println()
	fmt.Println(ui.formatRow("Project", projectLabel, 16))
	fmt.Println(ui.formatRow("Model", modelLabel, 16))
	fmt.Println(ui.formatRow(
		"Today",
		fmt.Sprintf("%s tok %s", presence.FormatCompactNumber(usageSnap.TodayTokens.Total), ui.dim("("+presence.FormatUSD(usageSnap.TodayCostUSD)+")")),
		16,
	))
	fmt.Println(ui.formatRow("T3 Code", procLabel, 16))
	fmt.Println()
	return nil
}

func handleStart(ctx context.Context, ui styler, version, configPath, clientIDOverride string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	if clientIDOverride != "" {
		cfg.ClientID = clientIDOverride
	}

	var dashboard *startDashboard
	if isTerminal(os.Stdout) {
		dashboard = newStartDashboard(ui, os.Stdout, configPath, cfg.PollIntervalMs)
		dashboard.render()
	} else {
		fmt.Printf("[t3cord] v%s started\n", version)
	}

	runner := service.NewRunner(service.RunnerOptions{
		Config: cfg,
		OnLog: func(message string) {
			if dashboard != nil {
				dashboard.setLog(message)
			} else {
				fmt.Printf("[t3cord] %s\n", message)
			}
		},
		OnActivity: func(activity *discord.Activity) {
			if dashboard != nil {
				dashboard.setActivity(activity)
			}
		},
	})

	runErr := runner.Run(ctx)
	if dashboard != nil {
		fmt.Printf("\n%s Stopped.\n", ui.dim("[t3cord]"))
	} else {
		fmt.Println("[t3cord] Shutting down...")
	}
	return runErr
}

func handleService(ctx context.Context, ui styler, version, subcommand, configPath string) error {
	switch subcommand {
	case "install", "restart":
		exePath, err := resolveExecutablePath()
		if err != nil {
			return err
		}
		installed, err := service.InstallAutostart(ctx, exePath, configPath)
		if err != nil {
			return err
		}
		verb := "Installed"
		if subcommand == "restart" {
			verb = "Restarted"
		}
		fmt.Println(ui.ok(fmt.Sprintf("%s autostart service: %s", verb, ui.cyan(installed))))
		return nil

	case "uninstall":
		removed, err := service.UninstallAutostart(ctx)
		if err != nil {
			return err
		}
		fmt.Println(ui.ok("Removed autostart service: " + ui.dim(removed)))
		return nil

	case "status":
		st := service.QueryAutostartStatus(ctx)
		fmt.Printf("\n%s %s\n\n", ui.bold("t3cord"), ui.dim("service (v"+version+")"))

		var statusText string
		switch {
		case st.Running:
			statusText = ui.green(fmt.Sprintf("● running (PID %d)", st.PID))
		case st.Installed:
			statusText = ui.yellow("○ installed (stopped)")
		default:
			statusText = ui.dim("○ not installed")
		}
		fmt.Println(ui.formatRow("Status", statusText, 16))
		fmt.Println(ui.formatRow("CLI version", "v"+version, 16))
		if st.BinaryPath != "" {
			fmt.Println(ui.formatRow("Binary", ui.dim(st.BinaryPath), 16))
		}
		if st.ServicePath != "" {
			fmt.Println(ui.formatRow("Service", ui.dim(st.ServicePath), 16))
		}
		if len(st.RecentLogs) > 0 {
			fmt.Printf("\n  %s\n", ui.dim("Recent logs"))
			for _, line := range st.RecentLogs {
				fmt.Printf("  %s\n", ui.dim(line))
			}
		}
		fmt.Println()
		return nil

	default:
		if subcommand == "" {
			subcommand = "(missing)"
		}
		return fmt.Errorf("unknown service action: %s", subcommand)
	}
}

func resolveExecutablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	return resolveStableBinaryPath(exe), nil
}

func resolveStableBinaryPath(exe string) string {
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return exe
	}

	if stable := homebrewStablePath(exe, resolved); stable != "" {
		return stable
	}
	return resolved
}

func homebrewStablePath(exe, resolved string) string {
	slashed := filepath.ToSlash(resolved)
	if prefix, rest, ok := strings.Cut(slashed, "/Cellar/"); ok && prefix != "" {
		if formula, _, found := strings.Cut(rest, "/"); found && formula != "" {
			optCandidate := filepath.Join(filepath.FromSlash(prefix), "opt", formula, "bin", filepath.Base(resolved))
			if target, err := filepath.EvalSymlinks(optCandidate); err == nil && target == resolved {
				return optCandidate
			}
		}
	}

	if strings.Contains(slashed, "/Cellar/") || strings.Contains(slashed, "/Caskroom/") {
		if exe != resolved {
			if target, err := filepath.EvalSymlinks(exe); err == nil && target == resolved {
				return exe
			}
		}
	}

	return ""
}
