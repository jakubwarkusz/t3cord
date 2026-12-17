package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/jakubwarkusz/t3cord/internal/config"
	"github.com/jakubwarkusz/t3cord/internal/presence"
	"github.com/jakubwarkusz/t3cord/internal/sources"
)

type previewMode int

const (
	previewLive previewMode = iota
	previewRunning
	previewWaiting
	previewIdle
)

func (p previewMode) label() string {
	switch p {
	case previewLive:
		return "live"
	case previewRunning:
		return "running"
	case previewWaiting:
		return "waiting"
	case previewIdle:
		return "idle"
	}
	return "live"
}

func (p previewMode) next() previewMode {
	return (p + 1) % 4
}

// PreviewData holds a snapshot of local T3 Code state and usage for live card rendering.
type PreviewData struct {
	State          *sources.StateSnapshot
	Usage          sources.UsageSnapshot
	RepositoryURL  string
	SessionStartMs int64
	NowMs          int64
}

// LoadPreviewData reads current local T3 Code state and usage, falling back to a sample snapshot.
func LoadPreviewData(ctx context.Context, cfg config.Config) PreviewData {
	nowMs := time.Now().UnixMilli()
	sessionStartMs := nowMs - int64(12*time.Minute/time.Millisecond)

	state, err := sources.ReadState(ctx, cfg.T3UserDataDir)
	if err != nil || state == nil {
		state = sampleState(nowMs)
	}

	var usageReader sources.UsageReader
	usage := usageReader.Read(ctx, cfg.T3UserDataDir, sessionStartMs, nowMs)

	repoURL := ""
	if state.ActiveProject != nil {
		var resolver sources.GitRemoteResolver
		repoURL = resolver.Resolve(ctx, state.ActiveProject.WorkspaceRoot)
	}

	return PreviewData{
		State:          state,
		Usage:          usage,
		RepositoryURL:  repoURL,
		SessionStartMs: sessionStartMs,
		NowMs:          nowMs,
	}
}

func sampleState(nowMs int64) *sources.StateSnapshot {
	return &sources.StateSnapshot{
		ActiveProject: &sources.ProjectInfo{
			ID:            "sample",
			Title:         "t3cord",
			WorkspaceRoot: "/workspace/t3cord",
		},
		ActiveThread: &sources.ThreadInfo{
			ID:        "sample-thread",
			ProjectID: "sample",
			Title:     "Add TUI config editor",
			Provider:  "claudeAgent",
			Model:     "claude-opus-5-5",
			Branch:    "main",
		},
		Activity:       sources.ActivityRunning,
		RunningAgents:  1,
		LastActivityMs: nowMs,
	}
}

func stateForMode(base *sources.StateSnapshot, mode previewMode, nowMs int64) *sources.StateSnapshot {
	if base == nil {
		base = sampleState(nowMs)
	}
	cp := *base
	cp.LastActivityMs = nowMs

	switch mode {
	case previewLive:
		return &cp
	case previewRunning:
		cp.Activity = sources.ActivityRunning
		if cp.RunningAgents == 0 {
			cp.RunningAgents = 1
		}
		cp.WaitingRequests = 0
	case previewWaiting:
		cp.Activity = sources.ActivityWaiting
		cp.WaitingRequests = 1
	case previewIdle:
		cp.Activity = sources.ActivityIdle
		cp.RunningAgents = 0
		cp.WaitingRequests = 0
	}
	return &cp
}

func renderPreviewPanel(cfg config.Config, data PreviewData, mode previewMode, width int, th theme) string {
	nowMs := data.NowMs
	if nowMs == 0 {
		nowMs = time.Now().UnixMilli()
	}

	st := stateForMode(data.State, mode, nowMs)
	activity := presence.BuildActivity(presence.BuildInput{
		State:          st,
		Usage:          data.Usage,
		Config:         cfg,
		SessionStartMs: data.SessionStartMs,
		RepositoryURL:  data.RepositoryURL,
		NowMs:          nowMs,
	})

	header := th.accent.Render("Live Preview") + " " + th.muted.Render("("+mode.label()+", press p)")

	var bodyLines []string
	if activity == nil {
		bodyLines = append(bodyLines, th.muted.Render("No active presence (cleared or idle timeout)."))
	} else {
		dot := th.muted.Render("○ idle")
		switch st.Activity {
		case sources.ActivityRunning:
			dot = th.statusOK.Render("● running")
		case sources.ActivityWaiting:
			dot = th.statusWarn.Render("● waiting")
		case sources.ActivityIdle:
			dot = th.muted.Render("○ idle")
		}

		title := "T3 Code"
		if activity.Assets != nil && activity.Assets.LargeText != "" {
			title = activity.Assets.LargeText
		}
		bodyLines = append(bodyLines, th.cardTitle.Render(title)+"  "+dot)
		if activity.Details != "" {
			bodyLines = append(bodyLines, th.cardDetails.Render(activity.Details))
		}
		if activity.State != "" {
			bodyLines = append(bodyLines, th.cardState.Render(activity.State))
		}
		if activity.Timestamps != nil && activity.Timestamps.Start > 0 {
			elapsed := time.Duration(max(int64(0), nowMs-activity.Timestamps.Start)) * time.Millisecond
			bodyLines = append(bodyLines, th.statusOK.Render(fmt.Sprintf("▸ %s elapsed", formatElapsed(elapsed))))
		}

		var meta []string
		if activity.Assets != nil {
			if activity.Assets.LargeImage != "" {
				meta = append(meta, "icon: "+activity.Assets.LargeImage)
			}
			if activity.Assets.SmallImage != "" {
				badge := activity.Assets.SmallImage
				if activity.Assets.SmallText != "" {
					badge += " (" + activity.Assets.SmallText + ")"
				}
				meta = append(meta, "badge: "+badge)
			}
		}
		if len(meta) > 0 {
			bodyLines = append(bodyLines, "", th.cardMeta.Render(strings.Join(meta, " · ")))
		}

		if len(activity.Buttons) > 0 {
			btns := make([]string, 0, len(activity.Buttons))
			for _, b := range activity.Buttons {
				btns = append(btns, th.cardButton.Render(b.Label))
			}
			bodyLines = append(bodyLines, "", lipgloss.JoinHorizontal(lipgloss.Left, btns...))
		}
	}

	innerWidth := max(26, width-6)
	card := th.cardBox.Width(innerWidth).Render(strings.Join(bodyLines, "\n"))

	privacyStatus := th.statusOK.Render("visible")
	if presence.IsProjectHidden(st.ActiveProject, cfg.Privacy) {
		privacyStatus = th.statusWarn.Render("masked -> " + cfg.Privacy.PrivateProjectLabel)
	}

	projectTitle := "No project"
	if st.ActiveProject != nil && st.ActiveProject.Title != "" {
		projectTitle = st.ActiveProject.Title
	}
	metaSummary := strings.Join([]string{
		th.muted.Render("Project: ") + th.rowValue.Render(projectTitle) + " " + th.muted.Render("(") + privacyStatus + th.muted.Render(")"),
		th.muted.Render("Today:   ") + th.rowValue.Render(fmt.Sprintf("%s tok ($%.2f)", presence.FormatCompactNumber(data.Usage.TodayTokens.Total), data.Usage.TodayCostUSD)),
	}, "\n")

	content := lipgloss.JoinVertical(lipgloss.Left, header, "", card, "", metaSummary)
	return th.panel.Width(width).Render(content)
}

func formatElapsed(d time.Duration) string {
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}
