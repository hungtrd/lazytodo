package domain

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func TestMergeNotes(t *testing.T) {
	join := func(parts ...string) string { return strings.Join(parts, "\n\n") }
	// ours is the older side, theirs the newer one.
	for _, tc := range []struct{ name, base, ours, theirs, want string }{
		{"one side unchanged", "a", "a", join("a", "b"), join("a", "b")},
		{"both append", "a", join("a", "x"), join("a", "y"), join("a", "x", "y")},
		{"both start from empty", "", "x", "y", join("x", "y")},
		{"same append once", "a", join("a", "x"), join("a", "x"), join("a", "x")},
		{"shared and own appends", "a", join("a", "x", "y"), join("a", "y", "z"), join("a", "x", "y", "z")},
		{"insert before an append", join("a", "b"), join("a", "x", "b"), join("a", "b", "c"), join("a", "x", "b", "c")},
		{"shared addition at different places", join("a", "b"), join("a", "x", "b"), join("a", "b", "x"), join("a", "x", "b")},
		{"edit one paragraph and append", "a", "a edited", join("a", "x"), join("a edited", "x")},
		{"edits to different paragraphs", join("a", "b", "c"), join("a1", "b", "c"), join("a", "b", "c1"), join("a1", "b", "c1")},
		{"clear and append", "a", "", join("a", "x"), "x"},
		{"both extend a paragraph", "a", "a one", "a two", join("a", "one", "two")},
		{"both rewrite a paragraph", "a", "older", "newer", "newer"},
		{"rewrite conflict keeps other paragraphs", join("a", "b"), join("older", "b", "x"), join("newer", "b", "y"), join("newer", "b", "x", "y")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := MergeNotes(tc.base, tc.ours, tc.theirs, 1, 2); got != tc.want {
				t.Errorf("got %q want %q", got, tc.want)
			}
			if got := MergeNotes(tc.base, tc.theirs, tc.ours, 2, 1); got != tc.want {
				t.Errorf("swapped: got %q want %q", got, tc.want)
			}
		})
	}
}

// Random interleavings of appends and merges on two machines, using the last
// revision both saw as base, must keep every paragraph exactly once.
func TestMergeNotes_RandomAppendsSurvive(t *testing.T) {
	for seed := range int64(300) {
		rng := rand.New(rand.NewSource(seed))
		base := "start"
		sides := [2]string{base, base}
		var stamps [2]int64
		want := []string{"start"}
		for step := range 40 {
			who := rng.Intn(2)
			if rng.Intn(3) > 0 {
				part := fmt.Sprintf("n%d", step)
				sides[who] += "\n\n" + part
				stamps[who] = int64(step / 3) // several steps share a second
				want = append(want, part)
				continue
			}
			// who pulls the other side: it becomes the next common ancestor.
			merged := MergeNotes(base, sides[who], sides[1-who], stamps[who], stamps[1-who])
			if swapped := MergeNotes(base, sides[1-who], sides[who], stamps[1-who], stamps[who]); swapped != merged {
				t.Fatalf("seed %d: not commutative: %q vs %q", seed, merged, swapped)
			}
			base = sides[1-who]
			sides[who] = merged
			stamps[who] = max(stamps[0], stamps[1])
		}
		got := strings.Split(MergeNotes(base, sides[0], sides[1], stamps[0], stamps[1]), "\n\n")
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("seed %d: got %v want %v", seed, got, want)
		}
	}
}
