package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/hungtrd/lazytodo/internal/domain"
)

const (
	minRowContentWidth = 16
	maxRowDueWidth     = 16
	maxRowSpaceWidth   = 12
	maxRowTagsWidth    = 18
)

// rowLayout captures column-wide alignment measurements so every row inside a
// column lines up cleanly along cursor, star, ID, content, space, tags, due, notes.
type rowLayout struct {
	innerW         int // inside borders (colW - 2); includes 1-cell left & right pad
	idWidth        int // max visual width of "#id" in column
	dueWidth       int // 0 if hidden
	spaceWidth     int // 0 if hidden
	tagsWidth      int // 0 if hidden
	showDue        bool
	compactDue     bool // true in narrow panes: drops year century / time when needed
	showSpace      bool
	showTags       bool
	now            time.Time
	activeSpace    string   // current space filter ("", "none", "work", "work/iam")
	exactSpace     bool     // true when Tab exact mode is active
	activeTags     []string // active #tags in filter (hidden on rows per Spec 1)
	colWidth       int      // full column width (determines full path vs leaf for Space)
	leafCollisions map[string]bool
}

func computeRowLayout(colW int, tasks []domain.Task, activeSpace string, exactSpace bool, activeTags []string, noColor bool) rowLayout {
	innerW := max(1, colW-2)
	usable := max(0, innerW-2) // 1 space padding left & right

	idW := 2
	leafOwner := make(map[string]string)
	leafCollisions := make(map[string]bool)
	for _, tk := range tasks {
		if w := len("#" + tk.ID); w > idW {
			idW = w
		}
		if tk.Space != "" {
			leaf := spaceLeaf(tk.Space)
			if prev, ok := leafOwner[leaf]; ok && prev != tk.Space {
				leafCollisions[leaf] = true
			} else {
				leafOwner[leaf] = tk.Space
			}
		}
	}

	now := time.Now()
	rl := rowLayout{
		innerW:         innerW,
		idWidth:        idW,
		now:            now,
		activeSpace:    activeSpace,
		exactSpace:     exactSpace,
		activeTags:     activeTags,
		colWidth:       colW,
		leafCollisions: leafCollisions,
	}

	// Fixed slots: cursor(1) + sp(1) + star(1) + sp(1) + id(idW) + sp(1) + ... + sp(1) + notes(1)
	fixed := 1 + 1 + 1 + 1 + idW + 1 + 1 + 1

	// Measure max due label width (full short form vs compact form for narrow panes).
	maxDueFull := 0
	maxDueCompact := 0
	for _, tk := range tasks {
		if tk.DueAt == "" {
			continue
		}
		if w := lipgloss.Width(domain.FormatDueShort(tk.DueAt, now)); w > maxDueFull {
			maxDueFull = w
		}
		if w := lipgloss.Width(formatDueCompact(tk.DueAt, now)); w > maxDueCompact {
			maxDueCompact = w
		}
	}
	if maxDueFull > maxRowDueWidth {
		maxDueFull = maxRowDueWidth
	}

	// Measure max space label width if space pill should appear.
	maxSpace := 0
	for _, tk := range tasks {
		label := rl.spaceLabel(tk.Space, noColor)
		if w := lipgloss.Width(label); w > maxSpace {
			maxSpace = w
		}
	}
	if maxSpace > maxRowSpaceWidth {
		maxSpace = maxRowSpaceWidth
	}

	// Measure max visible tag string width.
	maxTags := 0
	for _, tk := range tasks {
		label := rl.tagsLabel(tk.Tags)
		if w := lipgloss.Width(label); w > maxTags {
			maxTags = w
		}
	}
	if maxTags > maxRowTagsWidth {
		maxTags = maxRowTagsWidth
	}

	// Budget priority: content >= 16 first, then due (full or compact), then space, then tags.
	rem := usable - fixed
	if maxDueFull > 0 {
		if rem-(maxDueFull+1) >= minRowContentWidth {
			rl.showDue = true
			rl.dueWidth = maxDueFull
			rem -= maxDueFull + 1
		} else if maxDueCompact > 0 && rem-(maxDueCompact+1) >= minRowContentWidth {
			rl.showDue = true
			rl.compactDue = true
			rl.dueWidth = maxDueCompact
			rem -= maxDueCompact + 1
		}
	}
	if maxSpace > 0 && rem-(maxSpace+1) >= minRowContentWidth {
		rl.showSpace = true
		rl.spaceWidth = maxSpace
		rem -= maxSpace + 1
	}
	if maxTags > 0 && rem-(maxTags+1) >= minRowContentWidth {
		rl.showTags = true
		rl.tagsWidth = maxTags
	}
	return rl
}

func spaceLeaf(s string) string {
	if idx := strings.LastIndex(s, "/"); idx >= 0 {
		return s[idx+1:]
	}
	return s
}

// spaceLabel implements the Smart Space Pill rules from Spec 1.
func (rl rowLayout) spaceLabel(taskSpace string, noColor bool) string {
	if taskSpace == "" || rl.activeSpace == domain.SpaceNone {
		return ""
	}
	var text string
	switch {
	case rl.activeSpace == "":
		// Space: All -> leaf (shortest unique suffix), or full path if col >= 60.
		if rl.colWidth >= 60 || rl.leafCollisions[spaceLeaf(taskSpace)] {
			text = taskSpace
		} else {
			text = spaceLeaf(taskSpace)
		}
	case rl.exactSpace || taskSpace == rl.activeSpace:
		// Exact match -> completely hidden to give room to Content.
		return ""
	case strings.HasPrefix(taskSpace, rl.activeSpace+"/"):
		// Filtering parent "work" -> show only "/iam".
		text = "/" + strings.TrimPrefix(taskSpace, rl.activeSpace+"/")
	default:
		text = spaceLeaf(taskSpace)
	}
	if noColor && text != "" {
		return "[" + text + "]"
	}
	return text
}

func (rl rowLayout) tagsLabel(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	visible := make([]string, 0, len(tags))
	for _, tg := range tags {
		if slices.Contains(rl.activeTags, tg) {
			continue
		}
		visible = append(visible, "#"+tg)
	}
	if len(visible) == 0 {
		return ""
	}
	if len(visible) <= 2 {
		return strings.Join(visible, " ")
	}
	return fmt.Sprintf("%s %s +%d", visible[0], visible[1], len(visible)-2)
}

func (t uiTheme) renderTaskRow(tk domain.Task, rl rowLayout, isSelected, colFocused bool) string {
	sel := isSelected && colFocused
	pad := t.selSpace(1, sel)

	// Cursor slot (1 cell).
	var cursorCell string
	switch {
	case isSelected && colFocused:
		cursorCell = t.withSel(t.cursorFoc, true).Render(glyphCursorFocused)
	case isSelected && !colFocused:
		cursorCell = t.cursorBlur.Render(glyphCursorBlurred)
	default:
		cursorCell = t.selSpace(1, sel)
	}

	// Star slot (1 cell).
	var starCell string
	if tk.IsStarred {
		starCell = t.withSel(t.star, sel).Render(glyphStar)
	} else {
		starCell = t.selSpace(1, sel)
	}

	// ID slot (aligned to rl.idWidth).
	idText := "#" + tk.ID
	if padLen := rl.idWidth - len(idText); padLen > 0 {
		idText = strings.Repeat(" ", padLen) + idText
	}
	idCell := t.withSel(t.textMuted, sel).Render(idText)

	// Right-side slots.
	notesCell := t.selSpace(1, sel)
	if strings.TrimSpace(tk.Notes) != "" {
		notesCell = t.withSel(t.textMuted, sel).Render(glyphNotes)
	}

	var spaceCell string
	if rl.showSpace {
		lbl := rl.spaceLabel(tk.Space, t.noColor)
		lbl = truncateCell(lbl, rl.spaceWidth)
		w := lipgloss.Width(lbl)
		spaceCell = t.withSel(t.spaceRow, sel).Render(lbl) + t.selSpace(rl.spaceWidth-w, sel)
	}

	var tagsCell string
	if rl.showTags {
		lbl := rl.tagsLabel(tk.Tags)
		lbl = truncateCell(lbl, rl.tagsWidth)
		w := lipgloss.Width(lbl)
		tagsCell = t.withSel(t.tag, sel).Render(lbl) + t.selSpace(rl.tagsWidth-w, sel)
	}

	var dueCell string
	if rl.showDue {
		lbl := domain.FormatDueShort(tk.DueAt, rl.now)
		if rl.compactDue {
			lbl = formatDueCompact(tk.DueAt, rl.now)
		}
		lbl = truncateCell(lbl, rl.dueWidth)
		w := lipgloss.Width(lbl)
		st := t.dueStyle(domain.ClassifyDue(tk.DueAt, tk.Status, rl.now))
		dueCell = t.withSel(st, sel).Render(lbl) + t.selSpace(rl.dueWidth-w, sel)
	}

	// Compute content width budget.
	usable := max(0, rl.innerW-2)
	used := 1 + 1 + 1 + 1 + rl.idWidth + 1 + 1 + 1 // cursor sp star sp id sp ... sp notes
	if rl.showSpace {
		used += rl.spaceWidth + 1
	}
	if rl.showTags {
		used += rl.tagsWidth + 1
	}
	if rl.showDue {
		used += rl.dueWidth + 1
	}
	contentW := max(1, usable-used)

	// Sanitize ANSI and take first line, truncating with single-cell ellipsis.
	rawContent := firstLineClean(tk.Content)
	contentText := truncateCell(rawContent, contentW)
	contentPad := contentW - lipgloss.Width(contentText)

	contentStyle := t.textPrimary
	if tk.Status == domain.TaskStatusDone {
		contentStyle = t.doneRow
	}
	if sel {
		contentStyle = t.withSel(contentStyle.Bold(true), true)
	}
	contentCell := contentStyle.Render(contentText) + t.selSpace(contentPad, sel)

	var b strings.Builder
	b.WriteString(pad)
	b.WriteString(cursorCell)
	b.WriteString(t.selSpace(1, sel))
	b.WriteString(starCell)
	b.WriteString(t.selSpace(1, sel))
	b.WriteString(idCell)
	b.WriteString(t.selSpace(1, sel))
	b.WriteString(contentCell)
	if rl.showSpace {
		b.WriteString(t.selSpace(1, sel))
		b.WriteString(spaceCell)
	}
	if rl.showTags {
		b.WriteString(t.selSpace(1, sel))
		b.WriteString(tagsCell)
	}
	if rl.showDue {
		b.WriteString(t.selSpace(1, sel))
		b.WriteString(dueCell)
	}
	b.WriteString(t.selSpace(1, sel))
	b.WriteString(notesCell)
	b.WriteString(pad)
	return b.String()
}

func formatDueCompact(dueAt string, now time.Time) string {
	if dueAt == "" {
		return ""
	}
	today := now.Format("2006-01-02")
	tomorrow := now.AddDate(0, 0, 1).Format("2006-01-02")
	datePart := dueAt
	timePart := ""
	if domain.DueHasTime(dueAt) {
		datePart = dueAt[:10]
		timePart = dueAt[11:]
	}
	switch datePart {
	case today:
		if timePart != "" {
			return timePart
		}
		return "today"
	case tomorrow:
		return "tmrw"
	}
	parsed, err := time.Parse("2006-01-02", datePart)
	if err != nil {
		return dueAt
	}
	if parsed.Year() == now.Year() {
		return parsed.Format("Jan 02")
	}
	return parsed.Format("06-01-02")
}

func firstLineClean(s string) string {
	clean := ansi.Strip(s)
	if idx := strings.IndexAny(clean, "\r\n"); idx >= 0 {
		first := strings.TrimRight(clean[:idx], " \t")
		return first + glyphEllipsis
	}
	return clean
}

func truncateCell(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= limit {
		return s
	}
	if limit == 1 {
		return glyphEllipsis
	}
	return ansi.Truncate(s, limit, glyphEllipsis)
}
