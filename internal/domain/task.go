package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

type TaskStatus int

const (
	TaskStatusTodo TaskStatus = iota
	TaskStatusDoing
	TaskStatusDone
	TaskStatusArchived
	TaskStatusBacklog
)

type Task struct {
	// ID is the short sequential handle people type. It is only unique within
	// one machine's counter, so sync may renumber it; UID identifies the task.
	ID string `json:"id"`
	// UID is globally unique and immutable across machines and syncs.
	UID         string     `json:"uid"`
	Content     string     `json:"content"`
	Notes       string     `json:"notes,omitempty"`
	Status      TaskStatus `json:"status"`
	Space       string     `json:"space,omitempty"`
	Tags        []string   `json:"tags,omitempty"`
	IsStarred   bool       `json:"is_starred"`
	DueAt       string     `json:"due_at,omitempty"`
	StartedAt   int64      `json:"started_at,omitempty"`
	CompletedAt int64      `json:"completed_at,omitempty"`
	CreatedAt   int64      `json:"created_at"`
	UpdatedAt   int64      `json:"updated_at,omitempty"`
	ArchivedAt  int64      `json:"archived_at,omitempty"`
}

// NewUID returns a random 16-hex-character identifier for a freshly created task.
func NewUID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return hex.EncodeToString(buf)
}

// DeriveUID produces a deterministic UID when a task is missing one (e.g.
// hand-edited JSONL).
func DeriveUID(task Task) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%s", task.ID, task.CreatedAt, task.Content))
	return hex.EncodeToString(sum[:8])
}

// Clone returns a deep copy of the task so callers cannot alias its Tags slice.
func (t Task) Clone() Task {
	out := t
	if len(t.Tags) > 0 {
		out.Tags = append([]string(nil), t.Tags...)
	} else {
		out.Tags = nil
	}
	return out
}

// EqualTasks compares every persisted field of two tasks.
func EqualTasks(a, b Task) bool {
	return a.ID == b.ID &&
		a.UID == b.UID &&
		a.Content == b.Content &&
		a.Notes == b.Notes &&
		a.Status == b.Status &&
		a.Space == b.Space &&
		slices.Equal(a.Tags, b.Tags) &&
		a.IsStarred == b.IsStarred &&
		a.DueAt == b.DueAt &&
		a.StartedAt == b.StartedAt &&
		a.CompletedAt == b.CompletedAt &&
		a.CreatedAt == b.CreatedAt &&
		a.UpdatedAt == b.UpdatedAt &&
		a.ArchivedAt == b.ArchivedAt
}

// ActiveStatuses lists the board statuses shown by default in the TUI Kanban
// board and unfiltered CLI listings. Backlog and archived tasks are excluded.
func ActiveStatuses() []TaskStatus {
	return []TaskStatus{TaskStatusTodo, TaskStatusDoing, TaskStatusDone}
}

// NonArchivedStatuses lists every working status including backlog, excluding archived.
func NonArchivedStatuses() []TaskStatus {
	return []TaskStatus{TaskStatusBacklog, TaskStatusTodo, TaskStatusDoing, TaskStatusDone}
}

// AllStatuses lists every status in workflow order, including backlog and archived.
func AllStatuses() []TaskStatus {
	return []TaskStatus{TaskStatusBacklog, TaskStatusTodo, TaskStatusDoing, TaskStatusDone, TaskStatusArchived}
}

func (s TaskStatus) Valid() bool {
	return s >= TaskStatusTodo && s <= TaskStatusBacklog
}

func (s TaskStatus) String() string {
	switch s {
	case TaskStatusBacklog:
		return "backlog"
	case TaskStatusTodo:
		return "todo"
	case TaskStatusDoing:
		return "doing"
	case TaskStatusDone:
		return "done"
	case TaskStatusArchived:
		return "archived"
	default:
		return "unknown"
	}
}

func ParseTaskStatus(value string) (TaskStatus, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "backlog":
		return TaskStatusBacklog, nil
	case "todo":
		return TaskStatusTodo, nil
	case "doing":
		return TaskStatusDoing, nil
	case "done":
		return TaskStatusDone, nil
	case "archived":
		return TaskStatusArchived, nil
	default:
		return TaskStatusTodo, NewError(
			ErrCodeInvalidInput,
			fmt.Sprintf("invalid status %q (expected backlog, todo, doing, done, or archived)", value),
			"",
		)
	}
}

func (s TaskStatus) MarshalJSON() ([]byte, error) {
	value, err := s.MarshalText()
	if err != nil {
		return nil, err
	}
	return json.Marshal(string(value))
}

func (s *TaskStatus) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf("decode task status: %w", err)
	}
	return s.UnmarshalText([]byte(value))
}

func (s TaskStatus) MarshalText() ([]byte, error) {
	if !s.Valid() {
		return nil, fmt.Errorf("invalid task status %d", s)
	}
	return []byte(s.String()), nil
}

func (s *TaskStatus) UnmarshalText(data []byte) error {
	status, err := ParseTaskStatus(string(data))
	if err != nil {
		return err
	}
	*s = status
	return nil
}

// SortedOrder returns display indices for a status bucket: starred tasks first,
// then newest CreatedAt first.
func SortedOrder(list []Task) []int {
	order := make([]int, len(list))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		ti := list[order[i]]
		tj := list[order[j]]
		if ti.IsStarred != tj.IsStarred {
			return ti.IsStarred
		}
		return ti.CreatedAt > tj.CreatedAt
	})
	return order
}
