package gitsync

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.hung.rocks/lazytodo/internal/repository"
	repofs "go.hung.rocks/lazytodo/internal/repository/fs"
)

const (
	DefaultRemote     = "origin"
	DefaultBranch     = "main"
	DefaultDebounceMs = 3000
)

type State int

const (
	StateIdle State = iota
	StatePending
	StateSyncing
	StateError
)

type Status struct {
	State    State
	Message  string
	LastPush time.Time
}

func (s Status) Label() string {
	switch s.State {
	case StatePending:
		return "⇅ pending"
	case StateSyncing:
		return "⇅ syncing"
	case StateError:
		return "⚠ sync error"
	default:
		return "⇅ synced"
	}
}

// Service commits every task change immediately and pushes on a debounce.
// Local worktree operations (CommitAll, Merge) are serialized with the store
// through workMu, while network operations (Fetch, Push) run outside workMu so
// interactive UI writes are never blocked on the network.
type Service struct {
	runner   *Runner
	remote   string
	branch   string
	autoPush bool
	debounce time.Duration
	logPath  string

	// syncMu serializes full Sync/Pull network cycles.
	syncMu sync.Mutex
	// workMu serializes git worktree/index mutations with store file writes.
	// Can be shared with app.Engine via SetWorkMutex.
	workMu *sync.Mutex
	// tasksPath locates the store whose cross-process lock is taken with workMu.
	tasksPath string

	mu             sync.Mutex
	timer          *time.Timer
	stopped        bool
	dirtySeq       uint64
	pushedSeq      uint64
	status         Status
	onStatusChange func(Status)
	onReload       func()
}

func New(dir string, cfg repository.GitSync, logPath string) (*Service, error) {
	if !Available() {
		return nil, fmt.Errorf("git is not installed or not on PATH")
	}
	tasksPath, err := repofs.TasksFilePath(repository.Config{StorageRoot: dir})
	if err != nil {
		return nil, err
	}
	remoteURL := ""
	runner := NewRunner(dir, Auth{})
	if runner.IsRepoRoot() {
		remoteURL, _ = runner.RemoteURL(remoteName(cfg))
	}

	auth := NewAuth(cfg, remoteURL)
	return &Service{
		runner:    NewRunner(dir, auth),
		tasksPath: tasksPath,
		remote:    remoteName(cfg),
		branch:    branchName(cfg),
		autoPush:  cfg.AutoPush,
		debounce:  debounceDuration(cfg),
		logPath:   logPath,
		workMu:    &sync.Mutex{},
	}, nil
}

// SetWorkMutex attaches a shared mutex so store writes and git commit/merge
// never race on the working tree or index.lock.
func (s *Service) SetWorkMutex(mu *sync.Mutex) {
	if mu != nil {
		s.workMu = mu
	}
}

// lockWork takes workMu plus the store's cross-process lock, so git never
// touches the working tree while another lazytodo process is writing to it.
func (s *Service) lockWork() (unlock func(), err error) {
	s.workMu.Lock()
	release, err := repofs.LockStore(s.tasksPath)
	if err != nil {
		s.workMu.Unlock()
		return nil, err
	}
	return func() {
		release()
		s.workMu.Unlock()
	}, nil
}

// SetCallbacks registers optional listeners invoked on status transitions and
// whenever a remote merge updates the working tree on disk.
func (s *Service) SetCallbacks(onStatus func(Status), onReload func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onStatusChange = onStatus
	s.onReload = onReload
}

// Stop cancels any pending debounce timer, detaches callbacks, and waits for
// any in-flight Sync/Pull to finish so replacing the Service never races on the
// same git repository. Must be called without holding workMu.
func (s *Service) Stop() {
	s.mu.Lock()
	s.stopped = true
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.onStatusChange = nil
	s.onReload = nil
	s.mu.Unlock()

	// Wait for any in-flight Sync/Pull to release the repo cleanly.
	s.syncMu.Lock()
	s.syncMu.Unlock()
}

func remoteName(cfg repository.GitSync) string {
	if cfg.Remote == "" {
		return DefaultRemote
	}
	return cfg.Remote
}

func branchName(cfg repository.GitSync) string {
	if cfg.Branch == "" {
		return DefaultBranch
	}
	return cfg.Branch
}

func debounceDuration(cfg repository.GitSync) time.Duration {
	ms := cfg.DebounceMs
	if ms <= 0 {
		ms = DefaultDebounceMs
	}
	return time.Duration(ms) * time.Millisecond
}

func (s *Service) Runner() *Runner { return s.runner }
func (s *Service) Remote() string  { return s.remote }
func (s *Service) Branch() string  { return s.branch }

func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Service) StatusLabel() string { return s.Status().Label() }

// NotifyChanged commits changes locally right away and schedules a debounced
// push. Callers that already hold the shared workMu and the store lock must call
// NotifyChangedLocked.
func (s *Service) NotifyChanged(reason string) {
	unlock, err := s.lockWork()
	if err != nil {
		s.fail("commit", err)
		return
	}
	defer unlock()
	s.NotifyChangedLocked(reason)
}

// NotifyChangedLocked commits changes while the caller already holds workMu
// and the store lock.
func (s *Service) NotifyChangedLocked(reason string) {
	committed, err := s.runner.CommitAll("lazytodo: " + reason)
	if err != nil {
		s.fail("commit", err)
		return
	}
	if !committed {
		return
	}
	s.mu.Lock()
	s.dirtySeq++
	s.status.State = StatePending
	s.status.Message = ""
	if s.stopped {
		s.mu.Unlock()
		return
	}
	status := s.status
	onStatus := s.onStatusChange
	if s.autoPush {
		if s.timer != nil {
			s.timer.Stop()
		}
		s.timer = time.AfterFunc(s.debounce, func() {
			s.mu.Lock()
			stopped := s.stopped
			s.mu.Unlock()
			if stopped {
				return
			}
			if err := s.Sync(); err != nil {
				s.logf("background sync failed: %v", err)
			}
		})
	}
	s.mu.Unlock()

	if onStatus != nil {
		onStatus(status)
	}
}

// Flush cancels any pending debounce timer and pushes every committed change
// made so far, retrying once if another local change arrived mid-push.
func (s *Service) Flush() error {
	for range 2 {
		s.mu.Lock()
		if s.timer != nil {
			s.timer.Stop()
			s.timer = nil
		}
		needsSync := s.pushedSeq < s.dirtySeq || s.status.State == StatePending
		s.mu.Unlock()
		if !needsSync {
			return nil
		}
		if err := s.Sync(); err != nil {
			return err
		}
	}
	return nil
}

// Sync commits anything outstanding, fetches and merges remote changes, and
// pushes. If remote changes were merged into the working tree, onReload fires.
func (s *Service) Sync() error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	s.mu.Lock()
	stopped := s.stopped
	s.mu.Unlock()
	if stopped {
		return nil
	}

	s.setStatus(StateSyncing, "")

	unlock, err := s.lockWork()
	if err != nil {
		s.fail("commit", err)
		return err
	}
	err = s.prepareLocked()
	if err == nil {
		_, err = s.runner.CommitAll("lazytodo: sync")
	}
	hasCommits := err == nil && s.runner.HasCommits()
	s.mu.Lock()
	targetSeq := s.dirtySeq
	s.mu.Unlock()
	unlock()

	if err != nil {
		s.fail("commit", err)
		return err
	}
	if !hasCommits {
		s.markSynced(targetSeq)
		return nil
	}

	reloaded, err := s.pullUnlocked(false)
	if err != nil {
		s.fail("pull", err)
		return err
	}
	if reloaded {
		s.fireReload()
	}

	if err := s.runner.Push(s.remote, s.branch); err != nil {
		s.fail("push", err)
		return err
	}

	s.markSynced(targetSeq)
	return nil
}

// Pull brings in remote changes without pushing. Unlike Sync's opportunistic
// fetch against a brand-new empty remote, an explicit Pull surfaces fetch errors.
func (s *Service) Pull() error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	unlock, err := s.lockWork()
	if err != nil {
		return err
	}
	err = s.prepareLocked()
	unlock()
	if err != nil {
		return err
	}

	reloaded, err := s.pullUnlocked(true)
	if err != nil {
		return err
	}
	if reloaded {
		s.fireReload()
	}
	return nil
}

func (s *Service) pullUnlocked(strictFetch bool) (bool, error) {
	// Fetch is network-only and does not touch the working tree.
	if err := s.runner.Fetch(s.remote, s.branch); err != nil {
		s.logf("fetch failed: %v", err)
		if strictFetch {
			return false, err
		}
		return false, nil
	}

	unlock, err := s.lockWork()
	if err != nil {
		return false, err
	}
	defer unlock()

	remoteRef := s.remote + "/" + s.branch
	if !s.runner.RefExists(remoteRef) || !s.runner.HasCommits() {
		return false, nil
	}
	before := s.runner.HeadCommit()
	if err := s.runner.Merge(remoteRef); err != nil {
		return false, fmt.Errorf("%w\nlocal changes were kept; resolve the conflict in %s", err, s.runner.Dir())
	}
	after := s.runner.HeadCommit()
	return before != after, nil
}

func (s *Service) prepareLocked() error {
	if err := s.runner.Auth().Check(); err != nil {
		return err
	}
	if err := RegisterMergeDriver(s.runner); err != nil {
		return err
	}
	return EnsureMergeAttribute(s.runner.Dir())
}

func (s *Service) markSynced(targetSeq uint64) {
	s.mu.Lock()
	if targetSeq > s.pushedSeq {
		s.pushedSeq = targetSeq
	}
	if s.dirtySeq > s.pushedSeq {
		s.status.State = StatePending
		s.status.Message = ""
		if s.autoPush && s.timer == nil {
			s.timer = time.AfterFunc(s.debounce, func() {
				if err := s.Sync(); err != nil {
					s.logf("background sync failed: %v", err)
				}
			})
		}
	} else {
		s.status = Status{State: StateIdle, LastPush: time.Now()}
	}
	status := s.status
	onStatus := s.onStatusChange
	s.mu.Unlock()

	if onStatus != nil {
		onStatus(status)
	}
}

func (s *Service) fireReload() {
	s.mu.Lock()
	cb := s.onReload
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (s *Service) AheadBehind() (ahead, behind int, err error) {
	s.workMu.Lock()
	defer s.workMu.Unlock()
	if !s.runner.HasCommits() {
		return 0, 0, nil
	}
	return s.runner.AheadBehind(s.remote, s.branch)
}

func (s *Service) setStatus(state State, message string) {
	s.mu.Lock()
	s.status.State = state
	s.status.Message = message
	status := s.status
	onStatus := s.onStatusChange
	s.mu.Unlock()
	if onStatus != nil {
		onStatus(status)
	}
}

func (s *Service) fail(stage string, err error) {
	message := s.runner.Auth().Scrub(fmt.Sprintf("%s: %v", stage, err))
	s.mu.Lock()
	s.status.State = StateError
	s.status.Message = message
	status := s.status
	onStatus := s.onStatusChange
	s.mu.Unlock()
	s.logf("%s", message)
	if onStatus != nil {
		onStatus(status)
	}
}

func (s *Service) logf(format string, args ...any) {
	if s.logPath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.logPath), 0o755); err != nil {
		return
	}
	file, err := os.OpenFile(s.logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	line := s.runner.Auth().Scrub(fmt.Sprintf(format, args...))
	fmt.Fprintf(file, "%s %s\n", time.Now().Format(time.RFC3339), line)
}

// EnsureMergeAttribute writes the .gitattributes entries routing tasks.jsonl
// and settings.json to lazytodo's merge drivers.
func EnsureMergeAttribute(dir string) error {
	path := filepath.Join(dir, ".gitattributes")
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read .gitattributes: %w", err)
	}
	contents := string(existing)
	hasLine := func(target string) bool {
		for line := range strings.SplitSeq(contents, "\n") {
			if strings.TrimSpace(line) == target {
				return true
			}
		}
		return false
	}
	changed := false
	for _, attr := range []string{MergeAttribute, SettingsMergeAttribute} {
		if !hasLine(attr) {
			if contents != "" && !strings.HasSuffix(contents, "\n") {
				contents += "\n"
			}
			contents += attr + "\n"
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		return fmt.Errorf("write .gitattributes: %w", err)
	}
	return nil
}
