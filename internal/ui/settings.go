package ui

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"go.hung.rocks/lazytodo/internal/app"
	"go.hung.rocks/lazytodo/internal/gitsync"
	"go.hung.rocks/lazytodo/internal/repository"
	repofs "go.hung.rocks/lazytodo/internal/repository/fs"
)

type settingsTab int

const (
	settingsTabGeneral settingsTab = iota
	settingsTabBindings
	settingsTabGit
	settingsTabCount
)

type settingsSubMode int

const (
	smBrowse settingsSubMode = iota
	smEditStorageRoot
	smBindHere
	smSyncInit
	smSyncLog
)

type settingsSyncActionMsg struct {
	action string // "sync", "pull", "init", "enable", "disable", "set-storage", "reset-storage"
	err    error
}

type settingsSyncStatusMsg struct {
	snap app.SyncStatusSnapshot
	err  error
}

func fetchSyncStatusCmd(svc *app.Engine) tea.Cmd {
	if svc == nil {
		return nil
	}
	return func() tea.Msg {
		snap, err := svc.SyncStatus()
		return settingsSyncStatusMsg{snap: snap, err: err}
	}
}

type settingsModel struct {
	tab     settingsTab
	subMode settingsSubMode

	// Snapshots refreshed whenever the modal opens or mutates state.
	configPath        string
	tasksPath         string
	cfg               repository.Config
	bindings          []app.BindingEntry
	bindCursor        int
	cwd               string
	hereSpace         string
	syncSnap          app.SyncStatusSnapshot
	syncStatusLoading bool
	syncBusy          bool
	syncBusyMsg       string
	errMsg            string
	infoMsg           string

	// Sub-mode inputs
	singleInput textinput.Model

	// Sync init 3-field sub-form
	initURL    textinput.Model
	initBranch textinput.Model
	initPath   textinput.Model
	initFocus  int

	// Sync log viewer
	logPath   string
	logLines  []string
	logScroll int
}

func newSettingsModel(svc *app.Engine) settingsModel {
	si := textinput.New()
	si.Prompt = ""
	si.CharLimit = 256

	iu := textinput.New()
	iu.Prompt = ""
	iu.Placeholder = "git@github.com:user/lazytodo-data.git"
	iu.CharLimit = 256

	ib := textinput.New()
	ib.Prompt = ""
	ib.Placeholder = gitsync.DefaultBranch
	ib.CharLimit = 64

	ip := textinput.New()
	ip.Prompt = ""
	ip.Placeholder = "~/.lazytodo/sync (default)"
	ip.CharLimit = 256

	cwd, _ := os.Getwd()
	s := settingsModel{
		tab:         settingsTabGeneral,
		subMode:     smBrowse,
		cwd:         cwd,
		singleInput: si,
		initURL:     iu,
		initBranch:  ib,
		initPath:    ip,
	}
	s.refreshLocal(svc)
	return s
}

// refreshLocal updates local config, paths, and bindings without running any
// git subprocesses or acquiring Engine.workMu, keeping Update non-blocking (ADR 0006).
func (s *settingsModel) refreshLocal(svc *app.Engine) {
	if svc == nil {
		return
	}
	s.configPath, _ = repofs.ConfigFilePath()
	s.tasksPath = svc.TasksFilePath()
	if repo := svc.ConfigRepo(); repo != nil {
		if cfg, err := repo.Load(); err == nil {
			s.cfg = cfg
		}
		if entries, err := app.NewBindingService(repo).List(); err == nil {
			s.bindings = entries
		}
	}
	if s.bindCursor >= len(s.bindings) {
		s.bindCursor = max(0, len(s.bindings)-1)
	}
	s.hereSpace = svc.ResolveHereSpace(s.cwd)
	// Seed basic configured/enabled state from local config while async SyncStatus runs.
	if s.cfg.Git == nil {
		s.syncSnap = app.SyncStatusSnapshot{StorageRoot: s.cfg.StorageRoot}
	} else {
		s.syncSnap.Configured = true
		s.syncSnap.Enabled = s.cfg.Git.Enabled
		s.syncSnap.AutoPush = s.cfg.Git.AutoPush
		s.syncSnap.StorageRoot = s.cfg.StorageRoot
		if s.syncSnap.Remote == "" {
			s.syncSnap.Remote = s.cfg.Git.Remote
		}
		if s.syncSnap.Branch == "" {
			s.syncSnap.Branch = s.cfg.Git.Branch
		}
	}
}

func (s *settingsModel) refreshLogs(svc *app.Engine, termW, termH int) {
	if svc == nil {
		return
	}
	lines, path, err := svc.SyncLogTail(100)
	s.logPath = path
	if err != nil {
		s.errMsg = err.Error()
		s.logLines = nil
		s.logScroll = 0
		return
	}
	s.logLines = lines
	s.logScroll = s.logMaxScroll(termW, termH)
}

func (s *settingsModel) openStorageEdit() tea.Cmd {
	s.subMode = smEditStorageRoot
	s.errMsg = ""
	s.infoMsg = ""
	s.singleInput.Placeholder = "/path/to/storage-root"
	s.singleInput.SetValue(s.cfg.StorageRoot)
	s.singleInput.CursorEnd()
	s.singleInput.Focus()
	return textinput.Blink
}

func (s *settingsModel) openBindHere() tea.Cmd {
	s.subMode = smBindHere
	s.errMsg = ""
	s.infoMsg = ""
	s.singleInput.Placeholder = "e.g. work/iam"
	s.singleInput.SetValue(s.hereSpace)
	s.singleInput.CursorEnd()
	s.singleInput.Focus()
	return textinput.Blink
}

func (s *settingsModel) openSyncInit() tea.Cmd {
	s.subMode = smSyncInit
	s.errMsg = ""
	s.infoMsg = ""
	s.initFocus = 0
	s.initURL.SetValue(s.syncSnap.RemoteURL)
	s.initURL.CursorEnd()
	br := s.syncSnap.Branch
	if br == "" {
		br = gitsync.DefaultBranch
	}
	s.initBranch.SetValue(br)
	s.initBranch.CursorEnd()
	s.initPath.SetValue("")
	s.focusSyncInitField(0)
	return textinput.Blink
}

func (s *settingsModel) focusSyncInitField(idx int) {
	s.initURL.Blur()
	s.initBranch.Blur()
	s.initPath.Blur()
	s.initFocus = (idx + 3) % 3
	switch s.initFocus {
	case 0:
		s.initURL.Focus()
	case 1:
		s.initBranch.Focus()
	case 2:
		s.initPath.Focus()
	}
}

func (s *settingsModel) modalWidth(termW int) int {
	if termW <= 0 {
		return 80
	}
	return min(84, max(36, termW-4))
}

func (s *settingsModel) logMaxScroll(termW, termH int) int {
	w := s.modalWidth(termW)
	maxH := max(14, (termH*80)/100)
	viewH := max(5, maxH-9)
	wrapped := s.wrappedLogLines(max(24, w-6))
	return max(0, len(wrapped)-viewH)
}

func (s *settingsModel) wrappedLogLines(contentW int) []string {
	if len(s.logLines) == 0 {
		return nil
	}
	var out []string
	for _, ln := range s.logLines {
		out = append(out, wrapText(ansi.Strip(ln), contentW)...)
	}
	return out
}

func (s *settingsModel) render(t uiTheme, buildInfo app.BuildInfo, vertical bool, termW, termH int) string {
	w := s.modalWidth(termW)
	innerW := w - 2
	contentW := max(24, innerW-4)
	compactV := termH > 0 && termH <= 18

	title := t.textBold.Render("Settings & Git Sync")
	topRight := t.textMuted.Render("lazytodo " + buildInfo.ShortLabel())

	// Tab strip
	tabNames := []string{"1 General", "2 Bindings", "3 Git Sync"}
	tabParts := make([]string, len(tabNames))
	for i, name := range tabNames {
		if settingsTab(i) == s.tab {
			tabParts[i] = t.focusBorder.Bold(true).Render("[ " + name + " ]")
		} else {
			tabParts[i] = t.textMuted.Render("  " + name + "  ")
		}
	}
	tabStrip := "  " + strings.Join(tabParts, " ")

	lines := []string{
		t.renderTopBorder(w, title, topRight, true, false),
		t.wrapBoxLine(w, tabStrip, true, false),
		t.renderDivider(w, "", "", true, false),
	}

	var body []string
	var hintItems []string

	switch {
	case s.subMode == smEditStorageRoot:
		body, hintItems = s.renderSingleInputBody(t, contentW, "Set storage root", "Moves tasks.jsonl & settings.json into <path>/lazytodo/. Leave empty or press R later to reset.")
	case s.subMode == smBindHere:
		body, hintItems = s.renderSingleInputBody(t, contentW, "Bind current directory to Space", "Directory: "+truncateCell(s.cwd, max(16, contentW-12)))
	case s.subMode == smSyncInit:
		body, hintItems = s.renderSyncInitBody(t, contentW)
	case s.subMode == smSyncLog:
		body, hintItems = s.renderSyncLogBody(t, contentW, termH)
	case s.tab == settingsTabGeneral:
		body, hintItems = s.renderGeneralTab(t, buildInfo, vertical, contentW, compactV)
	case s.tab == settingsTabBindings:
		body, hintItems = s.renderBindingsTab(t, contentW, termH)
	case s.tab == settingsTabGit:
		body, hintItems = s.renderGitTab(t, contentW, compactV)
	}

	for _, bl := range body {
		lines = append(lines, t.wrapBoxLine(w, "  "+bl, true, false))
	}

	if s.syncBusy {
		lines = append(lines, t.wrapBoxLine(w, "  "+t.syncBusy.Render(glyphSync+" "+s.syncBusyMsg), true, false))
	} else if s.errMsg != "" {
		lines = append(lines, t.wrapBoxLine(w, "  "+t.errStyle.Render(glyphWarn+" "+truncateCell(s.errMsg, contentW-2)), true, false))
	} else if s.infoMsg != "" {
		lines = append(lines, t.wrapBoxLine(w, "  "+t.syncOK.Render(glyphBullet+" "+truncateCell(s.infoMsg, contentW-2)), true, false))
	} else if !compactV {
		lines = append(lines, t.wrapBoxLine(w, "", true, false))
	}

	lines = append(lines, t.renderDivider(w, "", "", true, false))
	hints := joinHintItems(t, hintItems, innerW-2, 2)
	lines = append(lines, t.wrapBoxLine(w, " "+hints, true, false))
	lines = append(lines, t.renderBottomBorder(w, "", true, false))
	return strings.Join(lines, "\n")
}

func (s *settingsModel) renderGeneralTab(t uiTheme, buildInfo app.BuildInfo, vertical bool, contentW int, compactV bool) ([]string, []string) {
	layoutVal := "Horizontal (3 columns)"
	if vertical {
		layoutVal = "Vertical (stacked)"
	}
	storageVal := "(default ~/.lazytodo)"
	if s.cfg.StorageRoot != "" {
		storageVal = s.cfg.StorageRoot
	}
	colorVal := "ANSI 16 / TrueColor"
	if t.noColor {
		colorVal = "NO_COLOR"
	}
	verDetail := buildInfo.ShortLabel()
	if buildInfo.Go != "" {
		verDetail += " " + glyphDot + " " + buildInfo.Go
	}
	if buildInfo.Platform != "" {
		verDetail += " " + glyphDot + " " + buildInfo.Platform
	}

	kv := func(label, val string, valStyle lipgloss.Style) string {
		maxVal := max(12, contentW-13)
		return t.textMuted.Render(fmt.Sprintf("%-12s", label)) + " " + valStyle.Render(truncateCell(val, maxVal))
	}

	body := []string{
		kv("Version", verDetail, t.textBold),
	}
	if buildInfo.Built != "" && !compactV {
		body = append(body, kv("Built", buildInfo.Built, t.textMuted))
	}
	if !compactV {
		body = append(body, "")
	}
	body = append(body,
		kv("Layout", layoutVal, t.statusDoing),
		kv("Storage", storageVal, t.textPrimary),
		kv("Tasks file", s.tasksPath, t.textMuted),
		kv("Config file", s.configPath, t.textMuted),
	)
	if !compactV {
		body = append(body, kv("Color", colorVal, t.textMuted), "")
		for _, ln := range wrapText("Auto-reload checks tasks.jsonl every 1s for CLI / agent updates.", contentW) {
			body = append(body, t.textMuted.Render(ln))
		}
	}

	hints := []string{
		renderKeyPair(t, "v/enter", "toggle layout"),
		renderKeyPair(t, "r", "set storage"),
		renderKeyPair(t, "R", "reset storage"),
		renderKeyPair(t, "tab/1-3", "tabs"),
		renderKeyPair(t, "esc", "close"),
	}
	return body, hints
}

func (s *settingsModel) renderBindingsTab(t uiTheme, contentW, termH int) ([]string, []string) {
	hereVal := t.textMuted.Render("(unbound)")
	if s.hereSpace != "" {
		hereVal = t.spacePill.Render(s.hereSpace)
	}
	body := []string{
		t.textMuted.Render("Current dir  ") + t.textPrimary.Render(truncateCell(s.cwd, max(12, contentW-14))),
		t.textMuted.Render("Active --here") + " " + hereVal,
		"",
	}
	if len(s.bindings) == 0 {
		body = append(body,
			t.textMuted.Render("No directory bindings configured yet."),
			renderKeyPair(t, "a", "bind current directory to a Space"),
		)
	} else {
		maxRows := max(4, min(len(s.bindings), (termH*40)/100))
		start := 0
		if s.bindCursor >= maxRows {
			start = s.bindCursor - maxRows + 1
		}
		for i := start; i < min(len(s.bindings), start+maxRows); i++ {
			b := s.bindings[i]
			sel := i == s.bindCursor
			cur := " "
			if sel {
				cur = t.cursorFoc.Render(glyphCursorFocused)
			}
			spW := min(18, max(8, contentW/3))
			dirW := max(12, contentW-spW-6)
			dirTxt := truncateCell(b.Dir, dirW)
			spTxt := truncateCell(b.Space, spW)
			row := cur + " " + t.withSel(t.textPrimary, sel).Render(dirTxt) +
				t.selSpace(dirW-lipgloss.Width(dirTxt)+2, sel) +
				t.withSel(t.spacePill, sel).Render(spTxt)
			body = append(body, row)
		}
	}

	hints := []string{
		renderKeyPair(t, "a", "bind cwd"),
		renderKeyPair(t, "d", "unbind"),
		renderKeyPair(t, "j/k", "select"),
		renderKeyPair(t, "tab/1-3", "tabs"),
		renderKeyPair(t, "esc", "close"),
	}
	return body, hints
}

func (s *settingsModel) renderGitTab(t uiTheme, contentW int, compactV bool) ([]string, []string) {
	if !s.syncSnap.Configured {
		body := []string{
			t.textBold.Render("Git sync is not configured."),
		}
		if !compactV {
			body = append(body, "")
		}
		for _, ln := range wrapText("Connect a git repository you own to sync tasks & settings across machines.", contentW) {
			body = append(body, t.textPrimary.Render(ln))
		}
		for _, ln := range wrapText("HTTPS remotes read $LAZYTODO_GIT_TOKEN from the environment only (never saved).", contentW) {
			body = append(body, t.textMuted.Render(ln))
		}
		if !compactV {
			body = append(body, "")
		}
		body = append(body,
			renderKeyPair(t, "i", "connect / init git repository")+"  "+
				t.mutedBorder.Render(glyphDot)+"  "+
				renderKeyPair(t, "l", "view sync.log"),
		)
		hints := []string{
			renderKeyPair(t, "i", "init sync"),
			renderKeyPair(t, "l", "sync.log"),
			renderKeyPair(t, "tab/1-3", "tabs"),
			renderKeyPair(t, "esc", "close"),
		}
		return body, hints
	}

	kv := func(label, val string, valStyle lipgloss.Style) string {
		maxVal := max(12, contentW-13)
		return t.textMuted.Render(fmt.Sprintf("%-12s", label)) + " " + valStyle.Render(truncateCell(val, maxVal))
	}

	statusTxt := "○ Disabled"
	statusSt := t.textMuted
	if s.syncSnap.Enabled {
		statusTxt = "● Enabled (" + syncStateWord(s.syncSnap.State) + ")"
		statusSt = t.syncOK
		if s.syncSnap.State == gitsync.StateError {
			statusSt = t.errStyle
		} else if s.syncSnap.State == gitsync.StateSyncing || s.syncSnap.State == gitsync.StatePending {
			statusSt = t.syncBusy
		}
	}
	remoteVal := s.syncSnap.Remote
	if s.syncSnap.RemoteURL != "" {
		remoteVal += " (" + s.syncSnap.RemoteURL + ")"
	}
	changeVal := fmt.Sprintf("ahead %d %s behind %d", s.syncSnap.Ahead, glyphDot, s.syncSnap.Behind)
	if s.syncSnap.Dirty {
		changeVal += " " + glyphDot + " uncommitted"
	} else {
		changeVal += " " + glyphDot + " clean"
	}
	if s.syncStatusLoading {
		changeVal = "checking…"
	}
	lastPushVal := "never"
	if !s.syncSnap.LastPush.IsZero() {
		lastPushVal = relativeTime(s.syncSnap.LastPush.Unix())
	}

	body := []string{
		kv("Status", statusTxt, statusSt),
		kv("Remote", remoteVal, t.textPrimary),
		kv("Branch", s.syncSnap.Branch, t.textPrimary),
		kv("Auth", s.syncSnap.Auth, t.textMuted),
		kv("Sync repo", s.syncSnap.StorageRoot, t.textMuted),
		kv("State", changeVal, t.textPrimary),
	}
	if !compactV {
		body = append(body, kv("Last push", lastPushVal, t.textMuted))
	}
	if s.syncSnap.Error != "" {
		body = append(body, kv("Last error", s.syncSnap.Error, t.errStyle))
	}

	toggleDesc := "enable"
	if s.syncSnap.Enabled {
		toggleDesc = "disable"
	}
	hints := []string{
		renderKeyPair(t, "s", "sync now"),
		renderKeyPair(t, "p", "pull"),
		renderKeyPair(t, "t", toggleDesc),
		renderKeyPair(t, "i", "re-init"),
		renderKeyPair(t, "l", "log"),
		renderKeyPair(t, "esc", "close"),
	}
	return body, hints
}

func (s *settingsModel) renderSingleInputBody(t uiTheme, contentW int, heading, help string) ([]string, []string) {
	boxInner := max(16, contentW-6)
	s.singleInput.Width = boxInner - 1
	val := s.singleInput.View()
	vis := lipgloss.Width(val)
	if vis > boxInner {
		val = truncateCell(val, boxInner)
		vis = lipgloss.Width(val)
	}
	if vis < boxInner {
		val += strings.Repeat(" ", boxInner-vis)
	}
	inputBox := t.focusBorder.Render("[ ") + val + t.focusBorder.Render(" ]")

	body := []string{
		t.textBold.Render(heading),
		t.textMuted.Render(truncateCell(help, contentW)),
		"",
		inputBox,
	}
	hints := []string{
		renderKeyPair(t, "enter", "apply"),
		renderKeyPair(t, "esc", "cancel"),
	}
	return body, hints
}

func (s *settingsModel) renderSyncInitBody(t uiTheme, contentW int) ([]string, []string) {
	boxInner := max(16, contentW-16)
	s.initURL.Width = boxInner - 1
	s.initBranch.Width = min(24, boxInner) - 1
	s.initPath.Width = boxInner - 1

	renderField := func(idx int, label string, ti textinput.Model, width int) string {
		mark := " "
		bs := t.mutedBorder
		if s.initFocus == idx {
			mark = t.cursorFoc.Render(glyphCursorFocused)
			bs = t.focusBorder
		}
		v := ti.View()
		if vis := lipgloss.Width(v); vis > width {
			v = truncateCell(v, width)
		} else if vis < width {
			v += strings.Repeat(" ", width-vis)
		}
		return mark + " " + t.textMuted.Render(fmt.Sprintf("%-7s", label)) + " " + bs.Render("[ ") + v + bs.Render(" ]")
	}

	body := []string{
		t.textBold.Render("Connect Git Sync Repository"),
	}
	for _, ln := range wrapText("HTTPS uses $LAZYTODO_GIT_TOKEN from env only (never stored on disk).", contentW) {
		body = append(body, t.textMuted.Render(ln))
	}
	body = append(body,
		"",
		renderField(0, "Git URL", s.initURL, boxInner),
		renderField(1, "Branch", s.initBranch, min(24, boxInner)),
		renderField(2, "Path", s.initPath, boxInner),
	)
	hints := []string{
		renderKeyPair(t, "tab", "next field"),
		renderKeyPair(t, "enter/ctrl+s", "connect & sync"),
		renderKeyPair(t, "esc", "cancel"),
	}
	return body, hints
}

func (s *settingsModel) renderSyncLogBody(t uiTheme, contentW, termH int) ([]string, []string) {
	maxH := max(14, (termH*80)/100)
	viewH := max(5, maxH-9)
	wrapped := s.wrappedLogLines(contentW)
	maxScroll := max(0, len(wrapped)-viewH)
	if s.logScroll > maxScroll {
		s.logScroll = maxScroll
	}
	if s.logScroll < 0 {
		s.logScroll = 0
	}

	body := []string{
		t.textBold.Render("sync.log") + "  " + t.textMuted.Render(truncateCell(s.logPath, max(12, contentW-12))),
	}
	if len(wrapped) == 0 {
		body = append(body, "", t.textMuted.Render("No sync log entries yet."))
	} else {
		for r := 0; r < viewH; r++ {
			idx := s.logScroll + r
			if idx >= len(wrapped) {
				body = append(body, "")
				continue
			}
			body = append(body, t.textPrimary.Render(wrapped[idx]))
		}
	}
	hints := []string{
		renderKeyPair(t, "j/k g/G", "scroll"),
		renderKeyPair(t, "r", "refresh"),
		renderKeyPair(t, "esc", "back"),
	}
	return body, hints
}

func syncStateWord(st gitsync.State) string {
	switch st {
	case gitsync.StatePending:
		return "pending"
	case gitsync.StateSyncing:
		return "syncing"
	case gitsync.StateError:
		return "error"
	default:
		return "synced"
	}
}
