package app

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
)

// TestServeEndToEnd drives a real JSON-RPC conversation over an in-memory pipe:
// a client initializes, opens documents, and hovers against a live serve loop,
// and receives the pushed diagnostics — exercising the serve wiring and every
// advertised handler through the transport.
func TestServeEndToEnd(t *testing.T) {
	t.Parallel()
	want, must := assert.New(t), require.New(t)

	serverEnd, clientEnd := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	served := make(chan error, 1)
	go func() { served <- serve(ctx, discardLogger(), serverEnd) }()

	client := newCapture()
	_, clientConn, remote := protocol.NewClient(ctx, client, jsonrpc2.NewStream(clientEnd))

	// initialize: the server advertises hover.
	init, err := remote.Initialize(ctx, &protocol.InitializeParams{})
	must.NoError(err)
	want.Equal(protocol.Boolean(true), init.Capabilities.HoverProvider)

	// didOpen a document with a bad formula: a syntax diagnostic is pushed.
	must.NoError(remote.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{URI: testURI, Text: "a\tb\n1\t=1+\n"},
	}))
	published := waitDiagnostics(t, client.published)
	must.Len(published.Diagnostics, 1)
	want.Equal(protocol.DiagnosticSeverityError, published.Diagnostics[0].Severity)

	// didChange to a clean sheet, then hover a formula cell.
	must.NoError(remote.DidChange(ctx, &protocol.DidChangeTextDocumentParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{
			TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: testURI},
		},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{
			&protocol.TextDocumentContentChangeWholeDocument{Text: "1\t2\n=A1\t=SUM(A1:B1)\n"},
		},
	}))
	cleaned := waitDiagnostics(t, client.published)
	want.Empty(cleaned.Diagnostics)

	h, err := remote.Hover(ctx, &protocol.HoverParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: testURI},
			Position:     protocol.Position{Line: 1, Character: 4},
		},
	})
	must.NoError(err)
	must.NotNil(h)
	want.Contains(h.Contents.(*protocol.MarkupContent).Value, "**B2** = `3`")

	// shutdown/exit, then close the transport to end the serve loop.
	must.NoError(remote.Shutdown(ctx))
	must.NoError(remote.Exit(ctx))
	must.NoError(clientConn.Close())

	select {
	case err := <-served:
		must.NoError(err)
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return after the connection closed")
	}
}

func waitDiagnostics(t *testing.T, ch <-chan *protocol.PublishDiagnosticsParams) *protocol.PublishDiagnosticsParams {
	t.Helper()
	select {
	case params := <-ch:
		return params
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for published diagnostics")
		return nil
	}
}

// The server waits for a client that sends nothing. The end of the context, as a
// signal causes it, ends that wait, and it is a clean end.
func TestServeActionStopsWaitingForTheClient(t *testing.T) {
	t.Parallel()
	stdin, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })
	errStop := errors.New("stop")
	ctx, cancel := context.WithCancelCause(t.Context())
	time.AfterFunc(10*time.Millisecond, func() { cancel(errStop) })

	served := make(chan error, 1)
	command := &cli.Command{Name: "x", Writer: io.Discard, Action: ServeAction(stdin, io.Discard)}
	go func() { served <- command.Run(ctx, []string{"x"}) }()
	select {
	case err := <-served:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the server still waits for its client")
	}
}

func TestStdioConnCloseLeavesTheStreamsOpen(t *testing.T) {
	t.Parallel()
	require.NoError(t, stdioConn{}.Close())
}

// A stream that fails is not a clean end.
func TestServeActionReportsAFailedStream(t *testing.T) {
	t.Parallel()
	errBroken := errors.New("broken stream")
	command := &cli.Command{Name: "x", Action: ServeAction(iotest.ErrReader(errBroken), io.Discard)}
	require.ErrorIs(t, command.Run(t.Context(), []string{"x"}), errBroken)
}
