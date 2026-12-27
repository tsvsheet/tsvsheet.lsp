// Command tsvsheet-lsp is the Language Server Protocol server for .tsvt spreadsheets.
// See https://tsvsheet.github.io/docs.tsvsheet.lsp/.
package main

import (
	"context"
	"os"

	app "github.com/gomatic/go-app"

	"github.com/tsvsheet/tsvsheet.lsp/internal/command"
)

// version is the application version. Set via ldflags: -X main.version=1.0.0
var version = "dev"

func main() {
	env := command.Env{In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Version: version}
	app.Run(context.Background(), command.Root(env), os.Args, os.Exit)
}
