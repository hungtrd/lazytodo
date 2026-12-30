package app

import (
	"fmt"

	"go.hung.rocks/lazytodo/internal/domain"
	"go.hung.rocks/lazytodo/internal/repository"
	repofs "go.hung.rocks/lazytodo/internal/repository/fs"
)

type ConfigService struct {
	repo repository.ConfigRepository
}

func NewConfigService(repo repository.ConfigRepository) *ConfigService {
	return &ConfigService{repo: repo}
}

func (s *ConfigService) Get() (repository.Config, error) {
	return s.repo.Load()
}

func (s *ConfigService) SetStorageRoot(value string, force bool) (repository.Config, error) {
	root, err := repofs.ResolveStorageRoot(value)
	if err != nil {
		return repository.Config{}, err
	}
	return s.updateStorageRoot(root, force)
}

func (s *ConfigService) ResetStorageRoot(force bool) (repository.Config, error) {
	return s.updateStorageRoot("", force)
}

func (s *ConfigService) updateStorageRoot(root string, force bool) (repository.Config, error) {
	cfg, err := s.repo.Load()
	if err != nil {
		return repository.Config{}, err
	}
	if cfg.Git != nil && cfg.Git.Enabled {
		return repository.Config{}, domain.NewError(
			domain.ErrCodeInvalidInput,
			"cannot change storage-root while git sync is enabled",
			"Run `lazytodo sync disable` first, then change storage-root.",
		)
	}

	oldTasksPath, err := repofs.TasksFilePath(cfg)
	if err != nil {
		return repository.Config{}, err
	}
	next := cfg
	next.StorageRoot = root
	newTasksPath, err := repofs.TasksFilePath(next)
	if err != nil {
		return repository.Config{}, err
	}

	// Another process must not write between the copy and the removal below.
	unlock, err := repofs.LockStore(oldTasksPath)
	if err != nil {
		return repository.Config{}, err
	}
	defer unlock()

	copiedTasks, err := repofs.CopyFile(oldTasksPath, newTasksPath, force)
	if err != nil {
		return repository.Config{}, err
	}
	oldSettingsPath := repofs.SettingsFilePath(oldTasksPath)
	newSettingsPath := repofs.SettingsFilePath(newTasksPath)
	copiedSettings, err := repofs.CopyFile(oldSettingsPath, newSettingsPath, force)
	if err != nil {
		return repository.Config{}, err
	}

	if err := s.repo.Save(next); err != nil {
		return repository.Config{}, fmt.Errorf("save storage config: %w", err)
	}
	if copiedTasks {
		if err := repofs.RemoveFile(oldTasksPath); err != nil {
			return next, err
		}
	}
	if copiedSettings {
		if err := repofs.RemoveFile(oldSettingsPath); err != nil {
			return next, err
		}
	}
	return next, nil
}
