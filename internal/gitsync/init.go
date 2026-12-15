package gitsync

import (
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/hungtrd/lazytodo/internal/domain"
	repofs "github.com/hungtrd/lazytodo/internal/repository/fs"
)

// PrepareRepo safely prepares a dedicated sync directory for url/branch/remote:
//   - If dir is already its own git repository root, updates the remote URL.
//   - Refuses to reuse a subdirectory inside an unrelated parent git repo.
//   - Queries remote branches before deciding between clone and init so a
//     network/auth failure never silently creates unrelated history.
//   - Clones the requested branch when present, or checks it out from default.
func PrepareRepo(runner *Runner, url, branch, remote string) error {
	if branch == "" {
		branch = DefaultBranch
	}
	if remote == "" {
		remote = DefaultRemote
	}
	if runner.IsRepoRoot() {
		return runner.SetRemote(remote, url)
	}
	if runner.IsInsideOtherRepo() {
		return domain.NewError(
			domain.ErrCodeSync,
			fmt.Sprintf("sync directory %q is inside another git repository", runner.Dir()),
			"Choose a dedicated directory outside other repositories (default: ~/.lazytodo/sync).",
		)
	}

	empty, err := runner.IsEmptyDir()
	if err != nil {
		return err
	}

	branches, err := runner.ListRemoteBranches(url)
	if err != nil {
		return domain.WrapError(domain.ErrCodeSync, "cannot reach remote repository", "Check the git URL and credentials.", err)
	}

	if len(branches) == 0 {
		if err := runner.Init(branch); err != nil {
			return err
		}
		return runner.SetRemote(remote, url)
	}

	if !empty {
		return domain.NewError(
			domain.ErrCodeSync,
			fmt.Sprintf("sync directory %q is not empty and not a git repository", runner.Dir()),
			"Choose an empty directory so lazytodo can clone the remote cleanly.",
		)
	}

	if slices.Contains(branches, branch) {
		if err := runner.Clone(url, branch); err != nil {
			return err
		}
	} else {
		if err := runner.Clone(url, ""); err != nil {
			return err
		}
		if err := runner.CheckoutNewBranch(branch); err != nil {
			return err
		}
	}
	if remote != DefaultRemote {
		return runner.SetRemote(remote, url)
	}
	return nil
}

// MergeExistingTasksFile merges a pre-existing local tasks.jsonl into the sync
// repo's tasks.jsonl so enabling sync on a second machine that already has local
// tasks never fails with "already exists" or drops tasks.
func MergeExistingTasksFile(localTasksPath, repoTasksPath string) (merged bool, err error) {
	if filepath.Clean(localTasksPath) == filepath.Clean(repoTasksPath) {
		return false, nil
	}
	localRaw, err := os.ReadFile(localTasksPath)
	if err != nil {
		if errors.Is(err, iofs.ErrNotExist) {
			return false, repofs.EnsureTasksDir(repoTasksPath)
		}
		return false, err
	}
	localData, err := repofs.DecodeTaskData(localRaw)
	if err != nil {
		return false, err
	}

	repoRaw, err := os.ReadFile(repoTasksPath)
	if err != nil {
		if errors.Is(err, iofs.ErrNotExist) {
			if err := repofs.NewTaskStoreAt(repoTasksPath).Save(localData); err != nil {
				return false, err
			}
			return true, nil
		}
		return false, err
	}
	repoData, err := repofs.DecodeTaskData(repoRaw)
	if err != nil {
		return false, err
	}

	combined, err := MergeTaskData(repofs.EmptyTaskData(), localData, repoData)
	if err != nil {
		return false, err
	}
	if err := repofs.NewTaskStoreAt(repoTasksPath).Save(combined); err != nil {
		return false, err
	}
	return true, nil
}
