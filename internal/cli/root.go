package cli

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"go.hung.rocks/lazytodo/internal/app"
	"go.hung.rocks/lazytodo/internal/domain"
	"go.hung.rocks/lazytodo/internal/gitsync"
	"go.hung.rocks/lazytodo/internal/repository"
	repofs "go.hung.rocks/lazytodo/internal/repository/fs"
)

type UIRunner func(*app.Engine, string) error

// EditFormRunner opens an interactive editor for a task and reports the fields
// the user changed. It is injected so CLI tests never need a terminal (ADR 0007).
type EditFormRunner func(domain.Task) (patch app.Patch, changed bool, err error)

type Dependencies struct {
	ConfigRepo  repository.ConfigRepository
	RunUI       UIRunner
	RunEditForm EditFormRunner
	In          io.Reader
	Out         io.Writer
	Err         io.Writer
}

type cliApp struct {
	configRepo  repository.ConfigRepository
	runUI       UIRunner
	runEditForm EditFormRunner
	jsonOutput  bool

	// activeSyncer is set when a command built an Engine with sync enabled so
	// the root command flushes any debounced push before exiting.
	activeSyncer *gitsync.Service
}

func NewRootCommand(deps Dependencies) *cobra.Command {
	a := &cliApp{
		configRepo:  deps.ConfigRepo,
		runUI:       deps.RunUI,
		runEditForm: deps.RunEditForm,
	}
	if a.configRepo == nil {
		a.configRepo = repofs.NewConfigStore()
	}

	var uiMode bool
	root := &cobra.Command{
		Use:           "lazytodo",
		Short:         "Manage todo tasks from the command line",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !uiMode {
				return cmd.Help()
			}
			return a.launchUI("")
		},
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if uiMode && cmd != cmd.Root() {
				return domain.NewError(domain.ErrCodeInvalidInput, "--ui cannot be combined with subcommands", "")
			}
			return nil
		},
		PersistentPostRunE: func(cmd *cobra.Command, _ []string) error {
			if a.activeSyncer == nil {
				return nil
			}
			if err := a.activeSyncer.Flush(); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: sync failed: %v\n", err)
			}
			return nil
		},
	}
	root.PersistentFlags().BoolVar(&uiMode, "ui", false, "run the terminal UI")
	root.PersistentFlags().BoolVar(&a.jsonOutput, "json", false, "output JSON")

	if deps.In != nil {
		root.SetIn(deps.In)
	}
	if deps.Out != nil {
		root.SetOut(deps.Out)
	}
	if deps.Err != nil {
		root.SetErr(deps.Err)
	}

	root.AddCommand(
		a.newCreateCommand(),
		a.newEditCommand(),
		a.newDeleteCommand(),
		a.newRestoreCommand(),
		a.newPurgeCommand(),
		a.newListCommand(),
		a.newShowCommand(),
		a.newSearchCommand(),
		a.newSpacesCommand(),
		a.newTagsCommand(),
		a.newBindCommand(),
		a.newUnbindCommand(),
		a.newBindingsCommand(),
		a.newUICommand(),
		a.newConfigCommand(),
		a.newSyncCommand(),
		a.newSkillCommand(),
		a.newVersionCommand(),
	)
	configureUsageTemplate(root)
	return root
}

// Execute runs the root command and renders any error in plain text or
// structured JSON on stderr according to --json.
func Execute(deps Dependencies) error {
	root := NewRootCommand(deps)
	err := root.Execute()
	if err != nil {
		jsonMode, _ := root.PersistentFlags().GetBool("json")
		errOut := deps.Err
		if errOut == nil {
			errOut = root.ErrOrStderr()
		}
		WriteError(errOut, err, jsonMode)
	}
	return err
}

func (a *cliApp) launchUI(initialSpace string) error {
	if err := app.CheckAgentAllowed("ui"); err != nil {
		return err
	}
	if a.runUI == nil {
		return domain.NewError(domain.ErrCodeNoTerminal, "UI runner is not configured", "")
	}
	eng, err := a.engine()
	if err != nil {
		return err
	}
	return a.runUI(eng, initialSpace)
}

func configureUsageTemplate(root *cobra.Command) {
	cobra.AddTemplateFunc("lazytodoCommandLabel", commandLabel)
	cobra.AddTemplateFunc("lazytodoCommandLabelPadding", commandLabelPadding)

	const defaultCommandRow = "{{rpad .Name .NamePadding }} {{.Short}}"
	const commandRowWithAliases = "{{rpad (lazytodoCommandLabel .) (lazytodoCommandLabelPadding $cmds) }} {{.Short}}"
	root.SetUsageTemplate(strings.ReplaceAll(root.UsageTemplate(), defaultCommandRow, commandRowWithAliases))
}

func commandLabel(cmd *cobra.Command) string {
	if len(cmd.Aliases) == 0 {
		return cmd.Name()
	}
	return fmt.Sprintf("%s (%s)", cmd.Name(), strings.Join(cmd.Aliases, ", "))
}

func commandLabelPadding(commands []*cobra.Command) int {
	padding := 0
	for _, cmd := range commands {
		if !cmd.IsAvailableCommand() && cmd.Name() != "help" {
			continue
		}
		if width := utf8.RuneCountInString(commandLabel(cmd)); width > padding {
			padding = width
		}
	}
	return padding
}

func (a *cliApp) engine() (*app.Engine, error) {
	cfg, err := a.configRepo.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	path, err := repofs.TasksFilePath(cfg)
	if err != nil {
		return nil, err
	}
	eng := app.NewEngine(repofs.NewTaskStoreAt(path), a.configRepo, repofs.NewSettingsStoreFor(path))
	eng.SetBuildInfo(currentBuildInfo())

	// Sync trouble must never stop a task operation (ADR 0006).
	if cfg.Git != nil && cfg.Git.Enabled {
		syncer, err := a.syncer(cfg)
		if err == nil {
			a.activeSyncer = syncer
			eng.SetSyncer(syncer)
		}
	}
	return eng, nil
}

func (a *cliApp) syncer(cfg repository.Config) (*gitsync.Service, error) {
	if cfg.Git == nil {
		return nil, domain.NewError(domain.ErrCodeSync, "sync is not configured", "Run: lazytodo sync init <git-url>")
	}
	if cfg.StorageRoot == "" {
		return nil, domain.NewError(domain.ErrCodeSync, "sync needs a storage root", "Run: lazytodo sync init <git-url>")
	}
	logPath, err := repofs.SyncLogPath()
	if err != nil {
		return nil, err
	}
	return gitsync.New(cfg.StorageRoot, *cfg.Git, logPath)
}

func (a *cliApp) enabledSyncer() (repository.Config, *gitsync.Service, error) {
	cfg, err := a.configRepo.Load()
	if err != nil {
		return repository.Config{}, nil, err
	}
	if cfg.Git == nil || !cfg.Git.Enabled {
		return cfg, nil, domain.NewError(domain.ErrCodeSync, "sync is not enabled", "Run: lazytodo sync init <git-url>")
	}
	syncer, err := a.syncer(cfg)
	return cfg, syncer, err
}
