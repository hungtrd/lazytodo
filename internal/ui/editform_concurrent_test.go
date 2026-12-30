package ui

import (
	"io"
	"slices"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"go.hung.rocks/lazytodo/internal/app"
	"go.hung.rocks/lazytodo/internal/domain"
)

func TestEditForm_SaveKeepsNotesAndTagsAddedWhileOpen(t *testing.T) {
	_, eng, _ := newTestModel(t, true)
	task, err := eng.Create(app.CreateInput{
		Content: "shared", Notes: "start", Tags: []string{"keep", "old"}, Status: domain.TaskStatusTodo,
	})
	if err != nil {
		t.Fatal(err)
	}
	form := newEditFormModel(task, false, lipgloss.NewRenderer(io.Discard), lipgloss.Color("0"))

	if _, err := eng.Update(task.UID, app.Patch{AppendNote: "agent progress", AddTags: []string{"agent"}}); err != nil {
		t.Fatal(err)
	}

	form.notes.SetValue("start\n\nuser note")
	form.tags.SetValue("keep, user")
	patch, changed, err := form.toPatch()
	if err != nil || !changed {
		t.Fatalf("toPatch changed=%t err=%v", changed, err)
	}
	got, err := eng.Update(task.UID, patch)
	if err != nil {
		t.Fatal(err)
	}
	if want := "start\n\nagent progress\n\nuser note"; got.Notes != want {
		t.Errorf("notes=%q want %q", got.Notes, want)
	}
	if want := []string{"agent", "keep", "user"}; !slices.Equal(got.Tags, want) {
		t.Errorf("tags=%v want %v", got.Tags, want)
	}
}
