package domain

import (
	"slices"
	"strings"
)

const noteSeparator = "\n\n"

// MergeNotes reconciles two revisions of a task's notes against their common
// ancestor, paragraph by paragraph:
//   - a paragraph added by either side survives, wherever it was added; one
//     added by both sides appears once;
//   - a paragraph removed by either side stays removed;
//   - when both sides rewrote the same paragraph, the later stamp wins.
//
// Paragraphs added at the same place are ordered by stamp. Equal stamps break
// the tie lexically, so swapping ours and theirs gives the same result.
func MergeNotes(base, ours, theirs string, oursStamp, theirsStamp int64) string {
	switch {
	case ours == theirs, theirs == base:
		return ours
	case ours == base:
		return theirs
	}
	older, newer := ours, theirs
	if theirsStamp < oursStamp || (theirsStamp == oursStamp && theirs < ours) {
		older, newer = theirs, ours
	}

	baseParts := splitNotes(base)
	olderEdit := diffNotes(baseParts, splitNotes(older))
	newerEdit := diffNotes(baseParts, splitNotes(newer))

	// Repeated merges can leave one added paragraph at different places on each
	// side; the budget keeps it from being written twice.
	budget := make(map[string]int)
	for part, count := range olderEdit.added() {
		budget[part] = count
	}
	for part, count := range newerEdit.added() {
		budget[part] = max(budget[part], count)
	}

	var out []string
	start := 0
	for end := range len(baseParts) + 1 {
		if end < len(baseParts) && !(olderEdit.kept[end] && newerEdit.kept[end]) {
			continue
		}
		// baseParts[start:end] is a run that at least one side changed.
		if olderEdit.rewroteWith(newerEdit, start, end) {
			out = append(out, resolveRewrite(
				strings.Join(baseParts[start:end], noteSeparator),
				olderEdit.text(baseParts, start, end),
				newerEdit.text(baseParts, start, end),
			)...)
		} else {
			for slot := start; slot <= end; slot++ {
				for _, part := range slices.Concat(olderEdit.inserts[slot], newerEdit.inserts[slot]) {
					if budget[part] > 0 {
						budget[part]--
						out = append(out, part)
					}
				}
			}
		}
		if end < len(baseParts) {
			out = append(out, baseParts[end])
		}
		start = end + 1
	}
	return strings.Join(out, noteSeparator)
}

// resolveRewrite settles a run of paragraphs that both sides rewrote. Text that
// both merely extended keeps both extensions; otherwise the newer side wins.
func resolveRewrite(base, older, newer string) []string {
	if older != newer && strings.HasPrefix(older, base) && strings.HasPrefix(newer, base) {
		return []string{
			base,
			strings.TrimSpace(strings.TrimPrefix(older, base)),
			strings.TrimSpace(strings.TrimPrefix(newer, base)),
		}
	}
	return []string{newer}
}

// noteEdit describes one side relative to base: which base paragraphs it kept,
// and what it inserted before each of them (the last slot is the end).
type noteEdit struct {
	kept    []bool
	inserts [][]string
}

func (e noteEdit) added() map[string]int {
	counts := make(map[string]int)
	for _, slot := range e.inserts {
		for _, part := range slot {
			counts[part]++
		}
	}
	return counts
}

// rewroteWith reports whether both sides replaced a common paragraph of
// base[start:end] with text of their own.
func (e noteEdit) rewroteWith(other noteEdit, start, end int) bool {
	inserted := func(edit noteEdit) bool {
		return slices.ContainsFunc(edit.inserts[start:end+1], func(slot []string) bool { return len(slot) > 0 })
	}
	if !inserted(e) || !inserted(other) {
		return false
	}
	for i := start; i < end; i++ {
		if !e.kept[i] && !other.kept[i] {
			return true
		}
	}
	return false
}

func (e noteEdit) text(base []string, start, end int) string {
	var parts []string
	for slot := start; slot <= end; slot++ {
		parts = append(parts, e.inserts[slot]...)
		if slot < end && e.kept[slot] {
			parts = append(parts, base[slot])
		}
	}
	return strings.Join(parts, noteSeparator)
}

// diffNotes aligns side with base on their longest common subsequence.
func diffNotes(base, side []string) noteEdit {
	lengths := make([][]int, len(base)+1)
	for i := range lengths {
		lengths[i] = make([]int, len(side)+1)
	}
	for i := len(base) - 1; i >= 0; i-- {
		for j := len(side) - 1; j >= 0; j-- {
			if base[i] == side[j] {
				lengths[i][j] = lengths[i+1][j+1] + 1
			} else {
				lengths[i][j] = max(lengths[i+1][j], lengths[i][j+1])
			}
		}
	}

	edit := noteEdit{kept: make([]bool, len(base)), inserts: make([][]string, len(base)+1)}
	i, j := 0, 0
	for i < len(base) && j < len(side) {
		switch {
		case base[i] == side[j]:
			edit.kept[i] = true
			i++
			j++
		case lengths[i+1][j] >= lengths[i][j+1]:
			i++
		default:
			edit.inserts[i] = append(edit.inserts[i], side[j])
			j++
		}
	}
	edit.inserts[i] = append(edit.inserts[i], side[j:]...)
	return edit
}

func splitNotes(notes string) []string {
	if notes == "" {
		return nil
	}
	return strings.Split(notes, noteSeparator)
}
