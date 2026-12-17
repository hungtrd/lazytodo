package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hungtrd/lazytodo/internal/domain"
)

type spaceItem struct {
	filterValue string // "", "none", "work", "work/iam"
	display     string // e.g. "All spaces", "Inbox (unassigned)", "work", "  ├─ iam"
	count       int
	isHere      bool
}

type switcherModel struct {
	input    textinput.Model
	allItems []spaceItem
	filtered []spaceItem
	cursor   int
	scroll   int
	current  string
}

func newSwitcherModel(tasks []domain.Task, currentSpace, hereSpace string) switcherModel {
	ti := textinput.New()
	ti.Placeholder = "type to filter…"
	ti.Prompt = ""
	ti.Focus()

	items := buildSpaceTree(tasks, hereSpace)
	m := switcherModel{
		input:    ti,
		allItems: items,
		filtered: items,
		current:  currentSpace,
	}
	// Pre-select current space if present.
	for i, it := range items {
		if it.filterValue == currentSpace {
			m.cursor = i
			break
		}
	}
	return m
}

// buildSpaceTree constructs Artboard 03's hierarchy:
// All spaces, Inbox (unassigned), then parent roots with ├─ / └─ children and
// rollup counts.
func buildSpaceTree(tasks []domain.Task, hereSpace string) []spaceItem {
	exactCounts := make(map[string]int)
	rollupCounts := make(map[string]int)
	rootSet := make(map[string]struct{})
	childrenOf := make(map[string]map[string]struct{})

	total := len(tasks)
	inbox := 0
	for _, tk := range tasks {
		if tk.Space == "" {
			inbox++
			continue
		}
		exactCounts[tk.Space]++
		parts := strings.Split(tk.Space, "/")
		root := parts[0]
		rootSet[root] = struct{}{}
		rollupCounts[root]++
		if len(parts) > 1 {
			if childrenOf[root] == nil {
				childrenOf[root] = make(map[string]struct{})
			}
			childrenOf[root][tk.Space] = struct{}{}
		}
	}
	// Ensure bound `hereSpace` shows up even if empty.
	if hereSpace != "" {
		parts := strings.Split(hereSpace, "/")
		root := parts[0]
		rootSet[root] = struct{}{}
		if len(parts) > 1 {
			if childrenOf[root] == nil {
				childrenOf[root] = make(map[string]struct{})
			}
			childrenOf[root][hereSpace] = struct{}{}
		}
	}

	items := []spaceItem{
		{filterValue: "", display: "All spaces", count: total},
		{filterValue: domain.SpaceNone, display: "Inbox (unassigned)", count: inbox},
	}

	roots := make([]string, 0, len(rootSet))
	for r := range rootSet {
		roots = append(roots, r)
	}
	sort.Strings(roots)

	for _, r := range roots {
		items = append(items, spaceItem{
			filterValue: r,
			display:     r,
			count:       rollupCounts[r],
			isHere:      r == hereSpace,
		})
		kids := make([]string, 0, len(childrenOf[r]))
		for c := range childrenOf[r] {
			kids = append(kids, c)
		}
		sort.Strings(kids)
		for i, c := range kids {
			branch := "├─ "
			if i == len(kids)-1 {
				branch = "└─ "
			}
			sub := strings.TrimPrefix(c, r+"/")
			items = append(items, spaceItem{
				filterValue: c,
				display:     "  " + branch + sub,
				count:       exactCounts[c],
				isHere:      c == hereSpace,
			})
		}
	}
	return items
}

func (s *switcherModel) applyFilter() {
	q := strings.ToLower(strings.TrimSpace(s.input.Value()))
	if q == "" {
		s.filtered = s.allItems
	} else {
		out := make([]spaceItem, 0, len(s.allItems))
		for _, it := range s.allItems {
			hay := strings.ToLower(it.filterValue + " " + it.display)
			if fuzzyContains(hay, q) {
				out = append(out, it)
			}
		}
		s.filtered = out
	}
	if s.cursor >= len(s.filtered) {
		s.cursor = max(0, len(s.filtered)-1)
	}
	s.scroll = 0
}

func fuzzyContains(haystack, needle string) bool {
	if strings.Contains(haystack, needle) {
		return true
	}
	// Subsequence match for fast fuzzy lookup.
	ni := 0
	nr := []rune(needle)
	for _, r := range haystack {
		if ni < len(nr) && r == nr[ni] {
			ni++
		}
	}
	return ni == len(nr)
}

func (s *switcherModel) update(msg tea.KeyMsg) (applied bool, exact bool, chosen string, closed bool, cmd tea.Cmd) {
	switch msg.String() {
	case "esc":
		return false, false, "", true, nil
	case "enter":
		if len(s.filtered) == 0 {
			return false, false, "", true, nil
		}
		return true, false, s.filtered[s.cursor].filterValue, true, nil
	case "tab":
		if len(s.filtered) == 0 {
			return false, false, "", true, nil
		}
		return true, true, s.filtered[s.cursor].filterValue, true, nil
	case "down", "ctrl+n":
		if s.cursor < len(s.filtered)-1 {
			s.cursor++
		}
		return false, false, "", false, nil
	case "up", "ctrl+p":
		if s.cursor > 0 {
			s.cursor--
		}
		return false, false, "", false, nil
	}
	s.input, cmd = s.input.Update(msg)
	s.applyFilter()
	return false, false, "", false, cmd
}

// render renders Artboard 03: 58 × min(items+6, 70%H).
func (s *switcherModel) render(t uiTheme, termW, termH int) string {
	w := min(58, max(36, termW-4))
	maxH := max(10, (termH*70)/100)
	listH := min(max(1, len(s.filtered)), max(1, maxH-6))
	if len(s.filtered) == 0 {
		listH = 1
	}

	if s.cursor < s.scroll {
		s.scroll = s.cursor
	}
	if s.cursor >= s.scroll+listH {
		s.scroll = s.cursor - listH + 1
	}

	curLabel := "All"
	if s.current == domain.SpaceNone {
		curLabel = "Inbox"
	} else if s.current != "" {
		curLabel = s.current
	}

	title := t.textBold.Render("Switch space")
	right := t.textMuted.Render("current: " + curLabel)
	innerW := w - 2

	lines := []string{t.renderTopBorder(w, title, right, true, false)}

	// Search input line.
	val := s.input.Value()
	var inputLine string
	if val == "" {
		inputLine = " " + t.focusBorder.Bold(true).Render("›") + "  " + t.textMuted.Render("type to filter…")
	} else {
		cur := t.focusBorder.Reverse(true).Render(" ")
		if t.noColor {
			cur = t.renderer.NewStyle().Reverse(true).Render(" ")
		}
		inputLine = " " + t.focusBorder.Bold(true).Render("›") + "  " + t.textPrimary.Render(val) + cur
	}
	lines = append(lines, t.wrapBoxLine(w, inputLine, true, false))
	lines = append(lines, t.renderDivider(w, "", "", true, false))

	if len(s.filtered) == 0 {
		lines = append(lines, t.wrapBoxLine(w, "   "+t.textMuted.Render("No matching spaces"), true, false))
	} else {
		for r := 0; r < listH; r++ {
			idx := s.scroll + r
			if idx >= len(s.filtered) {
				lines = append(lines, t.wrapBoxLine(w, "", true, false))
				continue
			}
			it := s.filtered[idx]
			sel := idx == s.cursor
			lines = append(lines, t.wrapBoxLine(w, renderSwitcherRow(t, it, sel, innerW), true, false))
		}
	}

	lines = append(lines, t.renderDivider(w, "", "", true, false))
	hints := joinHintItems(t, []string{
		renderKeyPair(t, "↑↓", "select"),
		renderKeyPair(t, "enter", "apply"),
		renderKeyPair(t, "tab", "exact"),
		renderKeyPair(t, "esc", "close"),
	}, innerW-2, 2)
	lines = append(lines, t.wrapBoxLine(w, " "+hints, true, false))
	lines = append(lines, t.renderBottomBorder(w, "", true, false))
	return strings.Join(lines, "\n")
}

func renderSwitcherRow(t uiTheme, it spaceItem, sel bool, innerW int) string {
	cursor := t.selSpace(1, sel)
	if sel {
		cursor = t.withSel(t.cursorFoc, true).Render(glyphCursorFocused)
	}
	labelSt := t.textPrimary
	if sel {
		labelSt = labelSt.Bold(true)
	}
	label := t.withSel(labelSt, sel).Render(it.display)
	hereBadge := ""
	if it.isHere {
		hereBadge = t.selSpace(2, sel) + t.withSel(t.statusDoing, sel).Render(glyphBullet+" here")
	}
	countStr := fmt.Sprintf("%d", it.count)
	countCell := t.withSel(t.textMuted, sel).Render(countStr)

	left := t.selSpace(1, sel) + cursor + t.selSpace(1, sel) + label + hereBadge
	right := countCell + t.selSpace(1, sel)

	gap := innerW - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + t.selSpace(gap, sel) + right
}
