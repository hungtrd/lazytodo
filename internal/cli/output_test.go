package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hungtrd/lazytodo/internal/domain"
	"github.com/hungtrd/lazytodo/internal/terminalstyle"
)

func TestWriteTaskTable_ShowsSpaceTagsNoteAndSanitizesANSI(t *testing.T) {
	var buf bytes.Buffer
	tasks := []domain.Task{{
		ID:        "7",
		UID:       "aabbccdd11223344",
		Content:   "\x1b[31mFix login\x1b[0m\nsecond line",
		Notes:     "extra details",
		Status:    domain.TaskStatusDoing,
		Space:     "work/iam",
		Tags:      []string{"bug", "urgent"},
		IsStarred: true,
		DueAt:     "2026-12-25 14:30",
		CreatedAt: 1700000000,
	}}
	if err := writeTaskTable(&buf, tasks, terminalstyle.New(&buf)); err != nil {
		t.Fatalf("writeTaskTable: %v", err)
	}
	out := buf.String()
	if strings.Contains(out, "\x1b[31m") {
		t.Fatalf("ANSI escape sequence leaked into table output: %q", out)
	}
	for _, want := range []string{"SPACE", "DUE", "work/iam", "2026-12-25 14:30", "Fix login", "#bug", "[note]"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in table output:\n%s", want, out)
		}
	}
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 2 {
		t.Fatalf("expected 2 lines (header + 1 row), got %d:\n%s", len(lines), out)
	}
}

func TestWriteTaskDetail_ShowsAllFields(t *testing.T) {
	var buf bytes.Buffer
	item := domain.Task{
		ID:          "3",
		UID:         "1122334455667788",
		Content:     "Ship v2",
		Notes:       "Line 1\nLine 2",
		Status:      domain.TaskStatusDoing,
		Space:       "personal/lazytodo",
		Tags:        []string{"release"},
		IsStarred:   true,
		DueAt:       "2026-12-25 14:30",
		StartedAt:   1700000100,
		CompletedAt: 1700000150,
		CreatedAt:   1700000000,
		UpdatedAt:   1700000200,
	}
	if err := writeTaskDetail(&buf, item, false); err != nil {
		t.Fatalf("writeTaskDetail: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"UID:       1122334455667788", "Space:     personal/lazytodo", "Tags:      #release", "Due:       2026-12-25 14:30", "Notes:     Line 1\n           Line 2", "Started:   ", "Completed: "} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in detail output:\n%s", want, out)
		}
	}
}

func TestWriteError_JSONStructure(t *testing.T) {
	var buf bytes.Buffer
	err := domain.NewError(domain.ErrCodeUnboundDirectory, "not bound", "Run: lazytodo bind <space>")
	WriteError(&buf, err, true)

	var env errorEnvelope
	if uerr := json.Unmarshal(buf.Bytes(), &env); uerr != nil {
		t.Fatalf("invalid json error: %v\n%s", uerr, buf.String())
	}
	if env.Error.Code != "unbound_directory" || env.Error.Hint != "Run: lazytodo bind <space>" {
		t.Fatalf("unexpected envelope: %+v", env)
	}
}
