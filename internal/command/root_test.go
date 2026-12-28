package command

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	app "github.com/gomatic/go-app"
	"github.com/gomatic/go-log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"github.com/tsvsheet/tsvsheet.lsp/internal/constants"
)

func TestVersion(t *testing.T) {
	var stdout bytes.Buffer
	cmd := Root(Env{In: strings.NewReader(""), Out: &stdout, Err: io.Discard, Version: "9.9.9"})
	require.NoError(t, cmd.Run(t.Context(), []string{name, "--version"}))
	assert.Contains(t, stdout.String(), "9.9.9")
}

func TestRoot(t *testing.T) {
	cmd := Root(Env{In: strings.NewReader(""), Out: io.Discard, Err: io.Discard, Version: "9.9.9"})
	assert.Equal(t, name, cmd.Name)
	assert.Equal(t, usage, cmd.Usage)
	require.Len(t, cmd.Flags, 3)
	assert.Equal(t, "log-format", cmd.Flags[0].Names()[0])
	assert.Equal(t, "log-level", cmd.Flags[1].Names()[0])
	assert.Equal(t, "stdio", cmd.Flags[2].Names()[0])
}

// The root command serves the streams that it was given, until the client goes.
func TestRootCommandServesTheStreams(t *testing.T) {
	for _, args := range [][]string{{name}, {name, "--stdio"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) { servesTheStreams(t, args) })
	}
}

func servesTheStreams(t *testing.T, args []string) {
	t.Helper()
	const request = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"capabilities":{}}}`
	stdin, client := io.Pipe()
	replies, stdout := io.Pipe()
	served := make(chan error, 1)
	go func() {
		served <- Root(Env{In: stdin, Out: stdout, Err: io.Discard, Version: "9.9.9"}).Run(t.Context(), args)
	}()

	_, err := fmt.Fprintf(client, "Content-Length: %d\r\n\r\n%s", len(request), request)
	require.NoError(t, err)
	reply := make([]byte, 4096)
	n, err := replies.Read(reply)
	require.NoError(t, err)
	assert.Contains(t, string(reply[:n]), "Content-Length")

	require.NoError(t, client.Close())
	go func() { _, _ = io.Copy(io.Discard, replies) }()
	require.NoError(t, <-served)
}

// runMain runs the program with one more command, and returns its exit codes and
// its log.
func runMain(t *testing.T, extra *cli.Command, args ...string) ([]int, string) {
	t.Helper()
	var logs bytes.Buffer
	var codes []int
	cmd := Root(Env{In: strings.NewReader(""), Out: io.Discard, Err: &logs, Version: "9.9.9"})
	cmd.Writer = io.Discard
	cmd.Commands = append(cmd.Commands, extra)
	app.Run(t.Context(), cmd, append([]string{name}, args...), func(code int) { codes = append(codes, code) })
	return codes, logs.String()
}

func TestUnknownLoggingValueStopsTheCommand(t *testing.T) {
	for _, tt := range []struct {
		name string
		env  string
		want error
		args []string
	}{
		{name: "level", args: []string{"--log-level", "debgu"}, want: log.ErrUnknownLevel},
		{name: "format", args: []string{"--log-format", "jsno"}, want: log.ErrUnknownFormat},
		{name: "level, environment", env: envPrefix + "LOG_LEVEL", want: log.ErrUnknownLevel},
		{name: "format, environment", env: envPrefix + "LOG_FORMAT", want: log.ErrUnknownFormat},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.env != "" {
				t.Setenv(tt.env, "bogus")
			}
			var hasRun bool
			speak := &cli.Command{Name: "speak", Action: func(context.Context, *cli.Command) error {
				hasRun = true
				return nil
			}}
			codes, logs := runMain(t, speak, append(tt.args, "speak")...)
			assert.Equal(t, []int{1}, codes)
			assert.Contains(t, logs, tt.want.Error())
			assert.False(t, hasRun)
		})
	}
}

func TestLoggingFlagsConfigureTheLogger(t *testing.T) {
	speak := &cli.Command{Name: "speak", Action: func(_ context.Context, c *cli.Command) error {
		app.GetLogger(c).Debug("spoken")
		return nil
	}}
	codes, logs := runMain(t, speak, "--log-level", "debug", "--log-format", "json", "speak")
	assert.Empty(t, codes)
	assert.Contains(t, logs, `"msg":"spoken"`)

	_, logs = runMain(t, speak, "speak")
	assert.Empty(t, logs)
}

// The root command takes no arguments, so a misspelled flag or a command that does not
// exist gives an error, and does not start a server.
func TestAnArgumentIsRefused(t *testing.T) {
	cmd := Root(Env{In: strings.NewReader(""), Out: io.Discard, Err: io.Discard, Version: "9.9.9"})
	require.ErrorIs(t, cmd.Run(t.Context(), []string{name, "serve"}), constants.ErrArguments)
}

// A client reads the output as messages, so an error of a flag writes nothing there.
func TestAWrongFlagLeavesTheOutputEmpty(t *testing.T) {
	var out, errs bytes.Buffer
	cmd := Root(Env{In: strings.NewReader(""), Out: &out, Err: &errs, Version: "9.9.9"})
	require.Error(t, cmd.Run(t.Context(), []string{name, "--bogus"}))
	assert.Empty(t, out.String())
}

// The program writes the completion script of a shell, which cli has off by default.
func TestRootWritesACompletionScript(t *testing.T) {
	var stdout bytes.Buffer
	cmd := Root(Env{In: strings.NewReader(""), Out: &stdout, Err: io.Discard, Version: "9.9.9"})
	require.NoError(t, cmd.Run(t.Context(), []string{name, "completion", "bash"}))
	assert.Contains(t, stdout.String(), name)
}
