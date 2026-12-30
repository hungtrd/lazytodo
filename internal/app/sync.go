package app

import (
	"errors"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.hung.rocks/lazytodo/internal/domain"
	"go.hung.rocks/lazytodo/internal/gitsync"
	"go.hung.rocks/lazytodo/internal/repository"
	repofs "go.hung.rocks/lazytodo/internal/repository/fs"
)

type SyncInitInput struct {
	URL       string
	Path      string
	Branch    string
	Remote    string
	TokenUser string
}

type SyncInitResult struct {
	StorageRoot string `json:"storage_root"`
	Remote      string `json:"remote"`
	Branch      string `json:"branch"`
	Auth        string `json:"auth"`
}

type SyncStatusSnapshot struct {
	Configured  bool          `json:"configured"`
	Enabled     bool          `json:"enabled"`
	AutoPush    bool          `json:"auto_push"`
	StorageRoot string        `json:"storage_root,omitempty"`
	Remote      string        `json:"remote,omitempty"`
	RemoteURL   string        `json:"remote_url,omitempty"`
	Branch      string        `json:"branch,omitempty"`
	Auth        string        `json:"auth,omitempty"`
	Ahead       int           `json:"ahead"`
	Behind      int           `json:"behind"`
	Dirty       bool          `json:"dirty"`
	State       gitsync.State `json:"-"`
	LastPush    time.Time     `json:"-"`
	Error       string        `json:"error,omitempty"`
}

// SetStorageRoot migrates storage via ConfigService and rebinds the running Engine.
func (e *Engine) SetStorageRoot(value string, force bool) (repository.Config, error) {
	if err := CheckAgentAllowed("config set"); err != nil {
		return repository.Config{}, err
	}
	if e.configRepo == nil {
		return repository.Config{}, domain.NewError(domain.ErrCodeStorage, "config repository is unavailable", "")
	}
	cfg, err := NewConfigService(e.configRepo).SetStorageRoot(value, force)
	if err != nil {
		return repository.Config{}, err
	}
	if err := e.RebindStorage(cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// ResetStorageRoot resets storage back to default and rebinds the running Engine.
func (e *Engine) ResetStorageRoot(force bool) (repository.Config, error) {
	if err := CheckAgentAllowed("config reset"); err != nil {
		return repository.Config{}, err
	}
	if e.configRepo == nil {
		return repository.Config{}, domain.NewError(domain.ErrCodeStorage, "config repository is unavailable", "")
	}
	cfg, err := NewConfigService(e.configRepo).ResetStorageRoot(force)
	if err != nil {
		return repository.Config{}, err
	}
	if err := e.RebindStorage(cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// RebindStorage switches the Engine's task/settings stores and optional git
// syncer to match cfg without restarting the process.
func (e *Engine) RebindStorage(cfg repository.Config) error {
	tasksPath, err := repofs.TasksFilePath(cfg)
	if err != nil {
		return err
	}

	// Stop any previous syncer first (outside workMu) so no lingering debounce
	// timer or background push races with the newly attached syncer on index.lock.
	e.workMu.Lock()
	prevSyncer := e.syncer
	e.syncer = nil
	e.workMu.Unlock()
	if prev, ok := prevSyncer.(*gitsync.Service); ok && prev != nil {
		prev.Stop()
	}

	var nextSyncer *gitsync.Service
	if cfg.Git != nil && cfg.Git.Enabled && cfg.StorageRoot != "" {
		logPath, err := repofs.SyncLogPath()
		if err != nil {
			return err
		}
		svc, err := gitsync.New(cfg.StorageRoot, *cfg.Git, logPath)
		if err != nil {
			return err
		}
		nextSyncer = svc
	}

	e.workMu.Lock()
	e.taskRepo = repofs.NewTaskStoreAt(tasksPath)
	e.settingsRepo = repofs.NewSettingsStoreFor(tasksPath)
	if nextSyncer != nil {
		nextSyncer.SetWorkMutex(&e.workMu)
		e.syncer = nextSyncer
	}
	e.workMu.Unlock()
	return nil
}

// SyncStatus inspects the current git sync configuration and live git repo state.
func (e *Engine) SyncStatus() (SyncStatusSnapshot, error) {
	if e.configRepo == nil {
		return SyncStatusSnapshot{}, nil
	}
	cfg, err := e.configRepo.Load()
	if err != nil {
		return SyncStatusSnapshot{}, err
	}
	if cfg.Git == nil {
		return SyncStatusSnapshot{StorageRoot: cfg.StorageRoot}, nil
	}
	snap := SyncStatusSnapshot{
		Configured:  true,
		Enabled:     cfg.Git.Enabled,
		AutoPush:    cfg.Git.AutoPush,
		StorageRoot: cfg.StorageRoot,
		Remote:      cfg.Git.Remote,
		Branch:      cfg.Git.Branch,
	}
	if snap.Remote == "" {
		snap.Remote = gitsync.DefaultRemote
	}
	if snap.Branch == "" {
		snap.Branch = gitsync.DefaultBranch
	}

	var gs *gitsync.Service
	if cur, ok := e.Syncer().(*gitsync.Service); ok && cur != nil {
		gs = cur
	} else if cfg.StorageRoot != "" {
		logPath, _ := repofs.SyncLogPath()
		if svc, err := gitsync.New(cfg.StorageRoot, *cfg.Git, logPath); err == nil {
			gs = svc
		}
	}
	if gs == nil {
		return snap, nil
	}

	snap.Remote = gs.Remote()
	snap.Branch = gs.Branch()
	snap.Auth = gs.Runner().Auth().Describe()
	if url, err := gs.Runner().RemoteURL(gs.Remote()); err == nil {
		snap.RemoteURL = url
	}
	if ahead, behind, err := gs.AheadBehind(); err == nil {
		snap.Ahead = ahead
		snap.Behind = behind
	} else {
		snap.Error = err.Error()
	}
	if dirty, err := gs.Runner().HasChanges(); err == nil {
		snap.Dirty = dirty
	}
	st := gs.Status()
	snap.State = st.State
	snap.LastPush = st.LastPush
	if st.Message != "" && snap.Error == "" {
		snap.Error = st.Message
	}
	return snap, nil
}

// SetSyncEnabled toggles automatic git sync and attaches/detaches the Engine's syncer.
func (e *Engine) SetSyncEnabled(enable bool) (repository.Config, error) {
	action := "sync disable"
	if enable {
		action = "sync enable"
	}
	if err := CheckAgentAllowed(action); err != nil {
		return repository.Config{}, err
	}
	if e.configRepo == nil {
		return repository.Config{}, domain.NewError(domain.ErrCodeSync, "config repository is unavailable", "")
	}
	cfg, err := e.configRepo.Load()
	if err != nil {
		return repository.Config{}, err
	}
	if cfg.Git == nil {
		return repository.Config{}, domain.NewError(domain.ErrCodeSync, "sync is not configured", "Run `lazytodo sync init <git-url>` or press i in Git Sync.")
	}
	cfg.Git.Enabled = enable
	if err := e.configRepo.Save(cfg); err != nil {
		return repository.Config{}, err
	}
	if err := e.RebindStorage(cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// InitSync connects task storage to a git repository, merges pre-existing local
// tasks cleanly under workMu, saves config, rebinds the Engine, and performs an initial sync.
func (e *Engine) InitSync(in SyncInitInput) (SyncInitResult, error) {
	if err := CheckAgentAllowed("sync init"); err != nil {
		return SyncInitResult{}, err
	}
	if e.configRepo == nil {
		return SyncInitResult{}, domain.NewError(domain.ErrCodeSync, "config repository is unavailable", "")
	}
	url := strings.TrimSpace(in.URL)
	if url == "" {
		return SyncInitResult{}, domain.NewError(domain.ErrCodeInvalidInput, "git URL is empty", "")
	}
	if !gitsync.Available() {
		return SyncInitResult{}, domain.NewError(domain.ErrCodeSync, "git is not installed or not on PATH", "")
	}
	branch := strings.TrimSpace(in.Branch)
	if branch == "" {
		branch = gitsync.DefaultBranch
	}
	remote := strings.TrimSpace(in.Remote)
	if remote == "" {
		remote = gitsync.DefaultRemote
	}
	tokenUser := strings.TrimSpace(in.TokenUser)
	if tokenUser == "" {
		tokenUser = gitsync.DefaultTokenUser
	}

	cfg, err := e.configRepo.Load()
	if err != nil {
		return SyncInitResult{}, err
	}
	oldTasksPath, err := repofs.TasksFilePath(cfg)
	if err != nil {
		return SyncInitResult{}, err
	}

	gitCfg := repository.GitSync{
		Enabled:   true,
		AutoPush:  true,
		Remote:    remote,
		Branch:    branch,
		TokenUser: tokenUser,
	}
	auth := gitsync.NewAuth(gitCfg, url)
	if err := auth.Check(); err != nil {
		return SyncInitResult{}, domain.WrapError(domain.ErrCodeSync, err.Error(), "", err)
	}

	root, err := resolveSyncRoot(in.Path)
	if err != nil {
		return SyncInitResult{}, err
	}
	runner := gitsync.NewRunner(root, auth)
	if err := gitsync.PrepareRepo(runner, url, branch, remote); err != nil {
		return SyncInitResult{}, err
	}
	if err := gitsync.EnsureMergeAttribute(root); err != nil {
		return SyncInitResult{}, err
	}
	if err := gitsync.RegisterMergeDriver(runner); err != nil {
		return SyncInitResult{}, err
	}

	next := cfg
	next.StorageRoot = root
	next.Git = &gitCfg
	newTasksPath, err := repofs.TasksFilePath(next)
	if err != nil {
		return SyncInitResult{}, err
	}

	// Stop any previous syncer before locking workMu for the atomic file migration.
	e.workMu.Lock()
	prevSyncer := e.syncer
	e.syncer = nil
	e.workMu.Unlock()
	if prev, ok := prevSyncer.(*gitsync.Service); ok && prev != nil {
		prev.Stop()
	}

	logPath, err := repofs.SyncLogPath()
	if err != nil {
		return SyncInitResult{}, err
	}
	nextSyncer, err := gitsync.New(root, gitCfg, logPath)
	if err != nil {
		return SyncInitResult{}, domain.WrapError(domain.ErrCodeSync, err.Error(), "", err)
	}

	// Hold the old store's lock across local-task merge, config save, old-file
	// cleanup, and store rebind so writes from this or another process can never
	// slip between merge and removal.
	unlock, err := e.lockStore()
	if err != nil {
		return SyncInitResult{}, err
	}
	mergedLocal, err := gitsync.MergeExistingTasksFile(oldTasksPath, newTasksPath)
	if err != nil {
		unlock()
		return SyncInitResult{}, err
	}
	oldSettingsPath := repofs.SettingsFilePath(oldTasksPath)
	newSettingsPath := repofs.SettingsFilePath(newTasksPath)
	copiedSettings, _ := repofs.CopyFile(oldSettingsPath, newSettingsPath, false)

	if err := e.configRepo.Save(next); err != nil {
		unlock()
		return SyncInitResult{}, err
	}
	if mergedLocal && oldTasksPath != newTasksPath {
		_ = repofs.RemoveFile(oldTasksPath)
	}
	if copiedSettings && oldSettingsPath != newSettingsPath {
		_ = repofs.RemoveFile(oldSettingsPath)
	}
	e.taskRepo = repofs.NewTaskStoreAt(newTasksPath)
	e.settingsRepo = repofs.NewSettingsStoreFor(newTasksPath)
	nextSyncer.SetWorkMutex(&e.workMu)
	e.syncer = nextSyncer
	unlock()

	if err := nextSyncer.Sync(); err != nil {
		return SyncInitResult{}, domain.WrapError(domain.ErrCodeSync, err.Error(), "", err)
	}
	return SyncInitResult{
		StorageRoot: root,
		Remote:      nextSyncer.Remote(),
		Branch:      nextSyncer.Branch(),
		Auth:        auth.Describe(),
	}, nil
}

// SyncLogTail returns up to maxLines trailing lines of sync.log along with its path.
func (e *Engine) SyncLogTail(maxLines int) ([]string, string, error) {
	logPath, err := repofs.SyncLogPath()
	if err != nil {
		return nil, "", err
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		if errors.Is(err, iofs.ErrNotExist) {
			return nil, logPath, nil
		}
		return nil, logPath, err
	}
	text := strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	if text == "" {
		return nil, logPath, nil
	}
	lines := strings.Split(text, "\n")
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines, logPath, nil
}

func resolveSyncRoot(path string) (string, error) {
	if strings.TrimSpace(path) != "" {
		return repofs.ResolveStorageRoot(path)
	}
	configPath, err := repofs.ConfigFilePath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(configPath), "sync"), nil
}
