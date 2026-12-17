package presence_test

import (
	"testing"

	"github.com/jakubwarkusz/t3cord/internal/presence"
)

func TestResolveProviderMeta(t *testing.T) {
	t.Parallel()

	cases := []struct {
		raw      string
		wantID   string
		wantKey  string
		wantName string
	}{
		{"codex", "codex", "provider-codex", "Codex"},
		{"claudeAgent", "claude", "provider-claude", "Claude"},
		{"cursor", "cursor", "provider-cursor", "Cursor"},
		{"grok", "grok", "provider-grok", "Grok"},
		{"opencode", "opencode", "provider-opencode", "OpenCode"},
		{"antigravity", "antigravity", "provider-antigravity", "Antigravity"},
		{"muse-code", "muse", "provider-muse", "Muse Code"},
		{"pi", "pi", "provider-pi", "Pi"},
		{"copilot", "copilot", "provider-agent", "copilot"},
	}

	for _, tc := range cases {
		got := presence.ResolveProviderMeta(tc.raw)
		if got == nil {
			t.Fatalf("ResolveProviderMeta(%q) = nil", tc.raw)
		}
		if got.ID != tc.wantID || got.AssetKey != tc.wantKey || got.Label != tc.wantName {
			t.Errorf("ResolveProviderMeta(%q) = %+v, want (%s, %s, %s)", tc.raw, got, tc.wantID, tc.wantKey, tc.wantName)
		}
	}
}
