package app

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.hung.rocks/lazytodo/internal/domain"
	"go.hung.rocks/lazytodo/internal/repository"
	repofs "go.hung.rocks/lazytodo/internal/repository/fs"
)

// Syncer mirrors task and settings persistence to a remote store.
type Syncer interface {
	NotifyChangedLocked(reason string)
	Pull() error
	Flush() error
	StatusLabel() string
	SetWorkMutex(mu *sync.Mutex)
}

type CreateInput struct {
	Content string
	Notes   string
	Status  domain.TaskStatus
	Space   string
	Tags    []string
	Starred bool
	DueAt   string
}

type Patch struct {
	Content *string
	Notes   *string
	// BaseNotes is the revision Notes was edited from. When set, paragraphs
	// added to the task since then are merged in instead of overwritten.
	BaseNotes       *string
	AppendNote      string
	AppendTimestamp bool
	Status          *domain.TaskStatus
	Space           *string
	ClearSpace      bool
	Tags            []string
	ReplaceTags     bool
	AddTags         []string
	RemoveTags      []string
	Starred         *bool
	DueAt           *string
	ClearDue        bool
}

type SpaceCount struct {
	Space string `json:"space"`
	Count int    `json:"count"`
}

type TagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// Engine coordinates task operations, persistence, bindings, settings, and git
// sync through a single work mutex. Every read/write reloads from disk under the
// lock so background sync merges or concurrent CLI invocations are never
// overwritten by a stale in-memory cache. workMu only covers this process;
// lockStore and rlockStore add the store's cross-process lock.
type Engine struct {
	workMu       sync.Mutex
	taskRepo     repository.TaskRepository
	configRepo   repository.ConfigRepository
	settingsRepo repository.SettingsRepository
	syncer       Syncer
	buildInfo    BuildInfo
	now          func() time.Time
}

func NewEngine(taskRepo repository.TaskRepository, configRepo repository.ConfigRepository, settingsRepo repository.SettingsRepository) *Engine {
	return &Engine{
		taskRepo:     taskRepo,
		configRepo:   configRepo,
		settingsRepo: settingsRepo,
		now:          time.Now,
	}
}

// SetSyncer attaches an optional syncer and binds it to the Engine's work mutex
// so local file saves and git commit/merge operations are strictly serialized.
func (e *Engine) SetSyncer(syncer Syncer) {
	e.workMu.Lock()
	defer e.workMu.Unlock()
	e.syncer = syncer
	if syncer != nil {
		syncer.SetWorkMutex(&e.workMu)
	}
}

func (e *Engine) Syncer() Syncer {
	e.workMu.Lock()
	defer e.workMu.Unlock()
	return e.syncer
}

// SetBuildInfo stores resolved version/build metadata for TUI surfaces.
func (e *Engine) SetBuildInfo(info BuildInfo) {
	e.workMu.Lock()
	defer e.workMu.Unlock()
	e.buildInfo = info
}

func (e *Engine) BuildInfo() BuildInfo {
	e.workMu.Lock()
	defer e.workMu.Unlock()
	return e.buildInfo
}

// lockStore serializes a load-modify-save cycle with every goroutine and every
// other lazytodo process using the same store.
func (e *Engine) lockStore() (unlock func(), err error) { return e.lockWith(repofs.LockStore) }

// rlockStore is lockStore for reads: it only waits for writers in other processes.
func (e *Engine) rlockStore() (unlock func(), err error) { return e.lockWith(repofs.RLockStore) }

func (e *Engine) lockWith(lock func(tasksPath string) (func(), error)) (func(), error) {
	e.workMu.Lock()
	pather, ok := e.taskRepo.(interface{ Path() string })
	if !ok {
		return e.workMu.Unlock, nil
	}
	release, err := lock(pather.Path())
	if err != nil {
		e.workMu.Unlock()
		return nil, err
	}
	return func() {
		release()
		e.workMu.Unlock()
	}, nil
}

// ConfigRepo exposes the config repository for Settings/Bindings views.
func (e *Engine) ConfigRepo() repository.ConfigRepository {
	return e.configRepo
}

// TasksFilePath returns the filesystem path of the active tasks.jsonl store, if backed by a file.
func (e *Engine) TasksFilePath() string {
	e.workMu.Lock()
	repo := e.taskRepo
	e.workMu.Unlock()
	if pather, ok := repo.(interface{ Path() string }); ok {
		return pather.Path()
	}
	return ""
}

// ResolveHereSpace returns the space bound to cwd (or empty string if unbound).
func (e *Engine) ResolveHereSpace(cwd string) string {
	if e.configRepo == nil {
		return ""
	}
	space, err := NewBindingService(e.configRepo).ResolveHere(cwd)
	if err != nil {
		return ""
	}
	return space
}

func (e *Engine) Load() (map[domain.TaskStatus][]domain.Task, error) {
	unlock, err := e.rlockStore()
	if err != nil {
		return nil, err
	}
	defer unlock()
	data, err := e.taskRepo.Load()
	if err != nil {
		return nil, err
	}
	return copyTaskMap(data.Tasks), nil
}

func (e *Engine) GetLayoutVertical() (bool, error) {
	unlock, err := e.rlockStore()
	if err != nil {
		return false, err
	}
	defer unlock()
	settings, err := e.settingsRepo.Load()
	if err != nil {
		return false, err
	}
	if settings.Vertical != nil {
		return *settings.Vertical, nil
	}
	return false, nil
}

func (e *Engine) SetLayoutVertical(vertical bool) error {
	unlock, err := e.lockStore()
	if err != nil {
		return err
	}
	defer unlock()
	settings, err := e.settingsRepo.Load()
	if err != nil {
		return err
	}
	settings.Vertical = &vertical
	settings.UpdatedAt = e.now().Unix()
	if err := e.settingsRepo.Save(settings); err != nil {
		return err
	}
	if e.syncer != nil {
		e.syncer.NotifyChangedLocked("update layout setting")
	}
	return nil
}

func (e *Engine) Add(content string) (domain.Task, error) {
	return e.Create(CreateInput{Content: content, Status: domain.TaskStatusTodo})
}

func (e *Engine) Create(in CreateInput) (domain.Task, error) {
	content := strings.TrimSpace(in.Content)
	if content == "" {
		return domain.Task{}, domain.NewError(domain.ErrCodeInvalidInput, "content is empty", "")
	}
	if !in.Status.Valid() {
		return domain.Task{}, domain.NewError(domain.ErrCodeInvalidInput, "invalid task status", "")
	}
	space, err := domain.NormalizeSpace(in.Space)
	if err != nil {
		return domain.Task{}, err
	}
	tags, err := domain.ParseTags(in.Tags)
	if err != nil {
		return domain.Task{}, err
	}
	nowTime := e.now()
	dueAt, err := domain.ParseDueAt(in.DueAt, nowTime)
	if err != nil {
		return domain.Task{}, err
	}

	unlock, err := e.lockStore()
	if err != nil {
		return domain.Task{}, err
	}
	defer unlock()

	data, err := e.taskRepo.Load()
	if err != nil {
		return domain.Task{}, err
	}
	now := nowTime.Unix()
	uid := domain.NewUID()
	t := domain.Task{
		ID:        strconv.FormatInt(data.NextID, 10),
		UID:       uid,
		Content:   content,
		Notes:     strings.TrimSpace(in.Notes),
		Status:    in.Status,
		Space:     space,
		Tags:      tags,
		IsStarred: in.Starred,
		DueAt:     dueAt,
		CreatedAt: now,
	}
	if t.UID == "" {
		t.UID = domain.DeriveUID(t)
	}
	if in.Status == domain.TaskStatusDoing {
		t.StartedAt = now
	}
	if in.Status == domain.TaskStatusDone {
		t.CompletedAt = now
	}
	if in.Status == domain.TaskStatusArchived {
		t.ArchivedAt = now
	}

	data.NextID++
	data.Tasks[in.Status] = append([]domain.Task{t}, data.Tasks[in.Status]...)
	if err := e.persistLocked(data, "create task "+t.ID); err != nil {
		return domain.Task{}, err
	}
	return t.Clone(), nil
}

func (e *Engine) Get(ref string) (domain.Task, error) {
	unlock, err := e.rlockStore()
	if err != nil {
		return domain.Task{}, err
	}
	defer unlock()
	data, err := e.taskRepo.Load()
	if err != nil {
		return domain.Task{}, err
	}
	status, idx, err := findTask(data.Tasks, ref)
	if err != nil {
		return domain.Task{}, err
	}
	return data.Tasks[status][idx].Clone(), nil
}

func (e *Engine) List(filter domain.TaskFilter) ([]domain.Task, error) {
	if filter.Status != nil && !filter.Status.Valid() {
		return nil, domain.NewError(domain.ErrCodeInvalidInput, "invalid task status", "")
	}
	if filter.Space != "" {
		normalized, err := domain.NormalizeSpaceFilter(filter.Space)
		if err != nil {
			return nil, err
		}
		filter.Space = normalized
	}
	if len(filter.Tags) > 0 {
		normalized, err := domain.ParseTags(filter.Tags)
		if err != nil {
			return nil, err
		}
		filter.Tags = normalized
	}
	if filter.Now.IsZero() {
		filter.Now = e.now()
	}
	if filter.DueBefore != "" {
		normalizedDue, err := domain.ParseDueAt(filter.DueBefore, filter.Now)
		if err != nil {
			return nil, err
		}
		filter.DueBefore = normalizedDue
	}

	unlock, err := e.rlockStore()
	if err != nil {
		return nil, err
	}
	defer unlock()
	data, err := e.taskRepo.Load()
	if err != nil {
		return nil, err
	}

	statuses := domain.ActiveStatuses()
	if filter.Status != nil {
		statuses = []domain.TaskStatus{*filter.Status}
	} else if filter.IncludeArchived {
		statuses = domain.AllStatuses()
	}

	var result []domain.Task
	for _, st := range statuses {
		list := data.Tasks[st]
		for _, idx := range domain.SortedOrder(list) {
			if filter.Matches(list[idx]) {
				result = append(result, list[idx].Clone())
			}
		}
	}
	return result, nil
}

func (e *Engine) Update(ref string, patch Patch) (domain.Task, error) {
	if patch.Space != nil && patch.ClearSpace {
		return domain.Task{}, domain.NewError(domain.ErrCodeInvalidInput, "--space and --clear-space cannot be used together", "")
	}
	if patch.DueAt != nil && patch.ClearDue {
		return domain.Task{}, domain.NewError(domain.ErrCodeInvalidInput, "--due and --clear-due cannot be used together", "")
	}
	if patch.Notes != nil && strings.TrimSpace(patch.AppendNote) != "" {
		return domain.Task{}, domain.NewError(domain.ErrCodeInvalidInput, "--notes and --append-note cannot be used together", "")
	}
	if patch.ReplaceTags && (len(patch.AddTags) > 0 || len(patch.RemoveTags) > 0) {
		return domain.Task{}, domain.NewError(domain.ErrCodeInvalidInput, "--tag cannot be combined with --add-tag or --remove-tag", "")
	}
	hasChange := patch.Content != nil ||
		patch.Notes != nil ||
		strings.TrimSpace(patch.AppendNote) != "" ||
		patch.Status != nil ||
		patch.Space != nil ||
		patch.ClearSpace ||
		patch.ReplaceTags ||
		len(patch.AddTags) > 0 ||
		len(patch.RemoveTags) > 0 ||
		patch.Starred != nil ||
		patch.DueAt != nil ||
		patch.ClearDue
	if !hasChange {
		return domain.Task{}, domain.NewError(domain.ErrCodeInvalidInput, "no changes specified", "")
	}

	nowTime := e.now()
	var normalizedSpace string
	if patch.Space != nil {
		var err error
		normalizedSpace, err = domain.NormalizeSpace(*patch.Space)
		if err != nil {
			return domain.Task{}, err
		}
	}
	var normalizedDue string
	var err error
	if patch.DueAt != nil {
		normalizedDue, err = domain.ParseDueAt(*patch.DueAt, nowTime)
		if err != nil {
			return domain.Task{}, err
		}
	}
	var replaceTags, addTags, removeTags []string
	if patch.ReplaceTags {
		replaceTags, err = domain.ParseTags(patch.Tags)
		if err != nil {
			return domain.Task{}, err
		}
	}
	if len(patch.AddTags) > 0 {
		addTags, err = domain.ParseTags(patch.AddTags)
		if err != nil {
			return domain.Task{}, err
		}
	}
	if len(patch.RemoveTags) > 0 {
		removeTags, err = domain.ParseTags(patch.RemoveTags)
		if err != nil {
			return domain.Task{}, err
		}
	}
	if patch.Status != nil && !patch.Status.Valid() {
		return domain.Task{}, domain.NewError(domain.ErrCodeInvalidInput, "invalid task status", "")
	}

	unlock, err := e.lockStore()
	if err != nil {
		return domain.Task{}, err
	}
	defer unlock()

	data, err := e.taskRepo.Load()
	if err != nil {
		return domain.Task{}, err
	}
	status, idx, err := findTask(data.Tasks, ref)
	if err != nil {
		return domain.Task{}, err
	}

	now := nowTime.Unix()
	t := data.Tasks[status][idx].Clone()

	if patch.Content != nil {
		content := strings.TrimSpace(*patch.Content)
		if content == "" {
			return domain.Task{}, domain.NewError(domain.ErrCodeInvalidInput, "content is empty", "")
		}
		t.Content = content
	}
	if patch.Notes != nil {
		notes := strings.TrimSpace(*patch.Notes)
		if patch.BaseNotes != nil {
			// The edit being saved is the newer side.
			notes = domain.MergeNotes(*patch.BaseNotes, t.Notes, notes, 0, 1)
		}
		t.Notes = notes
	}
	if note := strings.TrimSpace(patch.AppendNote); note != "" {
		if patch.AppendTimestamp {
			note = fmt.Sprintf("[%s] %s", nowTime.Local().Format("2006-01-02 15:04"), note)
		}
		if strings.TrimSpace(t.Notes) == "" {
			t.Notes = note
		} else {
			t.Notes = strings.TrimSpace(t.Notes) + "\n\n" + note
		}
	}
	if patch.ClearSpace {
		t.Space = ""
	} else if patch.Space != nil {
		t.Space = normalizedSpace
	}
	if patch.ReplaceTags {
		t.Tags = replaceTags
	} else {
		if len(addTags) > 0 {
			combined := append(append([]string(nil), t.Tags...), addTags...)
			t.Tags, _ = domain.ParseTags(combined)
		}
		if len(removeTags) > 0 && len(t.Tags) > 0 {
			filtered := make([]string, 0, len(t.Tags))
			for _, existing := range t.Tags {
				if !slices.Contains(removeTags, existing) {
					filtered = append(filtered, existing)
				}
			}
			if len(filtered) == 0 {
				t.Tags = nil
			} else {
				t.Tags = filtered
			}
		}
	}
	if patch.Starred != nil {
		t.IsStarred = *patch.Starred
	}
	if patch.ClearDue {
		t.DueAt = ""
	} else if patch.DueAt != nil {
		t.DueAt = normalizedDue
	}
	t.UpdatedAt = now

	if patch.Status != nil && *patch.Status != status {
		data.Tasks[status] = append(data.Tasks[status][:idx], data.Tasks[status][idx+1:]...)
		t.Status = *patch.Status
		if t.Status == domain.TaskStatusDoing && t.StartedAt == 0 {
			t.StartedAt = now
		}
		if t.Status == domain.TaskStatusDone {
			if t.CompletedAt == 0 {
				t.CompletedAt = now
			}
		} else if t.Status != domain.TaskStatusArchived {
			t.CompletedAt = 0
		}
		if t.Status == domain.TaskStatusArchived {
			t.ArchivedAt = now
		} else {
			t.ArchivedAt = 0
		}
		data.Tasks[t.Status] = append([]domain.Task{t}, data.Tasks[t.Status]...)
	} else {
		data.Tasks[status][idx] = t
	}

	if err := e.persistLocked(data, "update task "+t.ID); err != nil {
		return domain.Task{}, err
	}
	return t.Clone(), nil
}

func (e *Engine) UpdateContent(ref, content string) error {
	_, err := e.Update(ref, Patch{Content: &content})
	return err
}

func (e *Engine) ToggleStar(ref string) error {
	t, err := e.Get(ref)
	if err != nil {
		return err
	}
	starred := !t.IsStarred
	_, err = e.Update(t.UID, Patch{Starred: &starred})
	return err
}

func (e *Engine) Move(ref string, to domain.TaskStatus) error {
	t, err := e.Get(ref)
	if err != nil {
		return err
	}
	if t.Status == to {
		return nil
	}
	_, err = e.Update(t.UID, Patch{Status: &to})
	return err
}

func (e *Engine) Archive(ref string) (domain.Task, error) {
	current, err := e.Get(ref)
	if err != nil {
		return domain.Task{}, err
	}
	if current.Status == domain.TaskStatusArchived {
		return domain.Task{}, domain.NewError(
			domain.ErrCodeAlreadyArchived,
			"task is already archived (use purge to delete it permanently)",
			"",
		)
	}
	archived := domain.TaskStatusArchived
	return e.Update(current.UID, Patch{Status: &archived})
}

func (e *Engine) Restore(ref string, to domain.TaskStatus) (domain.Task, error) {
	if to == domain.TaskStatusArchived {
		return domain.Task{}, domain.NewError(domain.ErrCodeInvalidInput, "cannot restore a task to archived", "")
	}
	if !to.Valid() {
		return domain.Task{}, domain.NewError(domain.ErrCodeInvalidInput, "invalid task status", "")
	}
	current, err := e.Get(ref)
	if err != nil {
		return domain.Task{}, err
	}
	if current.Status != domain.TaskStatusArchived {
		return domain.Task{}, domain.NewError(domain.ErrCodeNotArchived, "task is not archived", "")
	}
	return e.Update(current.UID, Patch{Status: &to})
}

func (e *Engine) Purge(ref string) (domain.Task, error) {
	unlock, err := e.lockStore()
	if err != nil {
		return domain.Task{}, err
	}
	defer unlock()
	data, err := e.taskRepo.Load()
	if err != nil {
		return domain.Task{}, err
	}
	status, idx, err := findTask(data.Tasks, ref)
	if err != nil {
		return domain.Task{}, err
	}
	removed := data.Tasks[status][idx].Clone()
	data.Tasks[status] = append(data.Tasks[status][:idx], data.Tasks[status][idx+1:]...)
	if err := e.persistLocked(data, "purge task "+removed.ID); err != nil {
		return domain.Task{}, err
	}
	return removed, nil
}

func (e *Engine) PurgeArchived() (int, error) {
	unlock, err := e.lockStore()
	if err != nil {
		return 0, err
	}
	defer unlock()
	data, err := e.taskRepo.Load()
	if err != nil {
		return 0, err
	}
	count := len(data.Tasks[domain.TaskStatusArchived])
	if count == 0 {
		return 0, nil
	}
	data.Tasks[domain.TaskStatusArchived] = []domain.Task{}
	if err := e.persistLocked(data, fmt.Sprintf("purge %d archived task(s)", count)); err != nil {
		return 0, err
	}
	return count, nil
}

// Spaces returns non-archived task counts (backlog, todo, doing, done) grouped
// by exact Space.
func (e *Engine) Spaces() ([]SpaceCount, error) {
	items, err := e.listNonArchived("")
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int)
	for _, item := range items {
		counts[item.Space]++
	}
	out := make([]SpaceCount, 0, len(counts))
	for space, count := range counts {
		out = append(out, SpaceCount{Space: space, Count: count})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Space < out[j].Space })
	return out, nil
}

// Tags returns non-archived task counts grouped by Tag, optionally narrowed by Space.
func (e *Engine) Tags(spaceFilter string) ([]TagCount, error) {
	items, err := e.listNonArchived(spaceFilter)
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int)
	for _, item := range items {
		for _, tag := range item.Tags {
			counts[tag]++
		}
	}
	out := make([]TagCount, 0, len(counts))
	for tag, count := range counts {
		out = append(out, TagCount{Tag: tag, Count: count})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tag < out[j].Tag })
	return out, nil
}

func (e *Engine) listNonArchived(spaceFilter string) ([]domain.Task, error) {
	if spaceFilter != "" {
		normalized, err := domain.NormalizeSpaceFilter(spaceFilter)
		if err != nil {
			return nil, err
		}
		spaceFilter = normalized
	}
	unlock, err := e.rlockStore()
	if err != nil {
		return nil, err
	}
	defer unlock()
	data, err := e.taskRepo.Load()
	if err != nil {
		return nil, err
	}
	var out []domain.Task
	for _, st := range domain.NonArchivedStatuses() {
		for _, item := range data.Tasks[st] {
			if domain.MatchSpace(item.Space, spaceFilter) {
				out = append(out, item.Clone())
			}
		}
	}
	return out, nil
}

func (e *Engine) persistLocked(data repository.TaskData, reason string) error {
	if err := e.taskRepo.Save(data); err != nil {
		return err
	}
	if e.syncer != nil {
		e.syncer.NotifyChangedLocked(reason)
	}
	return nil
}

// findTask resolves a task by exact short ID, exact UID, or unique UID prefix
// (>= 8 characters).
func findTask(tasks map[domain.TaskStatus][]domain.Task, ref string) (domain.TaskStatus, int, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return domain.TaskStatusTodo, -1, domain.NewError(domain.ErrCodeNotFound, "task not found", "")
	}
	// 1. Exact short ID match.
	for _, status := range domain.AllStatuses() {
		for i := range tasks[status] {
			if tasks[status][i].ID == ref {
				return status, i, nil
			}
		}
	}
	// 2. Exact UID match.
	for _, status := range domain.AllStatuses() {
		for i := range tasks[status] {
			if tasks[status][i].UID == ref {
				return status, i, nil
			}
		}
	}
	// 3. Unique UID prefix (>= 8 chars).
	if len(ref) >= 8 {
		var foundStatus domain.TaskStatus
		foundIdx := -1
		matches := 0
		for _, status := range domain.AllStatuses() {
			for i := range tasks[status] {
				if strings.HasPrefix(tasks[status][i].UID, ref) {
					foundStatus = status
					foundIdx = i
					matches++
				}
			}
		}
		if matches == 1 {
			return foundStatus, foundIdx, nil
		}
		if matches > 1 {
			return domain.TaskStatusTodo, -1, domain.NewError(
				domain.ErrCodeInvalidInput,
				fmt.Sprintf("ambiguous task uid prefix %q", ref),
				"Pass the full 16-character uid.",
			)
		}
	}
	return domain.TaskStatusTodo, -1, domain.NewError(domain.ErrCodeNotFound, fmt.Sprintf("task %q not found", ref), "")
}

func copyTaskMap(tasks map[domain.TaskStatus][]domain.Task) map[domain.TaskStatus][]domain.Task {
	out := make(map[domain.TaskStatus][]domain.Task, len(domain.AllStatuses()))
	for _, status := range domain.AllStatuses() {
		src := tasks[status]
		dst := make([]domain.Task, len(src))
		for i, item := range src {
			dst[i] = item.Clone()
		}
		out[status] = dst
	}
	return out
}
