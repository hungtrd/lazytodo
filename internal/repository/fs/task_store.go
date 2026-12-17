package fs

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"sort"
	"strconv"

	"github.com/hungtrd/lazytodo/internal/domain"
	"github.com/hungtrd/lazytodo/internal/repository"
)

// maxLineBytes bounds a single JSONL record against a corrupt file.
const maxLineBytes = 1 << 20

// TaskStore persists tasks as clean-slate JSONL v5: a header line carrying the
// schema version and next_id counter, followed by one task per line sorted by id.
type TaskStore struct {
	path string
}

type fileHeader struct {
	Version int   `json:"version"`
	NextID  int64 `json:"next_id"`
}

func NewTaskStoreAt(path string) *TaskStore {
	return &TaskStore{path: path}
}

func (s *TaskStore) Path() string { return s.path }

func emptyTaskMap() map[domain.TaskStatus][]domain.Task {
	tasks := make(map[domain.TaskStatus][]domain.Task, len(domain.AllStatuses()))
	for _, status := range domain.AllStatuses() {
		tasks[status] = []domain.Task{}
	}
	return tasks
}

func EmptyTaskData() repository.TaskData {
	return repository.TaskData{
		Version: repository.CurrentTaskDataVersion,
		NextID:  1,
		Tasks:   emptyTaskMap(),
	}
}

func (s *TaskStore) Load() (repository.TaskData, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, iofs.ErrNotExist) {
			return EmptyTaskData(), nil
		}
		return repository.TaskData{}, domain.WrapError(domain.ErrCodeStorage, "read tasks file", "", err)
	}
	return decodeJSONL(data)
}

func (s *TaskStore) Save(data repository.TaskData) error {
	normalizeTaskData(&data)
	encoded, err := encodeJSONL(data)
	if err != nil {
		return err
	}
	if err := atomicWriteFile(s.path, encoded, 0o644); err != nil {
		return domain.WrapError(domain.ErrCodeStorage, "write tasks file", "", err)
	}
	return nil
}

// EncodeTaskData and DecodeTaskData expose the JSONL v5 codec for git sync's
// custom merge driver.
func EncodeTaskData(data repository.TaskData) ([]byte, error) {
	normalizeTaskData(&data)
	return encodeJSONL(data)
}

func DecodeTaskData(raw []byte) (repository.TaskData, error) { return decodeJSONL(raw) }

func encodeJSONL(data repository.TaskData) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)

	if err := enc.Encode(fileHeader{Version: data.Version, NextID: data.NextID}); err != nil {
		return nil, fmt.Errorf("encode tasks header: %w", err)
	}
	for _, item := range sortedTasks(data.Tasks) {
		if err := enc.Encode(item); err != nil {
			return nil, fmt.Errorf("encode task %s: %w", item.ID, err)
		}
	}
	return buf.Bytes(), nil
}

func decodeJSONL(raw []byte) (repository.TaskData, error) {
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 0, 64*1024), maxLineBytes)

	data := EmptyTaskData()
	headerSeen := false
	for line := 1; scanner.Scan(); line++ {
		text := bytes.TrimSpace(scanner.Bytes())
		if len(text) == 0 {
			continue
		}
		if !headerSeen {
			headerSeen = true
			var rawHeader map[string]json.RawMessage
			if err := json.Unmarshal(text, &rawHeader); err == nil {
				if _, hasVersion := rawHeader["version"]; hasVersion {
					var header fileHeader
					if err := json.Unmarshal(text, &header); err != nil {
						return repository.TaskData{}, domain.WrapError(domain.ErrCodeStorage, "decode tasks header", "", err)
					}
					if header.Version != repository.CurrentTaskDataVersion {
						return repository.TaskData{}, domain.NewError(
							domain.ErrCodeUnsupportedSchema,
							fmt.Sprintf("unsupported tasks schema version %d (expected %d)", header.Version, repository.CurrentTaskDataVersion),
							"lazytodo v2 uses a clean-slate v5 schema and does not migrate older task files.",
						)
					}
					data.Version = header.Version
					data.NextID = header.NextID
					continue
				}
			}
		}
		var item domain.Task
		if err := json.Unmarshal(text, &item); err != nil {
			return repository.TaskData{}, domain.WrapError(
				domain.ErrCodeStorage,
				fmt.Sprintf("decode task on line %d", line),
				"",
				err,
			)
		}
		data.Tasks[item.Status] = append(data.Tasks[item.Status], item)
	}
	if err := scanner.Err(); err != nil {
		return repository.TaskData{}, domain.WrapError(domain.ErrCodeStorage, "read tasks file", "", err)
	}

	normalizeTaskData(&data)
	return data, nil
}

func sortedTasks(tasks map[domain.TaskStatus][]domain.Task) []domain.Task {
	var out []domain.Task
	for _, status := range domain.AllStatuses() {
		out = append(out, tasks[status]...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		left, leftOK := numericID(out[i].ID)
		right, rightOK := numericID(out[j].ID)
		if leftOK && rightOK {
			return left < right
		}
		if leftOK != rightOK {
			return leftOK
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func numericID(id string) (int64, bool) {
	value, err := strconv.ParseInt(id, 10, 64)
	return value, err == nil
}

func normalizeTaskData(data *repository.TaskData) {
	data.Version = repository.CurrentTaskDataVersion
	if data.Tasks == nil {
		data.Tasks = emptyTaskMap()
	}
	var maxID int64
	for _, status := range domain.AllStatuses() {
		if data.Tasks[status] == nil {
			data.Tasks[status] = []domain.Task{}
		}
		for i := range data.Tasks[status] {
			item := &data.Tasks[status][i]
			item.Status = status
			if item.UID == "" {
				item.UID = domain.DeriveUID(*item)
			}
			if len(item.Tags) > 0 {
				if normalized, err := domain.ParseTags(item.Tags); err == nil {
					item.Tags = normalized
				}
			}
			if id, ok := numericID(item.ID); ok && id > maxID {
				maxID = id
			}
		}
	}
	if data.NextID <= maxID {
		data.NextID = maxID + 1
	}
	if data.NextID < 1 {
		data.NextID = 1
	}
}

var _ repository.TaskRepository = (*TaskStore)(nil)
