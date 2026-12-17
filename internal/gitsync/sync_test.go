package gitsync

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hungtrd/lazytodo/internal/domain"
	"github.com/hungtrd/lazytodo/internal/repository"
	repofs "github.com/hungtrd/lazytodo/internal/repository/fs"
)

func requireGit(t *testing.T) {
	t.Helper()
	if !Available() {
		t.Skip("git not installed")
	}
}

func initBareRemote(t *testing.T) string {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "remote.git")
	cmd := exec.Command("git", "init", "--bare", bare)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v: %s", err, out)
	}
	return bare
}

func configureGitUser(t *testing.T, dir string) {
	t.Helper()
	for _, kv := range [][2]string{{"user.name", "Test"}, {"user.email", "test@example.com"}} {
		cmd := exec.Command("git", "config", kv[0], kv[1])
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git config %s: %v: %s", kv[0], err, out)
		}
	}
}

func TestPrepareRepo_RefusesParentRepoSubdir(t *testing.T) {
	requireGit(t)
	parent := t.TempDir()
	rParent := NewRunner(parent, Auth{})
	if err := rParent.Init("main"); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(parent, "nested", "sync")
	bare := initBareRemote(t)

	err := PrepareRepo(NewRunner(sub, Auth{}), bare, "main", "origin")
	if err == nil {
		t.Fatal("expected PrepareRepo to refuse subdirectory inside parent git repo")
	}
	if domain.ErrorCodeOf(err) != domain.ErrCodeSync {
		t.Fatalf("expected sync_error code, got %q (%v)", domain.ErrorCodeOf(err), err)
	}
}

func TestPrepareRepo_DoesNotFallbackToInitOnBadRemote(t *testing.T) {
	requireGit(t)
	target := filepath.Join(t.TempDir(), "sync")
	err := PrepareRepo(NewRunner(target, Auth{}), "/nonexistent/path/to/remote.git", "main", "origin")
	if err == nil {
		t.Fatal("expected error for unreachable remote")
	}
	if NewRunner(target, Auth{}).IsRepoRoot() {
		t.Fatal("PrepareRepo must not run git init when remote is unreachable")
	}
}

func TestPrepareRepo_ClonesRequestedBranchAndMergesLocalTasks(t *testing.T) {
	requireGit(t)
	bare := initBareRemote(t)

	// Machine 1 pushes on custom branch "tasks"
	dir1 := filepath.Join(t.TempDir(), "m1")
	r1 := NewRunner(dir1, Auth{})
	if err := PrepareRepo(r1, bare, "tasks", "origin"); err != nil {
		t.Fatalf("m1 PrepareRepo: %v", err)
	}
	configureGitUser(t, dir1)
	tasks1Path := filepath.Join(dir1, "lazytodo", "tasks.jsonl")
	d1 := taskData(2, domain.Task{ID: "1", UID: "u-m1", Content: "from m1", Space: "work", CreatedAt: 10})
	if err := repofs.NewTaskStoreAt(tasks1Path).Save(d1); err != nil {
		t.Fatal(err)
	}
	if _, err := r1.CommitAll("init m1"); err != nil {
		t.Fatal(err)
	}
	if err := r1.Push("origin", "tasks"); err != nil {
		t.Fatalf("m1 push tasks: %v", err)
	}

	// Machine 2 already has local tasks before sync init
	localTasksPath := filepath.Join(t.TempDir(), "local", "tasks.jsonl")
	dLocal := taskData(2, domain.Task{ID: "1", UID: "u-m2", Content: "from m2", Space: "home", CreatedAt: 11})
	if err := repofs.NewTaskStoreAt(localTasksPath).Save(dLocal); err != nil {
		t.Fatal(err)
	}

	dir2 := filepath.Join(t.TempDir(), "m2")
	r2 := NewRunner(dir2, Auth{})
	if err := PrepareRepo(r2, bare, "tasks", "origin"); err != nil {
		t.Fatalf("m2 PrepareRepo: %v", err)
	}
	configureGitUser(t, dir2)
	branch, err := r2.CurrentBranch()
	if err != nil || branch != "tasks" {
		t.Fatalf("expected cloned branch 'tasks', got %q (%v)", branch, err)
	}

	repo2TasksPath := filepath.Join(dir2, "lazytodo", "tasks.jsonl")
	if _, err := MergeExistingTasksFile(localTasksPath, repo2TasksPath); err != nil {
		t.Fatalf("MergeExistingTasksFile: %v", err)
	}
	combined, err := repofs.NewTaskStoreAt(repo2TasksPath).Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := findByUID(t, combined, "u-m1"); !ok {
		t.Fatal("missing remote task u-m1 after merge")
	}
	if _, ok := findByUID(t, combined, "u-m2"); !ok {
		t.Fatal("missing local task u-m2 after merge")
	}
}

func TestService_ReloadCallbackAndDirtySeqFlush(t *testing.T) {
	requireGit(t)
	bare := initBareRemote(t)

	// Machine 1 initializes and pushes
	dir1 := filepath.Join(t.TempDir(), "m1")
	r1 := NewRunner(dir1, Auth{})
	if err := PrepareRepo(r1, bare, "main", "origin"); err != nil {
		t.Fatal(err)
	}
	configureGitUser(t, dir1)
	tasks1 := filepath.Join(dir1, "lazytodo", "tasks.jsonl")
	if err := repofs.NewTaskStoreAt(tasks1).Save(taskData(2, domain.Task{ID: "1", UID: "u1", Content: "one", CreatedAt: 1})); err != nil {
		t.Fatal(err)
	}
	svc1, err := New(dir1, repository.GitSync{Enabled: true, AutoPush: false, Branch: "main"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc1.Sync(); err != nil {
		t.Fatalf("svc1 sync: %v", err)
	}

	// Machine 2 clones
	dir2 := filepath.Join(t.TempDir(), "m2")
	if err := PrepareRepo(NewRunner(dir2, Auth{}), bare, "main", "origin"); err != nil {
		t.Fatal(err)
	}
	configureGitUser(t, dir2)
	svc2, err := New(dir2, repository.GitSync{Enabled: true, AutoPush: false, Branch: "main"}, "")
	if err != nil {
		t.Fatal(err)
	}
	var reloaded atomic.Int32
	svc2.SetCallbacks(nil, func() { reloaded.Add(1) })

	// Machine 1 pushes a second task
	if err := repofs.NewTaskStoreAt(tasks1).Save(taskData(3,
		domain.Task{ID: "1", UID: "u1", Content: "one", CreatedAt: 1},
		domain.Task{ID: "2", UID: "u2", Content: "two", CreatedAt: 2},
	)); err != nil {
		t.Fatal(err)
	}
	svc1.NotifyChanged("add u2")
	if err := svc1.Flush(); err != nil {
		t.Fatalf("svc1 flush: %v", err)
	}

	// Machine 2 pulls -> onReload fires
	if err := svc2.Pull(); err != nil {
		t.Fatalf("svc2 pull: %v", err)
	}
	if reloaded.Load() != 1 {
		t.Fatalf("expected onReload callback once, got %d", reloaded.Load())
	}

	// Verify local env never carries token
	t.Setenv(DefaultTokenEnv, fakeToken)
	auth := NewAuth(repository.GitSync{}, "https://github.com/u/repo.git")
	for _, entry := range auth.LocalEnv() {
		if strings.Contains(entry, fakeToken) {
			t.Fatalf("LocalEnv leaked token: %q", entry)
		}
	}
	stripped := stripTokenEnv([]string{"PATH=/usr/bin", DefaultTokenEnv + "=" + fakeToken}, DefaultTokenEnv)
	for _, entry := range stripped {
		if strings.Contains(entry, fakeToken) {
			t.Fatalf("stripTokenEnv left token: %q", entry)
		}
	}

	// Deleting remote must make explicit Pull() return an error (Bug #1 regression)
	if err := os.RemoveAll(bare); err != nil {
		t.Fatal(err)
	}
	if err := svc2.Pull(); err == nil {
		t.Fatal("expected Pull() to fail when remote repository is unreachable")
	}
}
