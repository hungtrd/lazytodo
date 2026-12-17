package fs

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hungtrd/lazytodo/internal/domain"
	"github.com/hungtrd/lazytodo/internal/repository"
)

func TestTaskStoreRoundTripV5(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.jsonl")
	store := NewTaskStoreAt(path)

	data := EmptyTaskData()
	data.NextID = 3
	data.Tasks[domain.TaskStatusDoing] = []domain.Task{{
		ID:        "2",
		UID:       "aabbccdd11223344",
		Content:   "Fix auth timeout",
		Notes:     "Line 1\n\nLine 2",
		Status:    domain.TaskStatusDoing,
		Space:     "work/iam",
		Tags:      []string{"urgent", "bug"},
		IsStarred: true,
		StartedAt: 100,
		CreatedAt: 90,
		UpdatedAt: 110,
	}}
	data.Tasks[domain.TaskStatusTodo] = []domain.Task{{
		ID:        "1",
		UID:       "1122334455667788",
		Content:   "Buy bulbs",
		Status:    domain.TaskStatusTodo,
		Space:     "home",
		CreatedAt: 80,
	}}

	if err := store.Save(data); err != nil {
		t.Fatalf("save: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read raw: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected header + 2 task lines, got %d:\n%s", len(lines), raw)
	}
	if !strings.Contains(lines[0], `"version":5`) {
		t.Fatalf("expected v5 header, got %s", lines[0])
	}
	if !strings.Contains(lines[1], `"id":"1"`) || !strings.Contains(lines[2], `"id":"2"`) {
		t.Fatalf("expected tasks ordered by numeric id, got:\n%s", raw)
	}

	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.Version != repository.CurrentTaskDataVersion || loaded.NextID != 3 {
		t.Fatalf("unexpected header: %+v", loaded)
	}
	got := loaded.Tasks[domain.TaskStatusDoing][0]
	if got.Space != "work/iam" || got.Notes != "Line 1\n\nLine 2" {
		t.Fatalf("unexpected task fields: %+v", got)
	}
	if !slices.Equal(got.Tags, []string{"bug", "urgent"}) {
		t.Fatalf("expected sorted tags, got %v", got.Tags)
	}
}

func TestTaskStoreRejectsUnsupportedSchemaVersions(t *testing.T) {
	for _, header := range []string{`{"version":0,"next_id":1}`, `{"version":4,"next_id":2}`, `{"version":6,"next_id":2}`} {
		path := filepath.Join(t.TempDir(), "tasks.jsonl")
		if err := os.WriteFile(path, []byte(header+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := NewTaskStoreAt(path).Load()
		if err == nil {
			t.Fatalf("expected error for header %s", header)
		}
		if domain.ErrorCodeOf(err) != domain.ErrCodeUnsupportedSchema {
			t.Fatalf("expected unsupported_schema code, got %q (%v)", domain.ErrorCodeOf(err), err)
		}
	}
}

func TestResolveStorageRootTildeExpansion(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)

	gotHome, err := ResolveStorageRoot("~")
	if err != nil || gotHome != filepath.Clean(fakeHome) {
		t.Fatalf("ResolveStorageRoot(~) = %q, %v; want %q", gotHome, err, fakeHome)
	}
	gotSub, err := ResolveStorageRoot("~/tasks-dir")
	if err != nil || gotSub != filepath.Join(fakeHome, "tasks-dir") {
		t.Fatalf("ResolveStorageRoot(~/tasks-dir) = %q, %v", gotSub, err)
	}
}

func TestConfigAndSettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LAZYTODO_DIR", dir)

	cfgStore := NewConfigStore()
	cfg := repository.Config{
		StorageRoot: filepath.Join(dir, "sync"),
		Bindings:    map[string]string{"/tmp/repo": "work/iam"},
	}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	gotCfg, err := cfgStore.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if gotCfg.Bindings["/tmp/repo"] != "work/iam" {
		t.Fatalf("expected binding preserved, got %+v", gotCfg.Bindings)
	}

	vertical := true
	settingsStore := NewSettingsStoreAt(filepath.Join(dir, "settings.json"))
	if err := settingsStore.Save(repository.Settings{Vertical: &vertical, UpdatedAt: 1234}); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	gotSettings, err := settingsStore.Load()
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}
	if gotSettings.Vertical == nil || !*gotSettings.Vertical || gotSettings.UpdatedAt != 1234 {
		t.Fatalf("unexpected settings: %+v", gotSettings)
	}
}
