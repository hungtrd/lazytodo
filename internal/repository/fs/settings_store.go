package fs

import (
	"encoding/json"
	"errors"
	"fmt"
	iofs "io/fs"
	"os"

	"github.com/hungtrd/lazytodo/internal/repository"
)

// SettingsStore keeps synced preferences beside the tasks file so they travel
// with the sync repository.
type SettingsStore struct {
	path string
}

func NewSettingsStoreFor(tasksPath string) *SettingsStore {
	return &SettingsStore{path: SettingsFilePath(tasksPath)}
}

func NewSettingsStoreAt(path string) *SettingsStore { return &SettingsStore{path: path} }

func (s *SettingsStore) Path() string { return s.path }

func (s *SettingsStore) Load() (repository.Settings, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, iofs.ErrNotExist) {
			return repository.Settings{}, nil
		}
		return repository.Settings{}, fmt.Errorf("read settings: %w", err)
	}
	return DecodeSettings(data)
}

func (s *SettingsStore) Save(settings repository.Settings) error {
	b, err := EncodeSettings(settings)
	if err != nil {
		return err
	}
	if err := atomicWriteFile(s.path, b, 0o644); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}
	return nil
}

func EncodeSettings(settings repository.Settings) ([]byte, error) {
	b, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode settings: %w", err)
	}
	return append(b, '\n'), nil
}

func DecodeSettings(raw []byte) (repository.Settings, error) {
	var settings repository.Settings
	if err := json.Unmarshal(raw, &settings); err != nil {
		return repository.Settings{}, fmt.Errorf("decode settings: %w", err)
	}
	return settings, nil
}

var _ repository.SettingsRepository = (*SettingsStore)(nil)
