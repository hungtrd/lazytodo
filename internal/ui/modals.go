package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"go.hung.rocks/lazytodo/internal/app"
	"go.hung.rocks/lazytodo/internal/domain"
)

func helpMaxScroll(t uiTheme, km uiKeyMap, termW, termH int) int {
	if termW >= 100 {
		return 0
	}
	w := max(36, min(termW-2, termW-4))
	if termW >= 50 {
		w = termW - 6
	}
	innerW := w - 2
	leftGroups, rightGroups := km.helpColumns()
	allGroups := append(leftGroups, rightGroups...)
	allLines := renderKeyGroupColumn(t, allGroups, innerW-4)
	viewH := max(6, min(len(allLines), termH-8))
	return max(0, len(allLines)-viewH)
}

// renderHelpModal renders Artboard 08 (6C · Help):
// 96 × 22 two-column layout generated from keymap.go; below 100 cols falls back
// to a scrollable single column. Displays build/version metadata in the header.
func renderHelpModal(t uiTheme, km uiKeyMap, buildInfo app.BuildInfo, scroll, termW, termH int) string {
	leftGroups, rightGroups := km.helpColumns()
	verLabel := "lazytodo " + buildInfo.ShortLabel()
	if buildInfo.Platform != "" {
		verLabel += " " + glyphDot + " " + buildInfo.Platform
	}

	if termW >= 100 {
		w := min(96, termW-4)
		innerW := w - 2
		colW := (innerW - 4) / 2

		leftLines := renderKeyGroupColumn(t, leftGroups, colW)
		rightLines := renderKeyGroupColumn(t, rightGroups, colW)
		bodyH := max(len(leftLines), len(rightLines))

		lines := []string{
			t.renderTopBorder(w, t.textBold.Render("Keyboard shortcuts"), t.textMuted.Render(verLabel), true, false),
			t.wrapBoxLine(w, "", true, false),
		}
		for r := 0; r < bodyH; r++ {
			l := ""
			if r < len(leftLines) {
				l = leftLines[r]
			}
			rr := ""
			if r < len(rightLines) {
				rr = rightLines[r]
			}
			lPad := max(0, colW-lipgloss.Width(l))
			row := "  " + l + strings.Repeat(" ", lPad+2) + rr
			lines = append(lines, t.wrapBoxLine(w, row, true, false))
		}
		lines = append(lines, t.wrapBoxLine(w, "", true, false))
		lines = append(lines, t.renderDivider(w, "", "", true, false))
		foot := renderKeyPair(t, "esc / ?", "close") + " " + t.mutedBorder.Render(glyphDot) + " " +
			renderKeyPair(t, ",", "settings & git sync") + " " + t.mutedBorder.Render(glyphDot) + " " +
			t.textMuted.Render("q never quits while an overlay or input is open")
		lines = append(lines, t.wrapBoxLine(w, " "+foot, true, false))
		lines = append(lines, t.renderBottomBorder(w, "", true, false))
		return strings.Join(lines, "\n")
	}

	// Narrow terminal (< 100 cols): single scrollable column.
	w := max(36, min(termW-2, termW-4))
	if termW >= 50 {
		w = termW - 6
	}
	innerW := w - 2
	allGroups := append(leftGroups, rightGroups...)
	allLines := renderKeyGroupColumn(t, allGroups, innerW-4)
	viewH := max(6, min(len(allLines), termH-8))
	maxScroll := max(0, len(allLines)-viewH)
	if scroll > maxScroll {
		scroll = maxScroll
	}
	if scroll < 0 {
		scroll = 0
	}

	shortVer := buildInfo.ShortLabel()
	if lipgloss.Width("Keyboard shortcuts")+lipgloss.Width(shortVer)+10 > w {
		shortVer = buildInfo.Version
		if shortVer == "" {
			shortVer = "dev"
		}
	}
	lines := []string{
		t.renderTopBorder(w, t.textBold.Render("Keyboard shortcuts"), t.textMuted.Render(shortVer), true, false),
		t.wrapBoxLine(w, "", true, false),
	}
	for r := 0; r < viewH; r++ {
		lines = append(lines, t.wrapBoxLine(w, "  "+allLines[scroll+r], true, false))
	}
	lines = append(lines, t.renderDivider(w, "", t.textMuted.Render("j/k g/G scroll"), true, false))
	lines = append(lines, t.wrapBoxLine(w, " "+renderKeyPair(t, "esc / ?", "close"), true, false))
	lines = append(lines, t.renderBottomBorder(w, "", true, false))
	return strings.Join(lines, "\n")
}

func renderKeyGroupColumn(t uiTheme, groups []keyGroup, colW int) []string {
	var out []string
	keyW := 13
	for gi, g := range groups {
		if gi > 0 {
			out = append(out, "")
		}
		out = append(out, t.textBold.Render(g.Title))
		for _, b := range g.Bindings {
			h := b.Help()
			k := h.Key
			pad := max(1, keyW-lipgloss.Width(k))
			line := t.keyHint.Render(k) + strings.Repeat(" ", pad) + t.descHint.Render(h.Desc)
			if lipgloss.Width(line) > colW {
				line = truncateCell(line, colW)
			}
			out = append(out, line)
		}
	}
	return out
}

// renderConfirmPurgeModal renders Artboard 09 (6D · Confirm purge):
// 58 × 9, red ANSI 1 border, default Cancel.
func renderConfirmPurgeModal(t uiTheme, tk domain.Task, termW int) string {
	w := min(58, max(44, termW-4))
	innerW := w - 2

	title := t.errStyle.Bold(true).Render(glyphWarn + " Purge task")
	question := fmt.Sprintf("Permanently purge #%s %q?", tk.ID, truncateCell(firstLineClean(tk.Content), max(12, innerW-28)))
	warn := "Removes it on every synced machine. Cannot be undone."
	actions := "  " + t.purgeBtn.Render(" y ") + " " + t.errStyle.Bold(true).Render("Purge") +
		"      " + t.keyHint.Render("n / esc") + " " + t.textPrimary.Render("Cancel")
	defHint := t.textMuted.Render("default: Cancel")
	defPad := max(2, innerW-lipgloss.Width(defHint)-2)

	lines := []string{
		t.renderTopBorder(w, title, "", true, true),
		t.wrapBoxLine(w, "", true, true),
		t.wrapBoxLine(w, "  "+t.textBold.Render(question), true, true),
		t.wrapBoxLine(w, "  "+t.textMuted.Render(warn), true, true),
		t.wrapBoxLine(w, "", true, true),
		t.wrapBoxLine(w, actions, true, true),
		t.wrapBoxLine(w, "", true, true),
		t.wrapBoxLine(w, strings.Repeat(" ", defPad)+defHint, true, true),
		t.renderBottomBorder(w, "", true, true),
	}
	return strings.Join(lines, "\n")
}

// renderConfirmDiscardModal prompts before discarding unsaved edits on Esc.
func renderConfirmDiscardModal(t uiTheme, isNew bool, termW int) string {
	w := min(58, max(44, termW-4))
	innerW := w - 2

	title := t.errStyle.Bold(true).Render(glyphWarn + " Discard changes")
	question := "Discard unsaved edits to this task?"
	if isNew {
		question = "Discard this unsaved task draft?"
	}
	sub := "Your changes have not been saved yet."
	actions := "  " + t.purgeBtn.Render(" y ") + " " + t.errStyle.Bold(true).Render("Discard") +
		"    " + t.keyHint.Render("n / esc") + " " + t.textPrimary.Render("Keep editing") +
		"    " + t.keyHint.Render("ctrl+s") + " " + t.textMuted.Render("Save")
	defHint := t.textMuted.Render("default: Keep editing")
	defPad := max(2, innerW-lipgloss.Width(defHint)-2)

	lines := []string{
		t.renderTopBorder(w, title, "", true, true),
		t.wrapBoxLine(w, "", true, true),
		t.wrapBoxLine(w, "  "+t.textBold.Render(question), true, true),
		t.wrapBoxLine(w, "  "+t.textMuted.Render(sub), true, true),
		t.wrapBoxLine(w, "", true, true),
		t.wrapBoxLine(w, actions, true, true),
		t.wrapBoxLine(w, "", true, true),
		t.wrapBoxLine(w, strings.Repeat(" ", defPad)+defHint, true, true),
		t.renderBottomBorder(w, "", true, true),
	}
	return strings.Join(lines, "\n")
}

// renderRestorePickerModal renders a compact status picker for `R` in Archive view.
func renderRestorePickerModal(t uiTheme, tk domain.Task, selected int, termW int) string {
	w := min(44, max(34, termW-4))
	innerW := w - 2
	targets := domain.NonArchivedStatuses()

	lines := []string{
		t.renderTopBorder(w, t.textBold.Render("Restore #"+tk.ID+" to…"), "", true, false),
		t.wrapBoxLine(w, "", true, false),
	}
	for i, st := range targets {
		sel := i == selected
		cur := t.selSpace(1, sel)
		if sel {
			cur = t.withSel(t.cursorFoc, true).Render(glyphCursorFocused)
		}
		lbl := t.withSel(t.statusStyle(st, sel), sel).Render(statusTitle(st))
		row := t.selSpace(2, sel) + cur + t.selSpace(1, sel) + lbl
		if rw := lipgloss.Width(row); rw < innerW {
			row += t.selSpace(innerW-rw, sel)
		}
		lines = append(lines, t.wrapBoxLine(w, row, true, false))
	}
	lines = append(lines, t.wrapBoxLine(w, "", true, false))
	lines = append(lines, t.renderDivider(w, "", "", true, false))
	lines = append(lines, t.wrapBoxLine(w, " "+renderKeyPair(t, "enter", "restore")+" "+t.mutedBorder.Render(glyphDot)+" "+renderKeyPair(t, "esc", "cancel"), true, false))
	lines = append(lines, t.renderBottomBorder(w, "", true, false))
	return strings.Join(lines, "\n")
}

// renderTooSmall renders Artboard 15 (< 60 × 16 fallback).
func renderTooSmall(t uiTheme, w, h int) string {
	if w < 1 {
		w = 40
	}
	if h < 1 {
		h = 10
	}
	body := []string{
		t.textBold.Render("Terminal too small"),
		"",
		t.textMuted.Render("lazytodo needs at least 60 × 16"),
		t.textMuted.Render("current ") + t.errStyle.Bold(true).Render(fmt.Sprintf("%d × %d", w, h)),
		"",
		"",
		renderKeyPair(t, "q", "quit"),
	}
	start := max(0, (h-len(body))/2)
	lines := make([]string, h)
	for y := 0; y < h; y++ {
		if idx := y - start; idx >= 0 && idx < len(body) {
			lines[y] = centerText(body[idx], w)
		}
	}
	return strings.Join(lines, "\n")
}
