package ui

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"go.hung.rocks/lazytodo/internal/app"
	"go.hung.rocks/lazytodo/internal/domain"
	"go.hung.rocks/lazytodo/internal/gitsync"
	"go.hung.rocks/lazytodo/internal/repository"
	repofs "go.hung.rocks/lazytodo/internal/repository/fs"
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
		case "ctrl+r":
			msg = tea.KeyMsg{Type: tea.KeyCtrlR}
		case "ctrl+d":
			msg = tea.KeyMsg{Type: tea.KeyCtrlD}
		case "ctrl+u":
			msg = tea.KeyMsg{Type: tea.KeyCtrlU}
		case "pgdown":
			msg = tea.KeyMsg{Type: tea.KeyPgDown}
		case "pgup":
			msg = tea.KeyMsg{Type: tea.KeyPgUp}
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

	// 3. Help modal (wide 2-col and narrow 1-col) displays version/build info
	eng.SetBuildInfo(app.BuildInfo{Version: "v2.1.0", Commit: "abc1234", Platform: "darwin/arm64"})
	m.width, m.height = 120, 30
	m, _ = pressKeys(m, "?")
	helpView := ansi.Strip(m.View())
	if !strings.Contains(helpView, "Keyboard shortcuts") || !strings.Contains(helpView, "lazytodo v2.1.0 (abc1234)") {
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

func TestUI_AutoReloadOnExternalDiskChangeAndCtrlR(t *testing.T) {
	m, eng, tasksPath := newTestModel(t, false)
	t1, _ := eng.Create(app.CreateInput{Content: "Original", Status: domain.TaskStatusTodo})
	m.reloadFromStore(false)

	// Open detail on t1, then simulate an external CLI updating t1 and adding t2
	m, _ = pressKeys(m, "enter")
	if m.overlay != overlayDetail {
		t.Fatalf("expected overlayDetail, got %v", m.overlay)
	}

	store := repofs.NewTaskStoreAt(tasksPath)
	disk, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	disk.Tasks[domain.TaskStatusTodo][0].Content = "Updated by CLI"
	disk.Tasks[domain.TaskStatusTodo][0].UpdatedAt = time.Now().Unix()
	disk.Tasks[domain.TaskStatusTodo] = append(disk.Tasks[domain.TaskStatusTodo], domain.Task{
		ID: "2", UID: "external-cli-uid", Content: "Added by agent", Status: domain.TaskStatusTodo, CreatedAt: time.Now().Unix(),
	})
	disk.NextID = 3
	if err := store.Save(disk); err != nil {
		t.Fatal(err)
	}
	// Bump mtime explicitly so fast filesystems with 1s granularity still differ.
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(tasksPath, future, future)

	next, _ := m.Update(filePollMsg{})
	m = next.(Model)
	if m.totalActiveCount() != 2 {
		t.Fatalf("expected auto-reload to load 2 tasks, got %d", m.totalActiveCount())
	}
	if m.detail.task.Content != "Updated by CLI" {
		t.Fatalf("open detail overlay did not refresh on external update: got %q", m.detail.task.Content)
	}
	if !strings.Contains(m.toast.message, "Reloaded 2 external update") {
		t.Fatalf("expected external reload toast, got %+v", m.toast)
	}

	// Verify ctrl+r reloads cleanly even without git sync
	m, _ = pressKeys(m, "esc", "ctrl+r")
	if !strings.Contains(m.toast.message, "Reloaded") {
		t.Fatalf("expected ctrl+r reload toast, got %+v", m.toast)
	}
	_ = t1
}

func TestUI_DetailAndHelpScrollClampingAndFastKeys(t *testing.T) {
	m, eng, _ := newTestModel(t, false)
	var noteLines []string
	for i := 1; i <= 40; i++ {
		noteLines = append(noteLines, fmt.Sprintf("Detail note line %02d", i))
	}
	tk, _ := eng.Create(app.CreateInput{
		Content: "Long note task",
		Notes:   strings.Join(noteLines, "\n"),
		Status:  domain.TaskStatusTodo,
	})
	m.reloadFromStore(false)
	m.width, m.height = 90, 24

	// Open Detail and overshoot down with 60 'j' presses
	m, _ = pressKeys(m, "enter")
	for range 60 {
		m, _ = pressKeys(m, "j")
	}
	_, _, _, _, maxSc, _, _, _ := m.detail.metrics(m.width, m.height)
	if maxSc <= 0 {
		t.Fatalf("expected positive maxScroll for 40-line notes, got %d", maxSc)
	}
	if m.detail.scroll != maxSc {
		t.Fatalf("detail.scroll must clamp to maxScroll=%d, got %d", maxSc, m.detail.scroll)
	}
	// Single 'k' must immediately move up by 1 (not stuck in overscrolled state!)
	m, _ = pressKeys(m, "k")
	if m.detail.scroll != maxSc-1 {
		t.Fatalf("expected single k to scroll to %d, got %d", maxSc-1, m.detail.scroll)
	}
	// g -> top, G -> bottom, ctrl+u -> up by pageStep, ctrl+d -> down
	m, _ = pressKeys(m, "g")
	if m.detail.scroll != 0 {
		t.Fatalf("g should jump to top, got %d", m.detail.scroll)
	}
	m, _ = pressKeys(m, "G")
	if m.detail.scroll != maxSc {
		t.Fatalf("G should jump to bottom %d, got %d", maxSc, m.detail.scroll)
	}
	m, _ = pressKeys(m, "ctrl+u")
	if m.detail.scroll >= maxSc {
		t.Fatalf("ctrl+u should scroll up from bottom, got %d", m.detail.scroll)
	}
	// Toggle done directly from Detail via space, then defer to backlog via b
	m, _ = pressKeys(m, " ")
	got, _ := eng.Get(tk.UID)
	if got.Status != domain.TaskStatusDone || m.detail.task.Status != domain.TaskStatusDone {
		t.Fatalf("space in Detail should mark task Done, got %v / %v", got.Status, m.detail.task.Status)
	}
	m, _ = pressKeys(m, "b")
	got, _ = eng.Get(tk.UID)
	if got.Status != domain.TaskStatusBacklog || m.detail.task.Status != domain.TaskStatusBacklog {
		t.Fatalf("b in Detail should defer task to Backlog, got %v / %v", got.Status, m.detail.task.Status)
	}
	m, _ = pressKeys(m, "esc")

	// Narrow Help modal scroll clamping
	m.width, m.height = 80, 18
	m, _ = pressKeys(m, "?")
	for range 50 {
		m, _ = pressKeys(m, "j")
	}
	hMax := helpMaxScroll(m.theme, m.keys, m.width, m.height)
	if m.helpScroll != hMax {
		t.Fatalf("helpScroll must clamp to %d, got %d", hMax, m.helpScroll)
	}
	m, _ = pressKeys(m, "g")
	if m.helpScroll != 0 {
		t.Fatalf("g in Help should return to 0, got %d", m.helpScroll)
	}
}

func setTestGitIdentity(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
}

func TestUI_SettingsGeneralBindingsAndGitSync(t *testing.T) {
	setTestGitIdentity(t)
	baseDir := t.TempDir()
	t.Setenv("LAZYTODO_DIR", baseDir)
	m, eng, _ := newTestModel(t, false)
	eng.SetBuildInfo(app.BuildInfo{Version: "v2.0.0", Commit: "deadbee", Go: "go1.24.2", Platform: "darwin/arm64"})
	_, _ = eng.Create(app.CreateInput{Content: "Sync me", Status: domain.TaskStatusTodo})
	m.reloadFromStore(false)

	// 1. Open Settings via ',' -> General tab shows version & toggles layout via 'v'
	m, _ = pressKeys(m, ",")
	if m.overlay != overlaySettings || m.settings.tab != settingsTabGeneral {
		t.Fatalf("expected Settings General tab, got overlay=%v tab=%v", m.overlay, m.settings.tab)
	}
	genView := ansi.Strip(m.View())
	for _, want := range []string{"Settings & Git Sync", "v2.0.0 (deadbee)", "Horizontal"} {
		if !strings.Contains(genView, want) {
			t.Fatalf("missing %q in General tab:\n%s", want, genView)
		}
	}
	m, _ = pressKeys(m, "v")
	if !m.vertical {
		t.Fatal("pressing v in General settings should toggle vertical layout")
	}

	// 2. Switch to Bindings tab via '2', bind cwd -> work/iam, then unbind via 'd'
	m, _ = pressKeys(m, "2")
	if m.settings.tab != settingsTabBindings {
		t.Fatalf("expected Bindings tab, got %v", m.settings.tab)
	}
	m, _ = pressKeys(m, "a")
	m.settings.singleInput.SetValue("work/iam")
	m, _ = pressKeys(m, "enter")
	if len(m.settings.bindings) != 1 || m.settings.bindings[0].Space != "work/iam" {
		t.Fatalf("expected 1 binding to work/iam, got %+v (err=%q)", m.settings.bindings, m.settings.errMsg)
	}
	m, _ = pressKeys(m, "d")
	if len(m.settings.bindings) != 0 {
		t.Fatalf("expected binding removed after 'd', got %+v", m.settings.bindings)
	}

	// 3. Switch to Git Sync tab via '3' -> must fetch git status asynchronously via Cmd
	var cmd tea.Cmd
	m, cmd = pressKeys(m, "3")
	if m.settings.tab != settingsTabGit {
		t.Fatalf("expected Git Sync tab, got %v", m.settings.tab)
	}
	if cmd == nil {
		t.Fatal("expected async fetchSyncStatusCmd when entering Git Sync tab")
	}
	next, _ := m.Update(cmd())
	m = next.(Model)
	if _, err := exec.LookPath("git"); err == nil {
		bareRepo := filepath.Join(t.TempDir(), "remote.git")
		if out, err := exec.Command("git", "init", "--bare", bareRepo).CombinedOutput(); err != nil {
			t.Fatalf("git init --bare: %v (%s)", err, out)
		}
		syncDir := filepath.Join(t.TempDir(), "sync-local")
		m, _ = pressKeys(m, "i")
		if m.settings.subMode != smSyncInit {
			t.Fatalf("expected smSyncInit, got %v", m.settings.subMode)
		}
		m.settings.initURL.SetValue(bareRepo)
		m.settings.initBranch.SetValue("main")
		m.settings.initPath.SetValue(syncDir)
		m, cmd = pressKeys(m, "ctrl+s")
		if cmd == nil {
			t.Fatal("expected async sync init cmd")
		}
		if !m.settings.syncBusy {
			t.Fatal("expected syncBusy=true while init is in flight")
		}
		// Esc must be blocked while init is running
		m, _ = pressKeys(m, "esc")
		if m.overlay != overlaySettings {
			t.Fatalf("esc must not close settings while syncBusy, got overlay=%v", m.overlay)
		}
		resMsg := cmd()
		next, statusCmd := m.Update(resMsg)
		m = next.(Model)
		if statusCmd != nil {
			next, _ = m.Update(statusCmd())
			m = next.(Model)
		}
		if m.settings.errMsg != "" || !m.settings.syncSnap.Enabled {
			t.Fatalf("git sync init failed: err=%q snap=%+v", m.settings.errMsg, m.settings.syncSnap)
		}
		// Toggle disable and re-enable via 't' (must run asynchronously under syncBusy)
		m, cmd = pressKeys(m, "t")
		if cmd == nil || !m.settings.syncBusy {
			t.Fatalf("expected async cmd + syncBusy when toggling sync off, cmd=%v busy=%v", cmd != nil, m.settings.syncBusy)
		}
		next, statusCmd = m.Update(cmd())
		m = next.(Model)
		if statusCmd != nil {
			next, _ = m.Update(statusCmd())
			m = next.(Model)
		}
		if m.settings.syncSnap.Enabled {
			t.Fatal("expected sync disabled after pressing t")
		}
		m, cmd = pressKeys(m, "t")
		if cmd == nil || !m.settings.syncBusy {
			t.Fatalf("expected async cmd + syncBusy when toggling sync on, cmd=%v busy=%v", cmd != nil, m.settings.syncBusy)
		}
		next, statusCmd = m.Update(cmd())
		m = next.(Model)
		if statusCmd != nil {
			next, _ = m.Update(statusCmd())
			m = next.(Model)
		}
		if !m.settings.syncSnap.Enabled {
			t.Fatal("expected sync re-enabled after pressing t")
		}
		// Open sync.log viewer via 'l' and close via 'esc'
		m, _ = pressKeys(m, "l")
		if m.settings.subMode != smSyncLog {
			t.Fatalf("expected smSyncLog after pressing l, got %v", m.settings.subMode)
		}
		logView := ansi.Strip(m.View())
		if !strings.Contains(logView, "sync.log") {
			t.Fatalf("expected sync.log title in viewer:\n%s", logView)
		}
		m, _ = pressKeys(m, "esc")
		if m.settings.subMode != smBrowse {
			t.Fatalf("esc in sync.log should return to Git tab, got %v", m.settings.subMode)
		}
	}
	m, _ = pressKeys(m, "esc")
	if m.overlay != overlayNone {
		t.Fatalf("esc should close settings overlay, got %v", m.overlay)
	}
}

func TestUI_GitSyncMutationDoesNotDeadlockProgram(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	setTestGitIdentity(t)
	baseDir := t.TempDir()
	t.Setenv("LAZYTODO_DIR", baseDir)
	bareRepo := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", bareRepo).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v (%s)", err, out)
	}

	tasksPath := filepath.Join(baseDir, "tasks.jsonl")
	cfgRepo := &memConfigRepo{}
	eng := app.NewEngine(repofs.NewTaskStoreAt(tasksPath), cfgRepo, repofs.NewSettingsStoreFor(tasksPath))
	if _, err := eng.Create(app.CreateInput{Content: "Star me without hanging", Status: domain.TaskStatusTodo}); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.InitSync(app.SyncInitInput{
		URL:    bareRepo,
		Branch: "main",
		Path:   filepath.Join(t.TempDir(), "sync"),
	}); err != nil {
		t.Fatalf("InitSync: %v", err)
	}

	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()

	renderer := lipgloss.NewRenderer(nil)
	renderer.SetColorProfile(termenv.Ascii)
	m := initialModel(eng, "", renderer, lipgloss.Color("#2a2d3e"))
	var p *tea.Program
	m.syncHook = func(gs *gitsync.Service) { makeProgramSyncHook(p)(gs) }
	p = tea.NewProgram(m, tea.WithInput(pr), tea.WithOutput(io.Discard))
	if gs, ok := eng.Syncer().(*gitsync.Service); ok && gs != nil {
		makeProgramSyncHook(p)(gs)
		defer gs.Stop()
	}

	done := make(chan error, 1)
	go func() {
		_, err := p.Run()
		done <- err
	}()

	// Send 's' (star task, triggering persistLocked -> NotifyChangedLocked -> onStatusChange -> p.Send)
	// followed by 'q' (quit). Previously this deadlocked forever on Bubble Tea's unbuffered msgs channel.
	go func() {
		time.Sleep(50 * time.Millisecond)
		_, _ = pw.Write([]byte("s"))
		time.Sleep(80 * time.Millisecond)
		_, _ = pw.Write([]byte("q"))
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("program returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		p.Kill()
		t.Fatal("TUI deadlocked during task mutation with git sync enabled")
	}

	tasks, err := eng.List(domain.TaskFilter{})
	if err != nil || len(tasks) != 1 || !tasks[0].IsStarred {
		t.Fatalf("expected task to be starred after pressing 's', got %+v (%v)", tasks, err)
	}
}

func TestUI_AuditRegressionsExternalPurgeScrollResizeAndNarrow(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv("LAZYTODO_DIR", baseDir)
	m, eng, tasksPath := newTestModel(t, false)
	eng.SetBuildInfo(app.BuildInfo{
		Version:  "v2.1.0",
		Commit:   "1234567",
		Built:    "2026-12-22T10:00:00Z",
		Go:       "go1.24.2",
		Platform: "darwin/arm64",
	})

	// 1. External purge while Detail overlay is open closes Detail cleanly.
	var noteLines []string
	for i := 1; i <= 35; i++ {
		noteLines = append(noteLines, fmt.Sprintf("Long note line %02d", i))
	}
	tk, _ := eng.Create(app.CreateInput{
		Content: "Will be purged externally",
		Notes:   strings.Join(noteLines, "\n"),
		Status:  domain.TaskStatusTodo,
	})
	m.reloadFromStore(false)
	m, _ = pressKeys(m, "enter")
	if m.overlay != overlayDetail {
		t.Fatalf("expected overlayDetail, got %v", m.overlay)
	}

	// 2. Detail scroll after resize shrinking maxScroll: single 'k' must immediately decrement.
	m.width, m.height = 90, 18
	m, _ = pressKeys(m, "G")
	oldScroll := m.detail.scroll
	m.width, m.height = 120, 42
	_, _, _, _, newMax, _, _, _ := m.detail.metrics(m.width, m.height)
	if oldScroll <= newMax {
		t.Fatalf("test setup expected oldScroll (%d) > newMax (%d)", oldScroll, newMax)
	}
	m, _ = pressKeys(m, "k")
	if m.detail.scroll != max(0, newMax-1) {
		t.Fatalf("expected first k after resize to clamp and step to %d, got %d", max(0, newMax-1), m.detail.scroll)
	}

	// Now purge task externally on disk and poll.
	store := repofs.NewTaskStoreAt(tasksPath)
	if err := store.Save(repofs.EmptyTaskData()); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(3 * time.Second)
	_ = os.Chtimes(tasksPath, future, future)
	next, _ := m.Update(filePollMsg{})
	m = next.(Model)
	if m.overlay != overlayNone {
		t.Fatalf("expected Detail to close after external purge, got overlay=%v", m.overlay)
	}
	if !strings.Contains(m.toast.message, "removed externally") {
		t.Fatalf("expected removed externally toast, got %+v", m.toast)
	}
	_ = tk

	// 3. Help scroll after resize shrinking maxScroll: single 'k' must not stay stuck.
	m.width, m.height = 80, 18
	m, _ = pressKeys(m, "?")
	m, _ = pressKeys(m, "G")
	smallMax := helpMaxScroll(m.theme, m.keys, m.width, m.height)
	m.width, m.height = 120, 30
	tallMax := helpMaxScroll(m.theme, m.keys, m.width, m.height)
	if smallMax <= tallMax {
		t.Fatalf("test setup expected smallMax (%d) > tallMax (%d)", smallMax, tallMax)
	}
	m, _ = pressKeys(m, "k")
	if m.helpScroll != max(0, tallMax-1) {
		t.Fatalf("expected Help first k after resize to land on %d, got %d", max(0, tallMax-1), m.helpScroll)
	}
	// Help modal at width 80 still renders version label cleanly.
	m.width, m.height = 80, 24
	if hv := ansi.Strip(m.View()); !strings.Contains(hv, "v2.1.0") {
		t.Fatalf("expected version label in Help modal at width 80:\n%s", hv)
	}
	m, _ = pressKeys(m, "esc")

	// 4. sync.log opens at exact maxScroll (not len-1), so first 'k' scrolls up immediately.
	logPath, err := repofs.SyncLogPath()
	if err != nil {
		t.Fatal(err)
	}
	var logEntries []string
	for i := 1; i <= 100; i++ {
		logEntries = append(logEntries, fmt.Sprintf("2026-12-22T10:00:%02dZ sync ok #%03d", i%60, i))
	}
	if err := os.WriteFile(logPath, []byte(strings.Join(logEntries, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.width, m.height = 100, 30
	m, _ = pressKeys(m, ",", "3", "l")
	wantMax := m.settings.logMaxScroll(m.width, m.height)
	if m.settings.logScroll != wantMax {
		t.Fatalf("sync.log opened at logScroll=%d, want exact maxScroll=%d", m.settings.logScroll, wantMax)
	}
	m, _ = pressKeys(m, "k")
	if m.settings.logScroll != wantMax-1 {
		t.Fatalf("first k in sync.log should decrement to %d, got %d", wantMax-1, m.settings.logScroll)
	}
	m, _ = pressKeys(m, "esc")

	// 5. Narrow terminal clipping checks (60x16 General, Git, SyncInit & 80x24 wrapping).
	m, _ = pressKeys(m, "1")
	m.width, m.height = 60, 16
	genNarrow := ansi.Strip(m.View())
	if lines := strings.Split(genNarrow, "\n"); len(lines) != 16 {
		t.Fatalf("Settings General at 60x16 expected 16 lines, got %d", len(lines))
	}
	for _, want := range []string{"Settings & Git Sync", "v2.1.0", "╰"} {
		if !strings.Contains(genNarrow, want) {
			t.Fatalf("Settings General at 60x16 clipped %q:\n%s", want, genNarrow)
		}
	}
	m.width, m.height = 80, 24
	m, _ = pressKeys(m, "3")
	gitView := ansi.Strip(m.View())
	if !strings.Contains(gitView, "$LAZYTODO_GIT_TOKEN") || !strings.Contains(gitView, "never saved") {
		t.Fatalf("Git Sync tab at 80x24 clipped token safety note:\n%s", gitView)
	}
}
