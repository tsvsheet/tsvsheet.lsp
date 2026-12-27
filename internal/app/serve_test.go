package app

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
	"go.lsp.dev/protocol"
)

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
	command := &cli.Command{Name: "x", Writer: io.Discard, Action: ServeAction("9.9.9", stdin, io.Discard)}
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
	command := &cli.Command{Name: "x", Action: ServeAction("9.9.9", iotest.ErrReader(errBroken), io.Discard)}
	require.ErrorIs(t, command.Run(t.Context(), []string{"x"}), errBroken)
}

// The codec knows the unions of LSP: a hover holds one of three kinds of contents.
func TestCodecReadsWhatItWrites(t *testing.T) {
	t.Parallel()
	want := protocol.Hover{Contents: &protocol.MarkupContent{Kind: protocol.MarkupKindMarkdown, Value: "x"}}
	data, err := codec{}.Marshal(&want)
	require.NoError(t, err)
	var got protocol.Hover
	require.NoError(t, codec{}.Unmarshal(data, &got))
	assert.Equal(t, want, got)
}
