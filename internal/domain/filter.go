package domain

import (
	"strings"
	"time"
)

// TaskFilter describes criteria for listing or searching tasks.
type TaskFilter struct {
	Status          *TaskStatus
	IncludeArchived bool
	Space           string   // normalized filter: "", "none", or space prefix
	Tags            []string // normalized required tags (AND logic)
	StarredOnly     bool
	OverdueOnly     bool
	DueBefore       string // normalized "YYYY-MM-DD" or "YYYY-MM-DD HH:MM"
	Now             time.Time
	Query           string // case-insensitive substring match against Content or Notes
}

// Matches reports whether t satisfies every criterion in f.
func (f TaskFilter) Matches(t Task) bool {
	if f.Status != nil {
		if t.Status != *f.Status {
			return false
		}
	} else if !f.IncludeArchived && (t.Status == TaskStatusArchived || t.Status == TaskStatusBacklog) {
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
	now := f.Now
	if now.IsZero() {
		now = time.Now()
	}
	if f.OverdueOnly && ClassifyDue(t.DueAt, t.Status, now) != DueOverdue {
		return false
	}
	if f.DueBefore != "" && !DueOnOrBefore(t.DueAt, f.DueBefore, now.Location()) {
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
