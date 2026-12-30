package gitsync

import (
	"testing"

	"go.hung.rocks/lazytodo/internal/domain"
)

// One machine merges first, placing its older note before the other machine's,
// while the other machine appends again before pulling. The other machine's
// notes are then no longer a prefix of the merged ones.
func TestMergeTaskData_KeepsNotesAppendedAfterAnEarlierMerge(t *testing.T) {
	note := func(notes string, updated int64) domain.Task {
		return domain.Task{ID: "1", UID: "u1", Content: "shared", Notes: notes, CreatedAt: 1, UpdatedAt: updated}
	}
	base := taskData(2, note("start", 1))
	a := taskData(2, note("start\n\nA1", 10))
	b := taskData(2, note("start\n\nB1", 20))

	mergedOnA, err := MergeTaskData(base, a, b)
	if err != nil {
		t.Fatal(err)
	}
	bAgain := taskData(2, note("start\n\nB1\n\nB2", 30))
	final, err := MergeTaskData(b, bAgain, mergedOnA)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := findByUID(t, final, "u1")
	if want := "start\n\nA1\n\nB1\n\nB2"; got.Notes != want {
		t.Fatalf("notes=%q want %q", got.Notes, want)
	}
}
