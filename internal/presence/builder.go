package presence

import (
	"fmt"
	"strconv"
	"time"

	"github.com/jakubwarkusz/t3cord/internal/config"
	"github.com/jakubwarkusz/t3cord/internal/discord"
	"github.com/jakubwarkusz/t3cord/internal/sources"
)

// BuildInput holds all inputs needed to compute a Discord Rich Presence activity.
type BuildInput struct {
	State          *sources.StateSnapshot
	Usage          sources.UsageSnapshot
	Config         config.Config
	SessionStartMs int64
	RepositoryURL  string
	NowMs          int64
}

// BuildActivity computes a Discord Activity payload, or returns nil when idle past IdleTimeoutMs.
func BuildActivity(in BuildInput) *discord.Activity {
	if in.State == nil {
		return nil
	}

	nowMs := in.NowMs
	if nowMs == 0 {
		nowMs = time.Now().UnixMilli()
	}

	state := in.State
	cfg := in.Config

	if cfg.IdleTimeoutMs > 0 &&
		state.Activity == sources.ActivityIdle &&
		state.LastActivityMs > 0 &&
		nowMs-state.LastActivityMs > int64(cfg.IdleTimeoutMs) {
		return nil
	}

	hiddenProject := IsProjectHidden(state.ActiveProject, cfg.Privacy)
	project := SanitizeProjectName(state.ActiveProject, cfg.Privacy)

	var rawThreadTitle, rawBranch, rawProvider, rawModel string
	if state.ActiveThread != nil {
		rawThreadTitle = state.ActiveThread.Title
		rawBranch = state.ActiveThread.Branch
		rawProvider = state.ActiveThread.Provider
		rawModel = state.ActiveThread.Model
	}

	thread := SanitizeThreadTitle(rawThreadTitle, state.ActiveProject, cfg.Privacy)
	branch := rawBranch
	if hiddenProject {
		branch = ""
	}
	branchSuffix := ""
	if branch != "" {
		branchSuffix = " (" + branch + ")"
	}

	providerMeta := ResolveProviderMeta(rawProvider)
	providerLabel := ""
	if providerMeta != nil {
		providerLabel = providerMeta.Label
	}

	model := formatModelName(rawModel, providerLabel)
	agentSummary := formatAgentSummary(state.RunningAgents)

	tokensToday := FormatCompactNumber(in.Usage.TodayTokens.Total)
	tokensSession := FormatCompactNumber(in.Usage.SessionTokens.Total)
	costToday := FormatUSD(in.Usage.TodayCostUSD)
	costSession := FormatUSD(in.Usage.SessionCostUSD)

	tokensSuffix := ""
	if in.Usage.TodayTokens.Total > 0 {
		tokensSuffix = " • " + tokensToday + " tok"
	}
	costSuffix := ""
	if in.Usage.TodayCostUSD > 0 {
		costSuffix = " • " + costToday
	}

	vars := map[string]string{
		"project":          project,
		"thread":           thread,
		"branch":           branch,
		"branch_suffix":    branchSuffix,
		"provider":         providerLabel,
		"model":            model,
		"status":           string(state.Activity),
		"agent_summary":    agentSummary,
		"running_agents":   strconv.Itoa(state.RunningAgents),
		"waiting_requests": strconv.Itoa(state.WaitingRequests),
		"active_subagents": strconv.Itoa(state.ActiveSubagents),
		"tokens_today":     tokensToday,
		"tokens_session":   tokensSession,
		"tokens_suffix":    tokensSuffix,
		"cost_today":       costToday,
		"cost_session":     costSession,
		"cost_suffix":      costSuffix,
	}

	var detailsTmpl, stateTmpl string
	switch state.Activity {
	case sources.ActivityRunning:
		detailsTmpl = cfg.Templates.DetailsRunning
		stateTmpl = cfg.Templates.StateRunning
	case sources.ActivityWaiting:
		detailsTmpl = cfg.Templates.DetailsWaiting
		stateTmpl = cfg.Templates.StateWaiting
	case sources.ActivityIdle:
		detailsTmpl = cfg.Templates.DetailsIdle
		stateTmpl = cfg.Templates.StateIdle
	}

	activity := &discord.Activity{
		Details: RenderTemplate(detailsTmpl, vars),
		State:   RenderTemplate(stateTmpl, vars),
	}

	if cfg.Templates.ShowElapsedTime && in.SessionStartMs > 0 {
		activity.Timestamps = &discord.ActivityTimestamps{
			Start: in.SessionStartMs / 1_000,
		}
	}

	var assets discord.ActivityAssets
	hasAssets := false
	if cfg.Templates.LargeImageKey != "" {
		assets.LargeImage = cfg.Templates.LargeImageKey
		hasAssets = true
	}
	if cfg.Templates.LargeImageText != "" {
		assets.LargeText = cfg.Templates.LargeImageText
		hasAssets = true
	}
	if cfg.Templates.ShowProviderBadge && providerMeta != nil {
		assets.SmallImage = providerMeta.AssetKey
		assets.SmallText = providerMeta.Label
		hasAssets = true
	}
	if hasAssets {
		activity.Assets = &assets
	}

	var buttons []discord.ActivityButton
	if cfg.Templates.ShowRepositoryButton &&
		!hiddenProject &&
		!IsScratchProject(state.ActiveProject) &&
		in.RepositoryURL != "" {
		buttons = append(buttons, discord.ActivityButton{
			Label: "View repository",
			URL:   in.RepositoryURL,
		})
	}
	for _, btn := range cfg.Templates.Buttons {
		if len(buttons) >= 2 {
			break
		}
		if hasButtonURL(buttons, btn.URL) {
			continue
		}
		buttons = append(buttons, discord.ActivityButton{
			Label: btn.Label,
			URL:   btn.URL,
		})
	}
	if len(buttons) > 0 {
		activity.Buttons = buttons
	}

	return activity
}

func formatModelName(model, providerLabel string) string {
	if model != "" {
		return model
	}
	if providerLabel != "" {
		return providerLabel
	}
	return "Agent"
}

func formatAgentSummary(running int) string {
	if running > 1 {
		return fmt.Sprintf("%d agents running", running)
	}
	if running == 1 {
		return "Agent running"
	}
	return "Idle"
}

func hasButtonURL(buttons []discord.ActivityButton, url string) bool {
	for _, b := range buttons {
		if b.URL == url {
			return true
		}
	}
	return false
}
