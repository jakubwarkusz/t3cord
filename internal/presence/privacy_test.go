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

	lookaheadCfg := base
	lookaheadCfg.HiddenProjects = []string{"/^(?!public-).*/"}
	if !presence.IsProjectHidden(proj, lookaheadCfg) {
		t.Fatalf("expected JS negative lookahead pattern to hide non-public project")
	}
	publicProj := &sources.ProjectInfo{
		ID:            "p2",
		Title:         "public-demo",
		WorkspaceRoot: "/Users/jakub/public-demo",
	}
	if !presence.IsProjectHidden(publicProj, lookaheadCfg) {
		// WorkspaceRoot "/Users/jakub/public-demo" does not start with "public-", so lookahead hides it.
		t.Fatalf("expected lookahead pattern to match workspace root")
	}

	titleOnlyLookahead := base
	titleOnlyLookahead.HiddenProjects = []string{"/^(?!.*public-).*/"}
	if presence.IsProjectHidden(publicProj, titleOnlyLookahead) {
		t.Fatalf("expected public project to remain visible with negative lookahead")
	}

	invalidHiddenCfg := base
	invalidHiddenCfg.HiddenProjects = []string{"/[unclosed/"}
	if !presence.IsProjectHidden(proj, invalidHiddenCfg) {
		t.Fatalf("expected invalid hidden regex to fail closed")
	}

	invalidAllowCfg := base
	invalidAllowCfg.AllowedProjects = []string{"/[unclosed/"}
	if !presence.IsProjectHidden(proj, invalidAllowCfg) {
		t.Fatalf("expected invalid allowlist regex to fail closed")
	}

	greekProj := &sources.ProjectInfo{
		ID:            "p3",
		Title:         "οδός",
		WorkspaceRoot: "/Users/jakub/work/οδός",
	}
	greekCfg := base
	greekCfg.HiddenProjects = []string{"/ΟΔΌΣ/"}
	if !presence.IsProjectHidden(greekProj, greekCfg) {
		t.Fatalf("expected Greek Σ/ς case folding to hide project")
	}

	greekLookaheadCfg := base
	greekLookaheadCfg.HiddenProjects = []string{"/(?=.*ΟΔΌΣ)/"}
	if !presence.IsProjectHidden(greekProj, greekLookaheadCfg) {
		t.Fatalf("expected Greek Σ/ς case folding with lookahead to hide project")
	}

	greekEscapedCfg := base
	greekEscapedCfg.HiddenProjects = []string{`/\u03c2/`}
	if !presence.IsProjectHidden(greekProj, greekEscapedCfg) {
		t.Fatalf("expected escaped Greek final sigma regex to hide project")
	}

	nbspProj := &sources.ProjectInfo{
		ID:            "p4",
		Title:         "secret\u00a0client",
		WorkspaceRoot: "/Users/jakub/work/secret\u00a0client",
	}
	nbspCfg := base
	nbspCfg.HiddenProjects = []string{`/secret\sclient/`}
	if !presence.IsProjectHidden(nbspProj, nbspCfg) {
		t.Fatalf("expected ECMAScript whitespace class to match NBSP")
	}
}
