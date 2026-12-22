package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.hung.rocks/lazytodo/internal/domain"
	"go.hung.rocks/lazytodo/internal/repository"
	repofs "go.hung.rocks/lazytodo/internal/repository/fs"
)

type memConfigRepo struct {
	cfg repository.Config
}

func (m *memConfigRepo) Load() (repository.Config, error) { return m.cfg, nil }
func (m *memConfigRepo) Save(cfg repository.Config) error { m.cfg = cfg; return nil }

func newTestEngine(t *testing.T) (*Engine, *memConfigRepo, string) {
	t.Helper()
	dir := t.TempDir()
	tasksPath := filepath.Join(dir, "tasks.jsonl")
	cfgRepo := &memConfigRepo{}
	eng := NewEngine(repofs.NewTaskStoreAt(tasksPath), cfgRepo, repofs.NewSettingsStoreFor(tasksPath))
	eng.now = func() time.Time { return time.Unix(1700000000, 0) }
	return eng, cfgRepo, tasksPath
}

func TestEngine_CreateUpdateLookupByIDAndUID(t *testing.T) {
	eng, _, _ := newTestEngine(t)

	created, err := eng.Create(CreateInput{
		Content: "Review PR #142 with @nam",
		Notes:   "Initial context",
		Status:  domain.TaskStatusTodo,
		Space:   "Work/IAM/",
		Tags:    []string{"#Urgent, backend"},
		Starred: true,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Content != "Review PR #142 with @nam" {
		t.Fatalf("content must remain verbatim, got %q", created.Content)
	}
	if created.Space != "work/iam" {
		t.Fatalf("space=%q want work/iam", created.Space)
	}
	if !slices.Equal(created.Tags, []string{"backend", "urgent"}) {
		t.Fatalf("tags=%v", created.Tags)
	}
	if created.UID == "" {
		t.Fatal("expected non-empty UID")
	}

	// Lookup by short ID, full UID, and 8-char UID prefix
	for _, ref := range []string{created.ID, created.UID, created.UID[:8]} {
		got, err := eng.Get(ref)
		if err != nil || got.UID != created.UID {
			t.Fatalf("Get(%q) = %+v, %v", ref, got, err)
		}
	}

	// Update via UID: append note (plain), add/remove tag, move to doing
	doing := domain.TaskStatusDoing
	updated, err := eng.Update(created.UID, Patch{
		Status:     &doing,
		AppendNote: "Agent checked logs",
		AddTags:    []string{"bug"},
		RemoveTags: []string{"backend"},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.StartedAt == 0 {
		t.Fatal("moving to doing must set StartedAt")
	}
	if updated.Notes != "Initial context\n\nAgent checked logs" {
		t.Fatalf("unexpected notes: %q", updated.Notes)
	}
	if !slices.Equal(updated.Tags, []string{"bug", "urgent"}) {
		t.Fatalf("unexpected tags: %v", updated.Tags)
	}

	// Append note with explicit timestamp
	tsUpdated, err := eng.Update(created.UID, Patch{
		AppendNote:      "PR opened",
		AppendTimestamp: true,
	})
	if err != nil {
		t.Fatalf("update timestamp: %v", err)
	}
	if !strings.Contains(tsUpdated.Notes, "] PR opened") {
		t.Fatalf("expected timestamp prefix in notes, got %q", tsUpdated.Notes)
	}

	// Clear space
	cleared, err := eng.Update(created.UID, Patch{ClearSpace: true})
	if err != nil || cleared.Space != "" {
		t.Fatalf("clear space failed: %+v, %v", cleared, err)
	}
}

func TestEngine_CreateArchivedSetsArchivedAt(t *testing.T) {
	eng, _, _ := newTestEngine(t)
	created, err := eng.Create(CreateInput{
		Content: "Old item",
		Status:  domain.TaskStatusArchived,
	})
	if err != nil {
		t.Fatalf("create archived: %v", err)
	}
	if created.ArchivedAt == 0 {
		t.Fatal("creating with status archived must populate ArchivedAt")
	}
}

func TestEngine_ListFiltersSpacesAndTags(t *testing.T) {
	eng, _, _ := newTestEngine(t)

	_, _ = eng.Create(CreateInput{Content: "IAM login", Notes: "redis timeout", Status: domain.TaskStatusTodo, Space: "work/iam", Tags: []string{"bug", "urgent"}})
	_, _ = eng.Create(CreateInput{Content: "Ops deploy", Status: domain.TaskStatusDoing, Space: "work/ops", Tags: []string{"ops"}})
	_, _ = eng.Create(CreateInput{Content: "Workshop prep", Status: domain.TaskStatusTodo, Space: "workshop", Tags: []string{"bug"}})
	_, _ = eng.Create(CreateInput{Content: "Inbox item", Status: domain.TaskStatusTodo})

	workItems, err := eng.List(domain.TaskFilter{Space: "work"})
	if err != nil || len(workItems) != 2 {
		t.Fatalf("expected 2 items under space 'work' (not workshop), got %d (%v)", len(workItems), err)
	}

	inboxItems, err := eng.List(domain.TaskFilter{Space: domain.SpaceNone})
	if err != nil || len(inboxItems) != 1 || inboxItems[0].Content != "Inbox item" {
		t.Fatalf("expected 1 inbox item, got %+v (%v)", inboxItems, err)
	}

	noteMatches, err := eng.List(domain.TaskFilter{Query: "REDIS"})
	if err != nil || len(noteMatches) != 1 {
		t.Fatalf("expected query to match Notes, got %d (%v)", len(noteMatches), err)
	}

	spaces, err := eng.Spaces()
	if err != nil || len(spaces) != 4 {
		t.Fatalf("expected 4 distinct spaces (including empty), got %+v (%v)", spaces, err)
	}
	tags, err := eng.Tags("work")
	if err != nil || len(tags) != 3 {
		t.Fatalf("expected 3 tags under work, got %+v (%v)", tags, err)
	}
}

func TestEngine_ReloadsOnWritePreventingStaleCacheDataLoss(t *testing.T) {
	eng, _, tasksPath := newTestEngine(t)

	// Simulate TUI initial Load()
	_, err := eng.Create(CreateInput{Content: "local 1", Status: domain.TaskStatusTodo})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Load(); err != nil {
		t.Fatal(err)
	}

	// Simulate background git sync writing a remote task directly to tasks.jsonl
	store := repofs.NewTaskStoreAt(tasksPath)
	disk, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	disk.Tasks[domain.TaskStatusTodo] = append(disk.Tasks[domain.TaskStatusTodo], domain.Task{
		ID:        "2",
		UID:       "remote-alice-uid",
		Content:   "from alice later",
		Status:    domain.TaskStatusTodo,
		CreatedAt: 1700000005,
	})
	disk.NextID = 3
	if err := store.Save(disk); err != nil {
		t.Fatal(err)
	}

	// Now TUI performs another write: must NOT overwrite Alice's task!
	if _, err := eng.Create(CreateInput{Content: "bob follow-up", Status: domain.TaskStatusTodo}); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Get("remote-alice-uid"); err != nil {
		t.Fatalf("remote task was overwritten by stale cache: %v", err)
	}
}

func TestBindingService_BindResolveHereAndUnbind(t *testing.T) {
	cfgRepo := &memConfigRepo{}
	svc := NewBindingService(cfgRepo)

	root := t.TempDir()
	nested := filepath.Join(root, "backend", "api")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.ResolveHere(nested); domain.ErrorCodeOf(err) != domain.ErrCodeUnboundDirectory {
		t.Fatalf("expected unbound_directory, got %v", err)
	}

	entry, err := svc.Bind(root, "Work/IAM")
	if err != nil || entry.Space != "work/iam" {
		t.Fatalf("bind failed: %+v, %v", entry, err)
	}

	space, err := svc.ResolveHere(nested)
	if err != nil || space != "work/iam" {
		t.Fatalf("ResolveHere(%s) = %q, %v", nested, space, err)
	}

	if _, err := svc.Unbind(root); err != nil {
		t.Fatalf("unbind: %v", err)
	}
	if _, err := svc.ResolveHere(nested); domain.ErrorCodeOf(err) != domain.ErrCodeUnboundDirectory {
		t.Fatalf("expected unbound after unbind, got %v", err)
	}
}

func TestAgentModeGuard(t *testing.T) {
	t.Setenv(AgentModeEnv, "")
	if err := CheckAgentAllowed("purge"); err != nil {
		t.Fatalf("unexpected error outside agent mode: %v", err)
	}

	t.Setenv(AgentModeEnv, "1")
	err := CheckAgentAllowed("purge")
	if err == nil || domain.ErrorCodeOf(err) != domain.ErrCodeAgentModeForbidden {
		t.Fatalf("expected agent_mode_forbidden, got %v", err)
	}

	eng, _, _ := newTestEngine(t)
	if _, err := eng.SetStorageRoot("/tmp/x", false); domain.ErrorCodeOf(err) != domain.ErrCodeAgentModeForbidden {
		t.Fatalf("SetStorageRoot should be blocked in agent mode, got %v", err)
	}
	if _, err := eng.ResetStorageRoot(false); domain.ErrorCodeOf(err) != domain.ErrCodeAgentModeForbidden {
		t.Fatalf("ResetStorageRoot should be blocked in agent mode, got %v", err)
	}
	if _, err := eng.SetSyncEnabled(true); domain.ErrorCodeOf(err) != domain.ErrCodeAgentModeForbidden {
		t.Fatalf("SetSyncEnabled should be blocked in agent mode, got %v", err)
	}
	if _, err := eng.InitSync(SyncInitInput{URL: "https://example.com/repo.git"}); domain.ErrorCodeOf(err) != domain.ErrCodeAgentModeForbidden {
		t.Fatalf("InitSync should be blocked in agent mode, got %v", err)
	}
}

func TestConfigService_BlocksChangeWhileSyncEnabledAndCopiesSettings(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv("LAZYTODO_DIR", baseDir)
	cfgRepo := &memConfigRepo{cfg: repository.Config{Git: &repository.GitSync{Enabled: true}}}
	svc := NewConfigService(cfgRepo)

	if _, err := svc.SetStorageRoot(filepath.Join(t.TempDir(), "new"), false); err == nil {
		t.Fatal("expected error when changing storage-root while sync is enabled")
	}

	// Disable sync, create tasks + settings, move root -> both files move
	cfgRepo.cfg.Git.Enabled = false
	tasksPath, _ := repofs.TasksFilePath(cfgRepo.cfg)
	if err := repofs.NewTaskStoreAt(tasksPath).Save(repofs.EmptyTaskData()); err != nil {
		t.Fatal(err)
	}
	vert := true
	if err := repofs.NewSettingsStoreFor(tasksPath).Save(repository.Settings{Vertical: &vert, UpdatedAt: 99}); err != nil {
		t.Fatal(err)
	}

	newRoot := filepath.Join(t.TempDir(), "moved")
	nextCfg, err := svc.SetStorageRoot(newRoot, false)
	if err != nil {
		t.Fatalf("SetStorageRoot: %v", err)
	}
	newTasksPath, _ := repofs.TasksFilePath(nextCfg)
	if _, err := os.Stat(newTasksPath); err != nil {
		t.Fatalf("tasks.jsonl not moved: %v", err)
	}
	if _, err := os.Stat(repofs.SettingsFilePath(newTasksPath)); err != nil {
		t.Fatalf("settings.json not moved: %v", err)
	}
}

func TestEngine_DueAtAndCompletedAtLifecycle(t *testing.T) {
	eng, _, _ := newTestEngine(t)
	loc := time.FixedZone("ICT", 7*3600)
	cur := time.Date(2026, 12, 17, 10, 0, 0, 0, loc)
	eng.now = func() time.Time { return cur }

	// Create with date-only due
	t1, err := eng.Create(CreateInput{
		Content: "Date only",
		Status:  domain.TaskStatusTodo,
		DueAt:   "2026-12-20",
	})
	if err != nil {
		t.Fatalf("create date-only: %v", err)
	}
	if t1.DueAt != "2026-12-20" || t1.CompletedAt != 0 {
		t.Fatalf("unexpected t1: %+v", t1)
	}

	// Create with relative date+time due
	t2, err := eng.Create(CreateInput{
		Content: "Date with time",
		Status:  domain.TaskStatusTodo,
		DueAt:   "today 09:00",
	})
	if err != nil {
		t.Fatalf("create date+time: %v", err)
	}
	if t2.DueAt != "2026-12-17 09:00" {
		t.Fatalf("expected 2026-12-17 09:00, got %q", t2.DueAt)
	}

	// Create directly in done sets CompletedAt
	tDone, err := eng.Create(CreateInput{
		Content: "Already finished",
		Status:  domain.TaskStatusDone,
	})
	if err != nil {
		t.Fatalf("create done: %v", err)
	}
	if tDone.CompletedAt != cur.Unix() {
		t.Fatalf("expected CompletedAt=%d, got %d", cur.Unix(), tDone.CompletedAt)
	}

	// List --overdue and --due-before
	overdue, err := eng.List(domain.TaskFilter{OverdueOnly: true})
	if err != nil || len(overdue) != 1 || overdue[0].UID != t2.UID {
		t.Fatalf("expected only t2 overdue, got %+v (%v)", overdue, err)
	}
	dueSoon, err := eng.List(domain.TaskFilter{DueBefore: "tomorrow"})
	if err != nil || len(dueSoon) != 1 || dueSoon[0].UID != t2.UID {
		t.Fatalf("expected only t2 due before tomorrow, got %+v (%v)", dueSoon, err)
	}

	// Update due and reject conflicting --due + --clear-due
	newDue := "tomorrow 15:30"
	if _, err := eng.Update(t1.UID, Patch{DueAt: &newDue, ClearDue: true}); err == nil {
		t.Fatal("expected error combining DueAt and ClearDue")
	}
	t1, err = eng.Update(t1.UID, Patch{DueAt: &newDue})
	if err != nil || t1.DueAt != "2026-12-18 15:30" {
		t.Fatalf("update due failed: %+v, %v", t1, err)
	}
	t1, err = eng.Update(t1.UID, Patch{ClearDue: true})
	if err != nil || t1.DueAt != "" {
		t.Fatalf("clear due failed: %+v, %v", t1, err)
	}

	// Move to done sets CompletedAt, archive preserves it, restore to todo clears it
	cur = cur.Add(time.Hour)
	doneStatus := domain.TaskStatusDone
	t1, err = eng.Update(t1.UID, Patch{Status: &doneStatus})
	if err != nil || t1.CompletedAt != cur.Unix() {
		t.Fatalf("expected CompletedAt=%d on done, got %+v (%v)", cur.Unix(), t1, err)
	}
	completedTS := t1.CompletedAt

	cur = cur.Add(time.Hour)
	t1, err = eng.Archive(t1.UID)
	if err != nil || t1.CompletedAt != completedTS || t1.ArchivedAt != cur.Unix() {
		t.Fatalf("archive must preserve CompletedAt=%d, got %+v (%v)", completedTS, t1, err)
	}

	cur = cur.Add(time.Hour)
	t1, err = eng.Restore(t1.UID, domain.TaskStatusTodo)
	if err != nil || t1.CompletedAt != 0 {
		t.Fatalf("restore to todo must clear CompletedAt, got %+v (%v)", t1, err)
	}
}
