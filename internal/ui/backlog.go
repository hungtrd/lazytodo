package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/hungtrd/lazytodo/internal/domain"
)

// renderBacklogView renders the full-width Backlog table (Phương án A):
// shares the visual language of Archive View while supporting Space/Tag/Live
// filtering, Star sorting, quick promote (t/L -> Todo), and inline capture (n).
func (m Model) renderBacklogView(mainH int) string {
	w := max(20, m.width)
	h := max(5, mainH)
	t := m.theme
	focused := m.overlay == overlayNone && !m.filterEditing
	items := m.filteredBacklog

	// 2 rows inside body for table header + divider.
	dataH := max(1, h-4)
	cur := m.backlogCursorIndex()
	scroll := m.backlogScroll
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

	title := t.textBold.Render("Backlog") + " " + t.textMuted.Render(fmt.Sprintf("%d", len(items)))
	topRight := t.textMuted.Render("someday / later")
	if above > 0 {
		topRight = t.focusBorder.Render(fmt.Sprintf("%s %d above", glyphUp, above))
	}
	botRight := ""
	if below > 0 {
		botRight = t.focusBorder.Render(fmt.Sprintf("%s %d more", glyphDown, below))
	}

	lines := make([]string, 0, h)
	lines = append(lines, t.renderTopBorder(w, title, topRight, focused, false))

	now := time.Now()
	innerW := w - 2
	idW := 5
	spaceW := min(18, max(8, innerW/5))
	const minBacklogContentW = 14
	// Base fixed width: " " + cursor(1) + " " + star(1) + " " + id(idW) + "  " + space(spaceW) + "  " + content + " " + notes(1) + " "
	baseFixedW := 1 + 1 + 1 + 1 + 1 + idW + 2 + spaceW + 2 + 1 + 1 + 1
	rem := innerW - baseFixedW

	// Priority: CONTENT >= 14 -> DUE (full or compact) -> TAGS.
	dueW := 0
	compactDue := false
	maxDueFull, maxDueCompact := 0, 0
	for _, tk := range items {
		if tk.DueAt == "" {
			continue
		}
		if dw := lipgloss.Width(domain.FormatDueShort(tk.DueAt, now)); dw > maxDueFull {
			maxDueFull = dw
		}
		if dw := lipgloss.Width(formatDueCompact(tk.DueAt, now)); dw > maxDueCompact {
			maxDueCompact = dw
		}
	}
	if maxDueFull > 0 {
		fullW := min(maxRowDueWidth, max(maxDueFull, 3))
		compW := min(maxRowDueWidth, max(maxDueCompact, 3))
		if rem-(2+fullW) >= minBacklogContentW {
			dueW = fullW
			rem -= 2 + dueW
		} else if rem-(2+compW) >= minBacklogContentW {
			dueW = compW
			compactDue = true
			rem -= 2 + dueW
		}
	}

	tagsW := 0
	wantTagsW := min(18, max(8, innerW/5))
	if rem-(2+wantTagsW) >= minBacklogContentW {
		tagsW = wantTagsW
		rem -= 2 + tagsW
	} else if avail := rem - minBacklogContentW - 2; avail >= 8 {
		tagsW = avail
		rem -= 2 + tagsW
	}
	contentW := max(1, rem)

	hdrParts := []string{
		fmt.Sprintf("     %-*s", idW, "ID"),
		fmt.Sprintf("%-*s", spaceW, "SPACE"),
	}
	if tagsW > 0 {
		hdrParts = append(hdrParts, fmt.Sprintf("%-*s", tagsW, "TAGS"))
	}
	if dueW > 0 {
		hdrParts = append(hdrParts, fmt.Sprintf("%-*s", dueW, "DUE"))
	}
	hdrParts = append(hdrParts, "CONTENT")
	hdr := strings.Join(hdrParts, "  ")
	lines = append(lines, t.wrapBoxLine(w, t.textMuted.Render(hdr), focused, false))
	divider := " " + t.mutedBorder.Render(strings.Repeat("─", max(0, innerW-2))) + " "
	lines = append(lines, t.wrapBoxLine(w, divider, focused, false))

	switch {
	case len(m.allTasks[domain.TaskStatusBacklog]) == 0:
		for r := 0; r < dataH; r++ {
			cell := ""
			switch r {
			case 1:
				cell = "   " + t.textMuted.Render("No backlog tasks yet.")
			case 2:
				cell = "   " + renderKeyPair(t, "n", "capture a task for later") + "  " +
					t.mutedBorder.Render(glyphDot) + "  " +
					renderKeyPair(t, "b", "defer from board")
			}
			lines = append(lines, t.wrapBoxLine(w, cell, focused, false))
		}
	case len(items) == 0:
		for r := 0; r < dataH; r++ {
			cell := ""
			if r == 1 {
				cell = "   " + t.textMuted.Render("No backlog tasks match current filter — ") +
					renderKeyPair(t, "esc", "clear") + "  " + renderKeyPair(t, "p", "space")
			}
			lines = append(lines, t.wrapBoxLine(w, cell, focused, false))
		}
	default:
		_, activeTags := parseLiveFilter(m.filterRaw)
		rl := rowLayout{activeTags: activeTags, now: now, compactDue: compactDue}
		for r := 0; r < dataH; r++ {
			idx := scroll + r
			if idx >= len(items) {
				lines = append(lines, t.wrapBoxLine(w, "", focused, false))
				continue
			}
			tk := items[idx]
			sel := idx == cur && focused
			lines = append(lines, t.wrapBoxLine(w, renderBacklogRow(t, tk, rl, sel, innerW, idW, spaceW, tagsW, dueW, contentW), focused, false))
		}
	}

	lines = append(lines, t.renderBottomBorder(w, botRight, focused, false))
	return strings.Join(lines, "\n")
}

func renderBacklogRow(t uiTheme, tk domain.Task, rl rowLayout, sel bool, innerW, idW, spaceW, tagsW, dueW, contentW int) string {
	cursor := t.selSpace(1, sel)
	if sel {
		cursor = t.withSel(t.cursorFoc, true).Render(glyphCursorFocused)
	}
	star := t.selSpace(1, sel)
	if tk.IsStarred {
		star = t.withSel(t.star, sel).Render(glyphStar)
	}

	idText := truncateCell("#"+tk.ID, idW)
	idCell := t.withSel(t.textMuted, sel).Render(idText) + t.selSpace(idW-lipgloss.Width(idText), sel)

	spaceLabel := tk.Space
	spaceSt := t.spaceRow
	if spaceLabel == "" {
		spaceLabel = "inbox"
		spaceSt = t.textMuted
	} else if t.noColor {
		spaceLabel = "[" + spaceLabel + "]"
	}
	spaceText := truncateCell(spaceLabel, spaceW)
	spaceCell := t.withSel(spaceSt, sel).Render(spaceText) + t.selSpace(spaceW-lipgloss.Width(spaceText), sel)

	var tagsCell string
	if tagsW > 0 {
		tagsText := truncateCell(rl.tagsLabel(tk.Tags), tagsW)
		tagsCell = t.withSel(t.tag, sel).Render(tagsText) + t.selSpace(tagsW-lipgloss.Width(tagsText), sel)
	}

	var dueCell string
	if dueW > 0 {
		dueLbl := domain.FormatDueShort(tk.DueAt, rl.now)
		if rl.compactDue {
			dueLbl = formatDueCompact(tk.DueAt, rl.now)
		}
		dueText := truncateCell(dueLbl, dueW)
		dueSt := t.dueStyle(domain.ClassifyDue(tk.DueAt, tk.Status, rl.now))
		dueCell = t.withSel(dueSt, sel).Render(dueText) + t.selSpace(dueW-lipgloss.Width(dueText), sel)
	}

	contentText := truncateCell(firstLineClean(tk.Content), contentW)
	contentSt := t.textPrimary
	if sel {
		contentSt = contentSt.Bold(true)
	}
	contentCell := t.withSel(contentSt, sel).Render(contentText) + t.selSpace(contentW-lipgloss.Width(contentText), sel)

	notesCell := t.selSpace(1, sel)
	if strings.TrimSpace(tk.Notes) != "" {
		notesCell = t.withSel(t.textMuted, sel).Render(glyphNotes)
	}

	var b strings.Builder
	b.WriteString(t.selSpace(1, sel))
	b.WriteString(cursor)
	b.WriteString(t.selSpace(1, sel))
	b.WriteString(star)
	b.WriteString(t.selSpace(1, sel))
	b.WriteString(idCell)
	b.WriteString(t.selSpace(2, sel))
	b.WriteString(spaceCell)
	if tagsW > 0 {
		b.WriteString(t.selSpace(2, sel))
		b.WriteString(tagsCell)
	}
	if dueW > 0 {
		b.WriteString(t.selSpace(2, sel))
		b.WriteString(dueCell)
	}
	b.WriteString(t.selSpace(2, sel))
	b.WriteString(contentCell)
	b.WriteString(t.selSpace(1, sel))
	b.WriteString(notesCell)
	b.WriteString(t.selSpace(1, sel))

	if curW := lipgloss.Width(b.String()); curW < innerW {
		b.WriteString(t.selSpace(innerW-curW, sel))
	}
	return b.String()
}
