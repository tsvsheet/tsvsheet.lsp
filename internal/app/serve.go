package app

import (
	"context"
	"errors"
	"io"
	"log/slog"

	app "github.com/gomatic/go-app"
	"github.com/gomatic/go-app/input"
	"github.com/urfave/cli/v3"
	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
)

// serve wires a tsvsheet LSP server onto rwc and blocks until the JSON-RPC
// connection terminates. It returns nil when the client closes the stream and
// when ctx ends, and the error of the connection otherwise. protocol.NewServer
// starts the read loop and embeds the client dispatcher in the request context,
// so handlers publish diagnostics without serve holding the client.
func serve(ctx context.Context, logger *slog.Logger, rwc io.ReadWriteCloser) error {
	srv := newServer(logger)
	_, conn, _ := protocol.NewServer(ctx, srv, jsonrpc2.NewStream(rwc))
	<-conn.Done()
	if err := conn.Err(); !errors.Is(err, context.Cause(ctx)) {
		return err
	}
	return nil
}

// ServeAction returns a cli action that serves stdin and stdout with the logger
// of the root command. The end of the context ends a read that waits for the
// client, so that a signal stops the server.
func ServeAction(stdin io.Reader, stdout io.Writer) cli.ActionFunc {
	return func(ctx context.Context, command *cli.Command) error {
		return serve(ctx, app.GetLogger(command), stdioConn{Reader: input.New(ctx, stdin), Writer: stdout})
	}
}

// stdioConn adapts the process's standard streams to an io.ReadWriteCloser.
// Close is a no-op: the process owns stdin/stdout, so closing them is the
// runtime's responsibility, not the connection's.
type stdioConn struct {
	io.Reader
	io.Writer
}

// Close is a no-op; the process's standard streams outlive the connection.
func (stdioConn) Close() error { return nil }
