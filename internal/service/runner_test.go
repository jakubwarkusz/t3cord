package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jakubwarkusz/t3cord/internal/config"
)

func TestReloadConfigIgnoresTruncatedFileAndPreservesPrivacy(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	initial := config.Default()
	initial.ClientID = "1234567890"
	initial.Privacy.HideAllProjects = true
	initial.Privacy.HiddenProjects = []string{"secret-project"}
	if err := config.Save(initial, cfgPath); err != nil {
		t.Fatalf("Save(initial): %v", err)
	}

	runner := NewRunner(RunnerOptions{
		Config:     initial,
		ConfigPath: cfgPath,
	})

	// Simulate an external writer truncating config.json before writing its new contents.
	if err := os.WriteFile(cfgPath, []byte{}, 0o600); err != nil {
		t.Fatalf("truncate config: %v", err)
	}

	runner.reloadConfigIfChanged()
	if !runner.cfg.Privacy.HideAllProjects {
		t.Fatalf("HideAllProjects became false on truncated config; privacy controls bypassed")
	}
	if len(runner.cfg.Privacy.HiddenProjects) != 1 || runner.cfg.Privacy.HiddenProjects[0] != "secret-project" {
		t.Fatalf("HiddenProjects = %v, want [secret-project]", runner.cfg.Privacy.HiddenProjects)
	}

	// Once a valid save lands, reload picks it up and updates the session tracker threshold.
	updated := initial
	updated.PollIntervalMs = 65_000
	if err := config.Save(updated, cfgPath); err != nil {
		t.Fatalf("Save(updated): %v", err)
	}
	runner.reloadConfigIfChanged()
	if runner.cfg.PollIntervalMs != 65_000 {
		t.Fatalf("PollIntervalMs = %d, want 65000", runner.cfg.PollIntervalMs)
	}
	if runner.session.sleepGapThresholdMs != 260_000 {
		t.Fatalf("sleepGapThresholdMs = %d, want 260000", runner.session.sleepGapThresholdMs)
	}
}

func TestDaemonPIDFileHelpers(t *testing.T) {
	t.Parallel()

	pidPath := filepath.Join(t.TempDir(), "t3cord.pid")
	writeDaemonPID(pidPath, 4242)
	if got := readDaemonPID(pidPath); got != 4242 {
		t.Fatalf("readDaemonPID() = %d, want 4242", got)
	}

	// Removing with a different PID must not delete a newer daemon's PID file.
	removeDaemonPID(pidPath, 9999)
	if got := readDaemonPID(pidPath); got != 4242 {
		t.Fatalf("PID file removed by non-owner; got %d, want 4242", got)
	}

	removeDaemonPID(pidPath, 4242)
	if got := readDaemonPID(pidPath); got != 0 {
		t.Fatalf("PID file still present after owner removal; got %d", got)
	}
}
