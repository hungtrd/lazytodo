package gitsync

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/hungtrd/lazytodo/internal/domain"
	"github.com/hungtrd/lazytodo/internal/repository"
	repofs "github.com/hungtrd/lazytodo/internal/repository/fs"
)

const (
	MergeAttribute         = "lazytodo/tasks.jsonl merge=lazytodo"
	SettingsMergeAttribute = "lazytodo/settings.json merge=lazytodo-settings"

	mergeDriverName          = "merge.lazytodo.name"
	mergeDriverExec          = "merge.lazytodo.driver"
	mergeDriverLabel         = "lazytodo task merge"
	settingsMergeDriverName  = "merge.lazytodo-settings.name"
	settingsMergeDriverExec  = "merge.lazytodo-settings.driver"
	settingsMergeDriverLabel = "lazytodo settings merge"
)

// mergeDriverExecutable resolves the binary git should invoke. Tests override it.
var mergeDriverExecutable = func() string {
	if path, err := os.Executable(); err == nil && path != "" {
		return path
	}
	return "lazytodo"
}

func MergeDriverCommand() string {
	return fmt.Sprintf("%q sync merge-driver %%O %%A %%B", mergeDriverExecutable())
}

func SettingsMergeDriverCommand() string {
	return fmt.Sprintf("%q sync merge-settings %%O %%A %%B", mergeDriverExecutable())
}

func RegisterMergeDriver(runner *Runner) error {
	if err := runner.ConfigSet(mergeDriverName, mergeDriverLabel); err != nil {
		return err
	}
	if err := runner.ConfigSet(mergeDriverExec, MergeDriverCommand()); err != nil {
		return err
	}
	if err := runner.ConfigSet(settingsMergeDriverName, settingsMergeDriverLabel); err != nil {
		return err
	}
	return runner.ConfigSet(settingsMergeDriverExec, SettingsMergeDriverCommand())
}

// MergeFiles merges base, ours, and theirs JSONL task stores and writes the
// merged output back into oursPath.
func MergeFiles(basePath, oursPath, theirsPath string) error {
	base, err := readMergeInput(basePath)
	if err != nil {
		return err
	}
	ours, err := readMergeInput(oursPath)
	if err != nil {
		return err
	}
	theirs, err := readMergeInput(theirsPath)
	if err != nil {
		return err
	}

	merged, err := MergeTaskData(base, ours, theirs)
	if err != nil {
		return err
	}
	encoded, err := repofs.EncodeTaskData(merged)
	if err != nil {
		return err
	}
	if err := os.WriteFile(oursPath, encoded, 0o644); err != nil {
		return fmt.Errorf("write merged tasks: %w", err)
	}
	return nil
}

// MergeSettingsFiles reconciles base, ours, and theirs settings.json files
// using three-way field LWW merge so concurrent preference toggles never wedge sync.
func MergeSettingsFiles(basePath, oursPath, theirsPath string) error {
	base, err := readSettingsInput(basePath)
	if err != nil {
		return err
	}
	ours, err := readSettingsInput(oursPath)
	if err != nil {
		return err
	}
	theirs, err := readSettingsInput(theirsPath)
	if err != nil {
		return err
	}
	merged := MergeSettings(base, ours, theirs)
	encoded, err := repofs.EncodeSettings(merged)
	if err != nil {
		return err
	}
	if err := os.WriteFile(oursPath, encoded, 0o644); err != nil {
		return fmt.Errorf("write merged settings: %w", err)
	}
	return nil
}

func readSettingsInput(path string) (repository.Settings, error) {
	if path == "" {
		return repository.Settings{}, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return repository.Settings{}, nil
		}
		return repository.Settings{}, fmt.Errorf("read %s: %w", path, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return repository.Settings{}, nil
	}
	return repofs.DecodeSettings(raw)
}

func MergeSettings(base, ours, theirs repository.Settings) repository.Settings {
	return repository.Settings{
		Vertical:  mergeBoolPtr(base.Vertical, ours.Vertical, theirs.Vertical, ours.UpdatedAt, theirs.UpdatedAt),
		UpdatedAt: max(ours.UpdatedAt, theirs.UpdatedAt),
	}
}

func mergeBoolPtr(base, ours, theirs *bool, oursStamp, theirsStamp int64) *bool {
	eq := func(a, b *bool) bool {
		if a == nil && b == nil {
			return true
		}
		if a == nil || b == nil {
			return false
		}
		return *a == *b
	}
	clone := func(v *bool) *bool {
		if v == nil {
			return nil
		}
		c := *v
		return &c
	}
	if eq(ours, theirs) {
		return clone(ours)
	}
	if eq(ours, base) {
		return clone(theirs)
	}
	if eq(theirs, base) {
		return clone(ours)
	}
	if theirsStamp != oursStamp {
		if theirsStamp > oursStamp {
			return clone(theirs)
		}
		return clone(ours)
	}
	// Deterministic commutative tie-break: non-nil > nil, true > false.
	if theirs != nil && (ours == nil || (*theirs && !*ours)) {
		return clone(theirs)
	}
	return clone(ours)
}

func readMergeInput(path string) (repository.TaskData, error) {
	if path == "" {
		return repofs.EmptyTaskData(), nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return repofs.EmptyTaskData(), nil
		}
		return repository.TaskData{}, fmt.Errorf("read %s: %w", path, err)
	}
	if len(raw) == 0 {
		return repofs.EmptyTaskData(), nil
	}
	return repofs.DecodeTaskData(raw)
}

// MergeTaskData reconciles two task stores against their common ancestor using
// field-level three-way merging (ADR 0009):
//   - Disjoint field edits on the same task both survive.
//   - Same-field conflicts resolve to the side with the later updated_at.
//   - Tags reconcile additions and removals relative to base.
//   - Dual appends to Notes relative to base are concatenated cleanly.
//   - Edits beat Purges; colliding short IDs are deterministically renumbered.
func MergeTaskData(base, ours, theirs repository.TaskData) (repository.TaskData, error) {
	baseByUID := indexByUID(base)
	oursByUID := indexByUID(ours)
	theirsByUID := indexByUID(theirs)

	var survivors []domain.Task
	for _, uid := range unionUIDs(ours, theirs) {
		ourTask, inOurs := oursByUID[uid]
		theirTask, inTheirs := theirsByUID[uid]
		baseTask, inBase := baseByUID[uid]

		switch {
		case inOurs && inTheirs:
			if domain.EqualTasks(ourTask, theirTask) {
				survivors = append(survivors, ourTask.Clone())
			} else if inBase {
				survivors = append(survivors, mergeTaskFields(baseTask, ourTask, theirTask))
			} else if taskWins(theirTask, ourTask) {
				survivors = append(survivors, theirTask.Clone())
			} else {
				survivors = append(survivors, ourTask.Clone())
			}
		case inOurs:
			if inBase && domain.EqualTasks(ourTask, baseTask) {
				continue
			}
			survivors = append(survivors, ourTask.Clone())
		default:
			if inBase && domain.EqualTasks(theirTask, baseTask) {
				continue
			}
			survivors = append(survivors, theirTask.Clone())
		}
	}

	merged := repofs.EmptyTaskData()
	merged.NextID = assignUniqueIDs(survivors, max(base.NextID, ours.NextID, theirs.NextID))
	for _, item := range survivors {
		merged.Tasks[item.Status] = append(merged.Tasks[item.Status], item)
	}
	return merged, nil
}

func mergeTaskFields(base, ours, theirs domain.Task) domain.Task {
	oursStamp, theirsStamp := stamp(ours), stamp(theirs)
	out := ours.Clone()

	out.Content = mergeOrdered(base.Content, ours.Content, theirs.Content, oursStamp, theirsStamp)
	out.Status = mergeOrdered(base.Status, ours.Status, theirs.Status, oursStamp, theirsStamp)
	out.Space = mergeOrdered(base.Space, ours.Space, theirs.Space, oursStamp, theirsStamp)
	out.IsStarred = mergeBool(base.IsStarred, ours.IsStarred, theirs.IsStarred, oursStamp, theirsStamp)
	out.DueAt = mergeOrdered(base.DueAt, ours.DueAt, theirs.DueAt, oursStamp, theirsStamp)
	out.StartedAt = mergeOrdered(base.StartedAt, ours.StartedAt, theirs.StartedAt, oursStamp, theirsStamp)
	out.CompletedAt = mergeOrdered(base.CompletedAt, ours.CompletedAt, theirs.CompletedAt, oursStamp, theirsStamp)
	out.ArchivedAt = mergeOrdered(base.ArchivedAt, ours.ArchivedAt, theirs.ArchivedAt, oursStamp, theirsStamp)
	out.Tags = mergeTags(base.Tags, ours.Tags, theirs.Tags)
	out.Notes = mergeNotes(base.Notes, ours.Notes, theirs.Notes, oursStamp, theirsStamp)

	if out.Status != domain.TaskStatusArchived {
		out.ArchivedAt = 0
	} else if out.ArchivedAt == 0 {
		out.ArchivedAt = max(ours.ArchivedAt, theirs.ArchivedAt, ours.UpdatedAt, theirs.UpdatedAt)
	}
	switch out.Status {
	case domain.TaskStatusDone:
		if out.CompletedAt == 0 {
			out.CompletedAt = max(ours.CompletedAt, theirs.CompletedAt, ours.UpdatedAt, theirs.UpdatedAt)
		}
	case domain.TaskStatusArchived:
		if out.CompletedAt == 0 {
			var archCompleted int64
			if ours.Status == domain.TaskStatusArchived {
				archCompleted = max(archCompleted, ours.CompletedAt)
			}
			if theirs.Status == domain.TaskStatusArchived {
				archCompleted = max(archCompleted, theirs.CompletedAt)
			}
			out.CompletedAt = archCompleted
		}
	default:
		out.CompletedAt = 0
	}
	out.CreatedAt = minNonZero(ours.CreatedAt, theirs.CreatedAt)
	out.UpdatedAt = max(ours.UpdatedAt, theirs.UpdatedAt)
	return out
}

type ordered interface {
	~string | ~int | ~int64
}

// mergeOrdered reconciles a scalar field deterministically and commutatively:
// single-side changes survive; same-field conflicts pick the newer timestamp,
// with a lexical/numeric tie-break so Merge(base, A, B) == Merge(base, B, A).
func mergeOrdered[T ordered](base, ours, theirs T, oursStamp, theirsStamp int64) T {
	if ours == theirs {
		return ours
	}
	if ours == base {
		return theirs
	}
	if theirs == base {
		return ours
	}
	if theirsStamp != oursStamp {
		if theirsStamp > oursStamp {
			return theirs
		}
		return ours
	}
	if theirs > ours {
		return theirs
	}
	return ours
}

func mergeBool(base, ours, theirs bool, oursStamp, theirsStamp int64) bool {
	if ours == theirs {
		return ours
	}
	if ours == base {
		return theirs
	}
	if theirs == base {
		return ours
	}
	if theirsStamp != oursStamp {
		if theirsStamp > oursStamp {
			return theirs
		}
		return ours
	}
	return ours || theirs
}

func mergeTags(base, ours, theirs []string) []string {
	if slices.Equal(ours, theirs) {
		return cloneTags(ours)
	}
	if slices.Equal(ours, base) {
		return cloneTags(theirs)
	}
	if slices.Equal(theirs, base) {
		return cloneTags(ours)
	}

	baseSet := toSet(base)
	oursSet := toSet(ours)
	theirsSet := toSet(theirs)

	result := make(map[string]struct{})
	for tag := range baseSet {
		_, inOurs := oursSet[tag]
		_, inTheirs := theirsSet[tag]
		if inOurs && inTheirs {
			result[tag] = struct{}{}
		}
	}
	for tag := range oursSet {
		if _, inBase := baseSet[tag]; !inBase {
			result[tag] = struct{}{}
		}
	}
	for tag := range theirsSet {
		if _, inBase := baseSet[tag]; !inBase {
			result[tag] = struct{}{}
		}
	}
	if len(result) == 0 {
		return nil
	}
	out := make([]string, 0, len(result))
	for tag := range result {
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

func mergeNotes(base, ours, theirs string, oursStamp, theirsStamp int64) string {
	if ours == theirs {
		return ours
	}
	if ours == base {
		return theirs
	}
	if theirs == base {
		return ours
	}
	// If both sides appended to base, preserve both appended segments in
	// chronological (or deterministic lexical) order.
	if strings.HasPrefix(ours, base) && strings.HasPrefix(theirs, base) {
		sufOurs := strings.TrimSpace(strings.TrimPrefix(ours, base))
		sufTheirs := strings.TrimSpace(strings.TrimPrefix(theirs, base))
		if sufOurs == sufTheirs {
			return joinNoteParts(base, sufOurs)
		}
		first, second := sufOurs, sufTheirs
		if theirsStamp < oursStamp || (theirsStamp == oursStamp && sufTheirs < sufOurs) {
			first, second = sufTheirs, sufOurs
		}
		return joinNoteParts(base, first, second)
	}
	if theirsStamp != oursStamp {
		if theirsStamp > oursStamp {
			return theirs
		}
		return ours
	}
	if theirs > ours {
		return theirs
	}
	return ours
}

func joinNoteParts(parts ...string) string {
	var nonEmpty []string
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			nonEmpty = append(nonEmpty, trimmed)
		}
	}
	return strings.Join(nonEmpty, "\n\n")
}

func toSet(items []string) map[string]struct{} {
	s := make(map[string]struct{}, len(items))
	for _, item := range items {
		s[item] = struct{}{}
	}
	return s
}

func cloneTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	out := append([]string(nil), tags...)
	sort.Strings(out)
	return out
}

func minNonZero(a, b int64) int64 {
	if a == 0 {
		return b
	}
	if b == 0 {
		return a
	}
	return min(a, b)
}

func assignUniqueIDs(tasks []domain.Task, nextID int64) int64 {
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].UID < tasks[j].UID })

	taken := make(map[string]bool, len(tasks))
	var conflicted []int
	var highest int64
	for i, item := range tasks {
		if taken[item.ID] {
			conflicted = append(conflicted, i)
			continue
		}
		taken[item.ID] = true
		if value, err := strconv.ParseInt(item.ID, 10, 64); err == nil && value > highest {
			highest = value
		}
	}

	nextID = max(nextID, highest+1)
	for _, index := range conflicted {
		for taken[strconv.FormatInt(nextID, 10)] {
			nextID++
		}
		id := strconv.FormatInt(nextID, 10)
		tasks[index].ID = id
		taken[id] = true
		nextID++
	}
	return nextID
}

func indexByUID(data repository.TaskData) map[string]domain.Task {
	out := make(map[string]domain.Task)
	for _, status := range domain.AllStatuses() {
		for _, item := range data.Tasks[status] {
			out[uidOf(item)] = item
		}
	}
	return out
}

func unionUIDs(ours, theirs repository.TaskData) []string {
	seen := make(map[string]bool)
	var uids []string
	for _, data := range []repository.TaskData{ours, theirs} {
		for _, status := range domain.AllStatuses() {
			for _, item := range data.Tasks[status] {
				uid := uidOf(item)
				if !seen[uid] {
					seen[uid] = true
					uids = append(uids, uid)
				}
			}
		}
	}
	return uids
}

func uidOf(item domain.Task) string {
	if item.UID != "" {
		return item.UID
	}
	return domain.DeriveUID(item)
}

// taskWins compares two tasks deterministically when no common ancestor exists.
func taskWins(candidate, current domain.Task) bool {
	if stamp(candidate) != stamp(current) {
		return stamp(candidate) > stamp(current)
	}
	if candidate.Content != current.Content {
		return candidate.Content > current.Content
	}
	if candidate.Notes != current.Notes {
		return candidate.Notes > current.Notes
	}
	if candidate.Space != current.Space {
		return candidate.Space > current.Space
	}
	if candidate.DueAt != current.DueAt {
		return candidate.DueAt > current.DueAt
	}
	if candidate.Status != current.Status {
		return candidate.Status > current.Status
	}
	if candidate.IsStarred != current.IsStarred {
		return candidate.IsStarred
	}
	if candidate.CompletedAt != current.CompletedAt {
		return candidate.CompletedAt > current.CompletedAt
	}
	if candidate.StartedAt != current.StartedAt {
		return candidate.StartedAt > current.StartedAt
	}
	if candidate.ArchivedAt != current.ArchivedAt {
		return candidate.ArchivedAt > current.ArchivedAt
	}
	if candidate.UpdatedAt != current.UpdatedAt {
		return candidate.UpdatedAt > current.UpdatedAt
	}
	if candidate.CreatedAt != current.CreatedAt {
		return candidate.CreatedAt > current.CreatedAt
	}
	candTags := strings.Join(candidate.Tags, ",")
	currTags := strings.Join(current.Tags, ",")
	if candTags != currTags {
		return candTags > currTags
	}
	return candidate.ID > current.ID
}

func stamp(item domain.Task) int64 {
	return max(item.CreatedAt, item.UpdatedAt, item.ArchivedAt, item.CompletedAt)
}
