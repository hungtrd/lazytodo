package cli

import (
	"fmt"
	"runtime/debug"

	"github.com/spf13/cobra"
	"go.hung.rocks/lazytodo/internal/app"
)

// version is overridden at build time with
//
//	-ldflags "-X go.hung.rocks/lazytodo/internal/cli.version=v0.1.0"
//
// Left at its default the value is recovered from the module build info
// instead, which covers an install done with `go install ...@v1.2.3`.
var version = "dev"

type versionInfo = app.BuildInfo

// buildVersionInfo takes the build info as arguments rather than reading it
// itself so the resolution rules stay testable without a real build.
func buildVersionInfo(ldflagsVersion string, info *debug.BuildInfo, ok bool) versionInfo {
	return app.ResolveBuildInfo(ldflagsVersion, info, ok)
}

func currentBuildInfo() app.BuildInfo {
	info, ok := debug.ReadBuildInfo()
	return buildVersionInfo(version, info, ok)
}

func (a *cliApp) newVersionCommand() *cobra.Command {
	var verbose bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Show the installed lazytodo version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			info, ok := debug.ReadBuildInfo()
			resolved := buildVersionInfo(version, info, ok)

			out := cmd.OutOrStdout()
			// JSON always carries every field: --verbose is about what a person
			// wants to read, not about what a consumer can parse.
			if a.jsonOutput {
				return writeJSON(out, resolved)
			}
			fmt.Fprintf(out, "lazytodo %s\n", resolved.Version)
			if !verbose {
				return nil
			}
			if resolved.Commit != "" {
				fmt.Fprintf(out, "Commit:   %s\n", resolved.Commit)
			}
			if resolved.Built != "" {
				fmt.Fprintf(out, "Built:    %s\n", resolved.Built)
			}
			fmt.Fprintf(out, "Go:       %s\n", resolved.Go)
			fmt.Fprintf(out, "Platform: %s\n", resolved.Platform)
			return nil
		},
	}
	cmd.Flags().BoolVar(&verbose, "verbose", false, "include commit, build date and Go version")
	return cmd
}
