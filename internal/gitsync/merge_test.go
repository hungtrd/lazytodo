package gitsync

import (
	"slices"
	"testing"

	"github.com/hungtrd/lazytodo/internal/domain"
	"github.com/hungtrd/lazytodo/internal/repository"
	repofs "github.com/hungtrd/lazytodo/internal/repository/fs"
)

func taskData(nextID int64, items ...domain.Task) repository.TaskData {
	d := repofs.EmptyTaskData()
	d.NextID = nextID
	for _, it := range items {
		d.Tasks[it.Status] = append(d.Tasks[it.Status], it)
	}
	return d
}

func findByUID(t *testing.T, d repository.TaskData, uid string) (domain.Task, bool) {
	t.Helper()
	for _, st := range domain.AllStatuses() {
		for _, item := range d.Tasks[st] {
			if item.UID == uid {
				return item, true
			}
		}
	}
	return domain.Task{}, false
}

func TestMergeTaskData_FieldLevelDisjointEditsSurvive(t *testing.T) {
	baseTask := domain.Task{
		ID: "1", UID: "u1", Content: "Fix auth", Status: domain.TaskStatusTodo,
		Space: "", Tags: []string{"api"}, Notes: "Initial", CreatedAt: 10, UpdatedAt: 10,
	}
	// Machine A adds tag + appends note at t=20
	oursTask := baseTask.Clone()
	oursTask.Tags = []string{"api", "urgent"}
	oursTask.Notes = "Initial\n\nReproduced on staging"
	oursTask.UpdatedAt = 20

	// Machine B sets space + appends different note + moves to doing at t=30
	theirsTask := baseTask.Clone()
	theirsTask.Space = "work/iam"
	theirsTask.Status = domain.TaskStatusDoing
	theirsTask.StartedAt = 30
	theirsTask.Notes = "Initial\n\nRoot cause in Redis pool"
	theirsTask.UpdatedAt = 30

	merged, err := MergeTaskData(taskData(2, baseTask), taskData(2, oursTask), taskData(2, theirsTask))
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	got, ok := findByUID(t, merged, "u1")
	if !ok {
		t.Fatal("merged task missing")
	}
	if got.Space != "work/iam" {
		t.Fatalf("expected space work/iam, got %q", got.Space)
	}
	if got.Status != domain.TaskStatusDoing || got.StartedAt != 30 {
		t.Fatalf("expected status doing/started 30, got %v/%d", got.Status, got.StartedAt)
	}
	if !slices.Equal(got.Tags, []string{"api", "urgent"}) {
		t.Fatalf("expected tags [api urgent], got %v", got.Tags)
	}
	wantNotes := "Initial\n\nReproduced on staging\n\nRoot cause in Redis pool"
	if got.Notes != wantNotes {
		t.Fatalf("notes mismatch:\ngot:\n%s\nwant:\n%s", got.Notes, wantNotes)
	}
}

func TestMergeTaskData_TagsAddAndRemoveReconciliation(t *testing.T) {
	base := domain.Task{ID: "1", UID: "u1", Content: "T", Tags: []string{"a", "b"}, CreatedAt: 1}
	ours := base.Clone()
	ours.Tags = []string{"a", "c"} // removed b, added c
	ours.UpdatedAt = 10

	theirs := base.Clone()
	theirs.Tags = []string{"a", "b", "d"} // added d
	theirs.UpdatedAt = 20

	merged, err := MergeTaskData(taskData(2, base), taskData(2, ours), taskData(2, theirs))
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	got, _ := findByUID(t, merged, "u1")
	if !slices.Equal(got.Tags, []string{"a", "c", "d"}) {
		t.Fatalf("expected [a c d], got %v", got.Tags)
	}
}

func TestMergeTaskData_SameFieldConflictTakesLaterUpdatedAt(t *testing.T) {
	base := domain.Task{ID: "1", UID: "u1", Content: "old", Space: "work", CreatedAt: 1}
	ours := base.Clone()
	ours.Content = "ours newer"
	ours.Space = "work/a"
	ours.UpdatedAt = 50

	theirs := base.Clone()
	theirs.Content = "theirs older"
	theirs.Space = "work/b"
	theirs.UpdatedAt = 40

	merged, err := MergeTaskData(taskData(2, base), taskData(2, ours), taskData(2, theirs))
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	got, _ := findByUID(t, merged, "u1")
	if got.Content != "ours newer" || got.Space != "work/a" {
		t.Fatalf("expected ours to win conflict, got %+v", got)
	}
}

func TestMergeTaskData_EditBeatsPurgeAndRenumberCollidingIDs(t *testing.T) {
	shared := domain.Task{ID: "1", UID: "u-shared", Content: "orig", CreatedAt: 1}
	edited := shared.Clone()
	edited.Content = "edited"
	edited.UpdatedAt = 20

	// Offline creations on both machines both got ID "2"
	oursNew := domain.Task{ID: "2", UID: "u-aaa", Content: "from A", CreatedAt: 10}
	theirsNew := domain.Task{ID: "2", UID: "u-bbb", Content: "from B", CreatedAt: 11}

	merged, err := MergeTaskData(
		taskData(2, shared),
		taskData(3, edited, oursNew),
		taskData(3, theirsNew), // theirs purged shared
	)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if _, ok := findByUID(t, merged, "u-shared"); !ok {
		t.Fatal("edited task must beat purge")
	}
	a, okA := findByUID(t, merged, "u-aaa")
	b, okB := findByUID(t, merged, "u-bbb")
	if !okA || !okB {
		t.Fatal("both offline tasks must survive")
	}
	if a.ID == b.ID {
		t.Fatalf("colliding IDs were not renumbered: both %q", a.ID)
	}
}

func TestMergeSettings_ThreeWayLWW(t *testing.T) {
	f, tr := false, true
	base := repository.Settings{Vertical: &f, UpdatedAt: 10}
	ours := repository.Settings{Vertical: &tr, UpdatedAt: 30}
	theirs := repository.Settings{Vertical: &f, UpdatedAt: 20}

	got := MergeSettings(base, ours, theirs)
	if got.Vertical == nil || !*got.Vertical || got.UpdatedAt != 30 {
		t.Fatalf("expected ours=true @30, got %+v", got)
	}

	// Both changed differently -> later UpdatedAt wins
	baseNil := repository.Settings{}
	oursF := repository.Settings{Vertical: &f, UpdatedAt: 40}
	theirsT := repository.Settings{Vertical: &tr, UpdatedAt: 50}
	got2 := MergeSettings(baseNil, oursF, theirsT)
	if got2.Vertical == nil || !*got2.Vertical || got2.UpdatedAt != 50 {
		t.Fatalf("expected theirs=true @50, got %+v", got2)
	}

	// Equal timestamps: must be commutative (Bug #2 regression)
	eqA := MergeSettings(baseNil, repository.Settings{Vertical: &f, UpdatedAt: 60}, repository.Settings{Vertical: &tr, UpdatedAt: 60})
	eqB := MergeSettings(baseNil, repository.Settings{Vertical: &tr, UpdatedAt: 60}, repository.Settings{Vertical: &f, UpdatedAt: 60})
	if eqA.Vertical == nil || eqB.Vertical == nil || *eqA.Vertical != *eqB.Vertical {
		t.Fatalf("MergeSettings tie-break not commutative: %+v vs %+v", eqA, eqB)
	}
}

func TestMergeTaskData_EqualTimestampTieBreakIsCommutative(t *testing.T) {
	base := domain.Task{ID: "1", UID: "u1", Content: "base", Notes: "n0", Space: "work", CreatedAt: 1, UpdatedAt: 1}
	sideA := base.Clone()
	sideA.Content = "alpha"
	sideA.Notes = "completely rewritten A"
	sideA.Space = "work/a"
	sideA.UpdatedAt = 50

	sideB := base.Clone()
	sideB.Content = "beta"
	sideB.Notes = "completely rewritten B"
	sideB.Space = "work/b"
	sideB.UpdatedAt = 50

	ab, err := MergeTaskData(taskData(2, base), taskData(2, sideA), taskData(2, sideB))
	if err != nil {
		t.Fatal(err)
	}
	ba, err := MergeTaskData(taskData(2, base), taskData(2, sideB), taskData(2, sideA))
	if err != nil {
		t.Fatal(err)
	}
	gotAB, _ := findByUID(t, ab, "u1")
	gotBA, _ := findByUID(t, ba, "u1")
	if !domain.EqualTasks(gotAB, gotBA) {
		t.Fatalf("equal-timestamp merge not commutative:\nAB=%+v\nBA=%+v", gotAB, gotBA)
	}
}

func TestMergeTaskData_DueAtAndCompletedAt(t *testing.T) {
	base := domain.Task{
		ID: "1", UID: "u1", Content: "Ship release", Status: domain.TaskStatusDoing,
		CreatedAt: 10, UpdatedAt: 10,
	}
	// Side A sets due_at at t=20
	ours := base.Clone()
	ours.DueAt = "2026-12-20 14:30"
	ours.UpdatedAt = 20

	// Side B completes task at t=30
	theirs := base.Clone()
	theirs.Status = domain.TaskStatusDone
	theirs.CompletedAt = 30
	theirs.UpdatedAt = 30

	merged, err := MergeTaskData(taskData(2, base), taskData(2, ours), taskData(2, theirs))
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	got, ok := findByUID(t, merged, "u1")
	if !ok {
		t.Fatal("merged task missing")
	}
	if got.DueAt != "2026-12-20 14:30" {
		t.Fatalf("expected DueAt to survive disjoint edit, got %q", got.DueAt)
	}
	if got.Status != domain.TaskStatusDone || got.CompletedAt != 30 {
		t.Fatalf("expected Done with CompletedAt=30, got status=%v completed=%d", got.Status, got.CompletedAt)
	}

	// Reopening clears CompletedAt even if the other side kept Done.
	reopenBase := got.Clone()
	reopenOurs := reopenBase.Clone()
	reopenOurs.Status = domain.TaskStatusTodo
	reopenOurs.CompletedAt = 0
	reopenOurs.UpdatedAt = 50
	reopenTheirs := reopenBase.Clone()
	reopenTheirs.Content = "Ship release v2"
	reopenTheirs.UpdatedAt = 40

	merged2, err := MergeTaskData(taskData(2, reopenBase), taskData(2, reopenOurs), taskData(2, reopenTheirs))
	if err != nil {
		t.Fatalf("merge reopen: %v", err)
	}
	got2, _ := findByUID(t, merged2, "u1")
	if got2.Status != domain.TaskStatusTodo || got2.CompletedAt != 0 || got2.Content != "Ship release v2" {
		t.Fatalf("unexpected reopened merge result: %+v", got2)
	}

	// Archive (newer) vs Reopen (older) on a Done task preserves CompletedAt commutatively.
	doneBase := domain.Task{
		ID: "1", UID: "u2", Content: "Done item", Status: domain.TaskStatusDone,
		CompletedAt: 100, CreatedAt: 10, UpdatedAt: 100,
	}
	archivedSide := doneBase.Clone()
	archivedSide.Status = domain.TaskStatusArchived
	archivedSide.ArchivedAt = 200
	archivedSide.UpdatedAt = 200
	reopenSide := doneBase.Clone()
	reopenSide.Status = domain.TaskStatusTodo
	reopenSide.CompletedAt = 0
	reopenSide.UpdatedAt = 150

	mAB, err := MergeTaskData(taskData(2, doneBase), taskData(2, archivedSide), taskData(2, reopenSide))
	if err != nil {
		t.Fatalf("merge archive vs reopen AB: %v", err)
	}
	mBA, err := MergeTaskData(taskData(2, doneBase), taskData(2, reopenSide), taskData(2, archivedSide))
	if err != nil {
		t.Fatalf("merge archive vs reopen BA: %v", err)
	}
	gAB, _ := findByUID(t, mAB, "u2")
	gBA, _ := findByUID(t, mBA, "u2")
	if gAB.Status != domain.TaskStatusArchived || gAB.CompletedAt != 100 || !domain.EqualTasks(gAB, gBA) {
		t.Fatalf("expected commutative Archived with CompletedAt=100:\nAB=%+v\nBA=%+v", gAB, gBA)
	}

	// No-ancestor equal-timestamp merge must be commutative even when only Status/Star/Tags differ.
	noBaseA := domain.Task{ID: "1", UID: "u3", Content: "Same", Status: domain.TaskStatusBacklog, CreatedAt: 50, UpdatedAt: 50}
	noBaseB := domain.Task{ID: "1", UID: "u3", Content: "Same", Status: domain.TaskStatusDone, CompletedAt: 50, CreatedAt: 50, UpdatedAt: 50}
	nbAB, err := MergeTaskData(taskData(2), taskData(2, noBaseA), taskData(2, noBaseB))
	if err != nil {
		t.Fatal(err)
	}
	nbBA, err := MergeTaskData(taskData(2), taskData(2, noBaseB), taskData(2, noBaseA))
	if err != nil {
		t.Fatal(err)
	}
	rAB, _ := findByUID(t, nbAB, "u3")
	rBA, _ := findByUID(t, nbBA, "u3")
	if !domain.EqualTasks(rAB, rBA) {
		t.Fatalf("no-ancestor merge not commutative:\nAB=%+v\nBA=%+v", rAB, rBA)
	}

	// Also commutative when only CreatedAt / UpdatedAt differ under equal stamp.
	tsA := domain.Task{ID: "1", UID: "u4", Content: "Same", Status: domain.TaskStatusDone, CompletedAt: 80, CreatedAt: 10, UpdatedAt: 40}
	tsB := domain.Task{ID: "1", UID: "u4", Content: "Same", Status: domain.TaskStatusDone, CompletedAt: 80, CreatedAt: 20, UpdatedAt: 30}
	tsAB, err := MergeTaskData(taskData(2), taskData(2, tsA), taskData(2, tsB))
	if err != nil {
		t.Fatal(err)
	}
	tsBA, err := MergeTaskData(taskData(2), taskData(2, tsB), taskData(2, tsA))
	if err != nil {
		t.Fatal(err)
	}
	tAB, _ := findByUID(t, tsAB, "u4")
	tBA, _ := findByUID(t, tsBA, "u4")
	if !domain.EqualTasks(tAB, tBA) {
		t.Fatalf("no-ancestor timestamp tie-break not commutative:\nAB=%+v\nBA=%+v", tAB, tBA)
	}
}
