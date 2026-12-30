package app

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"go.hung.rocks/lazytodo/internal/domain"
	"go.hung.rocks/lazytodo/internal/gitsync"
	"go.hung.rocks/lazytodo/internal/repository"
	repofs "go.hung.rocks/lazytodo/internal/repository/fs"
)

// Each lazytodo process builds its own Engine, so separate Engines on one store
// share no in-process mutex and stand in for concurrent CLI, TUI and agent
// processes.
func newProcessEngine(tasksPath string) *Engine {
	return NewEngine(repofs.NewTaskStoreAt(tasksPath), &memConfigRepo{}, repofs.NewSettingsStoreFor(tasksPath))
}

// runConcurrently starts n calls of fn together and reports every error.
func runConcurrently(t *testing.T, n int, fn func(i int) error) {
	t.Helper()
	start := make(chan struct{})
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = fn(i)
		})
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("writer %d: %v", i, err)
		}
	}
}

func assertDistinctTasks(t *testing.T, tasksPath string, want int) {
	t.Helper()
	items, err := newProcessEngine(tasksPath).List(domain.TaskFilter{IncludeArchived: true})
	if err != nil {
		t.Fatal(err)
	}
	ids := make(map[string]bool)
	contents := make(map[string]bool)
	for _, item := range items {
		ids[item.ID] = true
		contents[item.Content] = true
	}
	if len(items) != want || len(ids) != want || len(contents) != want {
		t.Fatalf("saved %d tasks (%d distinct ids, %d distinct contents), want %d",
			len(items), len(ids), len(contents), want)
	}
}

func TestEngine_ConcurrentProcessesKeepEveryCreate(t *testing.T) {
	const writers = 30
	tasksPath := filepath.Join(t.TempDir(), "store", "tasks.jsonl")

	runConcurrently(t, writers, func(i int) error {
		_, err := newProcessEngine(tasksPath).Add(fmt.Sprintf("task %d", i))
		return err
	})
	assertDistinctTasks(t, tasksPath, writers)
}

func TestEngine_ConcurrentProcessesKeepEveryUpdate(t *testing.T) {
	const writers = 30
	tasksPath := filepath.Join(t.TempDir(), "tasks.jsonl")
	created, err := newProcessEngine(tasksPath).Add("shared task")
	if err != nil {
		t.Fatal(err)
	}

	runConcurrently(t, writers, func(i int) error {
		_, err := newProcessEngine(tasksPath).Update(created.UID, Patch{AddTags: []string{fmt.Sprintf("tag-%d", i)}})
		return err
	})
	got, err := newProcessEngine(tasksPath).Get(created.UID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tags) != writers {
		t.Fatalf("kept %d tags, want %d: %v", len(got.Tags), writers, got.Tags)
	}
}

func TestEngine_ConcurrentProcessesCommitEveryCreateWithSync(t *testing.T) {
	if !gitsync.Available() {
		t.Skip("git not installed")
	}
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(key, "Test")
	}
	for _, key := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "test@example.com")
	}
	const writers = 8
	root := t.TempDir()
	if err := gitsync.NewRunner(root, gitsync.Auth{}).Init("main"); err != nil {
		t.Fatal(err)
	}
	tasksPath := filepath.Join(root, "lazytodo", "tasks.jsonl")

	runConcurrently(t, writers, func(i int) error {
		syncer, err := gitsync.New(root, repository.GitSync{Enabled: true, Branch: "main"}, "")
		if err != nil {
			return err
		}
		eng := newProcessEngine(tasksPath)
		eng.SetSyncer(syncer)
		if _, err := eng.Add(fmt.Sprintf("task %d", i)); err != nil {
			return err
		}
		if st := syncer.Status(); st.State == gitsync.StateError {
			return fmt.Errorf("sync: %s", st.Message)
		}
		return nil
	})
	assertDistinctTasks(t, tasksPath, writers)

	cmd := exec.Command("git", "rev-list", "--count", "HEAD")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out); got != fmt.Sprintf("%d\n", writers) {
		t.Fatalf("got %s commits, want one per create (%d)", got, writers)
	}
}
