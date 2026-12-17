package presence

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	discordMaxTextRunes = 128
	discordMinTextRunes = 2
)

var (
	placeholderRe   = regexp.MustCompile(`(?i)\{([a-z0-9_]+)\}`)
	multiSpaceRe    = regexp.MustCompile(`\s{2,}`)
	trailingBullet  = regexp.MustCompile(`\s*•\s*$`)
	leadingBulletRe = regexp.MustCompile(`^\s*•\s*`)
)

// FormatCompactNumber formats large token counts into compact strings such as 12.4K or 1.5M.
func FormatCompactNumber(count int64) string {
	if count <= 0 {
		return "0"
	}
	switch {
	case count >= 1_000_000_000:
		return formatScaled(float64(count)/1_000_000_000, "B")
	case count >= 1_000_000:
		return formatScaled(float64(count)/1_000_000, "M")
	case count >= 1_000:
		return formatScaled(float64(count)/1_000, "K")
	default:
		return strconv.FormatInt(count, 10)
	}
}

func formatScaled(v float64, suffix string) string {
	formatted := fmt.Sprintf("%.1f", v)
	formatted = strings.TrimSuffix(formatted, ".0")
	return formatted + suffix
}

// FormatUSD formats a USD amount for display in presence lines.
func FormatUSD(amount float64) string {
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 {
		return "$0.00"
	}
	if amount < 0.01 {
		return "<$0.01"
	}
	return fmt.Sprintf("$%.2f", amount)
}

// ClampDiscordText enforces Discord's 2 to 128 character field length limits.
func ClampDiscordText(text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ""
	}
	runeCount := utf8.RuneCountInString(trimmed)
	if runeCount < discordMinTextRunes {
		return trimmed + " "
	}
	if runeCount <= discordMaxTextRunes {
		return trimmed
	}
	runes := []rune(trimmed)
	return string(runes[:discordMaxTextRunes-1]) + "…"
}

// RenderTemplate interpolates {placeholder} tokens, strips dangling bullets, and clamps length.
func RenderTemplate(tmpl string, vars map[string]string) string {
	rendered := placeholderRe.ReplaceAllStringFunc(tmpl, func(match string) string {
		key := match[1 : len(match)-1]
		return vars[key]
	})
	rendered = multiSpaceRe.ReplaceAllString(rendered, " ")
	rendered = trailingBullet.ReplaceAllString(rendered, "")
	rendered = leadingBulletRe.ReplaceAllString(rendered, "")
	return ClampDiscordText(rendered)
}
