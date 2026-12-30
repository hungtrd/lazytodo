package ui

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
	"github.com/muesli/termenv"
	"go.hung.rocks/lazytodo/internal/app"
	"go.hung.rocks/lazytodo/internal/domain"
)

// ErrNoTerminal is returned when standalone `lazytodo edit <id>` is invoked
// without a terminal.
var ErrNoTerminal = domain.NewError(
	domain.ErrCodeNoTerminal,
	"editing interactively needs a terminal",
	"Pass field flags such as --content, --status, --space, --add-tag, or --append-note.",
)

type editField int

const (
	efContent editField = iota
	efSpace
	efStatus
	efStarred
	efTags
	efDue
	efNotes
	efCount
)

type editorFinishedMsg struct {
	content string
	err     error
}

// editFormModel implements Artboard 06 (6A · Edit form) and powers both TUI
// create/edit overlays and standalone `lazytodo edit <id>`.
type editFormModel struct {
	isNew    bool
	original domain.Task

	content textinput.Model
	space   textinput.Model
	status  domain.TaskStatus
	starred bool
	tags    textinput.Model
	due     textinput.Model
	notes   textarea.Model

	focus          editField
	errMsg         string
	confirmDiscard bool
	saved          bool
	cancelled      bool

	// Standalone CLI wrapper fields
	theme uiTheme
	width int
}

func newEditFormModel(item domain.Task, isNew bool, renderer *lipgloss.Renderer, selBg lipgloss.TerminalColor) editFormModel {
	ci := textinput.New()
	ci.Placeholder = "Task content…"
	ci.Prompt = ""
	ci.CharLimit = 0 // no artificial 256-char truncation (fixes audit bug #7)
	ci.SetValue(item.Content)
	ci.CursorEnd()
	ci.Focus()

	si := textinput.New()
	si.Placeholder = "inbox (optional, e.g. work/iam)"
	si.Prompt = ""
	si.CharLimit = 128
	si.SetValue(item.Space)
	si.CursorEnd()

	ti := textinput.New()
	ti.Placeholder = "bug, urgent"
	ti.Prompt = ""
	ti.CharLimit = 256
	if len(item.Tags) > 0 {
		ti.SetValue(strings.Join(item.Tags, ", "))
		ti.CursorEnd()
	}

	di := textinput.New()
	di.Placeholder = "YYYY-MM-DD [HH:MM]"
	di.Prompt = ""
	di.CharLimit = 32
	if item.DueAt != "" {
		di.SetValue(item.DueAt)
		di.CursorEnd()
	}

	na := textarea.New()
	na.Placeholder = "Optional multi-line notes…"
	na.CharLimit = 0 // unbounded multi-line notes
	na.SetHeight(5)
	na.ShowLineNumbers = false
	na.SetValue(item.Notes)
	na.CursorEnd()
	na.Blur()

	return editFormModel{
		isNew:    isNew,
		original: item,
		content:  ci,
		space:    si,
		status:   item.Status,
		starred:  item.IsStarred,
		tags:     ti,
		due:      di,
		notes:    na,
		focus:    efContent,
		theme:    newUITheme(renderer, selBg),
		width:    80,
	}
}

func (f *editFormModel) isModified() bool {
	if strings.TrimSpace(f.content.Value()) != f.original.Content {
		return true
	}
	if strings.TrimSpace(f.notes.Value()) != f.original.Notes {
		return true
	}
	if f.status != f.original.Status || f.starred != f.original.IsStarred {
		return true
	}
	sp, err := domain.NormalizeSpace(f.space.Value())
	if err != nil || sp != f.original.Space {
		return true
	}
	tgs, err := domain.ParseTags([]string{f.tags.Value()})
	if err != nil || !slices.Equal(tgs, f.original.Tags) {
		return true
	}
	due, err := domain.ParseDueAt(f.due.Value(), time.Now())
	if err != nil || due != f.original.DueAt {
		return true
	}
	return false
}

func (f *editFormModel) moveFocus(delta int) {
	f.content.Blur()
	f.space.Blur()
	f.tags.Blur()
	f.due.Blur()
	f.notes.Blur()

	f.focus = editField((int(f.focus) + delta + int(efCount)) % int(efCount))
	switch f.focus {
	case efContent:
		f.content.Focus()
	case efSpace:
		f.space.Focus()
	case efTags:
		f.tags.Focus()
	case efDue:
		f.due.Focus()
	case efNotes:
		f.notes.Focus()
	}
}

func (f *editFormModel) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case editorFinishedMsg:
		if msg.err != nil {
			f.errMsg = msg.err.Error()
			return nil
		}
		f.notes.SetValue(strings.TrimRight(msg.content, "\n"))
		f.notes.CursorEnd()
		f.errMsg = ""
		return nil

	case tea.KeyMsg:
		if f.confirmDiscard {
			switch msg.String() {
			case "y", "Y":
				f.confirmDiscard = false
				f.cancelled = true
			case "ctrl+c":
				f.confirmDiscard = false
				f.cancelled = true
			case "n", "N", "esc", "enter":
				f.confirmDiscard = false
			case "ctrl+s":
				f.confirmDiscard = false
				if err := f.validate(); err != nil {
					f.errMsg = err.Error()
					return nil
				}
				f.saved = true
			}
			return nil
		}

		f.errMsg = ""
		switch msg.String() {
		case "ctrl+c":
			f.cancelled = true
			return nil
		case "esc":
			if f.isModified() {
				f.confirmDiscard = true
				return nil
			}
			f.cancelled = true
			return nil
		case "ctrl+s":
			if err := f.validate(); err != nil {
				f.errMsg = err.Error()
				return nil
			}
			f.saved = true
			return nil
		case "tab":
			f.moveFocus(1)
			return nil
		case "shift+tab":
			f.moveFocus(-1)
			return nil
		case "ctrl+e":
			return openNotesInEditor(f.notes.Value())
		}

		switch f.focus {
		case efContent:
			if msg.Type == tea.KeyEnter {
				if err := f.validate(); err != nil {
					f.errMsg = err.Error()
					return nil
				}
				f.saved = true
				return nil
			}
			var cmd tea.Cmd
			f.content, cmd = f.content.Update(msg)
			return cmd
		case efSpace:
			if msg.Type == tea.KeyEnter {
				f.moveFocus(1)
				return nil
			}
			var cmd tea.Cmd
			f.space, cmd = f.space.Update(msg)
			return cmd
		case efStatus:
			switch msg.String() {
			case "left", "h":
				f.status = prevEditStatus(f.status, f.isNew)
			case "right", "l":
				f.status = nextEditStatus(f.status, f.isNew)
			case "enter":
				if err := f.validate(); err != nil {
					f.errMsg = err.Error()
					return nil
				}
				f.saved = true
			}
			return nil
		case efStarred:
			switch msg.String() {
			case " ", "x":
				f.starred = !f.starred
			case "enter":
				if err := f.validate(); err != nil {
					f.errMsg = err.Error()
					return nil
				}
				f.saved = true
			}
			return nil
		case efTags:
			if msg.Type == tea.KeyEnter {
				f.moveFocus(1)
				return nil
			}
			var cmd tea.Cmd
			f.tags, cmd = f.tags.Update(msg)
			return cmd
		case efDue:
			if msg.Type == tea.KeyEnter {
				f.moveFocus(1)
				return nil
			}
			var cmd tea.Cmd
			f.due, cmd = f.due.Update(msg)
			return cmd
		case efNotes:
			var cmd tea.Cmd
			f.notes, cmd = f.notes.Update(msg)
			return cmd
		}
	}
	return nil
}

func (f *editFormModel) validate() error {
	if strings.TrimSpace(f.content.Value()) == "" {
		return fmt.Errorf("content is empty")
	}
	if _, err := domain.NormalizeSpace(f.space.Value()); err != nil {
		return err
	}
	if _, err := domain.ParseTags([]string{f.tags.Value()}); err != nil {
		return err
	}
	if _, err := domain.ParseDueAt(f.due.Value(), time.Now()); err != nil {
		return err
	}
	return nil
}

func (f *editFormModel) toCreateInput() (app.CreateInput, error) {
	if err := f.validate(); err != nil {
		return app.CreateInput{}, err
	}
	space, err := domain.NormalizeSpace(f.space.Value())
	if err != nil {
		return app.CreateInput{}, err
	}
	tags, err := domain.ParseTags([]string{f.tags.Value()})
	if err != nil {
		return app.CreateInput{}, err
	}
	due, err := domain.ParseDueAt(f.due.Value(), time.Now())
	if err != nil {
		return app.CreateInput{}, err
	}
	return app.CreateInput{
		Content: strings.TrimSpace(f.content.Value()),
		Notes:   strings.TrimSpace(f.notes.Value()),
		Status:  f.status,
		Space:   space,
		Tags:    tags,
		Starred: f.starred,
		DueAt:   due,
	}, nil
}

func (f *editFormModel) toPatch() (app.Patch, bool, error) {
	if err := f.validate(); err != nil {
		return app.Patch{}, false, err
	}
	content := strings.TrimSpace(f.content.Value())
	notes := strings.TrimSpace(f.notes.Value())
	space, err := domain.NormalizeSpace(f.space.Value())
	if err != nil {
		return app.Patch{}, false, err
	}
	tags, err := domain.ParseTags([]string{f.tags.Value()})
	if err != nil {
		return app.Patch{}, false, err
	}
	due, err := domain.ParseDueAt(f.due.Value(), time.Now())
	if err != nil {
		return app.Patch{}, false, err
	}

	var p app.Patch
	changed := false
	if content != f.original.Content {
		p.Content = &content
		changed = true
	}
	if notes != f.original.Notes {
		p.Notes = &notes
		p.BaseNotes = &f.original.Notes
		changed = true
	}
	if f.status != f.original.Status {
		st := f.status
		p.Status = &st
		changed = true
	}
	if f.starred != f.original.IsStarred {
		st := f.starred
		p.Starred = &st
		changed = true
	}
	if space != f.original.Space {
		if space == "" {
			p.ClearSpace = true
		} else {
			p.Space = &space
		}
		changed = true
	}
	if !slices.Equal(tags, f.original.Tags) {
		// Send only the difference so tags added elsewhere while the form was
		// open are kept.
		p.AddTags = tagsNotIn(tags, f.original.Tags)
		p.RemoveTags = tagsNotIn(f.original.Tags, tags)
		changed = true
	}
	if due != f.original.DueAt {
		if due == "" {
			p.ClearDue = true
		} else {
			p.DueAt = &due
		}
		changed = true
	}
	return p, changed, nil
}

func tagsNotIn(tags, other []string) []string {
	var out []string
	for _, tag := range tags {
		if !slices.Contains(other, tag) {
			out = append(out, tag)
		}
	}
	return out
}

// render renders Artboard 06 (80 × 21 clamped cleanly down to 60 × 16).
func (f *editFormModel) render(t uiTheme, termW, termH int) string {
	w := min(80, max(54, termW-4))
	if termW >= 58 && termW-4 < 56 {
		w = termW - 2
	}
	innerW := w - 2
	boxW := max(24, innerW-4) // 2-cell side padding inside modal

	// Determine whether we need compact vertical chrome to stay within termH.
	compactV := termH > 0 && termH < 22
	narrowW := innerW < 68

	// bubbles/textinput renders Width+1 cells (extra cursor cell), so set Width = boxInner - 1
	// so bracket() never appends a spurious trailing ellipsis when text fits.
	contentInnerW := max(16, boxW-4)
	f.content.Width = contentInnerW - 1

	spaceInnerW := 18
	if narrowW {
		// Compact meta row: "▸ Space [ <space> ] ▸◀ Archived ▶ ▸Star [★ on]"
		// Fixed non-space cells: 8 + 4 + 1 + 1 + 12 + 1 + 1 + 5 + 8 = 41
		spaceInnerW = max(10, min(18, innerW-42))
	}
	f.space.Width = spaceInnerW - 1

	tagsInnerW := min(20, max(12, innerW-16))
	f.tags.Width = tagsInnerW - 1

	dueInnerW := min(20, max(16, innerW-16))
	f.due.Width = dueInnerW - 1

	f.notes.SetWidth(max(20, boxW-4))
	// Calculate exact notesH so total modal height never exceeds termH.
	// Spacious chrome: 16 lines + notesH; Compact chrome: 12 lines + notesH (+1 if errMsg).
	notesH := 5
	if compactV {
		chrome := 12
		if f.errMsg != "" {
			chrome++
		}
		notesH = max(1, termH-chrome)
		if notesH > 5 {
			notesH = 5
		}
	} else if termH > 0 && termH < 24 {
		notesH = max(3, termH-17)
	}
	f.notes.SetHeight(notesH)

	heading := "New task"
	if !f.isNew {
		heading = "Edit task #" + f.original.ID
	}
	title := t.textBold.Render(heading)
	topRight := ""
	if f.isModified() {
		topRight = t.syncBusy.Render(glyphBullet + " modified")
	}

	mark := func(field editField) string {
		if f.focus == field {
			return t.cursorFoc.Render(glyphCursorFocused)
		}
		return " "
	}
	bracket := func(field editField, inner string, width int) string {
		bs := t.mutedBorder
		if f.focus == field {
			bs = t.focusBorder
		}
		vis := lipgloss.Width(inner)
		if vis > width {
			inner = truncateCell(inner, width)
			vis = lipgloss.Width(inner)
		}
		if vis < width {
			inner += strings.Repeat(" ", width-vis)
		}
		return bs.Render("[ ") + inner + bs.Render(" ]")
	}

	lines := []string{
		t.renderTopBorder(w, title, topRight, true, false),
	}
	if !compactV {
		lines = append(lines, t.wrapBoxLine(w, "", true, false))
	}

	// Content field
	lines = append(lines, t.wrapBoxLine(w, mark(efContent)+" "+t.textBold.Render("Content"), true, false))
	lines = append(lines, t.wrapBoxLine(w, "  "+bracket(efContent, f.content.View(), contentInnerW), true, false))
	if !compactV {
		lines = append(lines, t.wrapBoxLine(w, "", true, false))
	}

	// Space + Status + Star row
	spaceBox := bracket(efSpace, f.space.View(), spaceInnerW)
	statusVal := t.statusStyle(f.status, f.focus == efStatus).Render(statusTitle(f.status))
	arrowSt := t.mutedBorder
	if f.focus == efStatus {
		arrowSt = t.focusBorder
	}
	statusCtrl := arrowSt.Render(glyphLeft) + " " + statusVal + " " + arrowSt.Render(glyphRight)

	starTxt := t.textMuted.Render("off")
	if f.starred {
		starTxt = t.star.Render(glyphStar + " on")
	}
	starCtrl := bracket(efStarred, starTxt, 4)

	var metaRow string
	if narrowW {
		metaRow = mark(efSpace) + " " + t.textMuted.Render("Space ") + spaceBox +
			" " + mark(efStatus) + statusCtrl +
			" " + mark(efStarred) + t.textMuted.Render("Star ") + starCtrl
	} else {
		metaRow = mark(efSpace) + " " + t.textMuted.Render("Space ") + spaceBox +
			"  " + mark(efStatus) + t.textMuted.Render("Status ") + statusCtrl +
			"  " + mark(efStarred) + t.textMuted.Render("Star ") + starCtrl
	}
	lines = append(lines, t.wrapBoxLine(w, metaRow, true, false))

	// Tags row
	tagsBox := bracket(efTags, f.tags.View(), tagsInnerW)
	tagsRow := mark(efTags) + " " + t.textMuted.Render("Tags  ") + tagsBox
	if !narrowW {
		tagsRow += "   " + t.textMuted.Render("comma separated "+glyphDot+" # optional")
	}
	lines = append(lines, t.wrapBoxLine(w, tagsRow, true, false))

	// Due row
	dueBox := bracket(efDue, f.due.View(), dueInnerW)
	dueRow := mark(efDue) + " " + t.textMuted.Render("Due   ") + dueBox
	if !narrowW {
		dueRow += "   " + t.textMuted.Render("YYYY-MM-DD [HH:MM] "+glyphDot+" today "+glyphDot+" +3d")
	} else {
		dueRow += "  " + t.textMuted.Render("YYYY-MM-DD [HH:MM]")
	}
	lines = append(lines, t.wrapBoxLine(w, dueRow, true, false))
	if !compactV {
		lines = append(lines, t.wrapBoxLine(w, "", true, false))
	}

	// Notes header + framed textarea
	notesHdrLeft := mark(efNotes) + " " + t.textBold.Render("Notes")
	notesHdrRight := renderKeyPair(t, "ctrl+e", "open in $EDITOR")
	gap := max(2, innerW-lipgloss.Width(notesHdrLeft)-lipgloss.Width(notesHdrRight)-2)
	lines = append(lines, t.wrapBoxLine(w, notesHdrLeft+strings.Repeat(" ", gap)+notesHdrRight, true, false))

	notesFocused := f.focus == efNotes
	lines = append(lines, t.wrapBoxLine(w, "  "+t.renderTopBorder(boxW, "", "", notesFocused, false), true, false))
	areaLines := strings.Split(f.notes.View(), "\n")
	for r := 0; r < notesH; r++ {
		ln := ""
		if r < len(areaLines) {
			ln = " " + areaLines[r]
		}
		lines = append(lines, t.wrapBoxLine(w, "  "+t.wrapBoxLine(boxW, ln, notesFocused, false), true, false))
	}
	totalNoteLines := strings.Count(f.notes.Value(), "\n") + 1
	moreHint := ""
	if totalNoteLines > notesH {
		moreHint = t.textMuted.Render(fmt.Sprintf("%s %d more lines", glyphDown, totalNoteLines-notesH))
	}
	lines = append(lines, t.wrapBoxLine(w, "  "+t.renderBottomBorder(boxW, moreHint, notesFocused, false), true, false))

	if f.errMsg != "" {
		lines = append(lines, t.wrapBoxLine(w, "  "+t.errStyle.Render(glyphWarn+" "+f.errMsg), true, false))
	} else if !compactV {
		lines = append(lines, t.wrapBoxLine(w, "", true, false))
	}

	lines = append(lines, t.renderDivider(w, "", "", true, false))
	var hints string
	if f.confirmDiscard {
		hints = t.errStyle.Bold(true).Render(glyphWarn+" Unsaved changes") + "  " +
			joinHintItems(t, []string{
				renderKeyPair(t, "y", "discard"),
				renderKeyPair(t, "n/esc", "Keep editing"),
				renderKeyPair(t, "ctrl+s", "save"),
			}, max(10, innerW-22), 2)
	} else {
		hints = joinHintItems(t, []string{
			renderKeyPair(t, "tab", "next field"),
			renderKeyPair(t, "shift+tab", "prev"),
			renderKeyPair(t, "ctrl+s", "save"),
			renderKeyPair(t, "esc", "cancel"),
		}, innerW-2, 2)
	}
	lines = append(lines, t.wrapBoxLine(w, " "+hints, true, false))
	lines = append(lines, t.renderBottomBorder(w, "", true, false))
	return strings.Join(lines, "\n")
}

func prevEditStatus(status domain.TaskStatus, isNew bool) domain.TaskStatus {
	list := domain.AllStatuses()
	if isNew {
		list = domain.NonArchivedStatuses()
	}
	for i, c := range list {
		if c == status && i > 0 {
			return list[i-1]
		}
	}
	return status
}

func nextEditStatus(status domain.TaskStatus, isNew bool) domain.TaskStatus {
	list := domain.AllStatuses()
	if isNew {
		list = domain.NonArchivedStatuses()
	}
	for i, c := range list {
		if c == status && i < len(list)-1 {
			return list[i+1]
		}
	}
	return status
}

func openNotesInEditor(current string) tea.Cmd {
	editor := strings.TrimSpace(os.Getenv("VISUAL"))
	if editor == "" {
		editor = strings.TrimSpace(os.Getenv("EDITOR"))
	}
	if editor == "" {
		return func() tea.Msg {
			return editorFinishedMsg{err: fmt.Errorf("$VISUAL / $EDITOR is not set")}
		}
	}
	tmp, err := os.CreateTemp("", "lazytodo-notes-*.md")
	if err != nil {
		return func() tea.Msg { return editorFinishedMsg{err: err} }
	}
	tmpPath := tmp.Name()
	_, _ = tmp.WriteString(current)
	_ = tmp.Close()

	parts := strings.Fields(editor)
	args := append(parts[1:], tmpPath)
	c := exec.Command(parts[0], args...)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		defer os.Remove(tmpPath)
		if err != nil {
			return editorFinishedMsg{err: err}
		}
		raw, readErr := os.ReadFile(tmpPath)
		return editorFinishedMsg{content: string(raw), err: readErr}
	})
}

// standaloneEditProgram wraps editFormModel as a tea.Model for `lazytodo edit <id>`.
type standaloneEditProgram struct {
	form editFormModel
}

func (p standaloneEditProgram) Init() tea.Cmd { return textinput.Blink }

func (p standaloneEditProgram) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if ws, ok := msg.(tea.WindowSizeMsg); ok {
		p.form.width = ws.Width
		return p, nil
	}
	cmd := p.form.update(msg)
	if p.form.saved || p.form.cancelled {
		return p, tea.Quit
	}
	return p, cmd
}

func (p standaloneEditProgram) View() string {
	return p.form.render(p.form.theme, p.form.width, 26)
}

// RunEditForm opens the standalone interactive editor for `lazytodo edit <id>`.
func RunEditForm(item domain.Task) (app.Patch, bool, error) {
	if !term.IsTerminal(os.Stdout.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
		return app.Patch{}, false, ErrNoTerminal
	}
	out := termenv.NewOutput(os.Stdout)
	renderer := lipgloss.NewRenderer(os.Stdout)
	selBg := detectSelectionBg(out)
	form := newEditFormModel(item, false, renderer, selBg)

	prog := tea.NewProgram(standaloneEditProgram{form: form}, tea.WithOutput(os.Stdout))
	res, err := prog.Run()
	if err != nil {
		return app.Patch{}, false, err
	}
	final, ok := res.(standaloneEditProgram)
	if !ok || final.form.cancelled || !final.form.saved {
		return app.Patch{}, false, nil
	}
	return final.form.toPatch()
}
