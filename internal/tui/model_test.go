package tui_test

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jakubwarkusz/t3cord/internal/config"
	"github.com/jakubwarkusz/t3cord/internal/sources"
	"github.com/jakubwarkusz/t3cord/internal/tui"
)

func sendKey(m tui.Model, key string) (tui.Model, tea.Cmd) {
	var msg tea.KeyMsg
	switch key {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "ctrl+s":
		msg = tea.KeyMsg{Type: tea.KeyCtrlS}
	case " ":
		msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	}
	next, cmd := m.Update(msg)
	return next.(tui.Model), cmd
}

func typeText(m tui.Model, text string) tui.Model {
	for _, r := range text {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(tui.Model)
	}
	return m
}

func samplePreview() tui.PreviewData {
	nowMs := time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC).UnixMilli()
	return tui.PreviewData{
		State: &sources.StateSnapshot{
			ActiveProject: &sources.ProjectInfo{
				ID:            "p1",
				Title:         "t3cord",
				WorkspaceRoot: "/workspace/t3cord",
			},
			ActiveThread: &sources.ThreadInfo{
				ID:       "t1",
				Provider: "claudeAgent",
				Model:    "claude-opus-5-5",
				Branch:   "main",
			},
			Activity:       sources.ActivityRunning,
			RunningAgents:  1,
			LastActivityMs: nowMs,
		},
		SessionStartMs: nowMs - 60_000,
		NowMs:          nowMs,
	}
}

func TestTogglePrivacyUpdatesLivePreviewAndSaves(t *testing.T) {
	t.Parallel()

	var saved *config.Config
	m := tui.NewModel(tui.Options{
		Config:     config.Default(),
		ConfigPath: "/tmp/t3cord-test.json",
		Version:    "1.0.1",
		Preview:    samplePreview(),
		OnSave: func(cfg config.Config) (string, error) {
			saved = &cfg
			return "Saved!", nil
		},
	})

	if !strings.Contains(m.View(), "Working on t3cord (main)") {
		t.Fatalf("expected visible project in initial preview, got:\n%s", m.View())
	}

	// Switch to Privacy tab (2) and toggle Hide All Projects (first row).
	m, _ = sendKey(m, "2")
	m, _ = sendKey(m, " ")

	if !m.Dirty() {
		t.Fatalf("expected model to be dirty after toggle")
	}
	if !m.Config().Privacy.HideAllProjects {
		t.Fatalf("expected HideAllProjects to be true")
	}
	if !strings.Contains(m.View(), "Working on Private Project") {
		t.Fatalf("expected masked project in live preview, got:\n%s", m.View())
	}

	// Save via Ctrl+S.
	m, _ = sendKey(m, "ctrl+s")
	if m.Dirty() {
		t.Fatalf("expected dirty flag to clear after save")
	}
	if saved == nil || !saved.Privacy.HideAllProjects {
		t.Fatalf("expected OnSave to receive updated config")
	}
}

func TestListAndButtonSubEditors(t *testing.T) {
	t.Parallel()

	m := tui.NewModel(tui.Options{
		Config:     config.Default(),
		ConfigPath: "/tmp/t3cord-test.json",
		Version:    "1.0.1",
		Preview:    samplePreview(),
	})

	// Switch to Privacy tab and move down to Hidden Projects (index 4).
	m, _ = sendKey(m, "2")
	for range 4 {
		m, _ = sendKey(m, "j")
	}
	m, _ = sendKey(m, "enter") // open list editor
	m, _ = sendKey(m, "a")     // add item
	m = typeText(m, "secret-*")
	m, _ = sendKey(m, "enter")
	m, _ = sendKey(m, "esc")

	if got := m.Config().Privacy.HiddenProjects; len(got) != 1 || got[0] != "secret-*" {
		t.Fatalf("HiddenProjects = %v, want [secret-*]", got)
	}

	// Switch to Buttons tab (4), add a button, then delete it.
	m, _ = sendKey(m, "4")
	m, _ = sendKey(m, "enter")
	m, _ = sendKey(m, "a")
	m = typeText(m, "GitHub")
	m, _ = sendKey(m, "enter")
	m = typeText(m, "https://github.com/jakubwarkusz/t3cord")
	m, _ = sendKey(m, "enter")

	if got := m.Config().Templates.Buttons; len(got) != 1 || got[0].Label != "GitHub" {
		t.Fatalf("Buttons = %+v, want 1 GitHub button", got)
	}

	m, _ = sendKey(m, "d")
	if got := m.Config().Templates.Buttons; len(got) != 0 {
		t.Fatalf("Buttons after delete = %+v, want empty", got)
	}
}

func TestDirtyQuitRequiresConfirmation(t *testing.T) {
	t.Parallel()

	m := tui.NewModel(tui.Options{
		Config:     config.Default(),
		ConfigPath: "/tmp/t3cord-test.json",
		Version:    "1.0.1",
		Preview:    samplePreview(),
	})

	// Toggle a field to make dirty.
	m, _ = sendKey(m, "2")
	m, _ = sendKey(m, " ")

	// First q asks confirmation (cmd == nil).
	var cmd tea.Cmd
	m, cmd = sendKey(m, "q")
	if cmd != nil {
		t.Fatalf("expected quit confirmation instead of immediate exit")
	}

	// Second q discards and quits.
	_, cmd = sendKey(m, "q")
	if cmd == nil {
		t.Fatalf("expected tea.Quit command on confirmation")
	}
}

func TestPreviewRendersWithoutAssets(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	cfg.Templates.LargeImageKey = ""
	cfg.Templates.LargeImageText = ""
	cfg.Templates.ShowProviderBadge = false

	m := tui.NewModel(tui.Options{
		Config:     cfg,
		ConfigPath: "/tmp/t3cord-test.json",
		Version:    "1.0.1",
		Preview:    samplePreview(),
	})

	view := m.View()
	if !strings.Contains(view, "T3 Code") || !strings.Contains(view, "Working on t3cord") {
		t.Fatalf("expected fallback title and details without assets, got:\n%s", view)
	}
}

func TestCompactTerminalKeepsActiveInputVisible(t *testing.T) {
	t.Parallel()

	m := tui.NewModel(tui.Options{
		Config:     config.Default(),
		ConfigPath: "/tmp/t3cord-test.json",
		Version:    "1.0.1",
		Preview:    samplePreview(),
	})

	resized, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = resized.(tui.Model)

	m, _ = sendKey(m, "3")
	m, _ = sendKey(m, "enter")

	view := m.View()
	if !strings.Contains(view, "Details (running)") {
		t.Fatalf("expected active template field visible at 80x24, got:\n%s", view)
	}
	if lineCount := strings.Count(view, "\n") + 1; lineCount > 24 {
		t.Fatalf("frame height = %d lines, exceeds 24-row terminal:\n%s", lineCount, view)
	}

	m, _ = sendKey(m, "esc")
	m, _ = sendKey(m, "v")
	if !strings.Contains(m.View(), "Live Preview") {
		t.Fatalf("expected preview toggle to render Live Preview at 80x24")
	}
}

func TestButtonLabelEditPreservesLongURL(t *testing.T) {
	t.Parallel()

	longURL := "https://example.com/repo?" + strings.Repeat("a=123456789&", 26)
	if len(longURL) <= 256 {
		t.Fatalf("test fixture URL length = %d, want > 256", len(longURL))
	}

	cfg := config.Default()
	cfg.Templates.Buttons = []config.Button{{Label: "Old", URL: longURL}}

	m := tui.NewModel(tui.Options{
		Config:     cfg,
		ConfigPath: "/tmp/t3cord-test.json",
		Version:    "1.0.1",
		Preview:    samplePreview(),
	})

	m, _ = sendKey(m, "4")
	m, _ = sendKey(m, "enter")
	m, _ = sendKey(m, "enter") // edit label
	m = typeText(m, "2")
	m, _ = sendKey(m, "enter") // confirm label -> opens URL input
	m, _ = sendKey(m, "enter") // confirm URL unchanged

	got := m.Config().Templates.Buttons
	if len(got) != 1 || got[0].Label != "Old2" || got[0].URL != longURL {
		t.Fatalf("button = %+v, want Label=Old2 and full %d-char URL", got, len(longURL))
	}
}

func TestIdleTimeoutZeroAndBounds(t *testing.T) {
	t.Parallel()

	m := tui.NewModel(tui.Options{
		Config:     config.Default(),
		ConfigPath: "/tmp/t3cord-test.json",
		Version:    "1.0.1",
		Preview:    samplePreview(),
	})

	// Move to Idle Timeout (index 3 on General tab).
	for range 3 {
		m, _ = sendKey(m, "j")
	}

	// Select, clear, enter invalid value 30000 -> rejected.
	m, _ = sendKey(m, "enter")
	for range 10 {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
		m = next.(tui.Model)
	}
	m = typeText(m, "30000")
	m, _ = sendKey(m, "enter")
	if m.Config().IdleTimeoutMs == 30_000 {
		t.Fatalf("expected 30000 ms to be rejected")
	}

	// Replace with 0 (disabled) -> accepted.
	for range 10 {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
		m = next.(tui.Model)
	}
	m = typeText(m, "0")
	m, _ = sendKey(m, "enter")
	if m.Config().IdleTimeoutMs != 0 {
		t.Fatalf("IdleTimeoutMs = %d, want 0", m.Config().IdleTimeoutMs)
	}
}

func TestCompactPreviewEnterRevealsEditor(t *testing.T) {
	t.Parallel()

	m := tui.NewModel(tui.Options{
		Config:     config.Default(),
		ConfigPath: "/tmp/t3cord-test.json",
		Version:    "1.0.1",
		Preview:    samplePreview(),
	})

	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = next.(tui.Model)

	// Press 'v' to switch to compact preview pane, then 'enter' to edit Client ID.
	m, _ = sendKey(m, "v")
	if !strings.Contains(m.View(), "Live Preview") {
		t.Fatalf("expected Live Preview after pressing v at 80x24")
	}

	m, _ = sendKey(m, "enter")
	view := m.View()
	if strings.Contains(view, "Live Preview") {
		t.Fatalf("expected compact preview to hide once editor opens on Enter")
	}
	if !strings.Contains(view, "Client ID") {
		t.Fatalf("expected editor pane with Client ID to be visible after v then Enter")
	}
}
