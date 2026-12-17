package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jakubwarkusz/t3cord/internal/config"
)

type tabID int

const (
	tabGeneral tabID = iota
	tabPrivacy
	tabTemplates
	tabButtons
)

var allTabs = []struct {
	id    tabID
	title string
}{
	{id: tabGeneral, title: "1 General"},
	{id: tabPrivacy, title: "2 Privacy"},
	{id: tabTemplates, title: "3 Templates"},
	{id: tabButtons, title: "4 Buttons"},
}

type fieldKind int

const (
	kindString fieldKind = iota
	kindInt
	kindBool
	kindList
	kindButtons
)

type fieldSpec struct {
	label       string
	description string
	kind        fieldKind
	getString   func(cfg *config.Config) string
	setString   func(cfg *config.Config, val string) error
	getBool     func(cfg *config.Config) bool
	setBool     func(cfg *config.Config, val bool)
	getList     func(cfg *config.Config) []string
	setList     func(cfg *config.Config, items []string)
	reset       func(cfg *config.Config)
}

func fieldsForTab(tab tabID) []fieldSpec {
	def := config.Default()

	switch tab {
	case tabGeneral:
		return []fieldSpec{
			{
				label:       "Client ID",
				description: "Discord Application Client ID for Rich Presence.",
				kind:        kindString,
				getString:   func(c *config.Config) string { return c.ClientID },
				setString: func(c *config.Config, v string) error {
					v = strings.TrimSpace(v)
					if v == "" {
						return errors.New("clientId cannot be empty")
					}
					c.ClientID = v
					return nil
				},
				reset: func(c *config.Config) { c.ClientID = def.ClientID },
			},
			{
				label:       "T3 User Data Dir",
				description: "Directory containing T3 Code's statev2.sqlite and usage caches.",
				kind:        kindString,
				getString:   func(c *config.Config) string { return c.T3UserDataDir },
				setString: func(c *config.Config, v string) error {
					v = strings.TrimSpace(v)
					if v == "" {
						return errors.New("t3UserDataDir cannot be empty")
					}
					c.T3UserDataDir = v
					return nil
				},
				reset: func(c *config.Config) { c.T3UserDataDir = def.T3UserDataDir },
			},
			{
				label:       "Poll Interval (ms)",
				description: "Fallback polling interval in milliseconds (minimum 1000).",
				kind:        kindInt,
				getString:   func(c *config.Config) string { return strconv.Itoa(c.PollIntervalMs) },
				setString: func(c *config.Config, v string) error {
					n, err := strconv.Atoi(strings.TrimSpace(v))
					if err != nil || n < 1000 {
						return errors.New("pollIntervalMs must be an integer >= 1000")
					}
					c.PollIntervalMs = n
					return nil
				},
				reset: func(c *config.Config) { c.PollIntervalMs = def.PollIntervalMs },
			},
			{
				label:       "Idle Timeout (ms)",
				description: "Clear Discord presence after this many ms of inactivity (0 disables, min 60000).",
				kind:        kindInt,
				getString:   func(c *config.Config) string { return strconv.Itoa(c.IdleTimeoutMs) },
				setString: func(c *config.Config, v string) error {
					n, err := strconv.Atoi(strings.TrimSpace(v))
					if err != nil || n < 0 || (n > 0 && n < 60_000) {
						return errors.New("idleTimeoutMs must be 0 (disabled) or >= 60000")
					}
					c.IdleTimeoutMs = n
					return nil
				},
				reset: func(c *config.Config) { c.IdleTimeoutMs = def.IdleTimeoutMs },
			},
			{
				label:       "Require T3 Process",
				description: "Only publish presence while a T3 Code process is running.",
				kind:        kindBool,
				getBool:     func(c *config.Config) bool { return c.RequireT3Process },
				setBool:     func(c *config.Config, v bool) { c.RequireT3Process = v },
				reset:       func(c *config.Config) { c.RequireT3Process = def.RequireT3Process },
			},
		}

	case tabPrivacy:
		return []fieldSpec{
			{
				label:       "Hide All Projects",
				description: "Mask every project name and git branch with the private label.",
				kind:        kindBool,
				getBool:     func(c *config.Config) bool { return c.Privacy.HideAllProjects },
				setBool:     func(c *config.Config, v bool) { c.Privacy.HideAllProjects = v },
				reset:       func(c *config.Config) { c.Privacy.HideAllProjects = def.Privacy.HideAllProjects },
			},
			{
				label:       "Hide Thread Title",
				description: "Suppress thread titles from template variables.",
				kind:        kindBool,
				getBool:     func(c *config.Config) bool { return c.Privacy.HideThreadTitle },
				setBool:     func(c *config.Config, v bool) { c.Privacy.HideThreadTitle = v },
				reset:       func(c *config.Config) { c.Privacy.HideThreadTitle = def.Privacy.HideThreadTitle },
			},
			{
				label:       "Private Project Label",
				description: "Replacement label shown for hidden projects.",
				kind:        kindString,
				getString:   func(c *config.Config) string { return c.Privacy.PrivateProjectLabel },
				setString: func(c *config.Config, v string) error {
					c.Privacy.PrivateProjectLabel = strings.TrimSpace(v)
					return nil
				},
				reset: func(c *config.Config) { c.Privacy.PrivateProjectLabel = def.Privacy.PrivateProjectLabel },
			},
			{
				label:       "Scratch Project Label",
				description: "Label shown when working in T3 Code's Scratch workspace.",
				kind:        kindString,
				getString:   func(c *config.Config) string { return c.Privacy.ScratchProjectLabel },
				setString: func(c *config.Config, v string) error {
					c.Privacy.ScratchProjectLabel = strings.TrimSpace(v)
					return nil
				},
				reset: func(c *config.Config) { c.Privacy.ScratchProjectLabel = def.Privacy.ScratchProjectLabel },
			},
			{
				label:       "Hidden Projects",
				description: "Denylist patterns (exact, glob *, or /regex/) to mask projects.",
				kind:        kindList,
				getList:     func(c *config.Config) []string { return c.Privacy.HiddenProjects },
				setList:     func(c *config.Config, items []string) { c.Privacy.HiddenProjects = items },
				reset:       func(c *config.Config) { c.Privacy.HiddenProjects = []string{} },
			},
			{
				label:       "Allowed Projects",
				description: "Optional allowlist; when non-empty, all other projects are masked.",
				kind:        kindList,
				getList:     func(c *config.Config) []string { return c.Privacy.AllowedProjects },
				setList:     func(c *config.Config, items []string) { c.Privacy.AllowedProjects = items },
				reset:       func(c *config.Config) { c.Privacy.AllowedProjects = []string{} },
			},
		}

	case tabTemplates:
		return []fieldSpec{
			{
				label:       "Details (running)",
				description: "Top line when an agent is running.",
				kind:        kindString,
				getString:   func(c *config.Config) string { return c.Templates.DetailsRunning },
				setString:   func(c *config.Config, v string) error { c.Templates.DetailsRunning = v; return nil },
				reset:       func(c *config.Config) { c.Templates.DetailsRunning = def.Templates.DetailsRunning },
			},
			{
				label:       "Details (waiting)",
				description: "Top line when waiting for approval.",
				kind:        kindString,
				getString:   func(c *config.Config) string { return c.Templates.DetailsWaiting },
				setString:   func(c *config.Config, v string) error { c.Templates.DetailsWaiting = v; return nil },
				reset:       func(c *config.Config) { c.Templates.DetailsWaiting = def.Templates.DetailsWaiting },
			},
			{
				label:       "Details (idle)",
				description: "Top line when T3 Code is idle.",
				kind:        kindString,
				getString:   func(c *config.Config) string { return c.Templates.DetailsIdle },
				setString:   func(c *config.Config, v string) error { c.Templates.DetailsIdle = v; return nil },
				reset:       func(c *config.Config) { c.Templates.DetailsIdle = def.Templates.DetailsIdle },
			},
			{
				label:       "State (running)",
				description: "Second line when an agent is running.",
				kind:        kindString,
				getString:   func(c *config.Config) string { return c.Templates.StateRunning },
				setString:   func(c *config.Config, v string) error { c.Templates.StateRunning = v; return nil },
				reset:       func(c *config.Config) { c.Templates.StateRunning = def.Templates.StateRunning },
			},
			{
				label:       "State (waiting)",
				description: "Second line when waiting for approval.",
				kind:        kindString,
				getString:   func(c *config.Config) string { return c.Templates.StateWaiting },
				setString:   func(c *config.Config, v string) error { c.Templates.StateWaiting = v; return nil },
				reset:       func(c *config.Config) { c.Templates.StateWaiting = def.Templates.StateWaiting },
			},
			{
				label:       "State (idle)",
				description: "Second line when T3 Code is idle.",
				kind:        kindString,
				getString:   func(c *config.Config) string { return c.Templates.StateIdle },
				setString:   func(c *config.Config, v string) error { c.Templates.StateIdle = v; return nil },
				reset:       func(c *config.Config) { c.Templates.StateIdle = def.Templates.StateIdle },
			},
			{
				label:       "Large Image Key",
				description: "Discord Rich Presence asset key for the large icon.",
				kind:        kindString,
				getString:   func(c *config.Config) string { return c.Templates.LargeImageKey },
				setString:   func(c *config.Config, v string) error { c.Templates.LargeImageKey = strings.TrimSpace(v); return nil },
				reset:       func(c *config.Config) { c.Templates.LargeImageKey = def.Templates.LargeImageKey },
			},
			{
				label:       "Large Image Text",
				description: "Hover tooltip for the large icon.",
				kind:        kindString,
				getString:   func(c *config.Config) string { return c.Templates.LargeImageText },
				setString:   func(c *config.Config, v string) error { c.Templates.LargeImageText = strings.TrimSpace(v); return nil },
				reset:       func(c *config.Config) { c.Templates.LargeImageText = def.Templates.LargeImageText },
			},
			{
				label:       "Show Provider Badge",
				description: "Display small provider icon (Claude, Codex, Antigravity, etc.).",
				kind:        kindBool,
				getBool:     func(c *config.Config) bool { return c.Templates.ShowProviderBadge },
				setBool:     func(c *config.Config, v bool) { c.Templates.ShowProviderBadge = v },
				reset:       func(c *config.Config) { c.Templates.ShowProviderBadge = def.Templates.ShowProviderBadge },
			},
			{
				label:       "Show Elapsed Time",
				description: "Display live session elapsed timer on the Discord card.",
				kind:        kindBool,
				getBool:     func(c *config.Config) bool { return c.Templates.ShowElapsedTime },
				setBool:     func(c *config.Config, v bool) { c.Templates.ShowElapsedTime = v },
				reset:       func(c *config.Config) { c.Templates.ShowElapsedTime = def.Templates.ShowElapsedTime },
			},
			{
				label:       "Show Repository Button",
				description: "Add a \"View repository\" button for public visible GitHub repos.",
				kind:        kindBool,
				getBool:     func(c *config.Config) bool { return c.Templates.ShowRepositoryButton },
				setBool:     func(c *config.Config, v bool) { c.Templates.ShowRepositoryButton = v },
				reset:       func(c *config.Config) { c.Templates.ShowRepositoryButton = def.Templates.ShowRepositoryButton },
			},
		}

	case tabButtons:
		return []fieldSpec{
			{
				label:       "Custom Buttons",
				description: "Up to 2 clickable buttons shown on your Discord profile card.",
				kind:        kindButtons,
				reset:       func(c *config.Config) { c.Templates.Buttons = []config.Button{} },
			},
		}
	}

	return nil
}

func formatListSummary(items []string) string {
	if len(items) == 0 {
		return "(empty)"
	}
	if len(items) == 1 {
		return items[0]
	}
	return fmt.Sprintf("%d items (%s, ...)", len(items), items[0])
}
