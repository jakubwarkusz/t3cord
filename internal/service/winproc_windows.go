//go:build windows

package service

import "golang.org/x/sys/windows"

const winStillActive = 259

func filetimeToInt64(ft windows.Filetime) int64 {
	return (int64(ft.HighDateTime) << 32) | int64(ft.LowDateTime)
}

func currentWindowsProcessCreationTime() int64 {
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &creation, &exit, &kernel, &user); err != nil {
		return 0
	}
	return filetimeToInt64(creation)
}

func isWindowsDaemonRunning(id daemonIdentity) bool {
	if id.PID <= 0 || id.CreationTime <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(id.PID))
	if err != nil {
		return false
	}
	defer func() {
		if closeErr := windows.CloseHandle(h); closeErr != nil {
			return
		}
	}()

	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return false
	}
	if filetimeToInt64(creation) != id.CreationTime {
		return false
	}

	var exitCode uint32
	if err := windows.GetExitCodeProcess(h, &exitCode); err != nil {
		return false
	}
	return exitCode == winStillActive
}

func stopWindowsDaemonByIdentity(id daemonIdentity) {
	if id.PID <= 0 || id.CreationTime <= 0 {
		return
	}
	access := uint32(windows.PROCESS_QUERY_LIMITED_INFORMATION | windows.PROCESS_TERMINATE)
	h, err := windows.OpenProcess(access, false, uint32(id.PID))
	if err != nil {
		return
	}
	defer func() {
		if closeErr := windows.CloseHandle(h); closeErr != nil {
			return
		}
	}()

	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return
	}
	if filetimeToInt64(creation) != id.CreationTime {
		return
	}

	if err := windows.TerminateProcess(h, 0); err != nil {
		return
	}
}
