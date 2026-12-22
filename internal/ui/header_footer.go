package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"go.hung.rocks/lazytodo/internal/domain"
	"go.hung.rocks/lazytodo/internal/gitsync"
)

type toastKind int

const (
	toastNone toastKind = iota
	toastInfo
	toastRemote
	toastError
)

type toastState struct {
	kind    toastKind
	message string
	seq     int
}

func (m Model) renderHeader() string {
	t := m.theme
	leftParts := []string{t.textBold.Render("lazytodo")}

	if m.view == viewArchive {
		leftParts = append(leftParts, t.spacePill.Render("[Archive]"))
		leftParts = append(leftParts, t.textMuted.Render(fmt.Sprintf("%d archived", len(m.archivedTasks))))
	} else {
		if m.view == viewBacklog {
			leftParts = append(leftParts, t.spacePill.Render("[Backlog]"))
		}
		// Space pill.
		spaceLabel := "All spaces"
		if m.spaceFilter == domain.SpaceNone {
			spaceLabel = "Inbox"
		} else if m.spaceFilter != "" {
			spaceLabel = m.spaceFilter
			if m.spaceExact {
				spaceLabel += " (exact)"
			}
		}
		pill := fmt.Sprintf("[%s %s]", spaceLabel, glyphDropdown)
		if m.spaceFilter != "" {
			leftParts = append(leftParts, t.spacePill.Render(pill))
		} else {
			leftParts = append(leftParts, t.textPrimary.Render(pill))
		}

		// Active filter pill when filter is kept (not actively editing in filter bar).
		if !m.filterEditing && strings.TrimSpace(m.filterRaw) != "" {
			fp := fmt.Sprintf("[/ %s %s]", strings.TrimSpace(m.filterRaw), glyphClear)
			leftParts = append(leftParts, t.spacePill.Render(fp))
		}

		// Counts summary.
		if !m.filterEditing {
			if m.view == viewBacklog {
				leftParts = append(leftParts, t.textMuted.Render(fmt.Sprintf("%d backlog", len(m.filteredBacklog))))
			} else {
				totalAll := m.totalActiveCount()
				backlogN := len(m.filteredBacklog)
				todoN := len(m.filtered[domain.TaskStatusTodo])
				doingN := len(m.filtered[domain.TaskStatusDoing])
				doneN := len(m.filtered[domain.TaskStatusDone])
				shown := todoN + doingN + doneN

				switch {
				case totalAll == 0 && len(m.allTasks[domain.TaskStatusBacklog]) == 0:
					leftParts = append(leftParts, t.textMuted.Render("0 tasks"))
				case shown == 0 && (m.spaceFilter != "" || strings.TrimSpace(m.filterRaw) != ""):
					leftParts = append(leftParts, t.textMuted.Render(fmt.Sprintf("0 of %d", totalAll)))
				default:
					sep := " " + t.mutedBorder.Render(glyphDot) + " "
					var parts []string
					if backlogN > 0 {
						parts = append(parts, t.textMuted.Render(fmt.Sprintf("%d backlog", backlogN)))
					}
					parts = append(parts,
						t.textMuted.Render(fmt.Sprintf("%d todo", todoN)),
						t.statusDoing.Render(fmt.Sprintf("%d doing", doingN)),
						t.textMuted.Render(fmt.Sprintf("%d done", doneN)),
					)
					leftParts = append(leftParts, strings.Join(parts, sep))
				}
			}
		}
	}

	left := " " + strings.Join(leftParts, "  ")
	right := m.renderSyncBadge()
	if right != "" {
		right += " "
	}

	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		avail := max(1, m.width-lipgloss.Width(right)-1)
		left = ansi.Truncate(left, avail, glyphEllipsis)
		gap = max(1, m.width-lipgloss.Width(left)-lipgloss.Width(right))
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) renderSyncBadge() string {
	if m.svc.Syncer() == nil {
		return ""
	}
	t := m.theme
	switch m.syncStatus.State {
	case gitsync.StateSyncing:
		if t.noColor {
			return "syncing"
		}
		return t.syncBusy.Render(glyphSync + " syncing")
	case gitsync.StatePending:
		if t.noColor {
			return "pending"
		}
		return t.syncBusy.Render(glyphSync + " pending")
	case gitsync.StateError:
		if t.noColor {
			return "[ERROR] sync"
		}
		return t.errStyle.Render(glyphWarn + " sync error")
	default:
		if t.noColor {
			return "synced"
		}
		return t.syncOK.Render(glyphSync + " synced")
	}
}

func (m Model) renderFilterBar() string {
	t := m.theme
	prompt := t.focusBorder.Bold(true).Render("/")
	renderedVal := styleFilterTokens(t, m.filterInput.Value())
	cursor := t.renderer.NewStyle().Reverse(true).Render(" ")
	if !t.noColor {
		cursor = t.focusBorder.Reverse(true).Render(" ")
	}
	left := " " + prompt + " " + renderedVal + cursor

	var shown, total int
	if m.view == viewBacklog {
		shown = len(m.filteredBacklog)
		total = m.totalBacklogSpaceScopedCount()
	} else {
		shown = len(m.filtered[domain.TaskStatusTodo]) + len(m.filtered[domain.TaskStatusDoing]) + len(m.filtered[domain.TaskStatusDone])
		total = m.totalSpaceScopedCount()
	}
	right := t.textMuted.Render(fmt.Sprintf("%d / %d matches", shown, total)) + " "

	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		avail := max(1, m.width-lipgloss.Width(right)-1)
		left = ansi.Truncate(left, avail, glyphEllipsis)
		gap = max(1, m.width-lipgloss.Width(left)-lipgloss.Width(right))
	}
	return left + strings.Repeat(" ", gap) + right
}

func styleFilterTokens(t uiTheme, raw string) string {
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, " ")
	for i, part := range parts {
		if strings.HasPrefix(part, "#") && len(part) > 1 {
			parts[i] = t.spacePill.Render(part)
		}
	}
	return strings.Join(parts, " ")
}

func (m Model) renderToast() string {
	if m.toast.kind == toastNone || m.toast.message == "" {
		return ""
	}
	t := m.theme
	var line string
	switch m.toast.kind {
	case toastError:
		prefix := glyphWarn + " "
		if t.noColor {
			prefix = "[ERROR] "
		}
		line = " " + t.errStyle.Render(prefix+m.toast.message)
	case toastRemote:
		line = " " + t.syncOK.Render(glyphSync+" ") + t.textPrimary.Render(m.toast.message)
	default:
		line = " " + t.textMuted.Render(m.toast.message)
	}
	return ansi.Truncate(line, max(1, m.width-1), glyphEllipsis)
}

func (m Model) renderFooter() string {
	t := m.theme
	var items []string
	alwaysKeep := 2

	switch {
	case m.filterEditing:
		items = []string{
			renderKeyPair(t, "type", "to filter"),
			renderKeyPair(t, "#tag", "by tag"),
			renderKeyPair(t, "enter", "keep filter"),
			renderKeyPair(t, "esc", "clear"),
			renderKeyPair(t, "ctrl+n/p", "move cursor"),
		}
		alwaysKeep = 2
	case m.view == viewBacklog:
		items = []string{
			renderKeyPair(t, "j/k", "move"),
			renderKeyPair(t, "t", "promote → Todo"),
			renderKeyPair(t, "enter", "detail"),
			renderKeyPair(t, "n", "new"),
			renderKeyPair(t, "e", "edit"),
			renderKeyPair(t, "p", "space"),
			renderKeyPair(t, "/", "filter"),
			renderKeyPair(t, "d", "archive"),
			renderKeyPair(t, "B/esc", "board"),
			renderKeyPair(t, "?", "help"),
		}
		alwaysKeep = 2
	case m.view == viewArchive:
		items = []string{
			renderKeyPair(t, "j/k", "move"),
			renderKeyPair(t, "r", "restore → Todo"),
			renderKeyPair(t, "R", "restore to…"),
			renderKeyPair(t, "P", "purge"),
			renderKeyPair(t, "enter", "detail"),
			renderKeyPair(t, "A/esc", "back to board"),
			renderKeyPair(t, "?", "help"),
		}
		alwaysKeep = 2
	case m.totalActiveCount() == 0:
		items = []string{
			renderKeyPair(t, "n", "new"),
			renderKeyPair(t, "p", "space"),
			renderKeyPair(t, "B", "backlog"),
			renderKeyPair(t, "?", "help"),
			renderKeyPair(t, "q", "quit"),
		}
	case m.totalFilteredCount() == 0 && (m.spaceFilter != "" || strings.TrimSpace(m.filterRaw) != ""):
		items = []string{
			renderKeyPair(t, "esc", "clear filter"),
			renderKeyPair(t, "p", "space"),
			renderKeyPair(t, "/", "edit filter"),
			renderKeyPair(t, "?", "help"),
			renderKeyPair(t, "q", "quit"),
		}
	case m.isVertical():
		items = []string{
			renderKeyPair(t, "h/l", "section"),
			renderKeyPair(t, "j/k", "move"),
			renderKeyPair(t, "enter", "detail"),
			renderKeyPair(t, "p", "space"),
			renderKeyPair(t, "/", "filter"),
			renderKeyPair(t, "V", "layout"),
			renderKeyPair(t, "?", "help"),
			renderKeyPair(t, "q", "quit"),
		}
	default:
		items = []string{
			renderKeyPair(t, "h/l", "col"),
			renderKeyPair(t, "j/k", "move"),
			renderKeyPair(t, "H/L", "shift"),
			renderKeyPair(t, "enter", "detail"),
			renderKeyPair(t, "n", "new"),
			renderKeyPair(t, "e", "edit"),
			renderKeyPair(t, "p", "space"),
			renderKeyPair(t, "/", "filter"),
			renderKeyPair(t, "B", "backlog"),
			renderKeyPair(t, "d", "archive"),
			renderKeyPair(t, ",", "settings"),
			renderKeyPair(t, "?", "help"),
			renderKeyPair(t, "q", "quit"),
		}
	}

	return " " + joinHintItems(t, items, max(1, m.width-2), alwaysKeep)
}
