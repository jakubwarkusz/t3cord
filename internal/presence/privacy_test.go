package presence_test

import (
	"testing"

	"github.com/jakubwarkusz/t3cord/internal/config"
	"github.com/jakubwarkusz/t3cord/internal/presence"
	"github.com/jakubwarkusz/t3cord/internal/sources"
)

func TestPrivacyRules(t *testing.T) {
	t.Parallel()

	proj := &sources.ProjectInfo{
		ID:            "p1",
		Title:         "secret-client-app",
		WorkspaceRoot: "/Users/jakub/work/secret-client-app",
	}

	base := config.Default().Privacy

	globCfg := base
	globCfg.HiddenProjects = []string{"secret-*"}
	if !presence.IsProjectHidden(proj, globCfg) {
		t.Fatalf("expected glob pattern to hide project")
	}

	regexCfg := base
	regexCfg.HiddenProjects = []string{"/^secret-/"}
	regexCfg.PrivateProjectLabel = "Stealth Mode"
	if got := presence.SanitizeProjectName(proj, regexCfg); got != "Stealth Mode" {
		t.Fatalf("SanitizeProjectName(regex) = %q, want Stealth Mode", got)
	}

	allowCfg := base
	allowCfg.AllowedProjects = []string{"t3cord"}
	if !presence.IsProjectHidden(proj, allowCfg) {
		t.Fatalf("expected non-allowlisted project to be hidden")
	}

	hideAllCfg := base
	hideAllCfg.HideAllProjects = true
	if got := presence.SanitizeProjectName(proj, hideAllCfg); got != "Private Project" {
		t.Fatalf("SanitizeProjectName(hideAll) = %q, want Private Project", got)
	}

	if got := presence.SanitizeThreadTitle("Fix billing", proj, base); got != "" {
		t.Fatalf("expected thread title to be hidden by default, got %q", got)
	}

	scratch := &sources.ProjectInfo{
		ID:            "s1",
		Title:         "No project",
		WorkspaceRoot: "/Users/jakub/.t3/scratch",
	}
	if !presence.IsScratchProject(scratch) {
		t.Fatalf("expected scratch workspace to be detected")
	}
	if got := presence.SanitizeProjectName(scratch, base); got != "Scratch" {
		t.Fatalf("SanitizeProjectName(scratch) = %q, want Scratch", got)
	}
}
