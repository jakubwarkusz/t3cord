// Package sources reads local T3 Code state, token usage, git remotes, and process status.
package sources

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // Pure-Go SQLite driver registered as "sqlite".
)

// AgentActivity represents the aggregate execution state of T3 Code agents.
type AgentActivity string

const (
	// ActivityRunning indicates at least one agent run is active.
	ActivityRunning AgentActivity = "running"
	// ActivityWaiting indicates at least one runtime approval or input request is pending.
	ActivityWaiting AgentActivity = "waiting"
	// ActivityIdle indicates no active runs or pending requests.
	ActivityIdle AgentActivity = "idle"
)

// ProjectInfo describes a local workspace project registered in T3 Code.
type ProjectInfo struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	WorkspaceRoot string `json:"workspaceRoot"`
}

// ThreadInfo describes the active or most recently visited T3 Code thread.
type ThreadInfo struct {
	ID              string `json:"id"`
	ProjectID       string `json:"projectId"`
	Title           string `json:"title"`
	Provider        string `json:"provider"`
	Model           string `json:"model"`
	Branch          string `json:"branch"`
	InteractionMode string `json:"interactionMode"`
	UpdatedAtMs     int64  `json:"updatedAt"`
	LastVisitedAtMs int64  `json:"lastVisitedAt"`
}

// StateSnapshot is a point-in-time snapshot read from T3 Code's SQLite projection tables.
type StateSnapshot struct {
	ActiveProject   *ProjectInfo  `json:"activeProject"`
	ActiveThread    *ThreadInfo   `json:"activeThread"`
	Activity        AgentActivity `json:"activity"`
	RunningAgents   int           `json:"runningAgents"`
	WaitingRequests int           `json:"waitingRequests"`
	ActiveSubagents int           `json:"activeSubagents"`
	LastActivityMs  int64         `json:"lastActivityAt"`
}

type runRow struct {
	threadID    string
	provider    string
	status      string
	requestedAt string
	payloadJSON string
}

type threadRow struct {
	threadID        string
	projectID       string
	title           string
	defaultProvider string
	interactionMode string
	updatedAt       string
	payloadJSON     string
}

type modelSelectionPayload struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type threadPayload struct {
	Branch         string                `json:"branch"`
	LastVisitedAt  any                   `json:"lastVisitedAt"`
	ModelSelection modelSelectionPayload `json:"modelSelection"`
	Lineage        struct {
		RelationshipToParent string `json:"relationshipToParent"`
	} `json:"lineage"`
}

type runPayload struct {
	ModelSelection modelSelectionPayload `json:"modelSelection"`
}

// DatabasePath returns the expected path to T3 Code's SQLite state database.
func DatabasePath(userDataDir string) string {
	return filepath.Join(userDataDir, "statev2.sqlite")
}

// OpenReadOnly opens statev2.sqlite in read-only mode with a busy timeout.
func OpenReadOnly(userDataDir string) (*sql.DB, error) {
	dbPath := DatabasePath(userDataDir)
	if _, err := os.Stat(dbPath); err != nil {
		return nil, fmt.Errorf("stat database %q: %w", dbPath, err)
	}

	dsn := fmt.Sprintf("file:%s?mode=ro&_pragma=busy_timeout(2000)&_pragma=cache_size(-512)", url.PathEscape(filepath.ToSlash(dbPath)))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", dbPath, err)
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// ReadState opens statev2.sqlite in read-only mode, reads a snapshot, and closes the handle.
// It returns (nil, nil) when the database file does not exist.
func ReadState(ctx context.Context, userDataDir string) (*StateSnapshot, error) {
	dbPath := DatabasePath(userDataDir)
	if _, err := os.Stat(dbPath); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	db, err := OpenReadOnly(userDataDir)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			return
		}
	}()

	return ReadStateFromDB(ctx, db)
}

// ReadStateFromDB reads the current T3 Code activity snapshot from an open SQLite database.
func ReadStateFromDB(ctx context.Context, db *sql.DB) (*StateSnapshot, error) {
	activeRuns, err := queryActiveRuns(ctx, db)
	if err != nil {
		return nil, err
	}

	waitingRequests, err := queryCount(ctx, db, `
		SELECT COUNT(*) FROM orchestration_v2_projection_runtime_requests WHERE status = 'pending'
	`)
	if err != nil {
		return nil, err
	}

	activeSubagents, err := queryCount(ctx, db, `
		SELECT COUNT(*) FROM orchestration_v2_projection_subagents WHERE status IN ('starting', 'running', 'waiting')
	`)
	if err != nil {
		activeSubagents = 0
	}

	recentThreads, err := queryRecentThreads(ctx, db)
	if err != nil {
		return nil, err
	}

	chosenThread := selectActiveThread(recentThreads, activeRuns)

	var activeThread *ThreadInfo
	var activeProject *ProjectInfo

	if chosenThread != nil {
		var tp threadPayload
		if err := json.Unmarshal([]byte(chosenThread.payloadJSON), &tp); err != nil {
			tp = threadPayload{}
		}

		var rp runPayload
		var matchingRun *runRow
		for i := range activeRuns {
			if activeRuns[i].threadID == chosenThread.threadID {
				matchingRun = &activeRuns[i]
				if err := json.Unmarshal([]byte(matchingRun.payloadJSON), &rp); err != nil {
					rp = runPayload{}
				}
				break
			}
		}

		provider := firstNonEmpty(
			rp.ModelSelection.Provider,
			runProvider(matchingRun),
			tp.ModelSelection.Provider,
			chosenThread.defaultProvider,
		)
		model := firstNonEmpty(rp.ModelSelection.Model, tp.ModelSelection.Model)
		updatedAtMs := parseTimestampMs(chosenThread.updatedAt)
		if updatedAtMs == 0 {
			updatedAtMs = time.Now().UnixMilli()
		}

		activeThread = &ThreadInfo{
			ID:              chosenThread.threadID,
			ProjectID:       chosenThread.projectID,
			Title:           chosenThread.title,
			Provider:        provider,
			Model:           model,
			Branch:          strings.TrimSpace(tp.Branch),
			InteractionMode: chosenThread.interactionMode,
			UpdatedAtMs:     updatedAtMs,
			LastVisitedAtMs: parseTimestampMs(tp.LastVisitedAt),
		}

		proj, projErr := queryProject(ctx, db, chosenThread.projectID)
		if projErr == nil {
			activeProject = proj
		}
	}

	activity := ActivityIdle
	if waitingRequests > 0 {
		activity = ActivityWaiting
	} else if len(activeRuns) > 0 {
		activity = ActivityRunning
	}

	var lastActivityMs int64
	if len(activeRuns) > 0 {
		lastActivityMs = parseTimestampMs(activeRuns[0].requestedAt)
	}
	if lastActivityMs == 0 && activeThread != nil {
		if activeThread.LastVisitedAtMs > 0 {
			lastActivityMs = activeThread.LastVisitedAtMs
		} else {
			lastActivityMs = activeThread.UpdatedAtMs
		}
	}

	return &StateSnapshot{
		ActiveProject:   activeProject,
		ActiveThread:    activeThread,
		Activity:        activity,
		RunningAgents:   len(activeRuns),
		WaitingRequests: waitingRequests,
		ActiveSubagents: activeSubagents,
		LastActivityMs:  lastActivityMs,
	}, nil
}

func queryActiveRuns(ctx context.Context, db *sql.DB) ([]runRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT thread_id, provider, status, requested_at, payload_json
		FROM orchestration_v2_projection_runs
		WHERE status IN ('queued', 'preparing', 'starting', 'running', 'waiting')
		ORDER BY requested_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("query active runs: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			return
		}
	}()

	var runs []runRow
	for rows.Next() {
		var r runRow
		if err := rows.Scan(&r.threadID, &r.provider, &r.status, &r.requestedAt, &r.payloadJSON); err != nil {
			return nil, fmt.Errorf("scan active run: %w", err)
		}
		runs = append(runs, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active runs: %w", err)
	}
	return runs, nil
}

func queryRecentThreads(ctx context.Context, db *sql.DB) ([]threadRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT thread_id, project_id, title, default_provider, interaction_mode, updated_at, payload_json
		FROM orchestration_v2_projection_threads
		WHERE deleted_at IS NULL AND archived_at IS NULL
		ORDER BY updated_at DESC
		LIMIT 25
	`)
	if err != nil {
		return nil, fmt.Errorf("query recent threads: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			return
		}
	}()

	var threads []threadRow
	for rows.Next() {
		var t threadRow
		if err := rows.Scan(
			&t.threadID,
			&t.projectID,
			&t.title,
			&t.defaultProvider,
			&t.interactionMode,
			&t.updatedAt,
			&t.payloadJSON,
		); err != nil {
			return nil, fmt.Errorf("scan thread: %w", err)
		}
		threads = append(threads, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate threads: %w", err)
	}
	return threads, nil
}

func queryProject(ctx context.Context, db *sql.DB, projectID string) (*ProjectInfo, error) {
	var p ProjectInfo
	err := db.QueryRowContext(ctx, `
		SELECT project_id, title, workspace_root
		FROM projection_projects
		WHERE project_id = ? AND deleted_at IS NULL
		LIMIT 1
	`, projectID).Scan(&p.ID, &p.Title, &p.WorkspaceRoot)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func queryCount(ctx context.Context, db *sql.DB, query string) (int, error) {
	var count int
	if err := db.QueryRowContext(ctx, query).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func selectActiveThread(recent []threadRow, activeRuns []runRow) *threadRow {
	if len(recent) == 0 {
		return nil
	}

	topLevel := make([]threadRow, 0, len(recent))
	for _, row := range recent {
		var tp threadPayload
		if err := json.Unmarshal([]byte(row.payloadJSON), &tp); err == nil &&
			tp.Lineage.RelationshipToParent == "subagent" {
			continue
		}
		topLevel = append(topLevel, row)
	}

	candidates := topLevel
	if len(candidates) == 0 {
		candidates = recent
	}

	if len(activeRuns) > 0 {
		targetID := activeRuns[0].threadID
		for i := range candidates {
			if candidates[i].threadID == targetID {
				return &candidates[i]
			}
		}
	}

	sorted := make([]threadRow, len(candidates))
	copy(sorted, candidates)
	sort.SliceStable(sorted, func(i, j int) bool {
		return threadVisitScore(sorted[i]) > threadVisitScore(sorted[j])
	})
	return &sorted[0]
}

func threadVisitScore(row threadRow) int64 {
	var tp threadPayload
	if err := json.Unmarshal([]byte(row.payloadJSON), &tp); err == nil {
		if visited := parseTimestampMs(tp.LastVisitedAt); visited > 0 {
			return visited
		}
	}
	return parseTimestampMs(row.updatedAt)
}

func parseTimestampMs(value any) int64 {
	switch v := value.(type) {
	case float64:
		if v > 0 {
			return int64(v)
		}
	case int64:
		if v > 0 {
			return v
		}
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0
		}
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
			if parsed, err := time.Parse(layout, trimmed); err == nil {
				return parsed.UnixMilli()
			}
		}
	}
	return 0
}

func runProvider(r *runRow) string {
	if r == nil {
		return ""
	}
	return r.provider
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
