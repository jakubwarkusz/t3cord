// Package config loads, validates, and persists t3cord configuration.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultDiscordClientID is the public Discord Application Client ID bundled with t3cord.
const DefaultDiscordClientID = "1579948406640738489"

// Button configures a clickable link button shown on a Discord Rich Presence card.
type Button struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// PrivacyConfig controls which workspace details may be published to Discord.
type PrivacyConfig struct {
	HideAllProjects     bool     `json:"hideAllProjects"`
	HideThreadTitle     bool     `json:"hideThreadTitle"`
	PrivateProjectLabel string   `json:"privateProjectLabel"`
	ScratchProjectLabel string   `json:"scratchProjectLabel"`
	HiddenProjects      []string `json:"hiddenProjects"`
	AllowedProjects     []string `json:"allowedProjects"`
}

// TemplateConfig configures Discord Rich Presence text templates and visual options.
type TemplateConfig struct {
	DetailsRunning       string   `json:"detailsRunning"`
	DetailsWaiting       string   `json:"detailsWaiting"`
	DetailsIdle          string   `json:"detailsIdle"`
	StateRunning         string   `json:"stateRunning"`
	StateWaiting         string   `json:"stateWaiting"`
	StateIdle            string   `json:"stateIdle"`
	LargeImageKey        string   `json:"largeImageKey"`
	LargeImageText       string   `json:"largeImageText"`
	ShowProviderBadge    bool     `json:"showProviderBadge"`
	ShowElapsedTime      bool     `json:"showElapsedTime"`
	ShowRepositoryButton bool     `json:"showRepositoryButton"`
	Buttons              []Button `json:"buttons"`
}

// Config is the root configuration schema stored at ~/.config/t3cord/config.json.
type Config struct {
	ClientID         string         `json:"clientId"`
	T3UserDataDir    string         `json:"t3UserDataDir"`
	PollIntervalMs   int            `json:"pollIntervalMs"`
	IdleTimeoutMs    int            `json:"idleTimeoutMs"`
	RequireT3Process bool           `json:"requireT3Process"`
	Privacy          PrivacyConfig  `json:"privacy"`
	Templates        TemplateConfig `json:"templates"`
}

// DefaultConfigDir returns ~/.config/t3cord.
func DefaultConfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".config", "t3cord")
	}
	return filepath.Join(home, ".config", "t3cord")
}

// DefaultConfigPath returns ~/.config/t3cord/config.json.
func DefaultConfigPath() string {
	return filepath.Join(DefaultConfigDir(), "config.json")
}

// DefaultT3UserDataDir returns ~/.t3/userdata.
func DefaultT3UserDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".t3", "userdata")
	}
	return filepath.Join(home, ".t3", "userdata")
}

// Default returns a fresh Config populated with default values.
func Default() Config {
	return Config{
		ClientID:         DefaultDiscordClientID,
		T3UserDataDir:    DefaultT3UserDataDir(),
		PollIntervalMs:   5_000,
		IdleTimeoutMs:    15 * 60 * 1_000,
		RequireT3Process: true,
		Privacy: PrivacyConfig{
			HideAllProjects:     false,
			HideThreadTitle:     true,
			PrivateProjectLabel: "Private Project",
			ScratchProjectLabel: "Scratch",
			HiddenProjects:      []string{},
			AllowedProjects:     []string{},
		},
		Templates: TemplateConfig{
			DetailsRunning:       "Working on {project}{branch_suffix}",
			DetailsWaiting:       "Reviewing {project}{branch_suffix}",
			DetailsIdle:          "In {project}{branch_suffix}",
			StateRunning:         "{agent_summary} • {model}{tokens_suffix}",
			StateWaiting:         "Waiting for approval • {model}{tokens_suffix}",
			StateIdle:            "Idle • {model}{tokens_suffix}",
			LargeImageKey:        "t3code",
			LargeImageText:       "T3 Code",
			ShowProviderBadge:    true,
			ShowElapsedTime:      true,
			ShowRepositoryButton: false,
			Buttons:              []Button{},
		},
	}
}

// Parse merges raw JSON config bytes over defaults, normalizing invalid bounds and buttons.
func Parse(data []byte) (Config, error) {
	cfg := Default()
	if len(strings.TrimSpace(string(data))) == 0 {
		return cfg, nil
	}

	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config JSON: %w", err)
	}

	defaults := Default()
	if cfg.PollIntervalMs < 1_000 {
		cfg.PollIntervalMs = defaults.PollIntervalMs
	}
	if cfg.IdleTimeoutMs < 0 || (cfg.IdleTimeoutMs > 0 && cfg.IdleTimeoutMs < 60_000) {
		cfg.IdleTimeoutMs = defaults.IdleTimeoutMs
	}
	if cfg.Privacy.HiddenProjects == nil {
		cfg.Privacy.HiddenProjects = []string{}
	} else {
		cfg.Privacy.HiddenProjects = filterNonEmpty(cfg.Privacy.HiddenProjects)
	}
	if cfg.Privacy.AllowedProjects == nil {
		cfg.Privacy.AllowedProjects = []string{}
	} else {
		cfg.Privacy.AllowedProjects = filterNonEmpty(cfg.Privacy.AllowedProjects)
	}
	cfg.Templates.Buttons = sanitizeButtons(cfg.Templates.Buttons)

	return cfg, nil
}

// Load reads config from path, returning defaults if the file does not exist.
func Load(path string) (Config, error) {
	if path == "" {
		path = DefaultConfigPath()
	}

	data, err := os.ReadFile(path) //nolint:gosec // user-specified config path
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}

	return Parse(data)
}

// Save writes cfg as formatted JSON to path atomically, preserving symlinks and creating parent directories when needed.
func Save(cfg Config, path string) error {
	if path == "" {
		path = DefaultConfigPath()
	}

	targetPath := resolveSaveTarget(path)
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	encoded, err := json.MarshalIndent(cfg, "", "\t")
	if err != nil {
		return fmt.Errorf("encode config JSON: %w", err)
	}
	encoded = append(encoded, '\n')

	tmp, err := os.CreateTemp(dir, ".t3cord-config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config in %q: %w", dir, err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := func() {
		if rmErr := os.Remove(tmpPath); rmErr != nil {
			return
		}
	}
	closeTmp := func() {
		if closeErr := tmp.Close(); closeErr != nil {
			return
		}
	}

	if err := tmp.Chmod(0o600); err != nil {
		closeTmp()
		cleanupTmp()
		return fmt.Errorf("chmod temp config %q: %w", tmpPath, err)
	}
	if _, err := tmp.Write(encoded); err != nil {
		closeTmp()
		cleanupTmp()
		return fmt.Errorf("write temp config %q: %w", tmpPath, err)
	}
	if err := tmp.Sync(); err != nil {
		closeTmp()
		cleanupTmp()
		return fmt.Errorf("sync temp config %q: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		cleanupTmp()
		return fmt.Errorf("close temp config %q: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		cleanupTmp()
		return fmt.Errorf("replace config %q: %w", targetPath, err)
	}
	return nil
}

func resolveSaveTarget(path string) string {
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return path
	}
	if resolved, evalErr := filepath.EvalSymlinks(path); evalErr == nil {
		return resolved
	}
	if linkTarget, readErr := os.Readlink(path); readErr == nil {
		if !filepath.IsAbs(linkTarget) {
			return filepath.Join(filepath.Dir(path), linkTarget)
		}
		return linkTarget
	}
	return path
}

func filterNonEmpty(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func sanitizeButtons(buttons []Button) []Button {
	out := make([]Button, 0, min(len(buttons), 2))
	for _, btn := range buttons {
		label := strings.TrimSpace(btn.Label)
		url := strings.TrimSpace(btn.URL)
		if len(label) < 1 || len(label) > 32 {
			continue
		}
		if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
			continue
		}
		out = append(out, Button{Label: label, URL: url})
		if len(out) >= 2 {
			break
		}
	}
	return out
}
