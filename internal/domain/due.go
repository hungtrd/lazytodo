package domain

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	dueDateLayout     = "2006-01-02"
	dueDateTimeLayout = "2006-01-02 15:04"
)

// DueUrgency classifies how close a task's DueAt is relative to now.
type DueUrgency int

const (
	DueNone DueUrgency = iota
	DueFuture
	DueSoon
	DueOverdue
)

// ParseDueAt normalizes a user-supplied due date or date+time into either
// "YYYY-MM-DD" (date-only) or "YYYY-MM-DD HH:MM" (no seconds).
// Supported forms:
//   - "" (clears due)
//   - "YYYY-MM-DD", "YYYY-MM-DD HH:MM", "YYYY-MM-DDTHH:MM"
//   - "MM-DD" [HH:MM] (current year)
//   - "HH:MM" (today)
//   - "today" [HH:MM], "tomorrow"/"tom" [HH:MM]
//   - weekday name ("mon".."sun", "monday".."sunday") [HH:MM]
//   - "+Nd" [HH:MM], "+Nw" [HH:MM], "+Nh"
func ParseDueAt(raw string, now time.Time) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if now.IsZero() {
		now = time.Now()
	}

	// Allow ISO "2026-12-25T14:30" (or "2026-12-25T9:30") by normalizing the 'T' separator.
	if len(s) >= 12 && s[4] == '-' && s[7] == '-' && (s[10] == 'T' || s[10] == 't') {
		s = s[:10] + " " + s[11:]
	}

	fields := strings.Fields(strings.ToLower(s))
	if len(fields) == 0 || len(fields) > 2 {
		return "", invalidDueErr(raw)
	}

	// Single time-only token like "14:30" -> today at 14:30.
	if len(fields) == 1 && strings.Contains(fields[0], ":") {
		hm, err := parseHourMinute(fields[0])
		if err != nil {
			return "", invalidDueErr(raw)
		}
		return now.Format(dueDateLayout) + " " + hm, nil
	}

	// Single "+Nh" relative hours -> exact date + HH:MM.
	if len(fields) == 1 && strings.HasPrefix(fields[0], "+") && strings.HasSuffix(fields[0], "h") {
		n, err := parseNonNegativeInt(fields[0][1 : len(fields[0])-1])
		if err != nil || n > 24*365*100 {
			return "", invalidDueErr(raw)
		}
		return now.Add(time.Duration(n) * time.Hour).Format(dueDateTimeLayout), nil
	}

	datePart, err := parseDateToken(fields[0], now)
	if err != nil {
		return "", invalidDueErr(raw)
	}

	if len(fields) == 1 {
		return datePart.Format(dueDateLayout), nil
	}

	hm, err := parseHourMinute(fields[1])
	if err != nil {
		return "", invalidDueErr(raw)
	}
	return datePart.Format(dueDateLayout) + " " + hm, nil
}

func invalidDueErr(raw string) error {
	return NewError(
		ErrCodeInvalidInput,
		fmt.Sprintf("invalid due date/time %q", raw),
		"Examples: 2026-12-25, \"2026-12-25 14:30\", today, \"tomorrow 09:00\", fri, +3d, +2h.",
	)
}

func parseDateToken(tok string, now time.Time) (time.Time, error) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	switch tok {
	case "today":
		return today, nil
	case "tomorrow", "tom":
		return today.AddDate(0, 0, 1), nil
	}

	if strings.HasPrefix(tok, "+") && len(tok) >= 3 {
		unit := tok[len(tok)-1]
		n, err := parseNonNegativeInt(tok[1 : len(tok)-1])
		if err == nil {
			switch unit {
			case 'd':
				if n <= 365*100 {
					return today.AddDate(0, 0, n), nil
				}
			case 'w':
				if n <= 52*100 {
					return today.AddDate(0, 0, n*7), nil
				}
			}
		}
	}

	if wd, ok := parseWeekday(tok); ok {
		delta := (int(wd) - int(today.Weekday()) + 7) % 7
		if delta == 0 {
			delta = 7
		}
		return today.AddDate(0, 0, delta), nil
	}

	if parsed, err := time.ParseInLocation(dueDateLayout, tok, now.Location()); err == nil {
		return parsed, nil
	}
	if len(tok) == 5 && tok[2] == '-' {
		full := fmt.Sprintf("%04d-%s", now.Year(), tok)
		if parsed, err := time.ParseInLocation(dueDateLayout, full, now.Location()); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized date %q", tok)
}

func parseNonNegativeInt(s string) (int, error) {
	if s == "" {
		return 0, fmt.Errorf("empty number")
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("non-digit")
		}
	}
	return strconv.Atoi(s)
}

func parseHourMinute(tok string) (string, error) {
	parts := strings.Split(tok, ":")
	if len(parts) != 2 || len(parts[0]) < 1 || len(parts[0]) > 2 || len(parts[1]) != 2 {
		return "", fmt.Errorf("expected HH:MM")
	}
	h, err1 := parseNonNegativeInt(parts[0])
	m, err2 := parseNonNegativeInt(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return "", fmt.Errorf("invalid hour/minute")
	}
	return fmt.Sprintf("%02d:%02d", h, m), nil
}

func parseWeekday(tok string) (time.Weekday, bool) {
	switch tok {
	case "sun", "sunday":
		return time.Sunday, true
	case "mon", "monday":
		return time.Monday, true
	case "tue", "tues", "tuesday":
		return time.Tuesday, true
	case "wed", "wednesday":
		return time.Wednesday, true
	case "thu", "thur", "thurs", "thursday":
		return time.Thursday, true
	case "fri", "friday":
		return time.Friday, true
	case "sat", "saturday":
		return time.Saturday, true
	default:
		return 0, false
	}
}

// DueHasTime reports whether dueAt includes an explicit HH:MM time component.
func DueHasTime(dueAt string) bool {
	return len(dueAt) == len(dueDateTimeLayout)
}

// dueDeadline returns the exact local instant after which a task is overdue.
// Date-only values expire at the end of that day (23:59:59.999999999).
func dueDeadline(dueAt string, loc *time.Location) (time.Time, bool) {
	if dueAt == "" {
		return time.Time{}, false
	}
	if DueHasTime(dueAt) {
		t, err := time.ParseInLocation(dueDateTimeLayout, dueAt, loc)
		return t, err == nil
	}
	t, err := time.ParseInLocation(dueDateLayout, dueAt, loc)
	if err != nil {
		return time.Time{}, false
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, int(time.Second-time.Nanosecond), loc), true
}

// ClassifyDue evaluates urgency for an active task relative to now.
// Done and archived tasks always return DueNone unless explicitly checked.
func ClassifyDue(dueAt string, status TaskStatus, now time.Time) DueUrgency {
	if dueAt == "" || status == TaskStatusDone || status == TaskStatusArchived {
		return DueNone
	}
	if now.IsZero() {
		now = time.Now()
	}
	deadline, ok := dueDeadline(dueAt, now.Location())
	if !ok {
		return DueNone
	}
	if now.After(deadline) {
		return DueOverdue
	}
	// Due today or within the next 2 calendar days counts as DueSoon.
	endSoon := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, int(time.Second-time.Nanosecond), now.Location()).AddDate(0, 0, 2)
	if !deadline.After(endSoon) {
		return DueSoon
	}
	return DueFuture
}

// DueOnOrBefore reports whether taskDue is set and falls on or before cutoff.
// Date-only cutoff matches any task due on that date (including with HH:MM).
func DueOnOrBefore(taskDue, cutoff string, loc *time.Location) bool {
	if taskDue == "" || cutoff == "" {
		return false
	}
	if loc == nil {
		loc = time.Local
	}
	cutInstant, ok := dueDeadline(cutoff, loc)
	if !ok {
		return false
	}
	taskInstant, ok := dueDeadline(taskDue, loc)
	if !ok {
		return false
	}
	if !DueHasTime(taskDue) && !DueHasTime(cutoff) {
		return taskDue <= cutoff
	}
	if !DueHasTime(taskDue) {
		// Date-only task starts at 00:00 of its day; compare its date <= cutoff date.
		return taskDue <= cutoff[:10]
	}
	return !taskInstant.After(cutInstant)
}

// FormatDueShort produces a compact label for TUI rows (e.g. "today",
// "today 14:30", "tmrw 09:00", "Dec 20", "Dec 20 14:30").
func FormatDueShort(dueAt string, now time.Time) string {
	if dueAt == "" {
		return ""
	}
	if now.IsZero() {
		now = time.Now()
	}
	today := now.Format(dueDateLayout)
	tomorrow := now.AddDate(0, 0, 1).Format(dueDateLayout)

	datePart := dueAt
	timePart := ""
	if DueHasTime(dueAt) {
		datePart = dueAt[:10]
		timePart = dueAt[11:]
	}

	switch datePart {
	case today:
		if timePart != "" {
			return "today " + timePart
		}
		return "today"
	case tomorrow:
		if timePart != "" {
			return "tmrw " + timePart
		}
		return "tmrw"
	}

	parsed, err := time.Parse(dueDateLayout, datePart)
	if err != nil {
		return dueAt
	}
	label := parsed.Format("Jan 02")
	if parsed.Year() != now.Year() {
		label = datePart
	}
	if timePart != "" {
		return label + " " + timePart
	}
	return label
}
