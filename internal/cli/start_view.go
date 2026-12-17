package cli

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/jakubwarkusz/t3cord/internal/discord"
)

var bannerLines = []string{
	" ▀█▀  ▀▀█  █▀▀  █▀▀█  █▀▀█  █▀▀▄",
	"  █    ▀█  █    █  █  █▄▄▀  █  █",
	"  ▀   ▀▀▀  ▀▀▀  ▀▀▀▀  ▀  ▀  ▀▀▀ ",
}

type startDashboard struct {
	ui             styler
	out            io.Writer
	configPath     string
	pollIntervalMs int

	mu             sync.Mutex
	connectionText string
	hasActivity    bool
	lastActivity   *discord.Activity
	lastUpdatedAt  time.Time
	lastRenderHash string
}

func newStartDashboard(ui styler, out io.Writer, configPath string, pollIntervalMs int) *startDashboard {
	return &startDashboard{
		ui:             ui,
		out:            out,
		configPath:     configPath,
		pollIntervalMs: pollIntervalMs,
		connectionText: ui.yellow("○ Waiting for Discord"),
	}
}

func (d *startDashboard) setLog(message string) {
	d.mu.Lock()
	switch {
	case strings.HasPrefix(message, "Connected to Discord IPC"):
		d.connectionText = d.ui.green("● Connected to Discord")
	case strings.HasPrefix(message, "Waiting for Discord"):
		d.connectionText = d.ui.yellow("○ Waiting for Discord")
	default:
		d.connectionText = d.ui.dim(message)
	}
	d.renderLocked()
	d.mu.Unlock()
}

func (d *startDashboard) setActivity(activity *discord.Activity) {
	d.mu.Lock()
	d.hasActivity = true
	d.lastActivity = activity
	d.lastUpdatedAt = time.Now()
	d.renderLocked()
	d.mu.Unlock()
}

func (d *startDashboard) render() {
	d.mu.Lock()
	d.renderLocked()
	d.mu.Unlock()
}

func (d *startDashboard) renderLocked() {
	var cardLines []string
	switch {
	case !d.hasActivity:
		cardLines = []string{d.ui.dim("Syncing T3 Code state...")}
	case d.lastActivity == nil:
		cardLines = []string{d.ui.dim("No active presence (idle or T3 Code closed)")}
	default:
		cardLines = append(cardLines, d.ui.bold("T3 Code"))
		if d.lastActivity.Details != "" {
			cardLines = append(cardLines, d.lastActivity.Details)
		}
		if d.lastActivity.State != "" {
			cardLines = append(cardLines, d.ui.dim(d.lastActivity.State))
		}
		if len(d.lastActivity.Buttons) > 0 {
			btns := make([]string, 0, len(d.lastActivity.Buttons))
			for _, b := range d.lastActivity.Buttons {
				btns = append(btns, d.ui.cyan("[ "+b.Label+" ]"))
			}
			cardLines = append(cardLines, "", strings.Join(btns, "  "))
		}
	}

	updatedLabel := "pending"
	if !d.lastUpdatedAt.IsZero() {
		updatedLabel = d.lastUpdatedAt.Format("15:04:05")
	}

	lines := make([]string, 0, 14)
	lines = append(lines, "")
	for _, b := range bannerLines {
		lines = append(lines, d.ui.bold(b))
	}
	lines = append(lines,
		"",
		d.ui.renderBox("Live Presence", cardLines),
		"",
		d.ui.formatRow("Discord", d.connectionText, 12),
		d.ui.formatRow("Config", d.ui.dim(d.configPath), 12),
		d.ui.formatRow(
			"Sync",
			d.ui.dim(fmt.Sprintf("every %ds + WAL watch (last: %s)", max(d.pollIntervalMs/1_000, 1), updatedLabel)),
			12,
		),
		d.ui.formatRow("GitHub", d.ui.link("github.com/jakubwarkusz/t3cord", RepoURL), 12),
		"",
		"  "+d.ui.dim("Press Ctrl+C to stop"),
		"",
	)

	frame := strings.Join(lines, "\n")
	if frame == d.lastRenderHash {
		return
	}
	d.lastRenderHash = frame

	if _, err := io.WriteString(d.out, "\x1b[2J\x1b[H"+frame); err != nil {
		return
	}
}
