package domain

import (
	"testing"
	"time"
)

func TestParseDueAt(t *testing.T) {
	loc := time.FixedZone("ICT", 7*3600)
	// 2026-12-17 is a Thursday.
	now := time.Date(2026, 12, 17, 10, 15, 0, 0, loc)

	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "", false},
		{"   ", "", false},
		{"2026-12-25", "2026-12-25", false},
		{"2026-12-25 14:30", "2026-12-25 14:30", false},
		{"2026-12-25 9:05", "2026-12-25 09:05", false},
		{"2026-12-25T14:30", "2026-12-25 14:30", false},
		{"2026-12-25t9:30", "2026-12-25 09:30", false},
		{"12-31", "2026-12-31", false},
		{"12-31 23:59", "2026-12-31 23:59", false},
		{"14:30", "2026-12-17 14:30", false},
		{"0:00", "2026-12-17 00:00", false},
		{"today", "2026-12-17", false},
		{"TODAY 18:00", "2026-12-17 18:00", false},
		{"tomorrow", "2026-12-18", false},
		{"tom 09:00", "2026-12-18 09:00", false},
		{"fri", "2026-12-18", false},
		{"friday 17:30", "2026-12-18 17:30", false},
		{"thu", "2026-12-24", false}, // same weekday advances 7 days
		{"+0d", "2026-12-17", false},
		{"+3d", "2026-12-20", false},
		{"+3d 12:00", "2026-12-20 12:00", false},
		{"+2w", "2026-12-31", false},
		{"+2h", "2026-12-17 12:15", false},
		// Invalid cases
		{"2026-02-30", "", true},
		{"2026-12-25 25:00", "", true},
		{"2026-12-25 14:60", "", true},
		{"2026-12-25 14:5", "", true},
		{"2026-12-25 14:30:00", "", true},
		{"++3d", "", true},
		{"-2d", "", true},
		{"+2h 14:00", "", true},
		{"+3000000h", "", true},
		{"+999999d", "", true},
		{"+999999w", "", true},
		{"next-week", "", true},
		{"2026-12-25 14:30 extra", "", true},
	}

	for _, tc := range cases {
		got, err := ParseDueAt(tc.in, now)
		if (err != nil) != tc.wantErr {
			t.Fatalf("ParseDueAt(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
		}
		if err == nil && got != tc.want {
			t.Fatalf("ParseDueAt(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
}

func TestDueHasTime(t *testing.T) {
	if DueHasTime("") || DueHasTime("2026-12-25") {
		t.Fatal("date-only or empty must not report DueHasTime")
	}
	if !DueHasTime("2026-12-25 00:00") || !DueHasTime("2026-12-25 14:30") {
		t.Fatal("YYYY-MM-DD HH:MM must report DueHasTime")
	}
}

func TestClassifyDue(t *testing.T) {
	loc := time.FixedZone("ICT", 7*3600)
	now := time.Date(2026, 12, 17, 14, 0, 0, 0, loc)

	cases := []struct {
		name   string
		dueAt  string
		status TaskStatus
		want   DueUrgency
	}{
		{"empty", "", TaskStatusTodo, DueNone},
		{"done ignores overdue", "2026-12-01", TaskStatusDone, DueNone},
		{"archived ignores overdue", "2026-12-01 09:00", TaskStatusArchived, DueNone},
		{"yesterday date-only overdue", "2026-12-16", TaskStatusTodo, DueOverdue},
		{"today date-only not overdue yet", "2026-12-17", TaskStatusTodo, DueSoon},
		{"today earlier HH:MM overdue", "2026-12-17 13:59", TaskStatusDoing, DueOverdue},
		{"today exact HH:MM not overdue", "2026-12-17 14:00", TaskStatusTodo, DueSoon},
		{"today later HH:MM soon", "2026-12-17 18:00", TaskStatusTodo, DueSoon},
		{"+2d soon", "2026-12-19", TaskStatusBacklog, DueSoon},
		{"+3d future", "2026-12-20", TaskStatusTodo, DueFuture},
		{"+3d with time future", "2026-12-20 09:00", TaskStatusTodo, DueFuture},
	}

	for _, tc := range cases {
		got := ClassifyDue(tc.dueAt, tc.status, now)
		if got != tc.want {
			t.Fatalf("%s: ClassifyDue(%q, %v)=%v want %v", tc.name, tc.dueAt, tc.status, got, tc.want)
		}
	}

	// Sub-second boundary on last second of due day must stay DueSoon, not DueOverdue.
	lateToday := time.Date(2026, 12, 17, 23, 59, 59, 500_000_000, loc)
	if got := ClassifyDue("2026-12-17", TaskStatusTodo, lateToday); got != DueSoon {
		t.Fatalf("expected DueSoon at 23:59:59.500 of due date, got %v", got)
	}
	nextMidnight := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	if got := ClassifyDue("2026-12-17", TaskStatusTodo, nextMidnight); got != DueOverdue {
		t.Fatalf("expected DueOverdue at 00:00:00 of next day, got %v", got)
	}
}

func TestDueOnOrBefore(t *testing.T) {
	loc := time.FixedZone("ICT", 7*3600)

	if DueOnOrBefore("", "2026-12-20", loc) {
		t.Fatal("empty due must not match DueOnOrBefore")
	}
	if !DueOnOrBefore("2026-12-20", "2026-12-20", loc) {
		t.Fatal("same date should match")
	}
	if !DueOnOrBefore("2026-12-20 23:59", "2026-12-20", loc) {
		t.Fatal("date-only cutoff must include any time on that date")
	}
	if DueOnOrBefore("2026-12-21 00:00", "2026-12-20", loc) {
		t.Fatal("next day must not match")
	}
	if !DueOnOrBefore("2026-12-20 09:00", "2026-12-20 14:00", loc) {
		t.Fatal("earlier time same day must match")
	}
	if DueOnOrBefore("2026-12-20 14:01", "2026-12-20 14:00", loc) {
		t.Fatal("later time same day must not match")
	}
	if !DueOnOrBefore("2026-12-20", "2026-12-20 14:00", loc) {
		t.Fatal("date-only task on cutoff date should match")
	}
	// Malformed taskDue must never match date-only cutoff.
	if DueOnOrBefore("0000", "2026-12-25", loc) || DueOnOrBefore("2026-01", "2026-12-25", loc) {
		t.Fatal("malformed taskDue must not match DueOnOrBefore")
	}
}

func TestFormatDueShort(t *testing.T) {
	loc := time.FixedZone("ICT", 7*3600)
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, loc)

	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"2026-12-17", "today"},
		{"2026-12-17 14:30", "today 14:30"},
		{"2026-12-18", "tmrw"},
		{"2026-12-18 09:00", "tmrw 09:00"},
		{"2026-12-25", "Dec 25"},
		{"2026-12-25 18:00", "Dec 25 18:00"},
		{"2027-01-05", "2027-01-05"},
		{"2027-01-05 08:00", "2027-01-05 08:00"},
	}
	for _, tc := range cases {
		if got := FormatDueShort(tc.in, now); got != tc.want {
			t.Fatalf("FormatDueShort(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
}

func TestTaskFilterDueCriteria(t *testing.T) {
	loc := time.FixedZone("ICT", 7*3600)
	now := time.Date(2026, 12, 17, 14, 0, 0, 0, loc)

	overdue := Task{ID: "1", UID: "u1", Content: "late", Status: TaskStatusTodo, DueAt: "2026-12-17 10:00"}
	soon := Task{ID: "2", UID: "u2", Content: "soon", Status: TaskStatusTodo, DueAt: "2026-12-18"}
	doneLate := Task{ID: "3", UID: "u3", Content: "done", Status: TaskStatusDone, DueAt: "2026-12-10"}
	noDue := Task{ID: "4", UID: "u4", Content: "none", Status: TaskStatusTodo}

	fOver := TaskFilter{OverdueOnly: true, Now: now}
	if !fOver.Matches(overdue) {
		t.Fatal("overdue task must match OverdueOnly")
	}
	if fOver.Matches(soon) || fOver.Matches(doneLate) || fOver.Matches(noDue) {
		t.Fatal("non-overdue / done / undated tasks must not match OverdueOnly")
	}

	fBefore := TaskFilter{DueBefore: "2026-12-18", Now: now}
	if !fBefore.Matches(overdue) || !fBefore.Matches(soon) || !fBefore.Matches(doneLate) {
		t.Fatal("tasks due on or before 2026-12-18 must match DueBefore")
	}
	if fBefore.Matches(noDue) {
		t.Fatal("task without due date must not match DueBefore")
	}
}
