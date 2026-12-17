package sources

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	githubSSHRe   = regexp.MustCompile(`(?i)^git@github\.com:([^/]+)/([^/\s]+?)(?:\.git)?$`)
	githubHTTPSRe = regexp.MustCompile(`(?i)^https?://github\.com/([^/]+)/([^/\s]+?)(?:\.git)?/?$`)
)

// NormalizeGitHubRemoteURL converts a GitHub SSH or HTTPS remote URL into a canonical HTTPS link.
func NormalizeGitHubRemoteURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if m := githubSSHRe.FindStringSubmatch(trimmed); len(m) == 3 {
		return "https://github.com/" + m[1] + "/" + m[2]
	}
	if m := githubHTTPSRe.FindStringSubmatch(trimmed); len(m) == 3 {
		return "https://github.com/" + m[1] + "/" + m[2]
	}
	return ""
}

// GitRemoteResolver resolves and caches normalized GitHub repository URLs per workspace root.
type GitRemoteResolver struct {
	mu    sync.Mutex
	cache map[string]string
}

// Resolve returns the normalized GitHub repository URL for workspaceRoot, or empty if unavailable.
func (r *GitRemoteResolver) Resolve(ctx context.Context, workspaceRoot string) string {
	root := strings.TrimSpace(workspaceRoot)
	if root == "" {
		return ""
	}

	r.mu.Lock()
	if r.cache != nil {
		if cached, ok := r.cache[root]; ok {
			r.mu.Unlock()
			return cached
		}
	}
	r.mu.Unlock()

	cmdCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()

	out, err := exec.CommandContext(cmdCtx, "git", "-C", root, "remote", "get-url", "origin").Output() //nolint:gosec // workspaceRoot comes from local T3 Code SQLite projection
	resolved := ""
	if err == nil {
		resolved = NormalizeGitHubRemoteURL(string(out))
	}

	r.mu.Lock()
	if r.cache == nil {
		r.cache = make(map[string]string)
	}
	r.cache[root] = resolved
	r.mu.Unlock()

	return resolved
}
