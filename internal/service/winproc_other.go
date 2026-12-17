//go:build !windows

package service

func currentWindowsProcessCreationTime() int64 {
	return 0
}

func isWindowsDaemonRunning(_ daemonIdentity) bool {
	return false
}

func stopWindowsDaemonByIdentity(_ daemonIdentity) {}
