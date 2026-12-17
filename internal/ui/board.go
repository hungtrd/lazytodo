package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hungtrd/lazytodo/internal/domain"
)

var boardStatuses = domain.ActiveStatuses()

func statusTitle(s domain.TaskStatus) string {
	switch s {
	case domain.TaskStatusBacklog:
		return "Backlog"
	case domain.TaskStatusTodo:
		return "Todo"
	case domain.TaskStatusDoing:
		return "Doing"
	case domain.TaskStatusDone:
		return "Done"
	case domain.TaskStatusArchived:
		return "Archived"
	default:
		return "Unknown"
	}
}

func prevBoardStatus(s domain.TaskStatus) domain.TaskStatus {
	switch s {
	case domain.TaskStatusDoing:
		return domain.TaskStatusTodo
	case domain.TaskStatusDone:
		return domain.TaskStatusDoing
	default:
		return domain.TaskStatusTodo
	}
}

func nextBoardStatus(s domain.TaskStatus) domain.TaskStatus {
	switch s {
	case domain.TaskStatusTodo:
		return domain.TaskStatusDoing
	case domain.TaskStatusDoing:
		return domain.TaskStatusDone
	default:
		return domain.TaskStatusDone
	}
}

// isVertical returns true when vertical layout is toggled on OR when terminal
// width is below the 100-column horizontal breakpoint (Spec 3).
func (m Model) isVertical() bool {
	return m.vertical || m.width < 100
}

func (m Model) renderBoard(mainH int) string {
	if mainH < 3 {
		mainH = 3
	}
	if m.isVertical() {
		return m.renderVerticalBoard(mainH)
	}
	return m.renderHorizontalBoard(mainH)
}

func (m Model) renderHorizontalBoard(mainH int) string {
	// Spec 3: colW = floor((W - 2) / 3), gap 1 cell, remainder goes to last col.
	baseW := (m.width - 2) / 3
	rem := (m.width - 2) - baseW*3
	widths := [3]int{baseW, baseW, baseW + rem}

	cols := make([]string, 3)
	for i, st := range boardStatuses {
		cols[i] = m.renderColumn(st, widths[i], mainH)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, cols[0], " ", cols[1], " ", cols[2])
}

func (m Model) renderVerticalBoard(mainH int) string {
	// Spec 3: focused section gets 50% height, others 25% each, min 3 rows each.
	focH := max(3, mainH/2)
	rem := max(6, mainH-focH)
	other1 := max(3, rem/2)
	other2 := max(3, mainH-focH-other1)
	// Adjust if total slightly exceeds mainH on small screens.
	for focH+other1+other2 > mainH && focH > 3 {
		focH--
	}

	heights := [3]int{}
	otherIdx := 0
	for i, st := range boardStatuses {
		if st == m.focused {
			heights[i] = focH
		} else {
			if otherIdx == 0 {
				heights[i] = other1
			} else {
				heights[i] = other2
			}
			otherIdx++
		}
	}

	sections := make([]string, 3)
	for i, st := range boardStatuses {
		sections[i] = m.renderColumn(st, m.width, heights[i])
	}
	return strings.Join(sections, "\n")
}

func (m Model) renderColumn(st domain.TaskStatus, w, h int) string {
	if w < 4 {
		w = 4
	}
	if h < 3 {
		h = 3
	}
	t := m.theme
	focused := st == m.focused && m.overlay == overlayNone && !m.filterEditing && m.view == viewBoard
	items := m.filtered[st]
	bodyH := h - 2

	// Calculate scroll window clamped cleanly to cursor.
	curIdx := m.cursorIndex(st)
	scroll := m.scrollOffset[st]
	if curIdx < scroll {
		scroll = curIdx
	}
	if curIdx >= scroll+bodyH {
		scroll = curIdx - bodyH + 1
	}
	maxScroll := max(0, len(items)-bodyH)
	if scroll > maxScroll {
		scroll = maxScroll
	}
	if scroll < 0 {
		scroll = 0
	}

	above := scroll
	below := max(0, len(items)-(scroll+bodyH))

	// Title on top border: "Todo 35" (name in status.*, bold if focused; count faint).
	titleText := t.statusStyle(st, focused).Render(statusTitle(st)) + " " + t.textMuted.Render(fmt.Sprintf("%d", len(items)))
	topHint := ""
	if above > 0 {
		hs := t.textMuted
		if focused && !t.noColor {
			hs = t.focusBorder
		}
		topHint = hs.Render(fmt.Sprintf("%s %d above", glyphUp, above))
	}
	botHint := ""
	if below > 0 {
		hs := t.textMuted
		if focused && !t.noColor {
			hs = t.focusBorder
		}
		botHint = hs.Render(fmt.Sprintf("%s %d more", glyphDown, below))
	}

	lines := make([]string, 0, h)
	lines = append(lines, t.renderTopBorder(w, titleText, topHint, focused, false))

	innerW := w - 2
	// Handle empty states matching Artboards 04, 11, 12!
	switch {
	case m.totalActiveCount() == 0 && st == domain.TaskStatusTodo:
		blCount := len(m.allTasks[domain.TaskStatusBacklog])
		var emptyLines []string
		if blCount > 0 {
			emptyLines = []string{
				"",
				" " + t.textMuted.Render("No active tasks."),
				" " + renderKeyPair(t, "n ", "create a task"),
				" " + renderKeyPair(t, "B ", fmt.Sprintf("open backlog (%d)", blCount)),
				" " + renderKeyPair(t, "? ", "all shortcuts"),
			}
		} else {
			emptyLines = []string{
				"",
				" " + t.textMuted.Render("No tasks yet."),
				" " + renderKeyPair(t, "n ", "create your first task"),
				" " + renderKeyPair(t, "? ", "all shortcuts"),
			}
		}
		for r := 0; r < bodyH; r++ {
			cell := ""
			if r < len(emptyLines) {
				cell = emptyLines[r]
			}
			lines = append(lines, t.wrapBoxLine(w, cell, focused, false))
		}
	case m.totalFilteredCount() == 0 && (m.spaceFilter != "" || strings.TrimSpace(m.filterRaw) != "") && st == domain.TaskStatusDoing:
		// Artboard 12: centered empty-filtered explanation in middle column.
		filterParts := m.activeFilterSummaryParts()
		msgLines := []string{
			t.textMuted.Render("No tasks match"),
			t.textPrimary.Render(strings.Join(filterParts, " "+glyphDot+" ")),
			"",
			renderKeyPair(t, "esc", "clear filter"),
			renderKeyPair(t, "p", "change space"),
		}
		startRow := max(0, (bodyH-len(msgLines))/2)
		for r := 0; r < bodyH; r++ {
			cell := ""
			if idx := r - startRow; idx >= 0 && idx < len(msgLines) {
				cell = centerText(msgLines[idx], innerW)
			}
			lines = append(lines, t.wrapBoxLine(w, cell, focused, false))
		}
	case len(items) == 0 && (m.filterEditing || strings.TrimSpace(m.filterRaw) != "") && m.totalFilteredCount() > 0:
		// Artboard 04: "no matches" in an empty column while other columns match.
		for r := 0; r < bodyH; r++ {
			cell := ""
			if r == 0 {
				cell = " " + t.textMuted.Render("no matches")
			}
			lines = append(lines, t.wrapBoxLine(w, cell, focused, false))
		}
	default:
		_, activeTags := parseLiveFilter(m.filterRaw)
		rl := computeRowLayout(w, items, m.spaceFilter, m.spaceExact, activeTags, t.noColor)
		for r := 0; r < bodyH; r++ {
			idx := scroll + r
			if idx >= len(items) {
				lines = append(lines, t.wrapBoxLine(w, "", focused, false))
				continue
			}
			tk := items[idx]
			isSel := idx == curIdx
			row := t.renderTaskRow(tk, rl, isSel, focused)
			lines = append(lines, t.wrapBoxLine(w, row, focused, false))
		}
	}

	lines = append(lines, t.renderBottomBorder(w, botHint, focused, false))
	return strings.Join(lines, "\n")
}

func centerText(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	left := (width - w) / 2
	return strings.Repeat(" ", left) + s
}

func (m Model) activeFilterSummaryParts() []string {
	var parts []string
	if m.spaceFilter == domain.SpaceNone {
		parts = append(parts, "inbox")
	} else if m.spaceFilter != "" {
		parts = append(parts, m.spaceFilter)
	}
	q, tags := parseLiveFilter(m.filterRaw)
	if q != "" {
		parts = append(parts, q)
	}
	for _, tg := range tags {
		parts = append(parts, "#"+tg)
	}
	return parts
}
