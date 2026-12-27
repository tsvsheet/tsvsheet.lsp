package constants

import errs "github.com/gomatic/go-error"

// Keep these constants sorted alphabetically.
const (
	// ErrArguments reports an argument of the program. The program takes only flags.
	ErrArguments errs.Const = "the program takes no arguments"
	// ErrExitEarly reports an exit notification without a shutdown request before it.
	// LSP asks for the exit code 1 then.
	ErrExitEarly errs.Const = "the client sent exit without shutdown"
	// ErrNoClient is returned by a notification handler that needs to push a
	// message back to the editor but finds no LSP client dispatcher in the
	// request context — the connection was not wired through protocol.NewServer.
	ErrNoClient errs.Const = "no LSP client in context"
)
