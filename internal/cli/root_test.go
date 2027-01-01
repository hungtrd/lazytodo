package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.hung.rocks/lazytodo/internal/app"
	"go.hung.rocks/lazytodo/internal/domain"
	"go.hung.rocks/lazytodo/internal/repository"
)

type testConfigRepo struct {
	cfg repository.Config
}

func (r *testConfigRepo) Load() (repository.Config, error) { return r.cfg, nil }
func (r *testConfigRepo) Save(cfg repository.Config) error { r.cfg = cfg; return nil }

func executeCLI(t *testing.T, repo *testConfigRepo, args ...string) string {
	t.Helper()
	var out, errBuf bytes.Buffer
	cmd := NewRootCommand(Dependencies{
		ConfigRepo: repo,
		Out:        &out,
		Err:        &errBuf,
	})
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("cli %v failed: %v (stderr: %s)", args, err, errBuf.String())
	}
	return out.String()
}

func executeCLIRaw(repo *testConfigRepo, deps Dependencies, args ...string) (stdout, stderr string, err error) {
	var out, errBuf bytes.Buffer
	deps.ConfigRepo = repo
	deps.Out = &out
	deps.Err = &errBuf
	cmd := NewRootCommand(deps)
	cmd.SetArgs(args)
	err = cmd.Execute()
	if err != nil {
		jsonMode, _ := cmd.PersistentFlags().GetBool("json")
		WriteError(&errBuf, err, jsonMode)
	}
	return out.String(), errBuf.String(), err
}

func TestCLI_CreateListShowSearchEditUIDWorkflow(t *testing.T) {
	repo := &testConfigRepo{cfg: repository.Config{StorageRoot: t.TempDir()}}

	// Create task with space, tags, notes, star, and verbatim #/@ in content
	raw := executeCLI(t, repo,
		"create", "Review PR #142 with @nam",
		"--space", "Work/IAM/",
		"-t", "#Urgent,backend",
		"--notes", "Check Redis pool",
		"--star",
		"--json",
	)
	var created taskJSON
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatalf("unmarshal create: %v\n%s", err, raw)
	}
	if created.UID == "" || created.ID != "1" {
		t.Fatalf("expected id=1 and non-empty uid, got %+v", created)
	}
	if created.Content != "Review PR #142 with @nam" || created.Space != "work/iam" {
		t.Fatalf("unexpected task: %+v", created)
	}

	// Edit via UID: append note, add/remove tag, move to doing
	rawEdit := executeCLI(t, repo,
		"edit", created.UID,
		"-s", "doing",
		"--append-note", "Agent verified fix",
		"--add-tag", "bug",
		"--remove-tag", "backend",
		"--json",
	)
	var updated taskJSON
	if err := json.Unmarshal([]byte(rawEdit), &updated); err != nil {
		t.Fatalf("unmarshal edit: %v", err)
	}
	if updated.Status != "doing" || updated.StartedAt == 0 {
		t.Fatalf("expected doing with started_at, got %+v", updated)
	}
	if updated.Notes != "Check Redis pool\n\nAgent verified fix" {
		t.Fatalf("unexpected notes: %q", updated.Notes)
	}

	// List filtered by parent space "work" and tag "bug"
	rawList := executeCLI(t, repo, "list", "--space", "work", "-t", "bug", "--json")
	var listed []taskJSON
	if err := json.Unmarshal([]byte(rawList), &listed); err != nil || len(listed) != 1 {
		t.Fatalf("expected 1 filtered task, got %d (%v)\n%s", len(listed), err, rawList)
	}

	// Search matches Notes content
	rawSearch := executeCLI(t, repo, "search", "verified fix", "--json")
	var searched []taskJSON
	if err := json.Unmarshal([]byte(rawSearch), &searched); err != nil || len(searched) != 1 {
		t.Fatalf("expected search to match notes, got %d (%v)", len(searched), err)
	}

	// Spaces & Tags commands
	spacesOut := executeCLI(t, repo, "spaces", "--json")
	if !strings.Contains(spacesOut, `"space": "work/iam"`) {
		t.Fatalf("unexpected spaces output: %s", spacesOut)
	}
	tagsOut := executeCLI(t, repo, "tags", "--space", "work", "--json")
	if !strings.Contains(tagsOut, `"tag": "bug"`) {
		t.Fatalf("unexpected tags output: %s", tagsOut)
	}

	// Delete (archive) via UID + restore via UID
	delOut := executeCLI(t, repo, "delete", created.UID, "--yes", "--json")
	if !strings.Contains(delOut, created.UID) {
		t.Fatalf("expected archived_uid in delete JSON, got %s", delOut)
	}
	restoreOut := executeCLI(t, repo, "restore", created.UID, "-s", "backlog", "--json")
	if !strings.Contains(restoreOut, `"status": "backlog"`) {
		t.Fatalf("expected restored backlog task, got %s", restoreOut)
	}
	// Default list hides backlog; -s backlog and --all include it
	defaultList := executeCLI(t, repo, "list", "--json")
	if strings.Contains(defaultList, created.UID) {
		t.Fatalf("default list must hide backlog task:\n%s", defaultList)
	}
	backlogList := executeCLI(t, repo, "list", "-s", "backlog", "--json")
	if !strings.Contains(backlogList, created.UID) {
		t.Fatalf("list -s backlog must include backlog task:\n%s", backlogList)
	}
	allList := executeCLI(t, repo, "list", "--all", "--json")
	if !strings.Contains(allList, created.UID) {
		t.Fatalf("list --all must include backlog task:\n%s", allList)
	}
}

func TestCLI_BindAndHereFlag(t *testing.T) {
	repo := &testConfigRepo{cfg: repository.Config{StorageRoot: t.TempDir()}}
	projectDir := t.TempDir()
	subDir := filepath.Join(projectDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	origWD, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(origWD) })
	if err := os.Chdir(subDir); err != nil {
		t.Fatal(err)
	}

	// Unbound directory returns structured unbound_directory error
	_, stderr, err := executeCLIRaw(repo, Dependencies{}, "list", "--here", "--json")
	if err == nil {
		t.Fatal("expected error for unbound directory")
	}
	var env errorEnvelope
	if uerr := json.Unmarshal([]byte(stderr), &env); uerr != nil {
		t.Fatalf("expected JSON error on stderr, got %q (%v)", stderr, uerr)
	}
	if env.Error.Code != string(domain.ErrCodeUnboundDirectory) {
		t.Fatalf("expected code %s, got %q", domain.ErrCodeUnboundDirectory, env.Error.Code)
	}

	// Bind projectDir -> work/iam, then --here works from subDir
	executeCLI(t, repo, "bind", "work/iam", projectDir)
	createdRaw := executeCLI(t, repo, "create", "Scoped task", "--here", "--json")
	var created taskJSON
	if err := json.Unmarshal([]byte(createdRaw), &created); err != nil {
		t.Fatal(err)
	}
	if created.Space != "work/iam" {
		t.Fatalf("expected space work/iam via --here, got %q", created.Space)
	}
}

func TestCLI_AgentModeBlocksDestructiveAndConfigCommands(t *testing.T) {
	repo := &testConfigRepo{cfg: repository.Config{StorageRoot: t.TempDir()}}
	t.Setenv(app.AgentModeEnv, "1")

	// Allowed: create + list + archive
	createdRaw := executeCLI(t, repo, "create", "Agent task", "--json")
	var created taskJSON
	if err := json.Unmarshal([]byte(createdRaw), &created); err != nil {
		t.Fatal(err)
	}
	executeCLI(t, repo, "delete", created.UID, "--yes", "--json")

	// Blocked commands under LAZYTODO_AGENT_MODE=1
	blocked := [][]string{
		{"purge", created.UID, "--yes", "--json"},
		{"purge", "--all", "--yes", "--json"},
		{"config", "set", "storage-root", t.TempDir(), "--json"},
		{"config", "reset", "storage-root", "--json"},
		{"sync", "init", "https://example.com/r.git", "--json"},
		{"sync", "enable", "--json"},
		{"sync", "disable", "--json"},
		{"bind", "work", t.TempDir(), "--json"},
		{"unbind", t.TempDir(), "--json"},
		{"skill", "install", "--json"},
		{"ui", "--json"},
		{"ui", "--here", "--json"},
		{"--ui", "--json"},
	}
	for _, args := range blocked {
		_, stderr, err := executeCLIRaw(repo, Dependencies{}, args...)
		if err == nil {
			t.Fatalf("expected %v to be blocked in agent mode", args)
		}
		var env errorEnvelope
		if uerr := json.Unmarshal([]byte(stderr), &env); uerr != nil {
			t.Fatalf("args %v: expected JSON error on stderr, got %q", args, stderr)
		}
		if env.Error.Code != string(domain.ErrCodeAgentModeForbidden) {
			t.Fatalf("args %v: got error code %q, want %q", args, env.Error.Code, domain.ErrCodeAgentModeForbidden)
		}
	}
}

func TestCLI_UISubcommandPassesInitialSpace(t *testing.T) {
	repo := &testConfigRepo{cfg: repository.Config{StorageRoot: t.TempDir()}}
	var gotSpace string
	_, _, err := executeCLIRaw(repo, Dependencies{
		RunUI: func(_ *app.Engine, initialSpace string) error {
			gotSpace = initialSpace
			return nil
		},
	}, "ui", "--space", "work/iam")
	if err != nil {
		t.Fatalf("ui command failed: %v", err)
	}
	if gotSpace != "work/iam" {
		t.Fatalf("expected initialSpace work/iam, got %q", gotSpace)
	}
}

func TestCLI_DueAtAndCompletedAtWorkflow(t *testing.T) {
	repo := &testConfigRepo{cfg: repository.Config{StorageRoot: t.TempDir()}}

	// Create overdue date+time task and future date-only task
	rawLate := executeCLI(t, repo, "create", "Past deadline", "--due", "2020-01-15 09:30", "--json")
	var late taskJSON
	if err := json.Unmarshal([]byte(rawLate), &late); err != nil {
		t.Fatalf("unmarshal late: %v", err)
	}
	if late.DueAt != "2020-01-15 09:30" || late.CompletedAt != 0 {
		t.Fatalf("unexpected late task: %+v", late)
	}

	rawFuture := executeCLI(t, repo, "create", "Future task", "--due", "2099-05-01", "--json")
	var future taskJSON
	if err := json.Unmarshal([]byte(rawFuture), &future); err != nil {
		t.Fatalf("unmarshal future: %v", err)
	}
	if future.DueAt != "2099-05-01" {
		t.Fatalf("unexpected future due: %+v", future)
	}

	// --overdue returns only past deadline task
	rawOver := executeCLI(t, repo, "list", "--overdue", "--json")
	var over []taskJSON
	if err := json.Unmarshal([]byte(rawOver), &over); err != nil || len(over) != 1 || over[0].UID != late.UID {
		t.Fatalf("expected 1 overdue task, got %+v (%v)", over, err)
	}

	// --due-before filters accurately
	rawBefore := executeCLI(t, repo, "list", "--due-before", "2021-01-01", "--json")
	var before []taskJSON
	if err := json.Unmarshal([]byte(rawBefore), &before); err != nil || len(before) != 1 || before[0].UID != late.UID {
		t.Fatalf("expected 1 task due before 2021-01-01, got %+v (%v)", before, err)
	}

	// Edit: mark done -> sets completed_at; clear due -> clears due_at
	rawDone := executeCLI(t, repo, "edit", late.UID, "-s", "done", "--clear-due", "--json")
	var doneTask taskJSON
	if err := json.Unmarshal([]byte(rawDone), &doneTask); err != nil {
		t.Fatalf("unmarshal done: %v", err)
	}
	if doneTask.CompletedAt == 0 || doneTask.DueAt != "" {
		t.Fatalf("expected completed_at set and due_at cleared, got %+v", doneTask)
	}

	// Show displays Completed
	showOut := executeCLI(t, repo, "show", late.UID)
	if !strings.Contains(showOut, "Completed:") {
		t.Fatalf("expected Completed in show output:\n%s", showOut)
	}

	// Reopening clears completed_at
	rawReopen := executeCLI(t, repo, "edit", late.UID, "-s", "todo", "--due", "2099-12-31 18:00", "--json")
	var reopened taskJSON
	if err := json.Unmarshal([]byte(rawReopen), &reopened); err != nil {
		t.Fatalf("unmarshal reopen: %v", err)
	}
	if reopened.CompletedAt != 0 || reopened.DueAt != "2099-12-31 18:00" {
		t.Fatalf("expected completed_at cleared and due updated, got %+v", reopened)
	}

	// Conflicting --due and --clear-due rejected
	if _, _, err := executeCLIRaw(repo, Dependencies{}, "edit", late.UID, "--due", "today", "--clear-due", "--json"); err == nil {
		t.Fatal("expected error when combining --due and --clear-due")
	}
}
