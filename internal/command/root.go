// Package command holds the command line of the program. It connects the language server
// to the arguments and the streams of a process.
package command

import (
	"context"
	"io"
	"log/slog"
	"sort"

	app "github.com/gomatic/go-app"
	"github.com/gomatic/go-log"
	"github.com/urfave/cli/v3"

	lsp "github.com/tsvsheet/tsvsheet.lsp/internal/app"
)

// Env is what the program takes from its process.
type Env struct {
	In      io.Reader
	Out     io.Writer
	Err     io.Writer
	Version string
}

const (
	argUsage    = ``
	description = `tsvsheet-lsp is the Language Server Protocol (LSP) server for .tsvt spreadsheets.

It speaks LSP over stdio (JSON-RPC) so editors can offer live tsvsheet support,
consuming the go-tsvsheet engine as the single source of semantics.

Capabilities:
  diagnostics  - formula syntax errors and Check findings, mapped to cells
  hover        - a cell's computed value, formula, and resolved inputs
  completion   - function names, and the names that the sheet declares
  code actions - fill a cell from the cell above or to the left`
	envName   = "TSVSHEET_LSP"
	envPrefix = envName + "_"
	name      = `tsvsheet-lsp`
	usage     = `Language Server Protocol server for .tsvt spreadsheets.`
)

// Root returns the command. Its action serves the client on the two standard streams, and
// its log goes to env.Err, because env.Out carries the protocol.
func Root(env Env) *cli.Command {
	var logging log.LoggerConfig

	loggerFlags := app.LoggerFlags{Config: &logging, EnvPrefix: envPrefix}

	root := &cli.Command{
		Name:                  name,
		Usage:                 usage,
		ArgsUsage:             argUsage,
		Description:           description,
		Version:               env.Version,
		EnableShellCompletion: true,
		Writer:                env.Out,
		ErrWriter:             env.Err,
		OnUsageError:          usageError,
		Action:                lsp.ServeAction(lsp.Version(env.Version), env.In, env.Out),
		Before:                app.LoggerBefore(func(*cli.Command) *slog.Logger { return logging.NewLogger(env.Err) }),
		Flags: []cli.Flag{
			loggerFlags.LevelFlag(),
			loggerFlags.FormatFlag(log.FormatText),
			&cli.BoolFlag{
				Name:    "stdio",
				Usage:   "use stdin and stdout, which is the only transport; VS Code gives this flag",
				Sources: cli.EnvVars(envPrefix + "STDIO"),
			},
		},
	}

	sort.Sort(cli.FlagsByName(root.Flags))

	return root
}

// usageError returns the error of a flag as it is. Without it, the library prints the
// help to the stream that carries the protocol.
func usageError(_ context.Context, _ *cli.Command, err error, _ bool) error { return err }
