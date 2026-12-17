package service_test

import (
	"testing"

	"github.com/jakubwarkusz/t3cord/internal/service"
)

func TestSessionTrackerNormalPolling(t *testing.T) {
	t.Parallel()

	const start int64 = 1_700_000_000_000
	tracker := service.NewSessionTracker(5_000, start)

	if tracker.Tick(start) {
		t.Fatalf("initial Tick() = true, want false")
	}
	if got := tracker.SessionStartMs(start); got != start {
		t.Fatalf("SessionStartMs(start) = %d, want %d", got, start)
	}
	tracker.SetActive(true, start)

	later := start + 5_000
	if tracker.Tick(later) {
		t.Fatalf("normal Tick() = true, want false")
	}
	if got := tracker.SessionStartMs(later); got != start {
		t.Fatalf("SessionStartMs(later) = %d, want %d", got, start)
	}
	if !tracker.IsActive() {
		t.Fatalf("IsActive() = false, want true")
	}
}

func TestSessionTrackerResetsAfterSleepGap(t *testing.T) {
	t.Parallel()

	const start int64 = 1_700_000_000_000
	tracker := service.NewSessionTracker(5_000, start)
	tracker.SetActive(true, start)

	afterSleep := start + 8*60*60*1_000
	if !tracker.Tick(afterSleep) {
		t.Fatalf("Tick(after 8h sleep) = false, want true")
	}
	if tracker.IsActive() {
		t.Fatalf("IsActive() = true after sleep, want false")
	}
	if got := tracker.SessionStartMs(afterSleep); got != afterSleep {
		t.Fatalf("SessionStartMs(afterSleep) = %d, want %d", got, afterSleep)
	}

	tracker.SetActive(true, afterSleep)
	if got := tracker.SessionStartMs(afterSleep + 5_000); got != afterSleep {
		t.Fatalf("SessionStartMs(afterSleep+5s) = %d, want %d", got, afterSleep)
	}
}

func TestSessionTrackerResetsAfterIdle(t *testing.T) {
	t.Parallel()

	const start int64 = 1_700_000_000_000
	tracker := service.NewSessionTracker(5_000, start)
	tracker.SetActive(true, start)

	tracker.Tick(start + 5_000)
	tracker.SetActive(false, start+5_000)

	resumeAt := start + 25_000
	if tracker.Tick(resumeAt) {
		t.Fatalf("Tick(resume) = true, want false")
	}
	if got := tracker.SessionStartMs(resumeAt); got != resumeAt {
		t.Fatalf("SessionStartMs(resume) = %d, want %d", got, resumeAt)
	}
	tracker.SetActive(true, resumeAt)
	if got := tracker.SessionStartMs(resumeAt + 5_000); got != resumeAt {
		t.Fatalf("SessionStartMs(resume+5s) = %d, want %d", got, resumeAt)
	}
}

func TestSessionTrackerSetPollIntervalPreservesSession(t *testing.T) {
	t.Parallel()

	const start int64 = 1_700_000_000_000
	tracker := service.NewSessionTracker(5_000, start)
	tracker.SetActive(true, start)

	// Slow polling to 65s: threshold recalibrates to 260s without resetting the active session.
	tracker.SetPollInterval(65_000)

	later := start + 65_000
	if tracker.Tick(later) {
		t.Fatalf("Tick(65s after recalibration) = true, want false")
	}
	if !tracker.IsActive() {
		t.Fatalf("IsActive() = false, want true")
	}
	if got := tracker.SessionStartMs(later); got != start {
		t.Fatalf("SessionStartMs(later) = %d, want %d", got, start)
	}
}
