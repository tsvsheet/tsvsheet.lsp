package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"

	app "github.com/gomatic/go-app"
	"github.com/gomatic/go-log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

func TestVersion(t *testing.T) {
	original := version
	t.Cleanup(func() { version = original })
	assert.Equal(t, "dev", version)

	version = "9.9.9"
	var stdout bytes.Buffer
	cmd := createApp(strings.NewReader(""), io.Discard, io.Discard)
	cmd.Writer = &stdout
	require.NoError(t, cmd.Run(t.Context(), []string{name, "--version"}))
	assert.Contains(t, stdout.String(), "9.9.9")
}

func TestCreateApp(t *testing.T) {
	cmd := createApp(strings.NewReader(""), io.Discard, io.Discard)
	assert.Equal(t, name, cmd.Name)
	assert.Equal(t, usage, cmd.Usage)
	require.Len(t, cmd.Flags, 2)
	assert.Equal(t, "log-format", cmd.Flags[0].Names()[0])
	assert.Equal(t, "log-level", cmd.Flags[1].Names()[0])
}

// The root command serves the streams that it was given, until the client goes.
func TestRootCommandServesTheStreams(t *testing.T) {
	const request = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"capabilities":{}}}`
	stdin, client := io.Pipe()
	replies, stdout := io.Pipe()
	served := make(chan error, 1)
	go func() { served <- createApp(stdin, stdout, io.Discard).Run(t.Context(), []string{name}) }()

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
	cmd := createApp(strings.NewReader(""), io.Discard, &logs)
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

// Ctrl-C and a plain kill both end the context of the running command.
func TestSignalsEndTheCommand(t *testing.T) {
	for _, tt := range []struct {
		name   string
		cause  string
		signal syscall.Signal
	}{
		{name: "SIGINT", signal: syscall.SIGINT, cause: "interrupt signal received"},
		{name: "SIGTERM", signal: syscall.SIGTERM, cause: "terminated signal received"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			wait := &cli.Command{Name: "wait", Action: func(ctx context.Context, _ *cli.Command) error {
				if err := syscall.Kill(os.Getpid(), tt.signal); err != nil {
					return err
				}
				<-ctx.Done()
				return ctx.Err()
			}}
			codes, logs := runMain(t, wait, "wait")
			assert.Equal(t, []int{1}, codes)
			assert.Contains(t, logs, tt.cause)
		})
	}
}

func TestMainRunsTheArguments(t *testing.T) {
	original := os.Args
	t.Cleanup(func() { os.Args = original })
	os.Args = []string{name, "--version"}
	assert.NotPanics(t, main)
}
