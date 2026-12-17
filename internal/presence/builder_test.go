package presence_test

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jakubwarkusz/t3cord/internal/config"
	"github.com/jakubwarkusz/t3cord/internal/presence"
	"github.com/jakubwarkusz/t3cord/internal/sources"
)

func TestBuildActivity(t *testing.T) {
	t.Parallel()

	nowMs := time.Date(2026, 12, 8, 19, 0, 0, 0, time.UTC).UnixMilli()
	cfg := config.Default()
	cfg.Templates.ShowRepositoryButton = true
	cfg.Templates.Buttons = []config.Button{
		{Label: "Website", URL: "https://wrksz.dev"},
		{Label: "Ignored", URL: "https://example.com"},
	}

	activity := presence.BuildActivity(presence.BuildInput{
		Config:         cfg,
		SessionStartMs: nowMs - 120_000,
		NowMs:          nowMs,
		RepositoryURL:  "https://github.com/jakubwarkusz/t3cord",
		State: &sources.StateSnapshot{
			ActiveProject: &sources.ProjectInfo{
				ID:            "p1",
				Title:         "t3cord",
				WorkspaceRoot: "/Users/jakub/projekty/t3cord",
			},
			ActiveThread: &sources.ThreadInfo{
				ID:       "t1",
				Provider: "claude",
				Model:    "claude-opus-5-5",
				Branch:   "main",
			},
			Activity:       sources.ActivityRunning,
			RunningAgents:  2,
			LastActivityMs: nowMs,
		},
		Usage: sources.UsageSnapshot{
			TodayTokens:  sources.TokenTotals{Total: 1_500_000},
			TodayCostUSD: 4.25,
		},
	})

	if activity == nil {
		t.Fatalf("BuildActivity() = nil, want activity")
	}
	if activity.Details != "Working on t3cord (main)" {
		t.Fatalf("Details = %q", activity.Details)
	}
	if activity.State != "2 agents running • claude-opus-5-5 • 1.5M tok" {
		t.Fatalf("State = %q", activity.State)
	}
	if activity.Assets == nil || activity.Assets.SmallImage != "provider-claude" {
		t.Fatalf("Assets = %+v", activity.Assets)
	}
	if len(activity.Buttons) != 2 || activity.Buttons[0].Label != "View repository" || activity.Buttons[1].Label != "Website" {
		t.Fatalf("Buttons = %+v", activity.Buttons)
	}
}

func TestBuildActivityReturnsNilWhenIdlePastTimeout(t *testing.T) {
	t.Parallel()

	nowMs := time.Date(2026, 12, 8, 19, 0, 0, 0, time.UTC).UnixMilli()
	cfg := config.Default()

	activity := presence.BuildActivity(presence.BuildInput{
		Config:         cfg,
		SessionStartMs: nowMs - 3_600_000,
		NowMs:          nowMs,
		State: &sources.StateSnapshot{
			Activity:       sources.ActivityIdle,
			LastActivityMs: nowMs - int64(cfg.IdleTimeoutMs) - 1_000,
		},
	})
	if activity != nil {
		t.Fatalf("BuildActivity(idle past timeout) = %+v, want nil", activity)
	}

	cfg.IdleTimeoutMs = 0
	noTimeout := presence.BuildActivity(presence.BuildInput{
		Config: cfg,
		NowMs:  nowMs,
		State: &sources.StateSnapshot{
			Activity:       sources.ActivityIdle,
			LastActivityMs: nowMs - int64(2*time.Hour/time.Millisecond),
		},
	})
	if noTimeout == nil {
		t.Fatalf("BuildActivity(idleTimeoutMs=0) = nil, want non-nil activity")
	}
}

func TestFormattersAndClamping(t *testing.T) {
	t.Parallel()

	if got := presence.FormatCompactNumber(950); got != "950" {
		t.Fatalf("FormatCompactNumber(950) = %q", got)
	}
	if got := presence.FormatCompactNumber(12_400); got != "12.4K" {
		t.Fatalf("FormatCompactNumber(12400) = %q", got)
	}
	if got := presence.FormatCompactNumber(2_000_000); got != "2M" {
		t.Fatalf("FormatCompactNumber(2000000) = %q", got)
	}
	if got := presence.FormatUSD(0.002); got != "<$0.01" {
		t.Fatalf("FormatUSD(0.002) = %q", got)
	}
	if got := presence.FormatUSD(1.5); got != "$1.50" {
		t.Fatalf("FormatUSD(1.5) = %q", got)
	}
	clamped := presence.ClampDiscordText(strings.Repeat("a", 200))
	if utf8.RuneCountInString(clamped) != 128 {
		t.Fatalf("len(ClampDiscordText) = %d, want 128", utf8.RuneCountInString(clamped))
	}
}
