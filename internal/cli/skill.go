package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"go.hung.rocks/lazytodo/internal/app"
	"go.hung.rocks/lazytodo/skills"
)

func (a *cliApp) newSkillCommand() *cobra.Command {
	command := &cobra.Command{Use: "skill", Short: "Install the lazytodo skill for coding agents"}
	command.AddCommand(a.newSkillInstallCommand(), a.newSkillStatusCommand(), a.newSkillPrintCommand())
	return command
}

func (a *cliApp) newSkillInstallCommand() *cobra.Command {
	var agents []string
	var force bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install or update the skill bundled with this binary",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := app.CheckAgentAllowed("skill install"); err != nil {
				return err
			}
			results, err := app.NewSkillService(skills.Lazytodo).Install(agents, force)
			if err != nil {
				return err
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), results)
			}
			for _, r := range results {
				fmt.Fprintf(cmd.OutOrStdout(), "%s: %s (%s)\n", r.Action, r.Path, strings.Join(r.Agents, ", "))
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&agents, "agent", nil, "install only for these agents: "+strings.Join(app.SkillAgents, ", ")+" (default all)")
	cmd.Flags().BoolVar(&force, "force", false, "replace a skill that was edited or not written by lazytodo")
	return cmd
}

func (a *cliApp) newSkillStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show where the skill is installed and whether it is current",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			statuses, err := app.NewSkillService(skills.Lazytodo).Status()
			if err != nil {
				return err
			}
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), statuses)
			}
			for _, s := range statuses {
				fmt.Fprintf(cmd.OutOrStdout(), "%s: %s (%s)\n", strings.ReplaceAll(string(s.State), "_", " "), s.Path, strings.Join(s.Agents, ", "))
			}
			return nil
		},
	}
}

func (a *cliApp) newSkillPrintCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "print",
		Short: "Print the bundled SKILL.md",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if a.jsonOutput {
				return writeJSON(cmd.OutOrStdout(), map[string]string{"content": skills.Lazytodo})
			}
			_, err := io.WriteString(cmd.OutOrStdout(), skills.Lazytodo)
			return err
		},
	}
}
