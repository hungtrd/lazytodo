package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/hungtrd/lazytodo/internal/app"
	"github.com/hungtrd/lazytodo/internal/domain"
	"github.com/hungtrd/lazytodo/internal/gitsync"
	"github.com/hungtrd/lazytodo/internal/repository"
	repofs "github.com/hungtrd/lazytodo/internal/repository/fs"
	"github.com/spf13/cobra"
)

func (a *cliApp) newSyncCommand() *cobra.Command {
	command := &cobra.Command{
		Use:   "sync",
		Short: "Sync tasks with a git repository",
		Long: "Store tasks in a git repository so they follow you across machines.\n\n" +
			"Every change is committed immediately and pushed shortly after. HTTPS remotes\n" +
			"authenticate with a personal access token read from $" + gitsync.DefaultTokenEnv + ";\n" +
			"the token is never written to disk or passed on the command line.",
	}
	command.AddCommand(
		a.newSyncInitCommand(),
		a.newSyncStatusCommand(),
		a.newSyncNowCommand(),
		a.newSyncPullCommand(),
		a.newSyncToggleCommand("enable", true),
		a.newSyncToggleCommand("disable", false),
		newSyncMergeDriverCommand(),
		newSyncMergeSettingsCommand(),
	)
	return command
}

func (a *cliApp) newSyncInitCommand() *cobra.Command {
	var path, branch, remote, tokenUser string
	cmd := &cobra.Command{
		Use:   "init <git-url>",
		Short: "Connect task storage to a git repository",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.CheckAgentAllowed("sync init"); err != nil {
				return err
			}
			url := strings.TrimSpace(args[0])
			if url == "" {
				return domain.NewError(domain.ErrCodeInvalidInput, "git URL is empty", "")
			}
			if !gitsync.Available() {
				return domain.NewError(domain.ErrCodeSync, "git is not installed or not on PATH", "")
			}

			cfg, err := a.configRepo.Load()
			if err != nil {
				return err
			}
			oldTasksPath, err := repofs.TasksFilePath(cfg)
			if err != nil {
				return err
			}

			gitCfg := repository.GitSync{
				Enabled:   true,
				AutoPush:  true,
				Remote:    remote,
				Branch:    branch,
				TokenUser: tokenUser,
			}
			auth := gitsync.NewAuth(gitCfg, url)
			if err := auth.Check(); err != nil {
				return domain.WrapError(domain.ErrCodeSync, err.Error(), "", err)
			}

			root, err := resolveSyncPath(path)
			if err != nil {
				return err
			}
			runner := gitsync.NewRunner(root, auth)
			if err := gitsync.PrepareRepo(runner, url, branch, remote); err != nil {
				return err
			}
			if err := gitsync.EnsureMergeAttribute(root); err != nil {
				return err
			}
			if err := gitsync.RegisterMergeDriver(runner); err != nil {
				return err
			}

			next := cfg
			next.StorageRoot = root
			next.Git = &gitCfg
			newTasksPath, err := repofs.TasksFilePath(next)
			if err != nil {
				return err
			}

			// Merge any pre-existing local tasks into the cloned repo instead of
			// failing with "already exists" (fixes audit bug #3).
			mergedLocal, err := gitsync.MergeExistingTasksFile(oldTasksPath, newTasksPath)
			if err != nil {
				return err
			}
			oldSettingsPath := repofs.SettingsFilePath(oldTasksPath)
			newSettingsPath := repofs.SettingsFilePath(newTasksPath)
			copiedSettings, _ := repofs.CopyFile(oldSettingsPath, newSettingsPath, false)

			if err := a.configRepo.Save(next); err != nil {
				return err
			}
			if mergedLocal && oldTasksPath != newTasksPath {
				_ = repofs.RemoveFile(oldTasksPath)
			}
			if copiedSettings && oldSettingsPath != newSettingsPath {
				_ = repofs.RemoveFile(oldSettingsPath)
			}

			syncer, err := a.syncer(next)
			if err != nil {
				return err
			}
			if err := syncer.Sync(); err != nil {
				return domain.WrapError(domain.ErrCodeSync, err.Error(), "", err)
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]string{
					"storage_root": root,
					"remote":       syncer.Remote(),
					"branch":       syncer.Branch(),
					"auth":         auth.Describe(),
				})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Syncing tasks with %s (%s/%s).\nStorage root: %s\nAuth: %s\n",
				url, syncer.Remote(), syncer.Branch(), root, auth.Describe())
			return nil
		},
	}
	cmd.Flags().StringVar(&path, "path", "", "local directory for the sync repository (default ~/.lazytodo/sync)")
	cmd.Flags().StringVar(&branch, "branch", gitsync.DefaultBranch, "branch to sync")
	cmd.Flags().StringVar(&remote, "remote", gitsync.DefaultRemote, "remote name")
	cmd.Flags().StringVar(&tokenUser, "token-user", gitsync.DefaultTokenUser, "username paired with the token (use oauth2 for GitLab)")
	return cmd
}

func (a *cliApp) newSyncStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show sync configuration and state",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := a.configRepo.Load()
			if err != nil {
				return err
			}
			if cfg.Git == nil || !cfg.Git.Enabled {
				if a.jsonOutput {
					return writeJSON(cmd.OutOrStdout(), map[string]any{"enabled": false})
				}
				fmt.Fprintln(cmd.OutOrStdout(), "Sync is not enabled. Run: lazytodo sync init <git-url>")
				return nil
			}
			syncer, err := a.syncer(cfg)
			if err != nil {
				return err
			}
			url, _ := syncer.Runner().RemoteURL(syncer.Remote())
			ahead, behind, err := syncer.AheadBehind()
			if err != nil {
				return err
			}
			dirty, err := syncer.Runner().HasChanges()
			if err != nil {
				return err
			}

			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]any{
					"enabled":      true,
					"auth":         syncer.Runner().Auth().Describe(),
					"storage_root": cfg.StorageRoot,
					"remote":       syncer.Remote(),
					"remote_url":   url,
					"branch":       syncer.Branch(),
					"ahead":        ahead,
					"behind":       behind,
					"dirty":        dirty,
					"auto_push":    cfg.Git.AutoPush,
				})
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Storage root: %s\n", cfg.StorageRoot)
			fmt.Fprintf(out, "Remote:       %s (%s)\n", syncer.Remote(), url)
			fmt.Fprintf(out, "Branch:       %s\n", syncer.Branch())
			fmt.Fprintf(out, "Auth:         %s\n", syncer.Runner().Auth().Describe())
			fmt.Fprintf(out, "Auto push:    %t\n", cfg.Git.AutoPush)
			fmt.Fprintf(out, "Ahead/behind: %d/%d\n", ahead, behind)
			fmt.Fprintf(out, "Uncommitted:  %t\n", dirty)
			return nil
		},
	}
}

func (a *cliApp) newSyncNowCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "now",
		Short: "Commit, merge and push right away",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, syncer, err := a.enabledSyncer()
			if err != nil {
				return err
			}
			if err := syncer.Sync(); err != nil {
				return domain.WrapError(domain.ErrCodeSync, err.Error(), "", err)
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]bool{"synced": true})
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Sync complete.")
			return nil
		},
	}
}

func (a *cliApp) newSyncPullCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "pull",
		Short: "Fetch and merge remote changes without pushing",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, syncer, err := a.enabledSyncer()
			if err != nil {
				return err
			}
			if err := syncer.Pull(); err != nil {
				return domain.WrapError(domain.ErrCodeSync, err.Error(), "", err)
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]bool{"pulled": true})
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Pull complete.")
			return nil
		},
	}
}

func (a *cliApp) newSyncToggleCommand(name string, enable bool) *cobra.Command {
	short := "Resume automatic sync"
	if !enable {
		short = "Stop automatic sync (files are left in place)"
	}
	return &cobra.Command{
		Use:   name,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := app.CheckAgentAllowed("sync " + name); err != nil {
				return err
			}
			cfg, err := a.configRepo.Load()
			if err != nil {
				return err
			}
			if cfg.Git == nil {
				return domain.NewError(domain.ErrCodeSync, "sync is not configured", "Run: lazytodo sync init <git-url>")
			}
			cfg.Git.Enabled = enable
			if err := a.configRepo.Save(cfg); err != nil {
				return err
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]bool{"enabled": enable})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Sync %sd.\n", name)
			return nil
		},
	}
}

func newSyncMergeDriverCommand() *cobra.Command {
	return &cobra.Command{
		Use:    "merge-driver <base> <ours> <theirs>",
		Short:  "Merge two revisions of a tasks file (used by git)",
		Args:   cobra.ExactArgs(3),
		Hidden: true,
		RunE: func(_ *cobra.Command, args []string) error {
			return gitsync.MergeFiles(args[0], args[1], args[2])
		},
	}
}

func newSyncMergeSettingsCommand() *cobra.Command {
	return &cobra.Command{
		Use:    "merge-settings <base> <ours> <theirs>",
		Short:  "Merge two revisions of settings.json (used by git)",
		Args:   cobra.ExactArgs(3),
		Hidden: true,
		RunE: func(_ *cobra.Command, args []string) error {
			return gitsync.MergeSettingsFiles(args[0], args[1], args[2])
		},
	}
}

func resolveSyncPath(path string) (string, error) {
	if strings.TrimSpace(path) != "" {
		return repofs.ResolveStorageRoot(path)
	}
	configPath, err := repofs.ConfigFilePath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(configPath), "sync"), nil
}
