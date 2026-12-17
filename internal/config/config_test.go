package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jakubwarkusz/t3cord/internal/config"
)

func TestParsePreservesDefaultsAndSanitizesFields(t *testing.T) {
	t.Parallel()

	raw := []byte(`{
		"pollIntervalMs": 100,
		"privacy": {
			"hideAllProjects": true,
			"hiddenProjects": ["secret-*", ""]
		},
		"templates": {
			"buttons": [
				{"label": "GitHub", "url": "https://github.com/jakubwarkusz/t3cord"},
				{"label": "Invalid", "url": "ftp://example.com"},
				{"label": "Site", "url": "https://wrksz.dev"},
				{"label": "Third", "url": "https://ignored.example.com"}
			]
		}
	}`)

	cfg, err := config.Parse(raw)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if cfg.ClientID != config.DefaultDiscordClientID {
		t.Fatalf("ClientID = %q, want %q", cfg.ClientID, config.DefaultDiscordClientID)
	}
	if cfg.PollIntervalMs != 5_000 {
		t.Fatalf("PollIntervalMs = %d, want 5000", cfg.PollIntervalMs)
	}
	if !cfg.Privacy.HideAllProjects {
		t.Fatalf("Privacy.HideAllProjects = false, want true")
	}
	if len(cfg.Privacy.HiddenProjects) != 1 || cfg.Privacy.HiddenProjects[0] != "secret-*" {
		t.Fatalf("Privacy.HiddenProjects = %v, want [secret-*]", cfg.Privacy.HiddenProjects)
	}
	if len(cfg.Templates.Buttons) != 2 {
		t.Fatalf("len(Templates.Buttons) = %d, want 2", len(cfg.Templates.Buttons))
	}
	if cfg.Templates.Buttons[1].Label != "Site" {
		t.Fatalf("Templates.Buttons[1].Label = %q, want Site", cfg.Templates.Buttons[1].Label)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "nested", "config.json")

	missing, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load(missing) error = %v", err)
	}
	if missing.ClientID != config.DefaultDiscordClientID {
		t.Fatalf("default ClientID = %q", missing.ClientID)
	}

	want := config.Default()
	want.Privacy.ScratchProjectLabel = "Sandbox"
	want.IdleTimeoutMs = 0
	if saveErr := config.Save(want, path); saveErr != nil {
		t.Fatalf("Save() error = %v", saveErr)
	}

	got, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.Privacy.ScratchProjectLabel != "Sandbox" {
		t.Fatalf("ScratchProjectLabel = %q, want Sandbox", got.Privacy.ScratchProjectLabel)
	}
	if got.IdleTimeoutMs != 0 {
		t.Fatalf("IdleTimeoutMs = %d, want 0 (disabled)", got.IdleTimeoutMs)
	}
}

func TestSavePreservesSymlink(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "config.json")
	link := filepath.Join(dir, "config.json")

	initial := config.Default()
	if err := config.Save(initial, target); err != nil {
		t.Fatalf("Save(target) error = %v", err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	updated := initial
	updated.Privacy.ScratchProjectLabel = "Linked"
	if err := config.Save(updated, link); err != nil {
		t.Fatalf("Save(link) error = %v", err)
	}

	info, err := os.Lstat(link)
	if err != nil {
		t.Fatalf("Lstat(link) error = %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected %q to remain a symlink after Save", link)
	}

	loaded, err := config.Load(target)
	if err != nil {
		t.Fatalf("Load(target) error = %v", err)
	}
	if loaded.Privacy.ScratchProjectLabel != "Linked" {
		t.Fatalf("target ScratchProjectLabel = %q, want Linked", loaded.Privacy.ScratchProjectLabel)
	}
}
