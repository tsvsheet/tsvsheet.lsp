package app

import (
	"context"
	"errors"
	"io"

	app "github.com/gomatic/go-app"
	"github.com/gomatic/go-app/input"
	"github.com/urfave/cli/v3"
	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"

	"github.com/tsvsheet/tsvsheet.lsp/internal/constants"
)

// serve serves one client on the two streams. It returns nil when the client ends the
// session or closes its stream, and when ctx ends. It returns constants.ErrExitEarly for
// an exit without a shutdown, and otherwise the error of the connection.
//
// The connection handles one message at a time, in the order of the client: an edit is
// complete before the next message starts.
//
// The server ignores $/cancelRequest, which LSP permits, because the engine does not stop
// in the middle of a formula.
func serve(ctx context.Context, srv server, stdin io.Reader, stdout io.Writer) error {
	ctx, end := context.WithCancelCause(ctx)
	defer end(nil)
	stream := jsonrpc2.NewStream(stdioConn{Reader: input.New(ctx, stdin), Writer: stdout})
	conn := jsonrpc2.NewConn(stream, jsonrpc2.WithCodec(codec{}))
	served := newSession(end).guard(protocol.ServerHandler(srv, jsonrpc2.MethodNotFoundHandler))
	conn.Go(
		protocol.WithClient(ctx, protocol.ClientDispatcher(conn)),
		tolerant(srv.logger, served),
	)
	<-conn.Done()
	cause := context.Cause(ctx)
	if errors.Is(cause, constants.ErrExitEarly) {
		return cause
	}
	if err := conn.Err(); !errors.Is(err, cause) {
		return err
	}
	return nil
}

// ServeAction returns a cli action that serves stdin and stdout with the logger
// of the root command. The end of the context ends a read that waits for the
// client, so that a signal stops the server.
func ServeAction(version Version, stdin io.Reader, stdout io.Writer) cli.ActionFunc {
	return func(ctx context.Context, command *cli.Command) error {
		if command.Args().Present() {
			return constants.ErrArguments.With(nil, "unexpected", command.Args().First())
		}
		return serve(ctx, newServer(version, app.GetLogger(command)), stdin, stdout)
	}
}

// codec writes and reads the payloads of LSP, whose union types need the functions of
// the protocol package.
type codec struct{}

// Marshal implements jsonrpc2.Codec.
func (codec) Marshal(v any) ([]byte, error) { return protocol.Marshal(v) }

// Unmarshal implements jsonrpc2.Codec.
func (codec) Unmarshal(data []byte, v any) error { return protocol.Unmarshal(data, v) }

// stdioConn adapts the process's standard streams to an io.ReadWriteCloser.
// Close is a no-op: the process owns stdin/stdout, so closing them is the
// runtime's responsibility, not the connection's.
type stdioConn struct {
	io.Reader
	io.Writer
}

// Close is a no-op; the process's standard streams outlive the connection.
func (stdioConn) Close() error { return nil }
