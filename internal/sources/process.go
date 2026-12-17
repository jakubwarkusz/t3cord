package sources

import (
	"context"
	"os/exec"
	"regexp"
	"runtime"
	"time"
)

var t3ProcessRe = regexp.MustCompile(`(?i)t3\s*code|t3code`)

// IsT3CodeRunning reports whether a T3 Code process is currently running locally.
// On lookup errors it returns true so presence is not cleared spuriously.
func IsT3CodeRunning(ctx context.Context) bool {
	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(cmdCtx, "tasklist", "/FO", "CSV", "/NH")
	} else {
		cmd = exec.CommandContext(cmdCtx, "ps", "-ax", "-o", "comm=")
	}

	out, err := cmd.Output()
	if err != nil {
		return true
	}
	return t3ProcessRe.Match(out)
}
