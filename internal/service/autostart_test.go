package service_test

import (
	"strings"
	"testing"

	"github.com/jakubwarkusz/t3cord/internal/service"
)

func TestAutostartRenderers(t *testing.T) {
	t.Parallel()

	plist := service.RenderLaunchdPlist("/opt/homebrew/bin/t3cord", "/cfg/config.json", "/cfg/logs")
	if !strings.Contains(plist, "<string>dev.t3cord.agent</string>") {
		t.Fatalf("plist missing label: %s", plist)
	}
	if !strings.Contains(plist, "<string>/opt/homebrew/bin/t3cord</string>") {
		t.Fatalf("plist missing binary path: %s", plist)
	}
	if !strings.Contains(plist, "<string>/cfg/config.json</string>") {
		t.Fatalf("plist missing config path: %s", plist)
	}

	unit := service.RenderSystemdUnit("/usr/local/bin/t3cord", "/cfg/config.json")
	if !strings.Contains(unit, "ExecStart=/usr/local/bin/t3cord start --config /cfg/config.json") {
		t.Fatalf("systemd unit invalid: %s", unit)
	}

	vbs := service.RenderWindowsLauncherVBS(`C:\t3cord\t3cord.exe`, `C:\Users\test\.config\t3cord\config.json`)
	if !strings.Contains(vbs, `CreateObject("WScript.Shell")`) ||
		!strings.Contains(vbs, `start --daemon --config`) ||
		!strings.Contains(vbs, `, 0, False`) {
		t.Fatalf("vbs launcher invalid: %s", vbs)
	}
}
