package presence

import "strings"

// ProviderMeta holds the normalized display label and Discord art asset key for a T3 Code provider.
type ProviderMeta struct {
	ID       string
	Label    string
	AssetKey string
}

type providerDef struct {
	aliases []string
	meta    ProviderMeta
}

var providerDefs = []providerDef{
	{aliases: []string{"codex", "openai"}, meta: ProviderMeta{ID: "codex", Label: "Codex", AssetKey: "provider-codex"}},
	{aliases: []string{"claude", "anthropic"}, meta: ProviderMeta{ID: "claude", Label: "Claude", AssetKey: "provider-claude"}},
	{aliases: []string{"cursor"}, meta: ProviderMeta{ID: "cursor", Label: "Cursor", AssetKey: "provider-cursor"}},
	{aliases: []string{"grok", "xai"}, meta: ProviderMeta{ID: "grok", Label: "Grok", AssetKey: "provider-grok"}},
	{aliases: []string{"opencode"}, meta: ProviderMeta{ID: "opencode", Label: "OpenCode", AssetKey: "provider-opencode"}},
	{aliases: []string{"antigravity"}, meta: ProviderMeta{ID: "antigravity", Label: "Antigravity", AssetKey: "provider-antigravity"}},
	{aliases: []string{"muse"}, meta: ProviderMeta{ID: "muse", Label: "Muse Code", AssetKey: "provider-muse"}},
	{aliases: []string{"pi"}, meta: ProviderMeta{ID: "pi", Label: "Pi", AssetKey: "provider-pi"}},
	{aliases: []string{"gemini"}, meta: ProviderMeta{ID: "gemini", Label: "Gemini", AssetKey: "provider-gemini"}},
}

func matchesProviderAlias(normalized, alias string) bool {
	if alias == "pi" {
		return normalized == "pi" || normalized == "pi-agent" || strings.HasPrefix(normalized, "pi_")
	}
	return normalized == alias || strings.Contains(normalized, alias)
}

// ResolveProviderMeta maps a raw T3 Code provider name to its display label and Discord asset key.
func ResolveProviderMeta(provider string) *ProviderMeta {
	trimmed := strings.TrimSpace(provider)
	if trimmed == "" {
		return nil
	}

	normalized := strings.ToLower(trimmed)
	for _, def := range providerDefs {
		for _, alias := range def.aliases {
			if matchesProviderAlias(normalized, alias) {
				meta := def.meta
				return &meta
			}
		}
	}

	return &ProviderMeta{
		ID:       normalized,
		Label:    trimmed,
		AssetKey: "provider-agent",
	}
}
