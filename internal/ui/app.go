package ui

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"go.hung.rocks/lazytodo/internal/app"
	"go.hung.rocks/lazytodo/internal/domain"
	"go.hung.rocks/lazytodo/internal/gitsync"
)

type baseView int

const (
	viewBoard baseView = iota
	viewBacklog
	viewArchive
)

type overlayKind int

const (
	overlayNone overlayKind = iota
	overlayDetail
	overlayEdit
	overlaySwitcher
	overlayHelp
	overlaySettings
	overlayConfirmPurge
	overlayRestorePicker
)

type undoKind int

const (
	undoArchive undoKind = iota
	undoMove
)

type undoEntry struct {
	kind       undoKind
	uid        string
	taskID     string
	prevStatus domain.TaskStatus
}

// Reactive messages pushed from background sync or timers.
type syncStatusMsg struct {
	status gitsync.Status
}

type storeReloadedMsg struct{}

type toastExpireMsg struct {
	seq int
}

type syncDoneMsg struct {
	err error
}

type filePollMsg struct{}

const filePollInterval = time.Second

func pollTasksFileCmd() tea.Cmd {
	return tea.Tick(filePollInterval, func(time.Time) tea.Msg {
		return filePollMsg{}
	})
}

// Model is the root Bubble Tea model for lazytodo v2 TUI.
type Model struct {
	width  int
	height int

	svc   *app.Engine
	theme uiTheme
	keys  uiKeyMap

	// Data snapshots (always refreshed from Engine — never mutated blindly).
	allTasks        map[domain.TaskStatus][]domain.Task
	filtered        map[domain.TaskStatus][]domain.Task
	filteredBacklog []domain.Task
	archivedTasks   []domain.Task

	// Navigation & viewport state (cursor tracked by UID so reloads/moves stay exact).
	view            baseView
	focused         domain.TaskStatus
	selectedUID     map[domain.TaskStatus]string
	scrollOffset    map[domain.TaskStatus]int
	backlogSelUID   string
	backlogScroll   int
	archiveSelUID   string
	archiveScroll   int
	vertical        bool
	hereSpace       string // space bound to cwd (shown as ● here in switcher)
	spaceFilter     string // "", "none", "work", "work/iam"
	spaceExact      bool
	filterRaw       string
	filterEditing   bool
	filterInput     textinput.Model
	overlay         overlayKind
	detail          detailModel
	editForm        editFormModel
	switcher        switcherModel
	settings        settingsModel
	helpScroll      int
	purgeTarget     domain.Task
	restoreTarget   domain.Task
	restorePickIdx  int
	undoStack       []undoEntry
	syncStatus      gitsync.Status
	syncHook        func(*gitsync.Service)
	lastFilePath    string
	lastFileMod     time.Time
	lastFileSize    int64
	lastFileExisted bool
	toast           toastState
	toastSeq        int
	clipboardWriter func(string) error
}

func InitialModel(svc *app.Engine, initialSpace string) Model {
	return initialModel(svc, initialSpace, lipgloss.DefaultRenderer(), nil)
}

func initialModel(svc *app.Engine, initialSpace string, renderer *lipgloss.Renderer, selBg lipgloss.TerminalColor) Model {
	fi := textinput.New()
	fi.Prompt = ""
	fi.CharLimit = 256

	normSpace, _ := domain.NormalizeSpaceFilter(initialSpace)

	m := Model{
		width:           120,
		height:          30,
		svc:             svc,
		theme:           newUITheme(renderer, selBg),
		keys:            defaultKeyMap(),
		allTasks:        map[domain.TaskStatus][]domain.Task{},
		filtered:        map[domain.TaskStatus][]domain.Task{},
		view:            viewBoard,
		focused:         domain.TaskStatusTodo,
		selectedUID:     map[domain.TaskStatus]string{},
		scrollOffset:    map[domain.TaskStatus]int{},
		spaceFilter:     normSpace,
		filterInput:     fi,
		clipboardWriter: clipboard.WriteAll,
	}

	if v, err := svc.GetLayoutVertical(); err == nil {
		m.vertical = v
	}
	m.hereSpace = svc.ResolveHereSpace("")
	if gs, ok := svc.Syncer().(*gitsync.Service); ok && gs != nil {
		m.syncStatus = gs.Status()
	}
	m.reloadFromStore(false)
	return m
}

func (m Model) Init() tea.Cmd { return pollTasksFileCmd() }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case filePollMsg:
		nextTick := pollTasksFileCmd()
		if m.settings.syncBusy || !m.tasksFileChanged() {
			return m, nextTick
		}
		wasDetail := m.overlay == overlayDetail
		prevDetailID := m.detail.task.ID
		changed := m.reloadFromStore(true)
		var cmds []tea.Cmd
		cmds = append(cmds, nextTick)
		if m.overlay == overlaySettings && m.settings.subMode == smBrowse {
			m.settings.refreshLocal(m.svc)
			if m.settings.tab == settingsTabGit {
				m.settings.syncStatusLoading = true
				cmds = append(cmds, fetchSyncStatusCmd(m.svc))
			}
		}
		if wasDetail && m.overlay == overlayNone {
			cmds = append(cmds, m.setToast(toastRemote, fmt.Sprintf("Task #%s was removed externally", prevDetailID)))
			return m, tea.Batch(cmds...)
		}
		if changed > 0 {
			cmds = append(cmds, m.setToast(toastRemote, fmt.Sprintf("Reloaded %d external update(s)", changed)))
		}
		return m, tea.Batch(cmds...)

	case toastExpireMsg:
		if msg.seq == m.toast.seq && m.toast.kind != toastError {
			m.toast = toastState{}
		}
		return m, nil

	case syncStatusMsg:
		m.syncStatus = msg.status
		var cmds []tea.Cmd
		if m.overlay == overlaySettings && m.settings.tab == settingsTabGit && m.settings.subMode == smBrowse {
			m.settings.syncSnap.State = msg.status.State
			m.settings.syncSnap.LastPush = msg.status.LastPush
			m.settings.syncStatusLoading = true
			cmds = append(cmds, fetchSyncStatusCmd(m.svc))
		}
		if msg.status.State == gitsync.StateError && msg.status.Message != "" {
			m.setToast(toastError, msg.status.Message+" "+glyphDot+" S retry "+glyphDot+" , settings")
		}
		return m, tea.Batch(cmds...)

	case storeReloadedMsg:
		wasDetail := m.overlay == overlayDetail
		prevDetailID := m.detail.task.ID
		changed := m.reloadFromStore(true)
		var cmds []tea.Cmd
		if m.overlay == overlaySettings && m.settings.subMode == smBrowse {
			m.settings.refreshLocal(m.svc)
			if m.settings.tab == settingsTabGit {
				m.settings.syncStatusLoading = true
				cmds = append(cmds, fetchSyncStatusCmd(m.svc))
			}
		}
		if wasDetail && m.overlay == overlayNone {
			cmds = append(cmds, m.setToast(toastRemote, fmt.Sprintf("Task #%s was removed from remote", prevDetailID)))
			return m, tea.Batch(cmds...)
		}
		if changed > 0 {
			cmds = append(cmds, m.setToast(toastRemote, fmt.Sprintf("Synced %d update(s) from remote", changed)))
		}
		return m, tea.Batch(cmds...)

	case syncDoneMsg:
		if msg.err != nil {
			m.setToast(toastError, msg.err.Error()+" "+glyphDot+" S retry")
			return m, nil
		}
		m.reloadFromStore(false)
		return m, m.setToast(toastInfo, "Sync complete")

	case settingsSyncStatusMsg:
		m.settings.syncStatusLoading = false
		if msg.err != nil {
			m.settings.syncSnap.Error = msg.err.Error()
		} else {
			m.settings.syncSnap = msg.snap
		}
		return m, nil

	case settingsSyncActionMsg:
		m.settings.syncBusy = false
		m.settings.syncBusyMsg = ""
		if msg.err != nil {
			m.settings.errMsg = msg.err.Error()
			m.settings.infoMsg = ""
		} else {
			m.settings.errMsg = ""
			switch msg.action {
			case "init", "enable", "set-storage", "reset-storage":
				m.attachSyncCallbacks()
			case "disable":
				m.syncStatus = gitsync.Status{}
			}
			if msg.action != "enable" && msg.action != "disable" {
				m.reloadFromStore(false)
				if v, err := m.svc.GetLayoutVertical(); err == nil {
					m.vertical = v
				}
			}
			switch msg.action {
			case "init":
				m.settings.infoMsg = "Connected git sync repository and synced"
			case "pull":
				m.settings.infoMsg = "Pull complete"
			case "enable":
				m.settings.infoMsg = "Git sync enabled"
			case "disable":
				m.settings.infoMsg = "Git sync disabled"
			case "set-storage":
				m.settings.infoMsg = "Updated storage root"
			case "reset-storage":
				m.settings.infoMsg = "Reset storage root to default"
			default:
				m.settings.infoMsg = "Sync complete"
			}
		}
		m.settings.refreshLocal(m.svc)
		if gs, ok := m.svc.Syncer().(*gitsync.Service); ok && gs != nil {
			m.syncStatus = gs.Status()
		}
		if m.settings.tab == settingsTabGit {
			m.settings.syncStatusLoading = true
			return m, fetchSyncStatusCmd(m.svc)
		}
		return m, nil

	case editorFinishedMsg:
		if m.overlay == overlayEdit {
			return m, m.editForm.update(msg)
		}
		return m, nil

	case tea.KeyMsg:
		if key.Matches(msg, m.keys.ForceQuit) {
			return m, tea.Quit
		}
		// Route keys strictly to the topmost overlay or active input first!
		// `q` NEVER reaches the global quit handler while an overlay or filter input is open.
		if m.overlay != overlayNone {
			return m.updateOverlay(msg)
		}
		if m.filterEditing {
			return m.updateFilterInput(msg)
		}
		if m.view == viewBacklog {
			return m.updateBacklogView(msg)
		}
		if m.view == viewArchive {
			return m.updateArchiveView(msg)
		}
		return m.updateBoardView(msg)
	}
	return m, nil
}

func (m Model) updateOverlay(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.overlay {
	case overlayHelp:
		maxSc := helpMaxScroll(m.theme, m.keys, m.width, m.height)
		step := max(1, (m.height-8)/2)
		switch msg.String() {
		case "esc", "?":
			m.overlay = overlayNone
			m.helpScroll = 0
		case ",":
			m.helpScroll = 0
			m.settings = newSettingsModel(m.svc)
			m.overlay = overlaySettings
		case "j", "down":
			m.helpScroll = min(maxSc, m.helpScroll+1)
		case "k", "up":
			m.helpScroll = max(0, min(maxSc, m.helpScroll)-1)
		case "ctrl+d", "pgdown":
			m.helpScroll = min(maxSc, m.helpScroll+step)
		case "ctrl+u", "pgup":
			m.helpScroll = max(0, min(maxSc, m.helpScroll)-step)
		case "g", "home":
			m.helpScroll = 0
		case "G", "end":
			m.helpScroll = maxSc
		}
		return m, nil

	case overlaySettings:
		return m.updateSettingsOverlay(msg)

	case overlaySwitcher:
		applied, exact, chosen, closed, cmd := m.switcher.update(msg)
		if applied {
			m.spaceFilter = chosen
			m.spaceExact = exact && chosen != "" && chosen != domain.SpaceNone
			m.recomputeFiltered()
			m.resetScrolls()
		}
		if closed {
			m.overlay = overlayNone
		}
		return m, cmd

	case overlayDetail:
		switch msg.String() {
		case "esc":
			m.overlay = overlayNone
		case "j", "down":
			m.detail.scrollBy(1, m.width, m.height)
		case "k", "up":
			m.detail.scrollBy(-1, m.width, m.height)
		case "ctrl+d", "pgdown":
			m.detail.scrollBy(m.detail.pageStep(m.width, m.height), m.width, m.height)
		case "ctrl+u", "pgup":
			m.detail.scrollBy(-m.detail.pageStep(m.width, m.height), m.width, m.height)
		case "g", "home":
			m.detail.scrollToTop()
		case "G", "end":
			m.detail.scrollToBottom(m.width, m.height)
		case "e":
			m.openEditOverlay(m.detail.task, false)
			return m, textinput.Blink
		case " ", "x":
			if m.detail.task.Status != domain.TaskStatusArchived {
				target := domain.TaskStatusDone
				if m.detail.task.Status == domain.TaskStatusDone {
					target = domain.TaskStatusTodo
				}
				return m.moveTaskFromDetail(target)
			}
		case "b":
			if m.detail.task.Status != domain.TaskStatusArchived && m.detail.task.Status != domain.TaskStatusBacklog {
				return m.moveTaskFromDetail(domain.TaskStatusBacklog)
			}
		case "s":
			if err := m.svc.ToggleStar(m.detail.task.UID); err != nil {
				return m, m.setToast(toastError, err.Error())
			}
			m.reloadFromStore(false)
			if fresh, err := m.svc.Get(m.detail.task.UID); err == nil {
				m.detail.task = fresh
			}
		case "H", "[":
			if m.detail.task.Status != domain.TaskStatusArchived && m.detail.task.Status != domain.TaskStatusBacklog {
				return m.moveTaskFromDetail(prevBoardStatus(m.detail.task.Status))
			}
		case "L", "]":
			if m.detail.task.Status == domain.TaskStatusBacklog {
				return m.moveTaskFromDetail(domain.TaskStatusTodo)
			}
			if m.detail.task.Status != domain.TaskStatusArchived {
				return m.moveTaskFromDetail(nextBoardStatus(m.detail.task.Status))
			}
		case "y":
			return m, m.yankTask(m.detail.task, false)
		case "Y":
			return m, m.yankTask(m.detail.task, true)
		case "d", "backspace", "delete":
			if m.detail.task.Status != domain.TaskStatusArchived {
				tk := m.detail.task
				m.overlay = overlayNone
				return m.archiveTask(tk)
			}
		}
		return m, nil

	case overlayEdit:
		cmd := m.editForm.update(msg)
		if m.editForm.cancelled {
			m.overlay = overlayNone
			return m, nil
		}
		if m.editForm.saved {
			return m.commitEditForm()
		}
		return m, cmd

	case overlayConfirmPurge:
		switch msg.String() {
		case "y", "Y":
			tk := m.purgeTarget
			m.overlay = overlayNone
			if _, err := m.svc.Purge(tk.UID); err != nil {
				return m, m.setToast(toastError, err.Error())
			}
			m.reloadFromStore(false)
			return m, m.setToast(toastInfo, fmt.Sprintf("Purged #%s %q", tk.ID, truncateCell(firstLineClean(tk.Content), 32)))
		case "n", "N", "esc", "enter":
			// Default is Cancel (Artboard 09).
			m.overlay = overlayNone
		}
		return m, nil

	case overlayRestorePicker:
		targets := domain.NonArchivedStatuses()
		switch msg.String() {
		case "esc":
			m.overlay = overlayNone
		case "j", "down":
			if m.restorePickIdx < len(targets)-1 {
				m.restorePickIdx++
			}
		case "k", "up":
			if m.restorePickIdx > 0 {
				m.restorePickIdx--
			}
		case "enter":
			tk := m.restoreTarget
			dest := targets[m.restorePickIdx]
			m.overlay = overlayNone
			if _, err := m.svc.Restore(tk.UID, dest); err != nil {
				return m, m.setToast(toastError, err.Error())
			}
			m.reloadFromStore(false)
			return m, m.setToast(toastInfo, fmt.Sprintf("Restored #%s → %s", tk.ID, statusTitle(dest)))
		}
		return m, nil
	}
	return m, nil
}

func (m Model) commitEditForm() (tea.Model, tea.Cmd) {
	if m.editForm.isNew {
		in, err := m.editForm.toCreateInput()
		if err != nil {
			m.editForm.saved = false
			m.editForm.errMsg = err.Error()
			return m, nil
		}
		created, err := m.svc.Create(in)
		if err != nil {
			m.editForm.saved = false
			m.editForm.errMsg = err.Error()
			return m, nil
		}
		m.overlay = overlayNone
		if created.Status == domain.TaskStatusBacklog {
			m.backlogSelUID = created.UID
		} else if created.Status != domain.TaskStatusArchived {
			m.focused = created.Status
			m.selectedUID[created.Status] = created.UID
		}
		m.reloadFromStore(false)
		return m, m.setToast(toastInfo, fmt.Sprintf("Created #%s %q", created.ID, truncateCell(firstLineClean(created.Content), 32)))
	}

	patch, changed, err := m.editForm.toPatch()
	if err != nil {
		m.editForm.saved = false
		m.editForm.errMsg = err.Error()
		return m, nil
	}
	if !changed {
		m.overlay = overlayNone
		return m, nil
	}
	updated, err := m.svc.Update(m.editForm.original.UID, patch)
	if err != nil {
		m.editForm.saved = false
		m.editForm.errMsg = err.Error()
		return m, nil
	}
	m.overlay = overlayNone
	if updated.Status == domain.TaskStatusBacklog {
		m.backlogSelUID = updated.UID
	} else if updated.Status != domain.TaskStatusArchived {
		m.focused = updated.Status
		m.selectedUID[updated.Status] = updated.UID
	}
	m.reloadFromStore(false)
	return m, m.setToast(toastInfo, fmt.Sprintf("Updated #%s", updated.ID))
}

func (m Model) updateFilterInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.filterEditing = false
		m.filterRaw = ""
		m.filterInput.SetValue("")
		m.filterInput.Blur()
		m.recomputeFiltered()
		m.resetScrolls()
		return m, nil
	case "enter":
		m.filterEditing = false
		m.filterRaw = strings.TrimSpace(m.filterInput.Value())
		m.filterInput.Blur()
		m.recomputeFiltered()
		return m, nil
	case "ctrl+n":
		if m.view == viewBacklog {
			m.moveBacklogCursor(1)
		} else {
			m.moveCursor(1)
		}
		return m, nil
	case "ctrl+p":
		if m.view == viewBacklog {
			m.moveBacklogCursor(-1)
		} else {
			m.moveCursor(-1)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.filterRaw = m.filterInput.Value()
	m.recomputeFiltered()
	m.resetScrolls()
	return m, cmd
}

func (m Model) updateBoardView(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.Help):
		m.overlay = overlayHelp
		m.helpScroll = 0
		return m, nil
	case key.Matches(msg, m.keys.Escape):
		if m.toast.kind == toastError {
			m.toast = toastState{}
			return m, nil
		}
		if strings.TrimSpace(m.filterRaw) != "" {
			m.filterRaw = ""
			m.filterInput.SetValue("")
			m.recomputeFiltered()
			m.resetScrolls()
		}
		return m, nil
	case key.Matches(msg, m.keys.Down):
		m.moveCursor(1)
	case key.Matches(msg, m.keys.Up):
		m.moveCursor(-1)
	case key.Matches(msg, m.keys.Top):
		if items := m.filtered[m.focused]; len(items) > 0 {
			m.selectedUID[m.focused] = items[0].UID
			m.scrollOffset[m.focused] = 0
		}
	case key.Matches(msg, m.keys.Bottom):
		if items := m.filtered[m.focused]; len(items) > 0 {
			m.selectedUID[m.focused] = items[len(items)-1].UID
		}
	case key.Matches(msg, m.keys.HalfDown):
		m.moveCursor(max(1, m.mainHeight()/2))
	case key.Matches(msg, m.keys.HalfUp):
		m.moveCursor(-max(1, m.mainHeight()/2))
	case key.Matches(msg, m.keys.Left):
		m.focused = prevBoardStatus(m.focused)
	case key.Matches(msg, m.keys.Right):
		m.focused = nextBoardStatus(m.focused)
	case key.Matches(msg, m.keys.SpaceSwitch):
		m.switcher = newSwitcherModel(m.allNonArchivedFlat(), m.spaceFilter, m.hereSpace)
		m.overlay = overlaySwitcher
		return m, textinput.Blink
	case key.Matches(msg, m.keys.Filter):
		m.filterEditing = true
		m.filterInput.SetValue(m.filterRaw)
		m.filterInput.CursorEnd()
		m.filterInput.Focus()
		return m, textinput.Blink
	case key.Matches(msg, m.keys.BacklogView):
		m.view = viewBacklog
		m.reloadFromStore(false)
		return m, nil
	case key.Matches(msg, m.keys.ArchiveView):
		m.view = viewArchive
		m.reloadFromStore(false)
		return m, nil
	case key.Matches(msg, m.keys.Settings):
		m.settings = newSettingsModel(m.svc)
		m.overlay = overlaySettings
		return m, nil
	case key.Matches(msg, m.keys.ToggleLayout):
		m.vertical = !m.vertical
		if err := m.svc.SetLayoutVertical(m.vertical); err != nil {
			return m, m.setToast(toastError, err.Error())
		}
		return m, nil
	case key.Matches(msg, m.keys.Reload):
		return m, m.triggerManualReload()
	case key.Matches(msg, m.keys.SyncNow):
		return m, m.triggerManualSync()
	case key.Matches(msg, m.keys.New):
		prefillSpace := ""
		if m.spaceFilter != "" && m.spaceFilter != domain.SpaceNone {
			prefillSpace = m.spaceFilter
		}
		m.openEditOverlay(domain.Task{Status: m.focused, Space: prefillSpace}, true)
		return m, textinput.Blink
	case key.Matches(msg, m.keys.Undo):
		return m.performUndo()
	case key.Matches(msg, m.keys.Detail):
		if tk, ok := m.selectedTask(); ok {
			m.detail = detailModel{task: tk}
			m.overlay = overlayDetail
		}
	case key.Matches(msg, m.keys.Edit):
		if tk, ok := m.selectedTask(); ok {
			m.openEditOverlay(tk, false)
			return m, textinput.Blink
		}
	case key.Matches(msg, m.keys.Star):
		if tk, ok := m.selectedTask(); ok {
			if err := m.svc.ToggleStar(tk.UID); err != nil {
				return m, m.setToast(toastError, err.Error())
			}
			m.reloadFromStore(false)
		}
	case key.Matches(msg, m.keys.ToggleDone):
		if tk, ok := m.selectedTask(); ok {
			target := domain.TaskStatusDone
			if tk.Status == domain.TaskStatusDone {
				target = domain.TaskStatusTodo
			}
			return m.moveTaskTo(tk, target)
		}
	case key.Matches(msg, m.keys.ShiftLeft):
		if tk, ok := m.selectedTask(); ok {
			return m.moveTaskTo(tk, prevBoardStatus(tk.Status))
		}
	case key.Matches(msg, m.keys.ShiftRight):
		if tk, ok := m.selectedTask(); ok {
			return m.moveTaskTo(tk, nextBoardStatus(tk.Status))
		}
	case key.Matches(msg, m.keys.BacklogMove):
		if tk, ok := m.selectedTask(); ok {
			return m.deferToBacklog(tk)
		}
	case key.Matches(msg, m.keys.Archive):
		if tk, ok := m.selectedTask(); ok {
			return m.archiveTask(tk)
		}
	case key.Matches(msg, m.keys.Yank):
		if tk, ok := m.selectedTask(); ok {
			return m, m.yankTask(tk, false)
		}
	case key.Matches(msg, m.keys.YankID):
		if tk, ok := m.selectedTask(); ok {
			return m, m.yankTask(tk, true)
		}
	}
	return m, nil
}

func (m Model) updateBacklogView(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "B":
		m.view = viewBoard
		return m, nil
	case "esc":
		if m.toast.kind == toastError {
			m.toast = toastState{}
			return m, nil
		}
		if strings.TrimSpace(m.filterRaw) != "" {
			m.filterRaw = ""
			m.filterInput.SetValue("")
			m.recomputeFiltered()
			m.resetScrolls()
			return m, nil
		}
		m.view = viewBoard
		return m, nil
	case "A":
		m.view = viewArchive
		m.reloadFromStore(false)
		return m, nil
	case "?":
		m.overlay = overlayHelp
		m.helpScroll = 0
		return m, nil
	case ",":
		m.settings = newSettingsModel(m.svc)
		m.overlay = overlaySettings
		return m, nil
	case "ctrl+r":
		return m, m.triggerManualReload()
	case "j", "down":
		m.moveBacklogCursor(1)
	case "k", "up":
		m.moveBacklogCursor(-1)
	case "g":
		if len(m.filteredBacklog) > 0 {
			m.backlogSelUID = m.filteredBacklog[0].UID
			m.backlogScroll = 0
		}
	case "G":
		if len(m.filteredBacklog) > 0 {
			m.backlogSelUID = m.filteredBacklog[len(m.filteredBacklog)-1].UID
		}
	case "ctrl+d":
		m.moveBacklogCursor(max(1, m.mainHeight()/2))
	case "ctrl+u":
		m.moveBacklogCursor(-max(1, m.mainHeight()/2))
	case "p":
		m.switcher = newSwitcherModel(m.allNonArchivedFlat(), m.spaceFilter, m.hereSpace)
		m.overlay = overlaySwitcher
		return m, textinput.Blink
	case "/":
		m.filterEditing = true
		m.filterInput.SetValue(m.filterRaw)
		m.filterInput.CursorEnd()
		m.filterInput.Focus()
		return m, textinput.Blink
	case "S":
		return m, m.triggerManualSync()
	case "n":
		prefillSpace := ""
		if m.spaceFilter != "" && m.spaceFilter != domain.SpaceNone {
			prefillSpace = m.spaceFilter
		}
		m.openEditOverlay(domain.Task{Status: domain.TaskStatusBacklog, Space: prefillSpace}, true)
		return m, textinput.Blink
	case "u":
		return m.performUndo()
	case "enter", "o":
		if tk, ok := m.selectedBacklogTask(); ok {
			m.detail = detailModel{task: tk}
			m.overlay = overlayDetail
		}
	case "e":
		if tk, ok := m.selectedBacklogTask(); ok {
			m.openEditOverlay(tk, false)
			return m, textinput.Blink
		}
	case "s":
		if tk, ok := m.selectedBacklogTask(); ok {
			if err := m.svc.ToggleStar(tk.UID); err != nil {
				return m, m.setToast(toastError, err.Error())
			}
			m.reloadFromStore(false)
		}
	case "t", "L", "]":
		if tk, ok := m.selectedBacklogTask(); ok {
			return m.promoteFromBacklog(tk)
		}
	case "d", "backspace", "delete":
		if tk, ok := m.selectedBacklogTask(); ok {
			return m.archiveTask(tk)
		}
	case "y":
		if tk, ok := m.selectedBacklogTask(); ok {
			return m, m.yankTask(tk, false)
		}
	case "Y":
		if tk, ok := m.selectedBacklogTask(); ok {
			return m, m.yankTask(tk, true)
		}
	}
	return m, nil
}

func (m Model) updateArchiveView(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "A", "esc":
		m.view = viewBoard
		return m, nil
	case "B":
		m.view = viewBacklog
		m.reloadFromStore(false)
		return m, nil
	case "?":
		m.overlay = overlayHelp
		m.helpScroll = 0
		return m, nil
	case ",":
		m.settings = newSettingsModel(m.svc)
		m.overlay = overlaySettings
		return m, nil
	case "ctrl+r":
		return m, m.triggerManualReload()
	case "j", "down":
		m.moveArchiveCursor(1)
	case "k", "up":
		m.moveArchiveCursor(-1)
	case "g":
		if len(m.archivedTasks) > 0 {
			m.archiveSelUID = m.archivedTasks[0].UID
			m.archiveScroll = 0
		}
	case "G":
		if len(m.archivedTasks) > 0 {
			m.archiveSelUID = m.archivedTasks[len(m.archivedTasks)-1].UID
		}
	case "enter", "o":
		if tk, ok := m.selectedArchivedTask(); ok {
			m.detail = detailModel{task: tk}
			m.overlay = overlayDetail
		}
	case "r":
		if tk, ok := m.selectedArchivedTask(); ok {
			if _, err := m.svc.Restore(tk.UID, domain.TaskStatusTodo); err != nil {
				return m, m.setToast(toastError, err.Error())
			}
			m.reloadFromStore(false)
			return m, m.setToast(toastInfo, fmt.Sprintf("Restored #%s → Todo", tk.ID))
		}
	case "R":
		if tk, ok := m.selectedArchivedTask(); ok {
			m.restoreTarget = tk
			m.restorePickIdx = 0
			m.overlay = overlayRestorePicker
		}
	case "P":
		if tk, ok := m.selectedArchivedTask(); ok {
			m.purgeTarget = tk
			m.overlay = overlayConfirmPurge
		}
	}
	return m, nil
}

func (m *Model) openEditOverlay(tk domain.Task, isNew bool) {
	m.editForm = newEditFormModel(tk, isNew, m.theme.renderer, m.theme.selBg)
	m.overlay = overlayEdit
}

func (m Model) moveTaskTo(tk domain.Task, target domain.TaskStatus) (tea.Model, tea.Cmd) {
	if tk.Status == target {
		return m, nil
	}
	prev := tk.Status
	if err := m.svc.Move(tk.UID, target); err != nil {
		return m, m.setToast(toastError, err.Error())
	}
	m.undoStack = append(m.undoStack, undoEntry{kind: undoMove, uid: tk.UID, taskID: tk.ID, prevStatus: prev})
	m.focused = target
	m.selectedUID[target] = tk.UID
	m.reloadFromStore(false)
	return m, nil
}

func (m Model) deferToBacklog(tk domain.Task) (tea.Model, tea.Cmd) {
	prev := tk.Status
	nextSel := m.neighborUID(prev, tk.UID)
	if err := m.svc.Move(tk.UID, domain.TaskStatusBacklog); err != nil {
		return m, m.setToast(toastError, err.Error())
	}
	m.undoStack = append(m.undoStack, undoEntry{kind: undoMove, uid: tk.UID, taskID: tk.ID, prevStatus: prev})
	m.selectedUID[prev] = nextSel
	m.backlogSelUID = tk.UID
	m.reloadFromStore(false)
	msg := fmt.Sprintf("Moved #%s to Backlog — press u to undo", tk.ID)
	return m, m.setToast(toastInfo, msg)
}

func (m Model) promoteFromBacklog(tk domain.Task) (tea.Model, tea.Cmd) {
	nextSel := m.neighborBacklogUID(tk.UID)
	if err := m.svc.Move(tk.UID, domain.TaskStatusTodo); err != nil {
		return m, m.setToast(toastError, err.Error())
	}
	m.undoStack = append(m.undoStack, undoEntry{kind: undoMove, uid: tk.UID, taskID: tk.ID, prevStatus: domain.TaskStatusBacklog})
	m.backlogSelUID = nextSel
	m.selectedUID[domain.TaskStatusTodo] = tk.UID
	m.reloadFromStore(false)
	msg := fmt.Sprintf("Promoted #%s → Todo — press u to undo", tk.ID)
	return m, m.setToast(toastInfo, msg)
}

func (m Model) moveTaskFromDetail(target domain.TaskStatus) (tea.Model, tea.Cmd) {
	if m.detail.task.Status == target {
		return m, nil
	}
	prev := m.detail.task.Status
	if err := m.svc.Move(m.detail.task.UID, target); err != nil {
		return m, m.setToast(toastError, err.Error())
	}
	m.undoStack = append(m.undoStack, undoEntry{kind: undoMove, uid: m.detail.task.UID, taskID: m.detail.task.ID, prevStatus: prev})
	if target == domain.TaskStatusBacklog {
		m.backlogSelUID = m.detail.task.UID
	} else {
		m.focused = target
		m.selectedUID[target] = m.detail.task.UID
	}
	m.reloadFromStore(false)
	if fresh, err := m.svc.Get(m.detail.task.UID); err == nil {
		m.detail.task = fresh
	}
	return m, nil
}

func (m Model) archiveTask(tk domain.Task) (tea.Model, tea.Cmd) {
	prev := tk.Status
	var nextSel string
	if prev == domain.TaskStatusBacklog {
		nextSel = m.neighborBacklogUID(tk.UID)
	} else {
		nextSel = m.neighborUID(prev, tk.UID)
	}
	if _, err := m.svc.Archive(tk.UID); err != nil {
		return m, m.setToast(toastError, err.Error())
	}
	m.undoStack = append(m.undoStack, undoEntry{kind: undoArchive, uid: tk.UID, taskID: tk.ID, prevStatus: prev})
	if prev == domain.TaskStatusBacklog {
		m.backlogSelUID = nextSel
	} else {
		m.selectedUID[prev] = nextSel
	}
	m.reloadFromStore(false)
	msg := fmt.Sprintf("Archived #%s %q — press u to undo", tk.ID, truncateCell(firstLineClean(tk.Content), 32))
	return m, m.setToast(toastInfo, msg)
}

func (m Model) performUndo() (tea.Model, tea.Cmd) {
	if len(m.undoStack) == 0 {
		return m, m.setToast(toastInfo, "Nothing to undo")
	}
	last := m.undoStack[len(m.undoStack)-1]
	m.undoStack = m.undoStack[:len(m.undoStack)-1]

	switch last.kind {
	case undoArchive:
		if _, err := m.svc.Restore(last.uid, last.prevStatus); err != nil {
			return m, m.setToast(toastError, err.Error())
		}
		if last.prevStatus == domain.TaskStatusBacklog {
			m.backlogSelUID = last.uid
		} else {
			m.focused = last.prevStatus
			m.selectedUID[last.prevStatus] = last.uid
		}
		m.reloadFromStore(false)
		return m, m.setToast(toastInfo, fmt.Sprintf("Restored #%s → %s", last.taskID, statusTitle(last.prevStatus)))
	case undoMove:
		if err := m.svc.Move(last.uid, last.prevStatus); err != nil {
			return m, m.setToast(toastError, err.Error())
		}
		if last.prevStatus == domain.TaskStatusBacklog {
			m.backlogSelUID = last.uid
		} else {
			m.focused = last.prevStatus
			m.selectedUID[last.prevStatus] = last.uid
		}
		m.reloadFromStore(false)
		return m, m.setToast(toastInfo, fmt.Sprintf("Moved #%s back to %s", last.taskID, statusTitle(last.prevStatus)))
	}
	return m, nil
}

func (m *Model) yankTask(tk domain.Task, idOnly bool) tea.Cmd {
	val := tk.Content
	label := fmt.Sprintf("Yanked content of #%s", tk.ID)
	if idOnly {
		val = tk.ID
		label = fmt.Sprintf("Yanked #%s (uid %s)", tk.ID, tk.UID)
	}
	if m.clipboardWriter == nil {
		return m.setToast(toastError, "clipboard unavailable")
	}
	if err := m.clipboardWriter(val); err != nil {
		return m.setToast(toastError, "clipboard: "+err.Error())
	}
	return m.setToast(toastInfo, label)
}

func (m *Model) triggerManualReload() tea.Cmd {
	changed := m.reloadFromStore(true)
	if changed > 0 {
		return m.setToast(toastInfo, fmt.Sprintf("Reloaded %d update(s)", changed))
	}
	return m.setToast(toastInfo, "Reloaded from disk (up to date)")
}

func (m *Model) triggerManualSync() tea.Cmd {
	gs, ok := m.svc.Syncer().(*gitsync.Service)
	if !ok || gs == nil {
		m.reloadFromStore(false)
		return m.setToast(toastInfo, "Git sync not enabled · press , to configure")
	}
	return func() tea.Msg {
		return syncDoneMsg{err: gs.Sync()}
	}
}

func (m *Model) attachSyncCallbacks() {
	if m.syncHook == nil {
		return
	}
	if gs, ok := m.svc.Syncer().(*gitsync.Service); ok && gs != nil {
		m.syncHook(gs)
	}
}

func (m *Model) recordTasksFileStat() {
	path := m.svc.TasksFilePath()
	m.lastFilePath = path
	if path == "" {
		m.lastFileExisted = false
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		m.lastFileExisted = false
		m.lastFileMod = time.Time{}
		m.lastFileSize = 0
		return
	}
	m.lastFileExisted = true
	m.lastFileMod = info.ModTime()
	m.lastFileSize = info.Size()
}

func (m Model) tasksFileChanged() bool {
	path := m.svc.TasksFilePath()
	if path == "" {
		return false
	}
	if path != m.lastFilePath {
		return true
	}
	info, err := os.Stat(path)
	if err != nil {
		return m.lastFileExisted
	}
	if !m.lastFileExisted {
		return true
	}
	return !info.ModTime().Equal(m.lastFileMod) || info.Size() != m.lastFileSize
}

func (m Model) updateSettingsOverlay(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := &m.settings
	if s.syncBusy {
		// Prevent closing the modal mid-sync/init so users cannot mutate tasks
		// while storage migration is in flight.
		return m, nil
	}

	switch s.subMode {
	case smEditStorageRoot:
		switch msg.String() {
		case "esc":
			s.subMode = smBrowse
			s.singleInput.Blur()
			return m, nil
		case "enter":
			val := strings.TrimSpace(s.singleInput.Value())
			s.subMode = smBrowse
			s.singleInput.Blur()
			s.errMsg = ""
			s.infoMsg = ""
			s.syncBusy = true
			svc := m.svc
			if val == "" {
				s.syncBusyMsg = "Resetting storage root…"
				return m, func() tea.Msg {
					_, err := svc.ResetStorageRoot(false)
					return settingsSyncActionMsg{action: "reset-storage", err: err}
				}
			}
			s.syncBusyMsg = "Updating storage root…"
			return m, func() tea.Msg {
				_, err := svc.SetStorageRoot(val, false)
				return settingsSyncActionMsg{action: "set-storage", err: err}
			}
		}
		var cmd tea.Cmd
		s.singleInput, cmd = s.singleInput.Update(msg)
		return m, cmd

	case smBindHere:
		switch msg.String() {
		case "esc":
			s.subMode = smBrowse
			s.singleInput.Blur()
			return m, nil
		case "enter":
			repo := m.svc.ConfigRepo()
			if repo == nil {
				s.errMsg = "config repository unavailable"
				return m, nil
			}
			entry, err := app.NewBindingService(repo).Bind(s.cwd, s.singleInput.Value())
			if err != nil {
				s.errMsg = err.Error()
				return m, nil
			}
			s.subMode = smBrowse
			s.singleInput.Blur()
			s.errMsg = ""
			s.infoMsg = fmt.Sprintf("Bound %s → %s", entry.Dir, entry.Space)
			m.hereSpace = m.svc.ResolveHereSpace("")
			s.refreshLocal(m.svc)
			return m, nil
		}
		var cmd tea.Cmd
		s.singleInput, cmd = s.singleInput.Update(msg)
		return m, cmd

	case smSyncInit:
		switch msg.String() {
		case "esc":
			s.subMode = smBrowse
			return m, nil
		case "tab":
			s.focusSyncInitField(s.initFocus + 1)
			return m, nil
		case "shift+tab":
			s.focusSyncInitField(s.initFocus - 1)
			return m, nil
		case "enter", "ctrl+s":
			if msg.String() == "enter" && s.initFocus < 2 && strings.TrimSpace(s.initURL.Value()) == "" {
				s.focusSyncInitField(s.initFocus + 1)
				return m, nil
			}
			url := strings.TrimSpace(s.initURL.Value())
			if url == "" {
				s.errMsg = "Git URL is required"
				return m, nil
			}
			in := app.SyncInitInput{
				URL:    url,
				Branch: strings.TrimSpace(s.initBranch.Value()),
				Path:   strings.TrimSpace(s.initPath.Value()),
			}
			s.subMode = smBrowse
			s.errMsg = ""
			s.infoMsg = ""
			s.syncBusy = true
			s.syncBusyMsg = "Connecting & syncing repository…"
			svc := m.svc
			return m, func() tea.Msg {
				_, err := svc.InitSync(in)
				return settingsSyncActionMsg{action: "init", err: err}
			}
		}
		var cmd tea.Cmd
		switch s.initFocus {
		case 0:
			s.initURL, cmd = s.initURL.Update(msg)
		case 1:
			s.initBranch, cmd = s.initBranch.Update(msg)
		case 2:
			s.initPath, cmd = s.initPath.Update(msg)
		}
		return m, cmd

	case smSyncLog:
		maxSc := s.logMaxScroll(m.width, m.height)
		step := max(1, (m.height-10)/2)
		switch msg.String() {
		case "esc", "l":
			s.subMode = smBrowse
		case "j", "down":
			s.logScroll = min(maxSc, s.logScroll+1)
		case "k", "up":
			s.logScroll = max(0, min(maxSc, s.logScroll)-1)
		case "ctrl+d", "pgdown":
			s.logScroll = min(maxSc, s.logScroll+step)
		case "ctrl+u", "pgup":
			s.logScroll = max(0, min(maxSc, s.logScroll)-step)
		case "g", "home":
			s.logScroll = 0
		case "G", "end":
			s.logScroll = maxSc
		case "r":
			s.refreshLogs(m.svc, m.width, m.height)
		}
		return m, nil
	}

	// Browse mode across the 3 tabs
	s.errMsg = ""
	switch msg.String() {
	case "esc", ",":
		m.overlay = overlayNone
		return m, nil
	case "1":
		s.tab = settingsTabGeneral
		s.infoMsg = ""
		return m, nil
	case "2":
		s.tab = settingsTabBindings
		s.infoMsg = ""
		return m, nil
	case "3":
		s.tab = settingsTabGit
		s.infoMsg = ""
		s.refreshLocal(m.svc)
		s.syncStatusLoading = true
		return m, fetchSyncStatusCmd(m.svc)
	case "tab", "right":
		s.tab = settingsTab((int(s.tab) + 1) % int(settingsTabCount))
		s.infoMsg = ""
		if s.tab == settingsTabGit {
			s.refreshLocal(m.svc)
			s.syncStatusLoading = true
			return m, fetchSyncStatusCmd(m.svc)
		}
		return m, nil
	case "shift+tab", "left":
		s.tab = settingsTab((int(s.tab) - 1 + int(settingsTabCount)) % int(settingsTabCount))
		s.infoMsg = ""
		if s.tab == settingsTabGit {
			s.refreshLocal(m.svc)
			s.syncStatusLoading = true
			return m, fetchSyncStatusCmd(m.svc)
		}
		return m, nil
	}

	switch s.tab {
	case settingsTabGeneral:
		switch msg.String() {
		case "v", "V", " ", "enter":
			m.vertical = !m.vertical
			if err := m.svc.SetLayoutVertical(m.vertical); err != nil {
				s.errMsg = err.Error()
				return m, nil
			}
			s.infoMsg = "Saved board layout"
		case "r":
			return m, s.openStorageEdit()
		case "R":
			s.errMsg = ""
			s.infoMsg = ""
			s.syncBusy = true
			s.syncBusyMsg = "Resetting storage root…"
			svc := m.svc
			return m, func() tea.Msg {
				_, err := svc.ResetStorageRoot(false)
				return settingsSyncActionMsg{action: "reset-storage", err: err}
			}
		}

	case settingsTabBindings:
		switch msg.String() {
		case "j", "down":
			if s.bindCursor < len(s.bindings)-1 {
				s.bindCursor++
			}
		case "k", "up":
			if s.bindCursor > 0 {
				s.bindCursor--
			}
		case "a", "n":
			return m, s.openBindHere()
		case "d", "backspace", "delete":
			if len(s.bindings) > 0 && s.bindCursor < len(s.bindings) {
				target := s.bindings[s.bindCursor]
				if repo := m.svc.ConfigRepo(); repo != nil {
					if _, err := app.NewBindingService(repo).Unbind(target.Dir); err != nil {
						s.errMsg = err.Error()
						return m, nil
					}
					m.hereSpace = m.svc.ResolveHereSpace("")
					s.refreshLocal(m.svc)
					s.infoMsg = fmt.Sprintf("Unbound %s", target.Dir)
				}
			}
		}

	case settingsTabGit:
		switch msg.String() {
		case "i":
			return m, s.openSyncInit()
		case "l":
			s.subMode = smSyncLog
			s.refreshLogs(m.svc, m.width, m.height)
		case "t":
			if !s.syncSnap.Configured {
				s.errMsg = "Sync is not configured yet · press i to connect"
				return m, nil
			}
			nextEnable := !s.syncSnap.Enabled
			action := "disable"
			s.syncBusyMsg = "Disabling git sync…"
			if nextEnable {
				action = "enable"
				s.syncBusyMsg = "Enabling git sync…"
			}
			s.errMsg = ""
			s.infoMsg = ""
			s.syncBusy = true
			svc := m.svc
			return m, func() tea.Msg {
				_, err := svc.SetSyncEnabled(nextEnable)
				return settingsSyncActionMsg{action: action, err: err}
			}
		case "s":
			gs, ok := m.svc.Syncer().(*gitsync.Service)
			if !ok || gs == nil {
				s.errMsg = "Git sync is disabled or not configured"
				return m, nil
			}
			s.syncBusy = true
			s.syncBusyMsg = "Syncing with remote…"
			return m, func() tea.Msg {
				return settingsSyncActionMsg{action: "sync", err: gs.Sync()}
			}
		case "p":
			gs, ok := m.svc.Syncer().(*gitsync.Service)
			if !ok || gs == nil {
				s.errMsg = "Git sync is disabled or not configured"
				return m, nil
			}
			s.syncBusy = true
			s.syncBusyMsg = "Pulling from remote…"
			return m, func() tea.Msg {
				return settingsSyncActionMsg{action: "pull", err: gs.Pull()}
			}
		}
	}
	return m, nil
}

func (m *Model) setToast(kind toastKind, message string) tea.Cmd {
	m.toastSeq++
	seq := m.toastSeq
	m.toast = toastState{kind: kind, message: message, seq: seq}
	if kind == toastError {
		// Error toasts stay until esc or S (Spec 3).
		return nil
	}
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg {
		return toastExpireMsg{seq: seq}
	})
}

func (m *Model) reloadFromStore(countDiff bool) int {
	prevUIDs := map[string]domain.Task{}
	if countDiff {
		for _, st := range domain.AllStatuses() {
			for _, tk := range m.allTasks[st] {
				prevUIDs[tk.UID] = tk
			}
		}
	}

	// Record file stat BEFORE Load() to prevent TOCTOU missed updates if a
	// concurrent CLI/agent writes to tasks.jsonl while Load() is reading.
	m.recordTasksFileStat()

	loaded, err := m.svc.Load()
	if err != nil {
		m.setToast(toastError, err.Error())
		return 0
	}
	m.allTasks = loaded

	// Sort archived newest-first (Artboard 07).
	arch := append([]domain.Task(nil), loaded[domain.TaskStatusArchived]...)
	sort.SliceStable(arch, func(i, j int) bool {
		ti := max(arch[i].ArchivedAt, arch[i].UpdatedAt, arch[i].CreatedAt)
		tj := max(arch[j].ArchivedAt, arch[j].UpdatedAt, arch[j].CreatedAt)
		return ti > tj
	})
	m.archivedTasks = arch
	m.recomputeFiltered()

	curUIDs := map[string]domain.Task{}
	for _, st := range domain.AllStatuses() {
		for _, tk := range loaded[st] {
			curUIDs[tk.UID] = tk
		}
	}
	if m.overlay == overlayDetail {
		if fresh, ok := curUIDs[m.detail.task.UID]; ok {
			m.detail.task = fresh
		} else {
			m.overlay = overlayNone
		}
	}

	if !countDiff {
		return 0
	}
	changes := 0
	for uid, tk := range curUIDs {
		if old, ok := prevUIDs[uid]; !ok || !domain.EqualTasks(old, tk) {
			changes++
		}
	}
	for uid := range prevUIDs {
		if _, ok := curUIDs[uid]; !ok {
			changes++
		}
	}
	return changes
}

func (m *Model) recomputeFiltered() {
	query, tags := parseLiveFilter(m.filterRaw)
	for _, st := range boardStatuses {
		src := m.allTasks[st]
		order := domain.SortedOrder(src)
		out := make([]domain.Task, 0, len(src))
		for _, idx := range order {
			tk := src[idx]
			if !m.matchesSpace(tk.Space) {
				continue
			}
			if len(tags) > 0 && !domain.HasAllTags(tk.Tags, tags) {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(tk.Content), query) &&
				!strings.Contains(strings.ToLower(tk.Notes), query) {
				continue
			}
			out = append(out, tk)
		}
		m.filtered[st] = out
		m.clampCursor(st)
	}
	// Filter Backlog with the exact same Space + live filter rules.
	blSrc := m.allTasks[domain.TaskStatusBacklog]
	blOrder := domain.SortedOrder(blSrc)
	blOut := make([]domain.Task, 0, len(blSrc))
	for _, idx := range blOrder {
		tk := blSrc[idx]
		if !m.matchesSpace(tk.Space) {
			continue
		}
		if len(tags) > 0 && !domain.HasAllTags(tk.Tags, tags) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(tk.Content), query) &&
			!strings.Contains(strings.ToLower(tk.Notes), query) {
			continue
		}
		blOut = append(blOut, tk)
	}
	m.filteredBacklog = blOut
	m.clampBacklogCursor()
	m.clampArchiveCursor()
}

func (m Model) matchesSpace(taskSpace string) bool {
	if m.spaceExact && m.spaceFilter != "" && m.spaceFilter != domain.SpaceNone {
		return taskSpace == m.spaceFilter
	}
	return domain.MatchSpace(taskSpace, m.spaceFilter)
}

func (m *Model) clampCursor(st domain.TaskStatus) {
	items := m.filtered[st]
	if len(items) == 0 {
		m.selectedUID[st] = ""
		m.scrollOffset[st] = 0
		return
	}
	curUID := m.selectedUID[st]
	for _, tk := range items {
		if tk.UID == curUID {
			return
		}
	}
	m.selectedUID[st] = items[0].UID
}

func (m *Model) clampBacklogCursor() {
	if len(m.filteredBacklog) == 0 {
		m.backlogSelUID = ""
		m.backlogScroll = 0
		return
	}
	for _, tk := range m.filteredBacklog {
		if tk.UID == m.backlogSelUID {
			return
		}
	}
	m.backlogSelUID = m.filteredBacklog[0].UID
}

func (m *Model) clampArchiveCursor() {
	if len(m.archivedTasks) == 0 {
		m.archiveSelUID = ""
		m.archiveScroll = 0
		return
	}
	for _, tk := range m.archivedTasks {
		if tk.UID == m.archiveSelUID {
			return
		}
	}
	m.archiveSelUID = m.archivedTasks[0].UID
}

func (m *Model) resetScrolls() {
	for _, st := range boardStatuses {
		m.scrollOffset[st] = 0
	}
	m.backlogScroll = 0
}

func (m Model) cursorIndex(st domain.TaskStatus) int {
	items := m.filtered[st]
	uid := m.selectedUID[st]
	for i, tk := range items {
		if tk.UID == uid {
			return i
		}
	}
	return 0
}

func (m Model) backlogCursorIndex() int {
	for i, tk := range m.filteredBacklog {
		if tk.UID == m.backlogSelUID {
			return i
		}
	}
	return 0
}

func (m *Model) moveBacklogCursor(delta int) {
	if len(m.filteredBacklog) == 0 {
		return
	}
	idx := m.backlogCursorIndex() + delta
	if idx < 0 {
		idx = 0
	}
	if idx >= len(m.filteredBacklog) {
		idx = len(m.filteredBacklog) - 1
	}
	m.backlogSelUID = m.filteredBacklog[idx].UID
	dataH := max(1, m.mainHeight()-4)
	if idx < m.backlogScroll {
		m.backlogScroll = idx
	}
	if idx >= m.backlogScroll+dataH {
		m.backlogScroll = idx - dataH + 1
	}
}

func (m Model) neighborBacklogUID(uid string) string {
	for i, tk := range m.filteredBacklog {
		if tk.UID == uid {
			if i+1 < len(m.filteredBacklog) {
				return m.filteredBacklog[i+1].UID
			}
			if i-1 >= 0 {
				return m.filteredBacklog[i-1].UID
			}
		}
	}
	return ""
}

func (m Model) selectedBacklogTask() (domain.Task, bool) {
	if len(m.filteredBacklog) == 0 {
		return domain.Task{}, false
	}
	return m.filteredBacklog[m.backlogCursorIndex()], true
}

func (m Model) allNonArchivedFlat() []domain.Task {
	var out []domain.Task
	for _, st := range domain.NonArchivedStatuses() {
		out = append(out, m.allTasks[st]...)
	}
	return out
}

func (m Model) totalBacklogSpaceScopedCount() int {
	n := 0
	for _, tk := range m.allTasks[domain.TaskStatusBacklog] {
		if m.matchesSpace(tk.Space) {
			n++
		}
	}
	return n
}

func (m Model) archiveCursorIndex() int {
	for i, tk := range m.archivedTasks {
		if tk.UID == m.archiveSelUID {
			return i
		}
	}
	return 0
}

func (m *Model) moveCursor(delta int) {
	items := m.filtered[m.focused]
	if len(items) == 0 {
		return
	}
	idx := m.cursorIndex(m.focused) + delta
	if idx < 0 {
		idx = 0
	}
	if idx >= len(items) {
		idx = len(items) - 1
	}
	m.selectedUID[m.focused] = items[idx].UID
	m.ensureScrollVisible(m.focused, idx)
}

func (m *Model) ensureScrollVisible(st domain.TaskStatus, idx int) {
	bodyH := max(1, m.columnBodyHeight(st))
	scroll := m.scrollOffset[st]
	if idx < scroll {
		scroll = idx
	}
	if idx >= scroll+bodyH {
		scroll = idx - bodyH + 1
	}
	if scroll < 0 {
		scroll = 0
	}
	m.scrollOffset[st] = scroll
}

func (m Model) columnBodyHeight(st domain.TaskStatus) int {
	mh := m.mainHeight()
	if !m.isVertical() {
		return max(1, mh-2)
	}
	if st == m.focused {
		return max(1, max(3, mh/2)-2)
	}
	return max(1, max(3, (mh-max(3, mh/2))/2)-2)
}

func (m *Model) moveArchiveCursor(delta int) {
	if len(m.archivedTasks) == 0 {
		return
	}
	idx := m.archiveCursorIndex() + delta
	if idx < 0 {
		idx = 0
	}
	if idx >= len(m.archivedTasks) {
		idx = len(m.archivedTasks) - 1
	}
	m.archiveSelUID = m.archivedTasks[idx].UID
	dataH := max(1, m.mainHeight()-4)
	if idx < m.archiveScroll {
		m.archiveScroll = idx
	}
	if idx >= m.archiveScroll+dataH {
		m.archiveScroll = idx - dataH + 1
	}
}

func (m Model) neighborUID(st domain.TaskStatus, uid string) string {
	items := m.filtered[st]
	for i, tk := range items {
		if tk.UID == uid {
			if i+1 < len(items) {
				return items[i+1].UID
			}
			if i-1 >= 0 {
				return items[i-1].UID
			}
		}
	}
	return ""
}

func (m Model) selectedTask() (domain.Task, bool) {
	items := m.filtered[m.focused]
	if len(items) == 0 {
		return domain.Task{}, false
	}
	return items[m.cursorIndex(m.focused)], true
}

func (m Model) selectedArchivedTask() (domain.Task, bool) {
	if len(m.archivedTasks) == 0 {
		return domain.Task{}, false
	}
	return m.archivedTasks[m.archiveCursorIndex()], true
}

func (m Model) allActiveFlat() []domain.Task {
	var out []domain.Task
	for _, st := range boardStatuses {
		out = append(out, m.allTasks[st]...)
	}
	return out
}

func (m Model) totalActiveCount() int {
	return len(m.allTasks[domain.TaskStatusTodo]) +
		len(m.allTasks[domain.TaskStatusDoing]) +
		len(m.allTasks[domain.TaskStatusDone])
}

func (m Model) totalSpaceScopedCount() int {
	n := 0
	for _, st := range boardStatuses {
		for _, tk := range m.allTasks[st] {
			if m.matchesSpace(tk.Space) {
				n++
			}
		}
	}
	return n
}

func (m Model) totalFilteredCount() int {
	return len(m.filtered[domain.TaskStatusTodo]) +
		len(m.filtered[domain.TaskStatusDoing]) +
		len(m.filtered[domain.TaskStatusDone])
}

func (m Model) hasSpacerLine() bool {
	return !m.filterEditing && m.height >= 26 && !m.isVertical()
}

func (m Model) mainHeight() int {
	// Header(1) + optional Filter/Spacer(0 or 1) + Toast(0 or 1) + Footer(1)
	chrome := 2
	if m.filterEditing || m.hasSpacerLine() {
		chrome++
	}
	if m.toast.kind != toastNone && m.toast.message != "" {
		chrome++
	} else if m.height >= 26 && !m.isVertical() {
		// 1-line breathing space above footer when no toast on roomy terminals (Artboards 03–08).
		chrome++
	}
	return max(3, m.height-chrome)
}

func (m Model) View() string {
	// Spec 3 & Artboard 15: Too-small fallback below 60 × 16.
	if m.width < 60 || m.height < 16 {
		return renderTooSmall(m.theme, m.width, m.height)
	}

	var rows []string
	rows = append(rows, m.renderHeader())
	if m.filterEditing {
		rows = append(rows, m.renderFilterBar())
	} else if m.hasSpacerLine() {
		rows = append(rows, "")
	}

	mainH := m.mainHeight()
	switch m.view {
	case viewBacklog:
		rows = append(rows, m.renderBacklogView(mainH))
	case viewArchive:
		rows = append(rows, m.renderArchiveView(mainH))
	default:
		rows = append(rows, m.renderBoard(mainH))
	}

	if toast := m.renderToast(); toast != "" {
		rows = append(rows, toast)
	} else if m.height >= 26 && !m.isVertical() {
		rows = append(rows, "")
	}
	rows = append(rows, m.renderFooter())

	base := strings.Join(rows, "\n")
	if m.overlay == overlayNone {
		return base
	}

	var modal string
	switch m.overlay {
	case overlaySwitcher:
		modal = m.switcher.render(m.theme, m.width, m.height)
	case overlayDetail:
		modal = m.detail.render(m.theme, m.width, m.height)
	case overlayEdit:
		modal = m.editForm.render(m.theme, m.width, m.height)
		composited := m.theme.compositeOverlay(base, modal, m.width, m.height)
		if m.editForm.confirmDiscard {
			confirm := renderConfirmDiscardModal(m.theme, m.editForm.isNew, m.width)
			return m.theme.compositeOverlay(composited, confirm, m.width, m.height)
		}
		return composited
	case overlayHelp:
		modal = renderHelpModal(m.theme, m.keys, m.svc.BuildInfo(), m.helpScroll, m.width, m.height)
	case overlaySettings:
		modal = m.settings.render(m.theme, m.svc.BuildInfo(), m.vertical, m.width, m.height)
	case overlayConfirmPurge:
		modal = renderConfirmPurgeModal(m.theme, m.purgeTarget, m.width)
	case overlayRestorePicker:
		modal = renderRestorePickerModal(m.theme, m.restoreTarget, m.restorePickIdx, m.width)
	}
	return m.theme.compositeOverlay(base, modal, m.width, m.height)
}

// parseLiveFilter splits "/ auth #bug #urgent" into text query "auth" and
// normalized tags ["bug", "urgent"].
func parseLiveFilter(raw string) (query string, tags []string) {
	var textParts []string
	for tok := range strings.FieldsSeq(raw) {
		if strings.HasPrefix(tok, "#") && len(tok) > 1 {
			if norm, err := domain.NormalizeTag(tok); err == nil {
				tags = append(tags, norm)
				continue
			}
		}
		textParts = append(textParts, tok)
	}
	return strings.ToLower(strings.Join(textParts, " ")), tags
}

func makeProgramSyncHook(p *tea.Program) func(*gitsync.Service) {
	return func(gs *gitsync.Service) {
		if gs == nil {
			return
		}
		// Dispatch p.Send asynchronously so status/reload callbacks invoked
		// synchronously from Update() -> Engine -> NotifyChangedLocked never
		// deadlock on Bubble Tea's unbuffered msgs channel.
		gs.SetCallbacks(
			func(st gitsync.Status) { go p.Send(syncStatusMsg{status: st}) },
			func() { go p.Send(storeReloadedMsg{}) },
		)
	}
}

// Run launches the full-screen Bubble Tea v2 TUI, wiring live sync status and
// remote-merge reload callbacks.
func Run(svc *app.Engine, initialSpace string) error {
	if syncer := svc.Syncer(); syncer != nil {
		if err := syncer.Pull(); err != nil {
			fmt.Fprintf(os.Stderr, "warning: sync pull failed: %v\n", err)
		}
	}

	out := termenv.NewOutput(os.Stdout)
	renderer := lipgloss.NewRenderer(os.Stdout)
	selBg := detectSelectionBg(out)
	m := initialModel(svc, initialSpace, renderer, selBg)

	var p *tea.Program
	hookSync := func(gs *gitsync.Service) {
		makeProgramSyncHook(p)(gs)
	}
	m.syncHook = hookSync
	p = tea.NewProgram(m, tea.WithAltScreen(), tea.WithOutput(os.Stdout))

	// Hook live sync callbacks so background debounced pushes & merges update
	// the board and header badge in real time (Artboards 13 & 14).
	if gs, ok := svc.Syncer().(*gitsync.Service); ok && gs != nil {
		hookSync(gs)
	}
	defer func() {
		if gs, ok := svc.Syncer().(*gitsync.Service); ok && gs != nil {
			gs.SetCallbacks(nil, nil)
		}
	}()

	_, err := p.Run()

	if syncer := svc.Syncer(); syncer != nil {
		if flushErr := syncer.Flush(); flushErr != nil && err == nil {
			fmt.Fprintf(os.Stderr, "warning: sync failed: %v\n", flushErr)
		}
	}
	return err
}
