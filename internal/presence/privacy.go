// Package presence formats T3 Code state and usage snapshots into Discord Rich Presence payloads.
package presence

import (
	"regexp"
	"strings"
	"time"

	"github.com/dlclark/regexp2"

	"github.com/jakubwarkusz/t3cord/internal/config"
	"github.com/jakubwarkusz/t3cord/internal/sources"
)

const regexMatchTimeout = 50 * time.Millisecond

func matchesPattern(value, pattern string, failClosed bool) bool {
	if strings.HasPrefix(pattern, "/") && strings.HasSuffix(pattern, "/") && len(pattern) > 2 {
		re, err := regexp2.Compile(pattern[1:len(pattern)-1], regexp2.ECMAScript|regexp2.IgnoreCase)
		if err != nil {
			return failClosed
		}
		re.MatchTimeout = regexMatchTimeout
		matched, matchErr := re.MatchString(value)
		if matchErr != nil {
			return failClosed
		}
		return matched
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
