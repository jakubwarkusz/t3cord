// Package presence formats T3 Code state and usage snapshots into Discord Rich Presence payloads.
package presence

import (
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/dlclark/regexp2"

	"github.com/jakubwarkusz/t3cord/internal/config"
	"github.com/jakubwarkusz/t3cord/internal/sources"
)

const regexMatchTimeout = 50 * time.Millisecond

func matchesPattern(value, pattern string, failClosed bool) bool {
	if strings.HasPrefix(pattern, "/") && strings.HasSuffix(pattern, "/") && len(pattern) > 2 {
		expr := pattern[1 : len(pattern)-1]
		const opts regexp2.RegexOptions = regexp2.ECMAScript | regexp2.Unicode | regexp2.IgnoreCase

		re, err := regexp2.Compile(expr, opts)
		if err != nil {
			return failClosed
		}
		re.MatchTimeout = regexMatchTimeout

		matched, matchErr := re.MatchString(value)
		if matchErr != nil {
			return failClosed
		}
		if matched {
			return true
		}

		foldedExpr := foldNonASCII(expr)
		foldedValue := foldNonASCII(value)
		if foldedExpr == expr && foldedValue == value {
			return false
		}

		reFolded, foldErr := regexp2.Compile(foldedExpr, opts)
		if foldErr != nil {
			return failClosed
		}
		reFolded.MatchTimeout = regexMatchTimeout
		foldedMatched, foldMatchErr := reFolded.MatchString(foldedValue)
		if foldMatchErr != nil {
			return failClosed
		}
		return foldedMatched
	}

	if strings.Contains(pattern, "*") {
		escaped := regexp.QuoteMeta(pattern)
		re, err := regexp.Compile("(?i)^" + strings.ReplaceAll(escaped, `\*`, ".*") + "$")
		if err != nil {
			return failClosed
		}
		return re.MatchString(value)
	}

	return strings.EqualFold(value, pattern)
}

func foldNonASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if r <= unicode.MaxASCII {
			return r
		}
		best := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f > unicode.MaxASCII && f < best {
				best = f
			}
		}
		return best
	}, s)
}

// IsScratchProject reports whether project represents T3 Code's built-in scratch workspace.
func IsScratchProject(project *sources.ProjectInfo) bool {
	if project == nil {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(project.Title), "no project") {
		return true
	}
	normalized := strings.TrimRight(strings.ReplaceAll(project.WorkspaceRoot, `\`, "/"), "/")
	return strings.HasSuffix(normalized, "/.t3/scratch")
}

// IsProjectHidden reports whether project must be masked according to privacy rules.
func IsProjectHidden(project *sources.ProjectInfo, privacy config.PrivacyConfig) bool {
	if privacy.HideAllProjects {
		return true
	}
	if project == nil || IsScratchProject(project) {
		return false
	}

	targets := [2]string{project.Title, project.WorkspaceRoot}

	if len(privacy.AllowedProjects) > 0 {
		allowed := false
		for _, pattern := range privacy.AllowedProjects {
			if matchesPattern(targets[0], pattern, false) || matchesPattern(targets[1], pattern, false) {
				allowed = true
				break
			}
		}
		if !allowed {
			return true
		}
	}

	for _, pattern := range privacy.HiddenProjects {
		if matchesPattern(targets[0], pattern, true) || matchesPattern(targets[1], pattern, true) {
			return true
		}
	}
	return false
}

// SanitizeProjectName returns the display name for a project, handling hidden and scratch workspaces.
func SanitizeProjectName(project *sources.ProjectInfo, privacy config.PrivacyConfig) string {
	if IsProjectHidden(project, privacy) {
		return privacy.PrivateProjectLabel
	}
	if IsScratchProject(project) {
		return privacy.ScratchProjectLabel
	}
	return project.Title
}

// SanitizeThreadTitle returns the thread title when permitted by privacy rules, or empty otherwise.
func SanitizeThreadTitle(title string, project *sources.ProjectInfo, privacy config.PrivacyConfig) string {
	if privacy.HideThreadTitle || title == "" || IsProjectHidden(project, privacy) {
		return ""
	}
	return title
}
