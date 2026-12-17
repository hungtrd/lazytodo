package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/hungtrd/lazytodo/internal/domain"
)

// renderArchiveView renders Artboard 07 (6B · Archive view): full-width table
// sorted newest archived first, with ID | ARCHIVED | SPACE | CONTENT.
func (m Model) renderArchiveView(mainH int) string {
	w := max(20, m.width)
	h := max(5, mainH)
	t := m.theme
	focused := m.overlay == overlayNone
	items := m.archivedTasks

	// Reserve 2 rows inside body for table header + divider line.
	dataH := max(1, h-4)
	cur := m.archiveCursorIndex()
	scroll := m.archiveScroll
	if cur < scroll {
		scroll = cur
	}
	if cur >= scroll+dataH {
		scroll = cur - dataH + 1
	}
	maxScroll := max(0, len(items)-dataH)
	if scroll > maxScroll {
		scroll = maxScroll
	}
	if scroll < 0 {
		scroll = 0
	}

	above := scroll
	below := max(0, len(items)-(scroll+dataH))

	title := t.textBold.Render("Archived") + " " + t.textMuted.Render(fmt.Sprintf("%d", len(items)))
	topRight := t.textMuted.Render("newest first")
	if above > 0 {
		topRight = t.focusBorder.Render(fmt.Sprintf("%s %d above", glyphUp, above))
	}
	botRight := ""
	if below > 0 {
		botRight = t.focusBorder.Render(fmt.Sprintf("%s %d more", glyphDown, below))
	}

	lines := make([]string, 0, h)
	lines = append(lines, t.renderTopBorder(w, title, topRight, focused, false))

	innerW := w - 2
	// Column widths inside innerW (with 1-cell padding each side).
	idW := 5
	dateW := 16
	spaceW := min(20, max(10, innerW/5))
	contentW := max(10, innerW-2-(2+idW+3+dateW+3+spaceW+3))

	hdr := fmt.Sprintf("   %-*s   %-*s   %-*s   %s", idW, "ID", dateW, "ARCHIVED", spaceW, "SPACE", "CONTENT")
	lines = append(lines, t.wrapBoxLine(w, t.textMuted.Render(hdr), focused, false))
	divider := " " + t.mutedBorder.Render(strings.Repeat("─", max(0, innerW-2))) + " "
	lines = append(lines, t.wrapBoxLine(w, divider, focused, false))

	if len(items) == 0 {
		for r := 0; r < dataH; r++ {
			cell := ""
			if r == 1 {
				cell = "   " + t.textMuted.Render("No archived tasks. Press A or esc to return to board.")
			}
			lines = append(lines, t.wrapBoxLine(w, cell, focused, false))
		}
	} else {
		for r := 0; r < dataH; r++ {
			idx := scroll + r
			if idx >= len(items) {
				lines = append(lines, t.wrapBoxLine(w, "", focused, false))
				continue
			}
			tk := items[idx]
			sel := idx == cur && focused
			lines = append(lines, t.wrapBoxLine(w, renderArchiveRow(t, tk, sel, innerW, idW, dateW, spaceW, contentW), focused, false))
		}
	}

	lines = append(lines, t.renderBottomBorder(w, botRight, focused, false))
	return strings.Join(lines, "\n")
}

func renderArchiveRow(t uiTheme, tk domain.Task, sel bool, innerW, idW, dateW, spaceW, contentW int) string {
	cursor := t.selSpace(1, sel)
	if sel {
		cursor = t.withSel(t.cursorFoc, true).Render(glyphCursorFocused)
	}
	idText := truncateCell("#"+tk.ID, idW)
	idCell := t.withSel(t.textMuted, sel).Render(idText) + t.selSpace(idW-lipgloss.Width(idText), sel)

	ts := tk.ArchivedAt
	if ts == 0 {
		ts = tk.UpdatedAt
	}
	dateText := "-"
	if ts != 0 {
		dateText = time.Unix(ts, 0).Local().Format("2006-01-02 15:04")
	}
	dateCell := t.withSel(t.textMuted, sel).Render(dateText) + t.selSpace(dateW-lipgloss.Width(dateText), sel)

	spaceLabel := tk.Space
	if spaceLabel == "" {
		spaceLabel = "inbox"
	}
	spaceText := truncateCell(spaceLabel, spaceW)
	spaceSt := t.spaceRow
	if tk.Space == "" {
		spaceSt = t.textMuted
	}
	spaceCell := t.withSel(spaceSt, sel).Render(spaceText) + t.selSpace(spaceW-lipgloss.Width(spaceText), sel)

	contentText := truncateCell(firstLineClean(tk.Content), contentW)
	contentSt := t.textPrimary
	if sel {
		contentSt = contentSt.Bold(true)
	}
	contentCell := t.withSel(contentSt, sel).Render(contentText)

	var b strings.Builder
	b.WriteString(t.selSpace(1, sel))
	b.WriteString(cursor)
	b.WriteString(t.selSpace(1, sel))
	b.WriteString(idCell)
	b.WriteString(t.selSpace(3, sel))
	b.WriteString(dateCell)
	b.WriteString(t.selSpace(3, sel))
	b.WriteString(spaceCell)
	b.WriteString(t.selSpace(3, sel))
	b.WriteString(contentCell)

	curW := lipgloss.Width(b.String())
	if curW < innerW {
		b.WriteString(t.selSpace(innerW-curW, sel))
	}
	return b.String()
}
