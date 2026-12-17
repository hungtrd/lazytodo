package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/hungtrd/lazytodo/internal/app"
	"github.com/hungtrd/lazytodo/internal/domain"
	"github.com/hungtrd/lazytodo/internal/gitsync"
	"github.com/hungtrd/lazytodo/internal/repository"
	repofs "github.com/hungtrd/lazytodo/internal/repository/fs"
	"github.com/muesli/termenv"
)

type memConfigRepo struct {
	cfg repository.Config
}

func (m *memConfigRepo) Load() (repository.Config, error) { return m.cfg, nil }
func (m *memConfigRepo) Save(cfg repository.Config) error { m.cfg = cfg; return nil }

func newTestModel(t *testing.T, noColor bool) (Model, *app.Engine, string) {
	t.Helper()
	dir := t.TempDir()
	tasksPath := filepath.Join(dir, "tasks.jsonl")
	cfgRepo := &memConfigRepo{}
	eng := app.NewEngine(repofs.NewTaskStoreAt(tasksPath), cfgRepo, repofs.NewSettingsStoreFor(tasksPath))

	renderer := lipgloss.NewRenderer(nil)
	if noColor {
		renderer.SetColorProfile(termenv.Ascii)
	} else {
		renderer.SetColorProfile(termenv.ANSI256)
	}
	m := initialModel(eng, "", renderer, lipgloss.Color("#2a2d3e"))
	m.width, m.height = 120, 30
	return m, eng, tasksPath
}

func pressKeys(m Model, keys ...string) (Model, tea.Cmd) {
	var lastCmd tea.Cmd
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case "shift+tab":
			msg = tea.KeyMsg{Type: tea.KeyShiftTab}
		case "ctrl+s":
			msg = tea.KeyMsg{Type: tea.KeyCtrlS}
		case "ctrl+c":
			msg = tea.KeyMsg{Type: tea.KeyCtrlC}
		case "ctrl+n":
			msg = tea.KeyMsg{Type: tea.KeyCtrlN}
		case "ctrl+p":
			msg = tea.KeyMsg{Type: tea.KeyCtrlP}
		case " ":
			msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
		case "left":
			msg = tea.KeyMsg{Type: tea.KeyLeft}
		case "right":
			msg = tea.KeyMsg{Type: tea.KeyRight}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "up":
			msg = tea.KeyMsg{Type: tea.KeyUp}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		next, cmd := m.Update(msg)
		m = next.(Model)
		lastCmd = cmd
	}
	return m, lastCmd
}

func isQuitCmd(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestUI_TypingQInInputsAndOverlaysNeverQuits(t *testing.T) {
	m, eng, _ := newTestModel(t, false)
	_, _ = eng.Create(app.CreateInput{Content: "Initial task", Status: domain.TaskStatusTodo, Space: "work/iam"})
	m.reloadFromStore(false)

	// 1. Typing 'q' in New task form must type 'q', NOT quit
	m, _ = pressKeys(m, "n")
	if m.overlay != overlayEdit {
		t.Fatalf("expected overlayEdit, got %v", m.overlay)
	}
	m, cmd := pressKeys(m, "q", "u", "i", "c", "k", " ", "f", "i", "x")
	if isQuitCmd(cmd) {
		t.Fatal("typing 'q' in New task form quit the app")
	}
	if m.editForm.content.Value() != "quick fix" {
		t.Fatalf("expected 'quick fix' in input, got %q", m.editForm.content.Value())
	}
	m, _ = pressKeys(m, "ctrl+s")
	if m.overlay != overlayNone {
		t.Fatal("ctrl+s did not close New task form")
	}

	// 2. Typing 'q' in Live Filter '/' must not quit
	m, _ = pressKeys(m, "/")
	m, cmd = pressKeys(m, "q", "u", "i", "c", "k")
	if isQuitCmd(cmd) {
		t.Fatal("typing 'q' in live filter quit the app")
	}
	if m.totalFilteredCount() != 1 {
		t.Fatalf("expected 1 match for 'quick', got %d", m.totalFilteredCount())
	}
	m, _ = pressKeys(m, "esc")

	// 3. Typing 'q' in Space Switcher 'p' must not quit
	m, _ = pressKeys(m, "p")
	m, cmd = pressKeys(m, "q")
	if isQuitCmd(cmd) {
		t.Fatal("typing 'q' in space switcher quit the app")
	}
	m, _ = pressKeys(m, "esc")

	// 4. Typing 'q' on base board DOES quit
	_, cmd = pressKeys(m, "q")
	if !isQuitCmd(cmd) {
		t.Fatal("pressing 'q' on base board should quit")
	}
}

func TestUI_ViewportScrollingAndStrictHeightBound(t *testing.T) {
	m, eng, _ := newTestModel(t, false)
	for i := 1; i <= 35; i++ {
		_, _ = eng.Create(app.CreateInput{
			Content: fmt.Sprintf("Task number %02d", i),
			Status:  domain.TaskStatusTodo,
			Space:   "work/iam",
		})
	}
	m.reloadFromStore(false)

	view := ansi.Strip(m.View())
	lines := strings.Split(view, "\n")
	if len(lines) != 30 {
		t.Fatalf("expected exact terminal height 30, got %d", len(lines))
	}
	if !strings.Contains(view, "▼ ") || !strings.Contains(view, "more") {
		t.Fatalf("expected bottom scroll hint in 35-task column:\n%s", view)
	}

	// Move down 30 rows -> top scroll hint "▲ ... above" must appear
	for range 30 {
		m, _ = pressKeys(m, "j")
	}
	scrolled := ansi.Strip(m.View())
	if !strings.Contains(scrolled, "▲ ") || !strings.Contains(scrolled, "above") {
		t.Fatalf("expected top scroll hint after scrolling down:\n%s", scrolled)
	}
}

func TestUI_EditFormPreservesLongMultilineContentAndNotes(t *testing.T) {
	m, eng, _ := newTestModel(t, false)
	longContent := strings.Repeat("abcdefghij", 32) // 320 chars (> 256)
	longNotes := "Line 1\n\nLine 2\nLine 3"
	created, _ := eng.Create(app.CreateInput{
		Content: longContent,
		Notes:   longNotes,
		Status:  domain.TaskStatusTodo,
		Space:   "work/iam",
		Tags:    []string{"bug"},
	})
	m.reloadFromStore(false)

	// Open edit form and save untouched -> must NOT truncate content or notes
	m, _ = pressKeys(m, "e", "ctrl+s")
	got, err := eng.Get(created.UID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Content != longContent || got.Notes != longNotes {
		t.Fatalf("edit truncated content/notes: len=%d notes=%q", len(got.Content), got.Notes)
	}
}

func TestUI_RemoteReloadKeepsCursorByUIDAndShowsToast(t *testing.T) {
	m, eng, tasksPath := newTestModel(t, false)
	t1, _ := eng.Create(app.CreateInput{Content: "First", Status: domain.TaskStatusTodo})
	_, _ = eng.Create(app.CreateInput{Content: "Second", Status: domain.TaskStatusTodo})
	m.reloadFromStore(false)

	// Select t1 specifically
	m.selectedUID[domain.TaskStatusTodo] = t1.UID

	// External remote sync inserts a starred task at top of Todo
	store := repofs.NewTaskStoreAt(tasksPath)
	disk, _ := store.Load()
	disk.Tasks[domain.TaskStatusTodo] = append(disk.Tasks[domain.TaskStatusTodo], domain.Task{
		ID: "99", UID: "remote-starred-uid", Content: "From agent",
		Status: domain.TaskStatusTodo, IsStarred: true, CreatedAt: 9999999999,
	})
	disk.NextID = 100
	_ = store.Save(disk)

	next, _ := m.Update(storeReloadedMsg{})
	m = next.(Model)
	if sel, ok := m.selectedTask(); !ok || sel.UID != t1.UID {
		t.Fatalf("cursor jumped after remote reload: got %+v, want %s", sel, t1.UID)
	}
	if m.toast.kind != toastRemote || !strings.Contains(m.toast.message, "Synced") {
		t.Fatalf("expected remote update toast, got %+v", m.toast)
	}
}

func TestUI_SpaceSwitcherLiveFilterDetailArchiveConfirmUndoYank(t *testing.T) {
	m, eng, _ := newTestModel(t, false)
	tWork, _ := eng.Create(app.CreateInput{Content: "Work root", Status: domain.TaskStatusTodo, Space: "work"})
	tIAM, _ := eng.Create(app.CreateInput{Content: "Auth timeout", Notes: "Redis pool details", Status: domain.TaskStatusDoing, Space: "work/iam", Tags: []string{"bug", "urgent"}, Starred: true})
	_, _ = eng.Create(app.CreateInput{Content: "Buy bulb", Status: domain.TaskStatusTodo, Space: "home"})
	m.hereSpace = "work/iam"
	m.reloadFromStore(false)

	var yanked string
	m.clipboardWriter = func(s string) error { yanked = s; return nil }

	// Space switcher shows tree and ● here
	m, _ = pressKeys(m, "p")
	swView := ansi.Strip(m.View())
	for _, want := range []string{"Switch space", "All spaces", "Inbox (unassigned)", "work", "iam", "● here"} {
		if !strings.Contains(swView, want) {
			t.Fatalf("missing %q in switcher view:\n%s", want, swView)
		}
	}
	// Filter to "work", apply with Tab (exact) -> only tWork matches (excludes work/iam)
	m, _ = pressKeys(m, "w", "o", "r", "k")
	// Move to exact "work" row if needed (first match after filtering "work" is "work")
	m, _ = pressKeys(m, "tab")
	if m.spaceFilter != "work" || !m.spaceExact {
		t.Fatalf("expected exact space filter 'work', got %q exact=%t", m.spaceFilter, m.spaceExact)
	}
	if m.totalFilteredCount() != 1 || m.filtered[domain.TaskStatusTodo][0].UID != tWork.UID {
		t.Fatalf("exact space filter should only include work root, got %d", m.totalFilteredCount())
	}

	// Reset to All spaces
	m.spaceFilter = ""
	m.spaceExact = false
	m.recomputeFiltered()

	// Live filter: "/ redis #bug" matches tIAM via Notes + tag
	m, _ = pressKeys(m, "/", "r", "e", "d", "i", "s", " ", "#", "b", "u", "g")
	filterView := ansi.Strip(m.View())
	if !strings.Contains(filterView, "1 / 3 matches") {
		t.Fatalf("expected '1 / 3 matches' in filter bar:\n%s", filterView)
	}
	// Press Enter to keep filter, switch to Doing, open Detail
	m, _ = pressKeys(m, "enter", "l", "enter")
	if m.overlay != overlayDetail {
		t.Fatalf("expected overlayDetail, got %v", m.overlay)
	}
	detView := ansi.Strip(m.View())
	for _, want := range []string{"Task #" + tIAM.ID, "uid " + tIAM.UID, "Redis pool details", "work/iam", "#bug #urgent"} {
		if !strings.Contains(detView, want) {
			t.Fatalf("missing %q in detail view:\n%s", want, detView)
		}
	}
	// Yank from detail
	m, _ = pressKeys(m, "y")
	if yanked != "Auth timeout" {
		t.Fatalf("expected yanked content, got %q", yanked)
	}
	m, _ = pressKeys(m, "Y")
	if yanked != tIAM.ID {
		t.Fatalf("expected yanked id %q, got %q", tIAM.ID, yanked)
	}

	// Archive from detail, then Undo via 'u'
	m, _ = pressKeys(m, "d")
	if m.overlay != overlayNone || !strings.Contains(m.toast.message, "press u to undo") {
		t.Fatalf("expected archive undo toast, got overlay=%v toast=%+v", m.overlay, m.toast)
	}
	m, _ = pressKeys(m, "u")
	restored, _ := eng.Get(tIAM.UID)
	if restored.Status != domain.TaskStatusDoing {
		t.Fatalf("undo did not restore task to Doing, got %v", restored.Status)
	}

	// Clear filter, archive tIAM again, open Archive view 'A', open Confirm Purge 'P', cancel then confirm
	m, _ = pressKeys(m, "esc", "d", "A")
	if m.view != viewArchive {
		t.Fatal("expected viewArchive")
	}
	archView := ansi.Strip(m.View())
	if !strings.Contains(archView, "Archived 1") || !strings.Contains(archView, "Auth timeout") {
		t.Fatalf("unexpected archive view:\n%s", archView)
	}
	m, _ = pressKeys(m, "P")
	if m.overlay != overlayConfirmPurge {
		t.Fatal("expected overlayConfirmPurge")
	}
	confirmView := ansi.Strip(m.View())
	if !strings.Contains(confirmView, "Purge task") || !strings.Contains(confirmView, "default: Cancel") {
		t.Fatalf("unexpected confirm modal:\n%s", confirmView)
	}
	// Pressing Enter defaults to Cancel!
	m, _ = pressKeys(m, "enter")
	if _, err := eng.Get(tIAM.UID); err != nil {
		t.Fatal("enter on confirm purge should default to Cancel")
	}
	// Pressing 'P' then 'y' permanently purges
	m, _ = pressKeys(m, "P", "y")
	if _, err := eng.Get(tIAM.UID); err == nil {
		t.Fatal("expected task to be permanently purged after 'y'")
	}
}

func TestUI_StatesNoColorHelpAndTooSmall(t *testing.T) {
	// 1. Empty board state
	m, eng, _ := newTestModel(t, false)
	emptyView := ansi.Strip(m.View())
	if !strings.Contains(emptyView, "No tasks yet.") || !strings.Contains(emptyView, "0 tasks") {
		t.Fatalf("unexpected empty board view:\n%s", emptyView)
	}

	// 2. Too-small fallback (< 60 × 16)
	m.width, m.height = 56, 14
	smallView := ansi.Strip(m.View())
	if !strings.Contains(smallView, "Terminal too small") || !strings.Contains(smallView, "current 56 × 14") {
		t.Fatalf("unexpected too-small fallback:\n%s", smallView)
	}

	// 3. Help modal (wide 2-col and narrow 1-col)
	m.width, m.height = 120, 30
	m, _ = pressKeys(m, "?")
	helpView := ansi.Strip(m.View())
	if !strings.Contains(helpView, "Keyboard shortcuts") || !strings.Contains(helpView, "from keymap.go") {
		t.Fatalf("unexpected help modal:\n%s", helpView)
	}
	m, _ = pressKeys(m, "esc")

	// 4. Offline / sync error state
	next, _ := m.Update(syncStatusMsg{status: gitsync.Status{State: gitsync.StateError, Message: "push rejected"}})
	m = next.(Model)
	if m.toast.kind != toastError || !strings.Contains(m.toast.message, "push rejected") {
		t.Fatalf("expected sticky error toast, got %+v", m.toast)
	}
	m, _ = pressKeys(m, "esc")
	if m.toast.kind != toastNone {
		t.Fatal("esc should dismiss sticky error toast")
	}

	// 5. NO_COLOR=1 uses ThickBorder on focused column and [space] brackets
	mNC, engNC, _ := newTestModel(t, true)
	_, _ = engNC.Create(app.CreateInput{Content: "No color test", Status: domain.TaskStatusTodo, Space: "work/iam"})
	mNC.reloadFromStore(false)
	ncView := mNC.View()
	if !strings.Contains(ncView, "┏━") || !strings.Contains(ncView, "[iam]") {
		t.Fatalf("NO_COLOR=1 should use ThickBorder and [iam] brackets:\n%s", ncView)
	}

	// 6. Vertical layout at 80×24 hides exact filtered Space pill
	_, _ = eng.Create(app.CreateInput{Content: "IAM vertical", Status: domain.TaskStatusTodo, Space: "work/iam", Tags: []string{"bug"}})
	m.width, m.height = 80, 24
	m.spaceFilter = "work/iam"
	m.reloadFromStore(false)
	vertView := ansi.Strip(m.View())
	if !strings.Contains(vertView, "[work/iam ▾]") || !strings.Contains(vertView, "#bug") {
		t.Fatalf("unexpected 80x24 vertical view:\n%s", vertView)
	}
}

func TestUI_EditFormConfirmDiscardOnEsc(t *testing.T) {
	m, eng, _ := newTestModel(t, false)
	created, _ := eng.Create(app.CreateInput{Content: "Existing task", Status: domain.TaskStatusTodo, Space: "work"})
	m.reloadFromStore(false)

	// 1. New form untouched: Esc closes immediately without confirmation
	m, _ = pressKeys(m, "n", "esc")
	if m.overlay != overlayNone {
		t.Fatalf("untouched new form should close immediately on esc, got overlay=%v", m.overlay)
	}

	// 2. New form modified: Esc asks confirmation, n/esc/enter keeps editing, y discards
	m, _ = pressKeys(m, "n", "d", "r", "a", "f", "t", "esc")
	if m.overlay != overlayEdit || !m.editForm.confirmDiscard {
		t.Fatalf("modified new form should prompt confirmDiscard on esc: overlay=%v confirm=%t", m.overlay, m.editForm.confirmDiscard)
	}
	confirmView := ansi.Strip(m.View())
	if !strings.Contains(confirmView, "Discard") || !strings.Contains(confirmView, "Keep editing") {
		t.Fatalf("expected discard confirmation modal in view:\n%s", confirmView)
	}
	// Cancel discard -> back to editing with draft preserved
	m, _ = pressKeys(m, "n")
	if m.overlay != overlayEdit || m.editForm.confirmDiscard || m.editForm.content.Value() != "draft" {
		t.Fatalf("cancelling discard should keep editing draft, got overlay=%v confirm=%t val=%q", m.overlay, m.editForm.confirmDiscard, m.editForm.content.Value())
	}
	// Esc again -> y discards
	m, _ = pressKeys(m, "esc", "y")
	if m.overlay != overlayNone {
		t.Fatalf("confirming discard with y should close form, got overlay=%v", m.overlay)
	}
	if m.totalActiveCount() != 1 {
		t.Fatalf("discarded new task must not be saved, count=%d", m.totalActiveCount())
	}

	// 3. Edit form untouched: Esc closes immediately
	m, _ = pressKeys(m, "e", "esc")
	if m.overlay != overlayNone {
		t.Fatalf("untouched edit form should close immediately on esc, got overlay=%v", m.overlay)
	}

	// 4. Edit form modified: Esc prompts, esc keeps editing, Esc -> y discards without saving
	m, _ = pressKeys(m, "e", "!", "esc")
	if m.overlay != overlayEdit || !m.editForm.confirmDiscard {
		t.Fatalf("modified edit form should prompt confirmDiscard on esc")
	}
	m, _ = pressKeys(m, "esc")
	if m.overlay != overlayEdit || m.editForm.confirmDiscard || m.editForm.content.Value() != "Existing task!" {
		t.Fatalf("pressing esc on discard prompt should keep editing")
	}
	m, _ = pressKeys(m, "esc", "y")
	if m.overlay != overlayNone {
		t.Fatalf("confirming discard should close edit form")
	}
	got, _ := eng.Get(created.UID)
	if got.Content != "Existing task" {
		t.Fatalf("discarded edit modified stored task: got %q", got.Content)
	}

	// 5. Ctrl+S from confirmDiscard still saves cleanly
	m, _ = pressKeys(m, "e", "!", "esc", "ctrl+s")
	if m.overlay != overlayNone {
		t.Fatalf("ctrl+s during confirmDiscard should save and close")
	}
	got, _ = eng.Get(created.UID)
	if got.Content != "Existing task!" {
		t.Fatalf("expected saved edit 'Existing task!', got %q", got.Content)
	}
}

func TestUI_BacklogViewDeferPromoteUndoAndCreate(t *testing.T) {
	m, eng, _ := newTestModel(t, false)
	t1, _ := eng.Create(app.CreateInput{Content: "Defer me later", Status: domain.TaskStatusTodo, Space: "work/iam", Tags: []string{"idea"}})
	_, _ = eng.Create(app.CreateInput{Content: "Keep active", Status: domain.TaskStatusDoing, Space: "work/iam"})
	m.reloadFromStore(false)

	// 1. Press 'b' on board to defer t1 to Backlog
	m, _ = pressKeys(m, "b")
	got, _ := eng.Get(t1.UID)
	if got.Status != domain.TaskStatusBacklog {
		t.Fatalf("pressing 'b' should move task to backlog, got %v", got.Status)
	}
	boardView := ansi.Strip(m.View())
	if !strings.Contains(boardView, "1 backlog") {
		t.Fatalf("expected '1 backlog' in board header:\n%s", boardView)
	}

	// 2. Press 'u' to undo defer -> back to Todo
	m, _ = pressKeys(m, "u")
	got, _ = eng.Get(t1.UID)
	if got.Status != domain.TaskStatusTodo {
		t.Fatalf("undo should restore deferred task to Todo, got %v", got.Status)
	}

	// 3. Defer again, press 'B' to open Backlog View
	m, _ = pressKeys(m, "b", "B")
	if m.view != viewBacklog {
		t.Fatalf("expected viewBacklog, got %v", m.view)
	}
	blView := ansi.Strip(m.View())
	for _, want := range []string{"[Backlog]", "Backlog 1", "Defer me later", "work/iam", "#idea"} {
		if !strings.Contains(blView, want) {
			t.Fatalf("missing %q in backlog view:\n%s", want, blView)
		}
	}

	// 4. Press 'n' inside Backlog View -> defaults Status to Backlog
	m, _ = pressKeys(m, "n", "W", "a", "i", "l", "s", " ", "a", "p", "p", "ctrl+s")
	if len(m.filteredBacklog) != 2 {
		t.Fatalf("expected 2 backlog tasks after creating inside Backlog View, got %d", len(m.filteredBacklog))
	}

	// 5. Press 't' to promote selected backlog task to Todo, then 'u' to undo
	sel, ok := m.selectedBacklogTask()
	if !ok {
		t.Fatal("expected selected backlog task")
	}
	m, _ = pressKeys(m, "t")
	promoted, _ := eng.Get(sel.UID)
	if promoted.Status != domain.TaskStatusTodo {
		t.Fatalf("pressing 't' in backlog should promote to Todo, got %v", promoted.Status)
	}
	m, _ = pressKeys(m, "u")
	undone, _ := eng.Get(sel.UID)
	if undone.Status != domain.TaskStatusBacklog {
		t.Fatalf("undoing promote should return task to Backlog, got %v", undone.Status)
	}

	// 6. Press Esc to return to Board
	m, _ = pressKeys(m, "esc")
	if m.view != viewBoard {
		t.Fatalf("esc in Backlog View should return to board, got %v", m.view)
	}
}

func TestUI_DueAtFormBoardDetailAndCompletedAt(t *testing.T) {
	m, eng, _ := newTestModel(t, false)

	// 1. Create a task with due date + HH:MM via New Task form
	m, _ = pressKeys(m, "n")
	m, _ = pressKeys(m, "S", "h", "i", "p", " ", "v", "2")
	// Tab: Content -> Space -> Status -> Star -> Tags -> Due (5 tabs)
	m, _ = pressKeys(m, "tab", "tab", "tab", "tab", "tab")
	if m.editForm.focus != efDue {
		t.Fatalf("expected focus on efDue, got %v", m.editForm.focus)
	}
	// Type invalid due first -> Ctrl+S must keep form open with error
	m, _ = pressKeys(m, "n", "o", "p", "e", "ctrl+s")
	if m.overlay != overlayEdit || m.editForm.errMsg == "" {
		t.Fatalf("invalid due should keep edit form open with error, overlay=%v err=%q", m.overlay, m.editForm.errMsg)
	}
	// Replace with valid overdue date+time and save
	m.editForm.due.SetValue("2020-05-10 14:30")
	m, _ = pressKeys(m, "ctrl+s")
	if m.overlay != overlayNone {
		t.Fatalf("valid due should save and close form, err=%q", m.editForm.errMsg)
	}

	items, err := eng.List(domain.TaskFilter{})
	if err != nil || len(items) != 1 || items[0].DueAt != "2020-05-10 14:30" {
		t.Fatalf("expected created task with DueAt=2020-05-10 14:30, got %+v (%v)", items, err)
	}

	// 2. Board row renders compact due and Detail shows Due + (overdue)
	boardView := ansi.Strip(m.View())
	if !strings.Contains(boardView, "20-05-10") && !strings.Contains(boardView, "2020-05-10") {
		t.Fatalf("expected due date in board row:\n%s", boardView)
	}
	m, _ = pressKeys(m, "enter")
	detView := ansi.Strip(m.View())
	if !strings.Contains(detView, "Due") || !strings.Contains(detView, "2020-05-10 14:30 (overdue)") {
		t.Fatalf("expected overdue Due line in detail view:\n%s", detView)
	}
	m, _ = pressKeys(m, "esc")

	// 3. Editing only Due triggers Esc discard confirmation
	m, _ = pressKeys(m, "e", "tab", "tab", "tab", "tab", "tab")
	m.editForm.due.SetValue("2099-12-31")
	m, _ = pressKeys(m, "esc")
	if m.overlay != overlayEdit || !m.editForm.confirmDiscard {
		t.Fatalf("modifying only Due must trigger confirmDiscard on Esc")
	}
	m, _ = pressKeys(m, "ctrl+s")
	updated, _ := eng.Get(items[0].UID)
	if updated.DueAt != "2099-12-31" {
		t.Fatalf("expected date-only DueAt=2099-12-31, got %q", updated.DueAt)
	}

	// 4. Move Todo -> Doing -> Done sets CompletedAt and displays Completed in Detail
	m, _ = pressKeys(m, "L", "L", "enter")
	doneTask, _ := eng.Get(items[0].UID)
	if doneTask.Status != domain.TaskStatusDone || doneTask.CompletedAt == 0 {
		t.Fatalf("expected Done with CompletedAt set, got %+v", doneTask)
	}
	doneDet := ansi.Strip(m.View())
	if !strings.Contains(doneDet, "Completed ") {
		t.Fatalf("expected Completed timestamp in detail view:\n%s", doneDet)
	}
	m, _ = pressKeys(m, "esc")

	// 5. Backlog view shows DUE column when a backlog task has a due date
	_, _ = eng.Create(app.CreateInput{Content: "Later deadline", Status: domain.TaskStatusBacklog, DueAt: "2099-06-15"})
	m.reloadFromStore(false)
	m, _ = pressKeys(m, "B")
	blView := ansi.Strip(m.View())
	if !strings.Contains(blView, "DUE") || !strings.Contains(blView, "2099-06-15") {
		t.Fatalf("expected DUE column and value in backlog view:\n%s", blView)
	}
}

func TestUI_QARegressionsDetailEditFormBacklogAndNarrow(t *testing.T) {
	m, eng, _ := newTestModel(t, false)
	tk, _ := eng.Create(app.CreateInput{
		Content: "Task to edit",
		Notes:   "Some notes",
		Status:  domain.TaskStatusTodo,
		Space:   "work/iam",
		Tags:    []string{"bug", "urgent"},
		DueAt:   "2026-12-25 14:30",
	})
	_ = eng.Move(tk.UID, domain.TaskStatusDoing)
	_ = eng.Move(tk.UID, domain.TaskStatusDone)
	m.reloadFromStore(false)
	m.focused = domain.TaskStatusDone

	// Bug #1: Detail wraps timestamps cleanly so Completed + Updated are never truncated.
	m.width, m.height = 160, 40
	m, _ = pressKeys(m, "enter")
	detView := ansi.Strip(m.View())
	doneTask, _ := eng.Get(tk.UID)
	wantCompleted := "Completed " + fmtTimestamp(doneTask.CompletedAt)
	for _, want := range []string{"Created ", "Started ", wantCompleted, "Updated "} {
		if !strings.Contains(detView, want) {
			t.Fatalf("Detail truncated timestamp %q:\n%s", want, detView)
		}
	}
	m, _ = pressKeys(m, "esc")

	// Bug #2: Edit form must not render spurious trailing "…" inside inputs that fit.
	m.width, m.height = 120, 30
	m, _ = pressKeys(m, "e")
	editView := ansi.Strip(m.View())
	if strings.Contains(editView, "…") {
		t.Fatalf("Edit form rendered spurious ellipsis on short inputs:\n%s", editView)
	}

	// Bug #6: Edit form at minimum supported size 60x16 must keep Star, ctrl+s, and bottom border.
	m.width, m.height = 60, 16
	narrowEdit := ansi.Strip(m.View())
	if lines := strings.Split(narrowEdit, "\n"); len(lines) != 16 {
		t.Fatalf("expected 16 lines at 60x16, got %d", len(lines))
	}
	for _, want := range []string{"Star", "ctrl+s", "╰"} {
		if !strings.Contains(narrowEdit, want) {
			t.Fatalf("Edit modal at 60x16 clipped %q:\n%s", want, narrowEdit)
		}
	}
	m, _ = pressKeys(m, "esc")

	// Bug #3: Backlog view at narrow widths 78..80 with long DUE must keep notes glyph "≡" visible.
	_, _ = eng.Create(app.CreateInput{
		Content: "Backlog item with notes",
		Notes:   "Has details",
		Status:  domain.TaskStatusBacklog,
		Space:   "work/iam",
		Tags:    []string{"idea", "v2"},
		DueAt:   "2027-01-15 14:30",
	})
	m.reloadFromStore(false)
	m, _ = pressKeys(m, "B")
	for _, w := range []int{78, 79, 80} {
		m.width, m.height = w, 24
		blView := ansi.Strip(m.View())
		if !strings.Contains(blView, glyphNotes) {
			t.Fatalf("Backlog view at width %d clipped notes glyph %q:\n%s", w, glyphNotes, blView)
		}
	}

	// UX: Archive view supports pressing 'B' to jump directly to Backlog view.
	m, _ = pressKeys(m, "A")
	if m.view != viewArchive {
		t.Fatalf("expected viewArchive, got %v", m.view)
	}
	m, _ = pressKeys(m, "B")
	if m.view != viewBacklog {
		t.Fatalf("expected pressing 'B' in Archive view to open Backlog view, got %v", m.view)
	}
	m, _ = pressKeys(m, "esc")

	// UX: Board with 0 active tasks and >=1 backlog task guides user to open Backlog.
	_, _ = eng.Archive(tk.UID)
	m.reloadFromStore(false)
	m.width, m.height = 120, 30
	emptyBoard := ansi.Strip(m.View())
	if !strings.Contains(emptyBoard, "open backlog (1)") || !strings.Contains(emptyBoard, "B backlog") {
		t.Fatalf("expected backlog guidance on board when only backlog tasks exist:\n%s", emptyBoard)
	}
}
