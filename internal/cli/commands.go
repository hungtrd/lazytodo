package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/hungtrd/lazytodo/internal/app"
	"github.com/hungtrd/lazytodo/internal/domain"
	"github.com/spf13/cobra"
)

func (a *cliApp) resolveSpace(flagValue string, flagChanged, here bool) (string, error) {
	if flagChanged && here {
		return "", domain.NewError(domain.ErrCodeInvalidInput, "--space and --here cannot be used together", "")
	}
	if flagChanged {
		return flagValue, nil
	}
	if here {
		return app.NewBindingService(a.configRepo).ResolveHere("")
	}
	if envSpace := strings.TrimSpace(os.Getenv(app.SpaceEnv)); envSpace != "" {
		return envSpace, nil
	}
	return "", nil
}

func (a *cliApp) newCreateCommand() *cobra.Command {
	var statusValue, spaceValue, notesValue, dueValue string
	var tags []string
	var starred, here bool
	cmd := &cobra.Command{
		Use:     "create <content>",
		Aliases: []string{"add", "new"},
		Short:   "Create a task",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			status, err := domain.ParseTaskStatus(statusValue)
			if err != nil {
				return err
			}
			space, err := a.resolveSpace(spaceValue, cmd.Flags().Changed("space"), here)
			if err != nil {
				return err
			}
			eng, err := a.engine()
			if err != nil {
				return err
			}
			created, err := eng.Create(app.CreateInput{
				Content: strings.Join(args, " "),
				Notes:   notesValue,
				Status:  status,
				Space:   space,
				Tags:    tags,
				Starred: starred,
				DueAt:   dueValue,
			})
			if err != nil {
				return err
			}
			return writeTask(cmd.OutOrStdout(), created, a.jsonOutput)
		},
	}
	cmd.Flags().StringVarP(&statusValue, "status", "s", "todo", "task status: backlog, todo, doing, done, or archived")
	cmd.Flags().StringVar(&spaceValue, "space", "", "assign task to a space (e.g. home, work/iam)")
	cmd.Flags().BoolVar(&here, "here", false, "assign task to the space bound to the current directory")
	cmd.Flags().StringSliceVarP(&tags, "tag", "t", nil, "attach tags (repeatable or comma-separated)")
	cmd.Flags().StringVar(&dueValue, "due", "", "optional due date or date+time (e.g. 2026-12-25, \"2026-12-25 14:30\", today, +3d)")
	cmd.Flags().StringVar(&notesValue, "notes", "", "optional multi-line notes")
	cmd.Flags().BoolVar(&starred, "star", false, "mark the task as starred")
	return cmd
}

func (a *cliApp) newEditCommand() *cobra.Command {
	var content, statusValue, spaceValue, notesValue, appendNote, dueValue string
	var tags, addTags, removeTags []string
	var clearSpace, clearDue, here, appendTimestamp, starred, unstarred bool
	cmd := &cobra.Command{
		Use:   "edit <id|uid>",
		Short: "Edit a task; opens an interactive form when no field flags are given",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if starred && unstarred {
				return domain.NewError(domain.ErrCodeInvalidInput, "--star and --unstar cannot be used together", "")
			}
			flags := cmd.Flags()
			if appendTimestamp && !flags.Changed("append-note") {
				return domain.NewError(domain.ErrCodeInvalidInput, "--timestamp requires --append-note", "")
			}
			if (flags.Changed("space") || here) && clearSpace {
				return domain.NewError(domain.ErrCodeInvalidInput, "--space/--here and --clear-space cannot be used together", "")
			}
			if flags.Changed("space") && here {
				return domain.NewError(domain.ErrCodeInvalidInput, "--space and --here cannot be used together", "")
			}
			if flags.Changed("due") && clearDue {
				return domain.NewError(domain.ErrCodeInvalidInput, "--due and --clear-due cannot be used together", "")
			}

			eng, err := a.engine()
			if err != nil {
				return err
			}

			anyFlag := flags.Changed("content") ||
				flags.Changed("status") ||
				flags.Changed("space") ||
				here ||
				clearSpace ||
				flags.Changed("tag") ||
				flags.Changed("add-tag") ||
				flags.Changed("remove-tag") ||
				flags.Changed("due") ||
				clearDue ||
				flags.Changed("notes") ||
				flags.Changed("append-note") ||
				starred ||
				unstarred

			if !anyFlag {
				return a.editInteractively(cmd, eng, args[0])
			}

			patch := app.Patch{
				ClearSpace:      clearSpace,
				ClearDue:        clearDue,
				AppendNote:      appendNote,
				AppendTimestamp: appendTimestamp,
				AddTags:         addTags,
				RemoveTags:      removeTags,
			}
			if flags.Changed("content") {
				patch.Content = &content
			}
			if flags.Changed("notes") {
				patch.Notes = &notesValue
			}
			if flags.Changed("status") {
				status, err := domain.ParseTaskStatus(statusValue)
				if err != nil {
					return err
				}
				patch.Status = &status
			}
			if flags.Changed("space") {
				patch.Space = &spaceValue
			} else if here {
				bound, err := app.NewBindingService(a.configRepo).ResolveHere("")
				if err != nil {
					return err
				}
				patch.Space = &bound
			}
			if flags.Changed("due") {
				patch.DueAt = &dueValue
			}
			if flags.Changed("tag") {
				patch.ReplaceTags = true
				patch.Tags = tags
			}
			if starred || unstarred {
				value := starred
				patch.Starred = &value
			}

			updated, err := eng.Update(args[0], patch)
			if err != nil {
				return err
			}
			return writeTask(cmd.OutOrStdout(), updated, a.jsonOutput)
		},
	}
	cmd.Flags().StringVar(&content, "content", "", "replace task content")
	cmd.Flags().StringVarP(&statusValue, "status", "s", "", "set task status: backlog, todo, doing, done, or archived")
	cmd.Flags().StringVar(&spaceValue, "space", "", "set task space")
	cmd.Flags().BoolVar(&here, "here", false, "set task space to the current directory binding")
	cmd.Flags().BoolVar(&clearSpace, "clear-space", false, "remove task from its space (move to inbox)")
	cmd.Flags().StringSliceVarP(&tags, "tag", "t", nil, "replace all tags (repeatable or comma-separated)")
	cmd.Flags().StringSliceVar(&addTags, "add-tag", nil, "add tags without removing existing ones")
	cmd.Flags().StringSliceVar(&removeTags, "remove-tag", nil, "remove specific tags")
	cmd.Flags().StringVar(&dueValue, "due", "", "set due date or date+time (e.g. 2026-12-25, \"2026-12-25 14:30\", today, +3d)")
	cmd.Flags().BoolVar(&clearDue, "clear-due", false, "remove due date/time from the task")
	cmd.Flags().StringVar(&notesValue, "notes", "", "replace task notes")
	cmd.Flags().StringVar(&appendNote, "append-note", "", "append a note paragraph to existing notes")
	cmd.Flags().BoolVar(&appendTimestamp, "timestamp", false, "prefix appended note with current timestamp")
	cmd.Flags().BoolVar(&starred, "star", false, "mark the task as starred")
	cmd.Flags().BoolVar(&unstarred, "unstar", false, "remove the starred mark")
	return cmd
}

func (a *cliApp) editInteractively(cmd *cobra.Command, eng *app.Engine, ref string) error {
	if err := app.CheckAgentAllowed("interactive edit"); err != nil {
		return err
	}
	if a.runEditForm == nil {
		return domain.NewError(
			domain.ErrCodeNoTerminal,
			"interactive editing is not available",
			"Pass at least one field flag such as --content, --status, --space, --add-tag, or --append-note.",
		)
	}
	item, err := eng.Get(ref)
	if err != nil {
		return err
	}
	patch, changed, err := a.runEditForm(item)
	if err != nil {
		return err
	}
	if !changed {
		if a.jsonOutput {
			return writeTask(cmd.OutOrStdout(), item, true)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "No changes.")
		return nil
	}
	updated, err := eng.Update(item.UID, patch)
	if err != nil {
		return err
	}
	return writeTask(cmd.OutOrStdout(), updated, a.jsonOutput)
}

func (a *cliApp) newDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <id|uid>",
		Aliases: []string{"del", "rm"},
		Short:   "Archive a task (reversible with restore)",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.jsonOutput && !yes {
				return domain.NewError(domain.ErrCodeConfirmationRequired, "--json requires --yes when archiving a task", "Pass --yes to confirm archiving.")
			}
			eng, err := a.engine()
			if err != nil {
				return err
			}
			item, err := eng.Get(args[0])
			if err != nil {
				return err
			}
			if !yes && !confirm(cmd, fmt.Sprintf("Archive task %s (%s)?", item.ID, sanitizeTerminal(item.Content))) {
				fmt.Fprintln(cmd.OutOrStdout(), "Archive cancelled.")
				return nil
			}
			archived, err := eng.Archive(item.UID)
			if err != nil {
				return err
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]string{
					"archived_id":  archived.ID,
					"archived_uid": archived.UID,
				})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Archived task %s. Restore it with: lazytodo restore %s\n", archived.ID, archived.ID)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip confirmation")
	return cmd
}

func (a *cliApp) newRestoreCommand() *cobra.Command {
	var statusValue string
	cmd := &cobra.Command{
		Use:   "restore <id|uid>",
		Short: "Restore an archived task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			status, err := domain.ParseTaskStatus(statusValue)
			if err != nil {
				return err
			}
			eng, err := a.engine()
			if err != nil {
				return err
			}
			restored, err := eng.Restore(args[0], status)
			if err != nil {
				return err
			}
			return writeTask(cmd.OutOrStdout(), restored, a.jsonOutput)
		},
	}
	cmd.Flags().StringVarP(&statusValue, "status", "s", "todo", "status to restore into: backlog, todo, doing, or done")
	return cmd
}

func (a *cliApp) newPurgeCommand() *cobra.Command {
	var all, yes bool
	cmd := &cobra.Command{
		Use:   "purge [id|uid]",
		Short: "Permanently delete a task or every archived task",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.CheckAgentAllowed("purge"); err != nil {
				return err
			}
			if all == (len(args) == 1) {
				return domain.NewError(domain.ErrCodeInvalidInput, "specify either an id/uid or --all", "")
			}
			if a.jsonOutput && !yes {
				return domain.NewError(domain.ErrCodeConfirmationRequired, "--json requires --yes when purging", "Pass --yes to confirm permanent deletion.")
			}
			eng, err := a.engine()
			if err != nil {
				return err
			}
			if all {
				return a.purgeAll(cmd, eng, yes)
			}
			item, err := eng.Get(args[0])
			if err != nil {
				return err
			}
			if !yes && !confirm(cmd, fmt.Sprintf("Permanently delete task %s (%s)? This cannot be undone.", item.ID, sanitizeTerminal(item.Content))) {
				fmt.Fprintln(cmd.OutOrStdout(), "Purge cancelled.")
				return nil
			}
			removed, err := eng.Purge(item.UID)
			if err != nil {
				return err
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]string{
					"purged_id":  removed.ID,
					"purged_uid": removed.UID,
				})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Purged task %s.\n", removed.ID)
			return nil
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "purge every archived task")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip confirmation")
	return cmd
}

func (a *cliApp) purgeAll(cmd *cobra.Command, eng *app.Engine, yes bool) error {
	archived := domain.TaskStatusArchived
	items, err := eng.List(domain.TaskFilter{Status: &archived})
	if err != nil {
		return err
	}
	if len(items) == 0 {
		if a.jsonOutput {
			return writeJSON(cmd.OutOrStdout(), map[string]int{"purged_count": 0})
		}
		fmt.Fprintln(cmd.OutOrStdout(), "No archived tasks to purge.")
		return nil
	}
	if !yes && !confirm(cmd, fmt.Sprintf("Permanently delete %d archived task(s)? This cannot be undone.", len(items))) {
		fmt.Fprintln(cmd.OutOrStdout(), "Purge cancelled.")
		return nil
	}
	count, err := eng.PurgeArchived()
	if err != nil {
		return err
	}
	if a.jsonOutput {
		return writeJSON(cmd.OutOrStdout(), map[string]int{"purged_count": count})
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Purged %d archived task(s).\n", count)
	return nil
}

func confirm(cmd *cobra.Command, prompt string) bool {
	fmt.Fprintf(cmd.ErrOrStderr(), "%s [y/N] ", prompt)
	answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}

func (a *cliApp) newListCommand() *cobra.Command {
	var statusValue, spaceValue, dueBefore string
	var tags []string
	var includeArchived, starredOnly, overdueOnly, here bool
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List tasks",
		Aliases: []string{"ls"},
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			status, err := optionalStatus(statusValue)
			if err != nil {
				return err
			}
			space, err := a.resolveSpace(spaceValue, cmd.Flags().Changed("space"), here)
			if err != nil {
				return err
			}
			eng, err := a.engine()
			if err != nil {
				return err
			}
			items, err := eng.List(domain.TaskFilter{
				Status:          status,
				IncludeArchived: includeArchived,
				Space:           space,
				Tags:            tags,
				StarredOnly:     starredOnly,
				OverdueOnly:     overdueOnly,
				DueBefore:       dueBefore,
			})
			if err != nil {
				return err
			}
			return writeTasks(cmd.OutOrStdout(), items, a.jsonOutput)
		},
	}
	cmd.Flags().StringVarP(&statusValue, "status", "s", "", "filter by task status")
	cmd.Flags().BoolVar(&includeArchived, "all", false, "include backlog and archived tasks")
	cmd.Flags().StringVar(&spaceValue, "space", "", "filter by space prefix (or 'none' for unassigned)")
	cmd.Flags().BoolVar(&here, "here", false, "filter by the space bound to the current directory")
	cmd.Flags().StringSliceVarP(&tags, "tag", "t", nil, "filter by tags (AND logic)")
	cmd.Flags().BoolVar(&starredOnly, "star", false, "show only starred tasks")
	cmd.Flags().BoolVar(&overdueOnly, "overdue", false, "show only overdue tasks")
	cmd.Flags().StringVar(&dueBefore, "due-before", "", "show tasks due on or before date/time (e.g. today, +3d, 2026-12-25)")
	return cmd
}

func (a *cliApp) newShowCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "show <id|uid>",
		Aliases: []string{"detail"},
		Short:   "Show task details",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			eng, err := a.engine()
			if err != nil {
				return err
			}
			item, err := eng.Get(args[0])
			if err != nil {
				return err
			}
			return writeTaskDetail(cmd.OutOrStdout(), item, a.jsonOutput)
		},
	}
	return cmd
}

func (a *cliApp) newSearchCommand() *cobra.Command {
	var statusValue, spaceValue, dueBefore string
	var tags []string
	var includeArchived, starredOnly, overdueOnly, here bool
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search task content and notes",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				return domain.NewError(domain.ErrCodeInvalidInput, "search query is empty", "")
			}
			status, err := optionalStatus(statusValue)
			if err != nil {
				return err
			}
			space, err := a.resolveSpace(spaceValue, cmd.Flags().Changed("space"), here)
			if err != nil {
				return err
			}
			eng, err := a.engine()
			if err != nil {
				return err
			}
			items, err := eng.List(domain.TaskFilter{
				Status:          status,
				IncludeArchived: includeArchived,
				Space:           space,
				Tags:            tags,
				StarredOnly:     starredOnly,
				OverdueOnly:     overdueOnly,
				DueBefore:       dueBefore,
				Query:           query,
			})
			if err != nil {
				return err
			}
			return writeTasks(cmd.OutOrStdout(), items, a.jsonOutput)
		},
	}
	cmd.Flags().StringVarP(&statusValue, "status", "s", "", "filter by task status")
	cmd.Flags().BoolVar(&includeArchived, "all", false, "include backlog and archived tasks")
	cmd.Flags().StringVar(&spaceValue, "space", "", "filter by space prefix (or 'none' for unassigned)")
	cmd.Flags().BoolVar(&here, "here", false, "filter by the space bound to the current directory")
	cmd.Flags().StringSliceVarP(&tags, "tag", "t", nil, "filter by tags (AND logic)")
	cmd.Flags().BoolVar(&starredOnly, "star", false, "show only starred tasks")
	cmd.Flags().BoolVar(&overdueOnly, "overdue", false, "show only overdue tasks")
	cmd.Flags().StringVar(&dueBefore, "due-before", "", "show tasks due on or before date/time (e.g. today, +3d, 2026-12-25)")
	return cmd
}

func (a *cliApp) newSpacesCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "spaces",
		Short: "List spaces and active task counts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			eng, err := a.engine()
			if err != nil {
				return err
			}
			spaces, err := eng.Spaces()
			if err != nil {
				return err
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), spaces)
			}
			for _, s := range spaces {
				name := s.Space
				if name == "" {
					name = "(inbox)"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%-24s %d\n", name, s.Count)
			}
			return nil
		},
	}
}

func (a *cliApp) newTagsCommand() *cobra.Command {
	var spaceValue string
	var here bool
	cmd := &cobra.Command{
		Use:   "tags",
		Short: "List tags and active task counts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			space, err := a.resolveSpace(spaceValue, cmd.Flags().Changed("space"), here)
			if err != nil {
				return err
			}
			eng, err := a.engine()
			if err != nil {
				return err
			}
			tags, err := eng.Tags(space)
			if err != nil {
				return err
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), tags)
			}
			for _, t := range tags {
				fmt.Fprintf(cmd.OutOrStdout(), "#%-23s %d\n", t.Tag, t.Count)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&spaceValue, "space", "", "limit tags to a space prefix")
	cmd.Flags().BoolVar(&here, "here", false, "limit tags to the current directory binding")
	return cmd
}

func (a *cliApp) newBindCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "bind <space> [dir]",
		Short: "Bind a directory (or current git repo) to a space",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.CheckAgentAllowed("bind"); err != nil {
				return err
			}
			dir := ""
			if len(args) == 2 {
				dir = args[1]
			}
			entry, err := app.NewBindingService(a.configRepo).Bind(dir, args[0])
			if err != nil {
				return err
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), entry)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Bound %s -> %s\n", entry.Dir, entry.Space)
			return nil
		},
	}
}

func (a *cliApp) newUnbindCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "unbind [dir]",
		Short: "Remove a directory space binding",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.CheckAgentAllowed("unbind"); err != nil {
				return err
			}
			dir := ""
			if len(args) == 1 {
				dir = args[0]
			}
			removedDir, err := app.NewBindingService(a.configRepo).Unbind(dir)
			if err != nil {
				return err
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]string{"unbound_dir": removedDir})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Unbound %s\n", removedDir)
			return nil
		},
	}
}

func (a *cliApp) newBindingsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "bindings",
		Short: "List configured directory-to-space bindings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			entries, err := app.NewBindingService(a.configRepo).List()
			if err != nil {
				return err
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), entries)
			}
			if len(entries) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No directory bindings configured.")
				return nil
			}
			for _, e := range entries {
				fmt.Fprintf(cmd.OutOrStdout(), "%s -> %s\n", e.Dir, e.Space)
			}
			return nil
		},
	}
}

func (a *cliApp) newUICommand() *cobra.Command {
	var spaceValue string
	var here bool
	cmd := &cobra.Command{
		Use:   "ui",
		Short: "Open the interactive terminal UI",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := app.CheckAgentAllowed("ui"); err != nil {
				return err
			}
			space, err := a.resolveSpace(spaceValue, cmd.Flags().Changed("space"), here)
			if err != nil {
				return err
			}
			return a.launchUI(space)
		},
	}
	cmd.Flags().StringVar(&spaceValue, "space", "", "open filtered to a space")
	cmd.Flags().BoolVar(&here, "here", false, "open filtered to the current directory binding")
	return cmd
}

func (a *cliApp) newConfigCommand() *cobra.Command {
	command := &cobra.Command{Use: "config", Short: "Manage lazytodo configuration"}
	command.AddCommand(a.newConfigGetCommand(), a.newConfigSetCommand(), a.newConfigResetCommand())
	return command
}

func (a *cliApp) newConfigGetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "get [storage-root]",
		Short: "Show configuration and resolved paths",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && args[0] != "storage-root" {
				return domain.NewError(domain.ErrCodeInvalidInput, fmt.Sprintf("unknown config key %q", args[0]), "")
			}
			cfg, err := a.configRepo.Load()
			if err != nil {
				return err
			}
			if len(args) == 1 {
				if a.jsonOutput {
					return writeJSON(cmd.OutOrStdout(), map[string]string{"storage_root": cfg.StorageRoot})
				}
				fmt.Fprintln(cmd.OutOrStdout(), cfg.StorageRoot)
				return nil
			}
			return writeConfig(cmd.OutOrStdout(), cfg, a.jsonOutput)
		},
	}
}

func (a *cliApp) newConfigSetCommand() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "set storage-root <path>",
		Short: "Set the root directory used to store tasks",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.CheckAgentAllowed("config set"); err != nil {
				return err
			}
			if args[0] != "storage-root" {
				return domain.NewError(domain.ErrCodeInvalidInput, fmt.Sprintf("unknown config key %q", args[0]), "")
			}
			cfg, err := app.NewConfigService(a.configRepo).SetStorageRoot(args[1], force)
			if err != nil {
				return err
			}
			return writeConfig(cmd.OutOrStdout(), cfg, a.jsonOutput)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "overwrite an existing destination tasks file")
	return cmd
}

func (a *cliApp) newConfigResetCommand() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "reset storage-root",
		Short: "Return task storage to ~/.lazytodo",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.CheckAgentAllowed("config reset"); err != nil {
				return err
			}
			if args[0] != "storage-root" {
				return domain.NewError(domain.ErrCodeInvalidInput, fmt.Sprintf("unknown config key %q", args[0]), "")
			}
			cfg, err := app.NewConfigService(a.configRepo).ResetStorageRoot(force)
			if err != nil {
				return err
			}
			return writeConfig(cmd.OutOrStdout(), cfg, a.jsonOutput)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "overwrite an existing destination tasks file")
	return cmd
}

func optionalStatus(value string) (*domain.TaskStatus, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	status, err := domain.ParseTaskStatus(value)
	if err != nil {
		return nil, err
	}
	return &status, nil
}
