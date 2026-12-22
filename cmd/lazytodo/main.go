package main

import (
	"os"

	"go.hung.rocks/lazytodo/internal/cli"
	"go.hung.rocks/lazytodo/internal/ui"
)

func main() {
	err := cli.Execute(cli.Dependencies{
		RunUI:       ui.Run,
		RunEditForm: ui.RunEditForm,
		In:          os.Stdin,
		Out:         os.Stdout,
		Err:         os.Stderr,
	})
	if err != nil {
		os.Exit(1)
	}
}
