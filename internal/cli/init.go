package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/jakubwarkusz/t3cord/internal/config"
	"github.com/jakubwarkusz/t3cord/internal/service"
)

func parseYesNo(answer string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	case "n", "no":
		return false
	default:
		return fallback
	}
}

func promptLine(ctx context.Context, reader *bufio.Reader, prompt string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	fmt.Print(prompt)

	type readResult struct {
		line string
		err  error
	}
	ch := make(chan readResult, 1)
	go func() {
		line, err := reader.ReadString('\n')
		ch <- readResult{line: line, err: err}
	}()

	select {
	case <-ctx.Done():
		fmt.Println()
		return "", ctx.Err()
	case res := <-ch:
		if res.err != nil && res.line == "" {
			return "", res.err
		}
		return strings.TrimSpace(res.line), nil
	}
}

func runInitWizard(ctx context.Context, ui styler, configPath, clientID string, nonInteractive bool) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	if clientID != "" {
		cfg.ClientID = clientID
	}

	if nonInteractive || !isTerminal(os.Stdin) {
		if saveErr := config.Save(cfg, configPath); saveErr != nil {
			return saveErr
		}
		fmt.Println(ui.ok("Saved config to " + ui.cyan(configPath)))
		return nil
	}

	fmt.Printf("\n%s %s\n\n", ui.bold("t3cord"), ui.dim("setup"))
	reader := bufio.NewReader(os.Stdin)

	hideDefault := "y/N"
	if cfg.Privacy.HideAllProjects {
		hideDefault = "Y/n"
	}
	ans, err := promptLine(ctx, reader, fmt.Sprintf("  %s Hide all project names? %s ", ui.cyan("?"), ui.dim("("+hideDefault+")")))
	if err != nil {
		return err
	}
	cfg.Privacy.HideAllProjects = parseYesNo(ans, cfg.Privacy.HideAllProjects)

	ans, err = promptLine(ctx, reader, fmt.Sprintf("  %s Label for scratch threads %s ", ui.cyan("?"), ui.dim("["+cfg.Privacy.ScratchProjectLabel+"]")))
	if err != nil {
		return err
	}
	if ans != "" {
		cfg.Privacy.ScratchProjectLabel = ans
	}

	repoDefault := "y/N"
	if cfg.Templates.ShowRepositoryButton {
		repoDefault = "Y/n"
	}
	ans, err = promptLine(ctx, reader, fmt.Sprintf("  %s Show \"View repository\" button for visible GitHub repos? %s ", ui.cyan("?"), ui.dim("("+repoDefault+")")))
	if err != nil {
		return err
	}
	cfg.Templates.ShowRepositoryButton = parseYesNo(ans, cfg.Templates.ShowRepositoryButton)

	ans, err = promptLine(ctx, reader, fmt.Sprintf("  %s Install background autostart service now? %s ", ui.cyan("?"), ui.dim("(y/N)")))
	if err != nil {
		return err
	}
	installService := parseYesNo(ans, false)

	fmt.Println()
	if err := config.Save(cfg, configPath); err != nil {
		return err
	}
	fmt.Println(ui.ok("Saved config to " + ui.cyan(configPath)))

	if installService {
		exePath, exeErr := resolveExecutablePath()
		if exeErr != nil {
			return exeErr
		}
		installed, installErr := service.InstallAutostart(ctx, exePath, configPath)
		if installErr != nil {
			return installErr
		}
		fmt.Println(ui.ok("Installed autostart service: " + ui.dim(installed)))
	}
	fmt.Println()
	return nil
}
