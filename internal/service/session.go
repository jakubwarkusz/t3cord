// Package service implements the background presence runner, session timer tracking, and OS autostart.
package service

import "time"

// SessionTracker tracks active presence session start time, resetting on idle, stop, or OS sleep gaps.
type SessionTracker struct {
	sleepGapThresholdMs int64
	sessionStartMs      int64
	lastTickMs          int64
	active              bool
}

// NewSessionTracker creates a SessionTracker calibrated to pollIntervalMs.
func NewSessionTracker(pollIntervalMs int, initialNowMs int64) *SessionTracker {
	if initialNowMs == 0 {
		initialNowMs = time.Now().UnixMilli()
	}
	threshold := max(int64(pollIntervalMs)*4, 60_000)
	return &SessionTracker{
		sleepGapThresholdMs: threshold,
		sessionStartMs:      initialNowMs,
		lastTickMs:          initialNowMs,
	}
}

// IsActive reports whether a presence session is currently active.
func (s *SessionTracker) IsActive() bool {
	return s.active
}

// SetPollInterval recalibrates the sleep-gap threshold without resetting the active session.
func (s *SessionTracker) SetPollInterval(pollIntervalMs int) {
	s.sleepGapThresholdMs = max(int64(pollIntervalMs)*4, 60_000)
}

// Tick records a sync tick and returns true when the wall-clock jump exceeds the sleep threshold.
func (s *SessionTracker) Tick(nowMs int64) bool {
	gapMs := nowMs - s.lastTickMs
	s.lastTickMs = nowMs

	if gapMs > s.sleepGapThresholdMs {
		s.active = false
		s.sessionStartMs = nowMs
		return true
	}
	return false
}

// SessionStartMs returns the effective session start timestamp for the current tick without mutating state.
func (s *SessionTracker) SessionStartMs(nowMs int64) int64 {
	if s.active {
		return s.sessionStartMs
	}
	return nowMs
}

// SetActive commits whether presence is active on the current tick, starting a fresh timer on resume.
func (s *SessionTracker) SetActive(active bool, nowMs int64) {
	if !active {
		s.active = false
		return
	}
	if !s.active {
		s.sessionStartMs = nowMs
		s.active = true
	}
}
