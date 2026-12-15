package domain

import "strings"

// TaskFilter describes criteria for listing or searching tasks.
type TaskFilter struct {
	Status          *TaskStatus
	IncludeArchived bool
	Space           string   // normalized filter: "", "none", or space prefix
	Tags            []string // normalized required tags (AND logic)
	StarredOnly     bool
	Query           string // case-insensitive substring match against Content or Notes
}

// Matches reports whether t satisfies every criterion in f.
func (f TaskFilter) Matches(t Task) bool {
	if f.Status != nil {
		if t.Status != *f.Status {
			return false
		}
	} else if !f.IncludeArchived && t.Status == TaskStatusArchived {
		return false
	}
	if !MatchSpace(t.Space, f.Space) {
		return false
	}
	if len(f.Tags) > 0 && !HasAllTags(t.Tags, f.Tags) {
		return false
	}
	if f.StarredOnly && !t.IsStarred {
		return false
	}
	if q := strings.ToLower(strings.TrimSpace(f.Query)); q != "" {
		if !strings.Contains(strings.ToLower(t.Content), q) &&
			!strings.Contains(strings.ToLower(t.Notes), q) {
			return false
		}
	}
	return true
}
