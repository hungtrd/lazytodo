package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"go.hung.rocks/lazytodo/internal/domain"
)

type detailModel struct {
	task   domain.Task
	scroll int
}

// detailMetrics computes layout measurements shared by Update (for scroll clamping)
// and render so scroll bounds never drift from the rendered viewport.
func (d detailModel) metrics(termW, termH int) (w, innerW, contentW, notesAvail, maxScroll int, contentLines, tsLines, noteLines []string) {
	w = min(80, max(44, termW-8))
	maxH := max(14, (termH*80)/100)
	innerW = w - 2
	contentW = max(20, innerW-4)

	contentLines = wrapText(ansi.Strip(d.task.Content), contentW)
	if len(contentLines) > 3 {
		contentLines = contentLines[:3]
	}

	tsParts := []string{"Created " + fmtTimestamp(d.task.CreatedAt)}
	if d.task.StartedAt != 0 {
		tsParts = append(tsParts, "Started "+fmtTimestamp(d.task.StartedAt))
	}
	if d.task.CompletedAt != 0 {
		tsParts = append(tsParts, "Completed "+fmtTimestamp(d.task.CompletedAt))
	}
	if d.task.UpdatedAt != 0 {
		tsParts = append(tsParts, "Updated "+relativeTime(d.task.UpdatedAt))
	}
	if d.task.ArchivedAt != 0 {
		tsParts = append(tsParts, "Archived "+fmtTimestamp(d.task.ArchivedAt))
	}
	tsSep := " " + glyphDot + " "
	curTS := ""
	for _, part := range tsParts {
		if curTS == "" {
			curTS = part
			continue
		}
		if lipgloss.Width(curTS+tsSep+part) <= contentW {
			curTS += tsSep + part
		} else {
			tsLines = append(tsLines, curTS)
			curTS = part
		}
	}
	if curTS != "" {
		tsLines = append(tsLines, curTS)
	}

	if strings.TrimSpace(d.task.Notes) != "" {
		noteLines = wrapText(ansi.Strip(d.task.Notes), contentW)
	}

	fixedH := 8 + len(contentLines) + len(tsLines)
	if d.task.DueAt != "" {
		fixedH++
	}
	notesAvail = max(3, maxH-fixedH)
	if len(noteLines) > 0 && len(noteLines) < notesAvail {
		notesAvail = len(noteLines)
	}
	if len(noteLines) == 0 {
		notesAvail = 1
	}
	maxScroll = max(0, len(noteLines)-notesAvail)
	return
}

func (d *detailModel) scrollBy(delta, termW, termH int) {
	_, _, _, _, maxScroll, _, _, _ := d.metrics(termW, termH)
	if d.scroll > maxScroll {
		d.scroll = maxScroll
	}
	if d.scroll < 0 {
		d.scroll = 0
	}
	d.scroll += delta
	if d.scroll < 0 {
		d.scroll = 0
	}
	if d.scroll > maxScroll {
		d.scroll = maxScroll
	}
}

func (d *detailModel) scrollToTop() {
	d.scroll = 0
}

func (d *detailModel) scrollToBottom(termW, termH int) {
	_, _, _, _, maxScroll, _, _, _ := d.metrics(termW, termH)
	d.scroll = maxScroll
}

func (d detailModel) pageStep(termW, termH int) int {
	_, _, _, notesAvail, _, _, _, _ := d.metrics(termW, termH)
	return max(1, notesAvail/2)
}

// render renders Artboard 05 (Task detail overlay):
// width = min(80, W-8), max height = 80% H, scrollable Notes section.
func (d *detailModel) render(t uiTheme, termW, termH int) string {
	w, innerW, _, notesAvail, maxScroll, contentLines, tsLines, noteLines := d.metrics(termW, termH)

	title := t.textBold.Render("Task #" + d.task.ID)
	rightParts := []string{t.textMuted.Render("uid " + d.task.UID)}
	if d.task.IsStarred {
		rightParts = append(rightParts, t.star.Render(glyphStar))
	}
	topRight := strings.Join(rightParts, "  ")

	// Metadata row 1: Status ● Doing   Space work/iam   Tags #bug #urgent
	statusVal := t.statusStyle(d.task.Status, false).Render(glyphBullet + " " + statusTitle(d.task.Status))
	spaceVal := t.textMuted.Render("inbox")
	if d.task.Space != "" {
		lbl := d.task.Space
		if t.noColor {
			lbl = "[" + lbl + "]"
		}
		spaceVal = t.spacePill.Render(lbl)
	}
	tagsVal := t.textMuted.Render("—")
	if len(d.task.Tags) > 0 {
		parts := make([]string, len(d.task.Tags))
		for i, tg := range d.task.Tags {
			parts[i] = "#" + tg
		}
		tagsVal = t.tag.Render(strings.Join(parts, " "))
	}
	meta1 := t.textMuted.Render("Status ") + statusVal +
		"     " + t.textMuted.Render("Space ") + spaceVal +
		"     " + t.textMuted.Render("Tags ") + tagsVal

	// Optional Due line
	metaDue := ""
	if d.task.DueAt != "" {
		urgency := domain.ClassifyDue(d.task.DueAt, d.task.Status, time.Now())
		dueText := d.task.DueAt
		switch urgency {
		case domain.DueOverdue:
			dueText += " (overdue)"
		case domain.DueSoon:
			dueText += " (due soon)"
		}
		metaDue = t.textMuted.Render("Due    ") + t.dueStyle(urgency).Render(dueText)
	}

	if d.scroll > maxScroll {
		d.scroll = maxScroll
	}
	if d.scroll < 0 {
		d.scroll = 0
	}
	below := max(0, len(noteLines)-(d.scroll+notesAvail))

	lines := make([]string, 0, 12+len(contentLines)+len(tsLines)+notesAvail)
	lines = append(lines, t.renderTopBorder(w, title, topRight, true, false))
	lines = append(lines, t.wrapBoxLine(w, "", true, false))
	for _, cl := range contentLines {
		lines = append(lines, t.wrapBoxLine(w, "  "+t.textBold.Render(cl), true, false))
	}
	lines = append(lines, t.wrapBoxLine(w, "", true, false))
	lines = append(lines, t.wrapBoxLine(w, "  "+meta1, true, false))
	if metaDue != "" {
		lines = append(lines, t.wrapBoxLine(w, "  "+metaDue, true, false))
	}
	for _, tl := range tsLines {
		lines = append(lines, t.wrapBoxLine(w, "  "+t.textMuted.Render(tl), true, false))
	}
	lines = append(lines, t.wrapBoxLine(w, "", true, false))

	notesRight := t.textMuted.Render("empty")
	if len(noteLines) > 0 {
		notesRight = t.textMuted.Render(fmt.Sprintf("%d lines", len(noteLines)))
	}
	lines = append(lines, t.renderDivider(w, t.textBold.Render("Notes"), notesRight, true, false))

	if len(noteLines) == 0 {
		lines = append(lines, t.wrapBoxLine(w, "  "+t.textMuted.Render("No notes yet. Press e to add notes."), true, false))
	} else {
		for r := 0; r < notesAvail; r++ {
			idx := d.scroll + r
			if idx >= len(noteLines) {
				lines = append(lines, t.wrapBoxLine(w, "", true, false))
				continue
			}
			lines = append(lines, t.wrapBoxLine(w, "  "+t.textPrimary.Render(noteLines[idx]), true, false))
		}
	}

	scrollRight := ""
	if below > 0 && d.scroll > 0 {
		scrollRight = t.focusBorder.Render(fmt.Sprintf("%s %d %s %s %d %s j/k g/G ctrl+d/u", glyphUp, d.scroll, glyphDot, glyphDown, below, glyphDot))
	} else if below > 0 {
		scrollRight = t.focusBorder.Render(fmt.Sprintf("%s %d more %s j/k g/G ctrl+d/u", glyphDown, below, glyphDot))
	} else if d.scroll > 0 {
		scrollRight = t.focusBorder.Render(fmt.Sprintf("%s %d above %s j/k g/G ctrl+d/u", glyphUp, d.scroll, glyphDot))
	}
	lines = append(lines, t.renderDivider(w, "", scrollRight, true, false))

	hintItems := []string{
		renderKeyPair(t, "e", "edit"),
		renderKeyPair(t, "space", "done"),
		renderKeyPair(t, "s", "star"),
		renderKeyPair(t, "H/L", "move"),
		renderKeyPair(t, "b", "backlog"),
		renderKeyPair(t, "y", "yank"),
		renderKeyPair(t, "Y", "id"),
		renderKeyPair(t, "d", "archive"),
		renderKeyPair(t, "esc", "close"),
	}
	hints := joinHintItems(t, hintItems, innerW-2, 2)
	lines = append(lines, t.wrapBoxLine(w, " "+hints, true, false))
	lines = append(lines, t.renderBottomBorder(w, "", true, false))
	return strings.Join(lines, "\n")
}

func wrapText(text string, width int) []string {
	if width < 4 {
		width = 4
	}
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	rawLines := strings.Split(normalized, "\n")
	var out []string
	for _, raw := range rawLines {
		if raw == "" {
			out = append(out, "")
			continue
		}
		for lipgloss.Width(raw) > width {
			cut := ansi.Truncate(raw, width, "")
			// Try breaking at last space for readability.
			if sp := strings.LastIndex(cut, " "); sp > width/3 {
				out = append(out, strings.TrimRight(cut[:sp], " "))
				raw = strings.TrimLeft(raw[sp+1:], " ")
			} else {
				out = append(out, cut)
				raw = strings.TrimPrefix(raw, cut)
			}
		}
		out = append(out, raw)
	}
	return out
}

func fmtTimestamp(ts int64) string {
	if ts == 0 {
		return "-"
	}
	return time.Unix(ts, 0).Local().Format("2006-01-02 15:04")
}

func relativeTime(ts int64) string {
	if ts == 0 {
		return "-"
	}
	d := time.Since(time.Unix(ts, 0))
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmtTimestamp(ts)
	}
}
