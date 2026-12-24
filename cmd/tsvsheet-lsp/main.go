package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sort"

	app "github.com/gomatic/go-app"
	"github.com/gomatic/go-log"
	"github.com/urfave/cli/v3"

	lsp "github.com/tsvsheet/tsvsheet.lsp/internal/app"
)

const (
	argUsage    = ``
	description = `tsvsheet-lsp is the Language Server Protocol (LSP) server for .tsvt spreadsheets.

It speaks LSP over stdio (JSON-RPC) so editors can offer live tsvsheet support,
consuming the go-tsvsheet engine as the single source of semantics.

Capabilities:
  diagnostics  - formula syntax errors and Check findings, mapped to cells
  hover        - a cell's computed value, formula, and resolved inputs`
	envName   = "TSVSHEET_LSP"
	envPrefix = envName + "_"
	name      = `tsvsheet-lsp`
	usage     = `Language Server Protocol server for .tsvt spreadsheets.`
)

// version is the application version. Set via ldflags: -X main.version=1.0.0
var version = "dev"

func main() {
	app.Run(context.Background(), createApp(os.Stdin, os.Stdout, os.Stderr), os.Args, os.Exit)
}

// createApp constructs the definition of the CLI. The root Action starts the
// stdio LSP server; the Before hook builds the logger from the
// logging flags.
func createApp(stdin io.Reader, stdout, logs io.Writer) *cli.Command {
	var logging log.LoggerConfig

	loggerFlags := app.LoggerFlags{Config: &logging, EnvPrefix: envPrefix}

	cliApp := &cli.Command{
		Name:                  name,
		Usage:                 usage,
		ArgsUsage:             argUsage,
		Description:           description,
		Version:               version,
		EnableShellCompletion: true,
		Action:                lsp.ServeAction(stdin, stdout),
		Before:                app.LoggerBefore(func(*cli.Command) *slog.Logger { return logging.NewLogger(logs) }),
		Flags: []cli.Flag{
			loggerFlags.LevelFlag(),
			loggerFlags.FormatFlag(log.FormatText),
		},
	}

	sort.Sort(cli.FlagsByName(cliApp.Flags))

	return cliApp
}
