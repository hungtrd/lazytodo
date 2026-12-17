package domain

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestParseTaskStatus(t *testing.T) {
	cases := []struct {
		in      string
		want    TaskStatus
		wantErr bool
	}{
		{"backlog", TaskStatusBacklog, false},
		{"BACKLOG", TaskStatusBacklog, false},
		{"todo", TaskStatusTodo, false},
		{"DOING", TaskStatusDoing, false},
		{" done ", TaskStatusDone, false},
		{"archived", TaskStatusArchived, false},
		{"0", TaskStatusTodo, true},
		{"invalid", TaskStatusTodo, true},
	}
	for _, tc := range cases {
		got, err := ParseTaskStatus(tc.in)
		if (err != nil) != tc.wantErr {
			t.Fatalf("ParseTaskStatus(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
		}
		if err == nil && got != tc.want {
			t.Fatalf("ParseTaskStatus(%q)=%v want %v", tc.in, got, tc.want)
		}
	}
}

func TestTaskStatusJSONRoundTrip(t *testing.T) {
	for _, st := range AllStatuses() {
		raw, err := json.Marshal(st)
		if err != nil {
			t.Fatalf("marshal %v: %v", st, err)
		}
		var got TaskStatus
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal %s: %v", raw, err)
		}
		if got != st {
			t.Fatalf("roundtrip %v got %v", st, got)
		}
	}
}

func TestNormalizeSpace(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "", false},
		{"  ", "", false},
		{"/", "", false},
		{"Home", "home", false},
		{"/Work/IAM/", "work/iam", false},
		{"personal/lazy-todo_2", "personal/lazy-todo_2", false},
		{"none", "", true},
		{"all", "", true},
		{"none/sub", "", true},
		{"all/sub", "", true},
		{"//", "", true},
		{"///", "", true},
		{"work//", "", true},
		{"//work", "", true},
		{"work//iam", "", true},
		{"work/../secret", "", true},
		{"work/.", "", true},
		{"work/bad space", "", true},
		{"@work", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeSpace(tc.in)
		if (err != nil) != tc.wantErr {
			t.Fatalf("NormalizeSpace(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
		}
		if got != tc.want {
			t.Fatalf("NormalizeSpace(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeSpaceFilterAndMatch(t *testing.T) {
	f, err := NormalizeSpaceFilter("none")
	if err != nil || f != SpaceNone {
		t.Fatalf("NormalizeSpaceFilter(none)=%q, %v", f, err)
	}
	f, err = NormalizeSpaceFilter("ALL")
	if err != nil || f != "" {
		t.Fatalf("NormalizeSpaceFilter(ALL)=%q, %v", f, err)
	}

	if !MatchSpace("work", "work") {
		t.Fatal("expected exact match for work")
	}
	if !MatchSpace("work/iam", "work") {
		t.Fatal("expected child prefix match for work/iam")
	}
	if MatchSpace("workshop", "work") {
		t.Fatal("must not match workshop on work filter")
	}
	if !MatchSpace("", SpaceNone) || MatchSpace("home", SpaceNone) {
		t.Fatal("SpaceNone should match only empty space")
	}
}

func TestParseTags(t *testing.T) {
	got, err := ParseTags([]string{"#Urgent, bug", "BUG", "backend-v2"})
	if err != nil {
		t.Fatalf("ParseTags failed: %v", err)
	}
	want := []string{"backend-v2", "bug", "urgent"}
	if !slices.Equal(got, want) {
		t.Fatalf("ParseTags=%v want %v", got, want)
	}

	if _, err := ParseTags([]string{"bad tag"}); err == nil {
		t.Fatal("expected error for tag containing whitespace")
	}
	if _, err := ParseTags([]string{"work/iam"}); err == nil {
		t.Fatal("expected error for slash in tag")
	}
}

func TestTaskFilterMatches(t *testing.T) {
	todo := TaskStatusTodo
	item := Task{
		ID:        "1",
		UID:       "aabbccdd11223344",
		Content:   "Fix login",
		Notes:     "Redis pool timeout",
		Status:    TaskStatusTodo,
		Space:     "work/iam",
		Tags:      []string{"bug", "urgent"},
		IsStarred: true,
	}

	if !(TaskFilter{Status: &todo, Space: "work", Tags: []string{"bug", "urgent"}, StarredOnly: true, Query: "redis"}).Matches(item) {
		t.Fatal("expected filter to match content/notes, space prefix, AND tags, star")
	}
	if (TaskFilter{Tags: []string{"bug", "other"}}).Matches(item) {
		t.Fatal("expected AND tags filter to reject missing tag")
	}
	if (TaskFilter{Space: "workshop"}).Matches(item) {
		t.Fatal("expected space mismatch")
	}

	archived := item.Clone()
	archived.Status = TaskStatusArchived
	if (TaskFilter{}).Matches(archived) {
		t.Fatal("unfiltered TaskFilter must hide archived")
	}
	backlog := item.Clone()
	backlog.Status = TaskStatusBacklog
	if (TaskFilter{}).Matches(backlog) {
		t.Fatal("unfiltered TaskFilter must hide backlog")
	}
	if !(TaskFilter{IncludeArchived: true}).Matches(backlog) {
		t.Fatal("IncludeArchived (--all) must include backlog")
	}
	blStatus := TaskStatusBacklog
	if !(TaskFilter{Status: &blStatus}).Matches(backlog) {
		t.Fatal("explicit Status=backlog filter must match backlog")
	}
	if !(TaskFilter{IncludeArchived: true}).Matches(archived) {
		t.Fatal("IncludeArchived must show archived")
	}
}

func TestCloneAndEqualTasks(t *testing.T) {
	a := Task{ID: "1", UID: "u1", Content: "x", Tags: []string{"a", "b"}}
	b := a.Clone()
	if !EqualTasks(a, b) {
		t.Fatal("clone should equal original")
	}
	b.Tags[0] = "z"
	if EqualTasks(a, b) {
		t.Fatal("mutating cloned tags should not affect original")
	}
	if a.Tags[0] != "a" {
		t.Fatal("original tags were aliased")
	}
}
