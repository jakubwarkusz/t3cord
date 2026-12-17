package service

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/jakubwarkusz/t3cord/internal/config"
	"github.com/jakubwarkusz/t3cord/internal/discord"
	"github.com/jakubwarkusz/t3cord/internal/presence"
	"github.com/jakubwarkusz/t3cord/internal/sources"
)

const (
	processCheckTTLMs = 20_000
	walDebounce       = 500 * time.Millisecond
)

// RunnerOptions configures a background Runner instance.
type RunnerOptions struct {
	Config           config.Config
	ConfigPath       string
	ClientIDOverride string
	ManagedDaemon    bool
	OnLog            func(message string)
	OnActivity       func(activity *discord.Activity)
}

// Runner watches T3 Code's SQLite WAL and publishes live Discord Rich Presence updates.
type Runner struct {
	cfg              config.Config
	configPath       string
	clientIDOverride string
	managedDaemon    bool
	configMtimeNs    int64
	configSize       int64
	onLog            func(string)
	onActivity       func(*discord.Activity)

	client      *discord.Client
	session     *SessionTracker
	usage       sources.UsageReader
	remotes     sources.GitRemoteResolver
	db          *sql.DB
	dbFile      os.FileInfo
	lastProcAt  int64
	lastProcRun bool
}

// NewRunner constructs a Runner from opts.
func NewRunner(opts RunnerOptions) *Runner {
	var cfgMtime, cfgSize int64
	if opts.ConfigPath != "" {
		if info, err := os.Stat(opts.ConfigPath); err == nil {
			cfgMtime = info.ModTime().UnixNano()
			cfgSize = info.Size()
		}
	}

	return &Runner{
		cfg:              opts.Config,
		configPath:       opts.ConfigPath,
		clientIDOverride: opts.ClientIDOverride,
		managedDaemon:    opts.ManagedDaemon,
		configMtimeNs:    cfgMtime,
		configSize:       cfgSize,
		onLog:            opts.OnLog,
		onActivity:       opts.OnActivity,
		client: discord.NewClient(discord.ClientOptions{
			ClientID: opts.Config.ClientID,
			OnLog:    opts.OnLog,
		}),
		session:     NewSessionTracker(opts.Config.PollIntervalMs, 0),
		lastProcRun: true,
	}
}

// Run starts the polling and WAL-watching loop and blocks until ctx is cancelled.
func (r *Runner) Run(ctx context.Context) error {
	if strings.TrimSpace(r.cfg.ClientID) == "" {
		return errors.New("missing Discord clientId; run `t3cord init --client-id <YOUR_APP_ID>` first")
	}

	defer r.cleanup()
	if runtime.GOOS == "windows" && r.managedDaemon {
		pidPath := WindowsPIDPath(os.Getenv)
		own := daemonIdentity{
			PID:          os.Getpid(),
			CreationTime: currentWindowsProcessCreationTime(),
		}
		writeDaemonIdentity(pidPath, own)
		defer removeDaemonIdentity(pidPath, own)
	}

	r.syncOnce(ctx)

	currentPollMs := r.cfg.PollIntervalMs
	ticker := time.NewTicker(time.Duration(currentPollMs) * time.Millisecond)
	defer ticker.Stop()

	watchedDir := r.cfg.T3UserDataDir
	watcher, watchEvents := r.startWalWatcher()
	defer func() {
		if watcher != nil {
			if closeErr := watcher.Close(); closeErr != nil {
				return
			}
		}
	}()

	var debounceTimer *time.Timer
	var debounceCh <-chan time.Time

	stopDebounce := func() {
		if debounceTimer != nil {
			if !debounceTimer.Stop() {
				select {
				case <-debounceTimer.C:
				default:
				}
			}
			debounceTimer = nil
		}
		debounceCh = nil
	}

	syncAndReconcile := func() {
		r.syncOnce(ctx)
		if r.cfg.PollIntervalMs != currentPollMs && r.cfg.PollIntervalMs >= 1_000 {
			currentPollMs = r.cfg.PollIntervalMs
			ticker.Reset(time.Duration(currentPollMs) * time.Millisecond)
		}
		if r.cfg.T3UserDataDir != watchedDir {
			stopDebounce()
			if watcher != nil {
				if closeErr := watcher.Close(); closeErr != nil {
					watcher = nil
				}
			}
			watcher, watchEvents = r.startWalWatcher()
			watchedDir = r.cfg.T3UserDataDir
		}
	}

	for {
		select {
		case <-ctx.Done():
			stopDebounce()
			return nil
		case <-ticker.C:
			syncAndReconcile()
		case ev, ok := <-watchEvents:
			if !ok {
				watchEvents = nil
				continue
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
				continue
			}
			if !strings.Contains(filepath.Base(ev.Name), "statev2.sqlite") {
				continue
			}
			r.lastProcRun = true
			r.lastProcAt = time.Now().UnixMilli()
			if debounceTimer == nil {
				debounceTimer = time.NewTimer(walDebounce)
				debounceCh = debounceTimer.C
			} else {
				if !debounceTimer.Stop() {
					select {
					case <-debounceTimer.C:
					default:
					}
				}
				debounceTimer.Reset(walDebounce)
			}
		case <-debounceCh:
			debounceCh = nil
			debounceTimer = nil
			syncAndReconcile()
		}
	}
}

func (r *Runner) cleanup() {
	r.closeDB()
	r.client.ClearActivity()
	r.client.Disconnect()
}

func (r *Runner) closeDB() {
	db := r.db
	r.db, r.dbFile = nil, nil
	if db != nil {
		if err := db.Close(); err != nil {
			return
		}
	}
}

func (r *Runner) startWalWatcher() (*fsnotify.Watcher, <-chan fsnotify.Event) {
	if _, err := os.Stat(r.cfg.T3UserDataDir); err != nil {
		return nil, nil
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, nil
	}
	if err := watcher.Add(r.cfg.T3UserDataDir); err != nil {
		if closeErr := watcher.Close(); closeErr != nil {
			return nil, nil
		}
		return nil, nil
	}
	return watcher, watcher.Events
}

func (r *Runner) readState(ctx context.Context) *sources.StateSnapshot {
	info, err := os.Stat(sources.DatabasePath(r.cfg.T3UserDataDir))
	if err != nil {
		r.closeDB()
		return nil
	}
	if r.db != nil && !os.SameFile(info, r.dbFile) {
		r.closeDB()
	}

	if r.db == nil {
		if openErr := r.openDB(info); openErr != nil {
			return nil
		}
	}

	snap, err := sources.ReadStateFromDB(ctx, r.db)
	if err == nil {
		return snap
	}

	r.closeDB()
	if reopenErr := r.openDB(info); reopenErr != nil {
		return nil
	}

	snap, err = sources.ReadStateFromDB(ctx, r.db)
	if err != nil {
		r.closeDB()
		return nil
	}
	return snap
}

func (r *Runner) openDB(info os.FileInfo) error {
	db, err := sources.OpenReadOnly(r.cfg.T3UserDataDir)
	if err != nil {
		return err
	}
	r.db, r.dbFile = db, info
	return nil
}

func (r *Runner) isT3Active(ctx context.Context, nowMs int64) bool {
	if !r.cfg.RequireT3Process {
		return true
	}
	if nowMs-r.lastProcAt < processCheckTTLMs {
		return r.lastProcRun
	}
	r.lastProcRun = sources.IsT3CodeRunning(ctx)
	r.lastProcAt = nowMs
	return r.lastProcRun
}

func (r *Runner) reloadConfigIfChanged() {
	if r.configPath == "" {
		return
	}
	info, err := os.Stat(r.configPath)
	if err != nil {
		return
	}
	mtimeNs := info.ModTime().UnixNano()
	size := info.Size()
	// Skip transient empty/truncated files so non-atomic external writes never fall back to
	// default config and temporarily disable privacy masking.
	if size == 0 {
		return
	}
	if mtimeNs == r.configMtimeNs && size == r.configSize {
		return
	}

	raw, readErr := os.ReadFile(r.configPath)
	if readErr != nil || len(strings.TrimSpace(string(raw))) == 0 {
		return
	}

	updated, loadErr := config.Parse(raw)
	if loadErr != nil {
		return
	}
	if r.clientIDOverride != "" {
		updated.ClientID = r.clientIDOverride
	}

	r.configMtimeNs = mtimeNs
	r.configSize = size

	if updated.ClientID != r.cfg.ClientID && strings.TrimSpace(updated.ClientID) != "" {
		r.client.ClearActivity()
		r.client.Disconnect()
		r.client = discord.NewClient(discord.ClientOptions{
			ClientID: updated.ClientID,
			OnLog:    r.onLog,
		})
	}
	if updated.T3UserDataDir != r.cfg.T3UserDataDir {
		r.closeDB()
		r.usage.Clear()
	}
	if updated.PollIntervalMs != r.cfg.PollIntervalMs {
		r.session.SetPollInterval(updated.PollIntervalMs)
	}

	r.cfg = updated
	if r.onLog != nil {
		r.onLog("Reloaded config from " + r.configPath)
	}
}

func (r *Runner) syncOnce(ctx context.Context) {
	nowMs := time.Now().UnixMilli()
	// Evaluate the just-completed gap under the previous polling schedule before applying
	// any reloaded pollIntervalMs so shortening the interval does not falsely reset the session.
	if slept := r.session.Tick(nowMs); slept {
		r.lastProcAt = 0
	}

	r.reloadConfigIfChanged()

	if !r.isT3Active(ctx, nowMs) {
		r.session.SetActive(false, nowMs)
		r.client.ClearActivity()
		r.emitActivity(nil)
		return
	}

	state := r.readState(ctx)
	if state == nil {
		r.session.SetActive(false, nowMs)
		r.client.ClearActivity()
		r.emitActivity(nil)
		return
	}

	sessionStartMs := r.session.SessionStartMs(nowMs)
	usageSnap := r.usage.ReadFromDB(ctx, r.db, r.cfg.T3UserDataDir, sessionStartMs, nowMs)

	repoURL := ""
	if r.cfg.Templates.ShowRepositoryButton && state.ActiveProject != nil {
		repoURL = r.remotes.Resolve(ctx, state.ActiveProject.WorkspaceRoot)
	}

	activity := presence.BuildActivity(presence.BuildInput{
		State:          state,
		Usage:          usageSnap,
		Config:         r.cfg,
		SessionStartMs: sessionStartMs,
		RepositoryURL:  repoURL,
		NowMs:          nowMs,
	})

	r.session.SetActive(activity != nil, nowMs)

	if !r.client.IsConnected() {
		if !r.client.Connect(ctx) {
			if r.onLog != nil {
				r.onLog("Waiting for Discord desktop client...")
			}
			return
		}
	}

	r.client.SetActivity(activity)
	r.emitActivity(activity)
}

func (r *Runner) emitActivity(activity *discord.Activity) {
	if r.onActivity != nil {
		r.onActivity(activity)
	}
}
