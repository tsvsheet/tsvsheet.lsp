package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.lsp.dev/jsonrpc2"

	"github.com/tsvsheet/tsvsheet.lsp/internal/constants"
)

// editor is a client that reads and writes the wire itself, so a test sees the
// messages of the server in their order.
type editor struct {
	stdin  io.WriteCloser
	stdout *bufio.Reader
	served chan error
}

// message is one message in either direction.
type message struct {
	Error  *wireError      `json:"error,omitempty"`
	ID     *int            `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
}

type wireError struct {
	Message string        `json:"message"`
	Code    jsonrpc2.Code `json:"code"`
}

// start serves an editor that has sent nothing yet.
func start(t *testing.T) editor {
	t.Helper()
	stdin, toServer := io.Pipe()
	fromServer, stdout := io.Pipe()
	served := make(chan error, 1)
	go func() { served <- serve(t.Context(), newServer("9.9.9", discardLogger()), stdin, stdout) }()
	t.Cleanup(func() { _, _ = toServer.Close(), fromServer.Close() })
	return editor{stdin: toServer, stdout: bufio.NewReader(fromServer), served: served}
}

// ready serves an editor that has initialized the server.
func ready(t *testing.T) editor {
	t.Helper()
	e := start(t)
	reply := e.call(t, "initialize", `{"capabilities":{}}`)
	require.Nil(t, reply.Error)
	e.send(t, note("initialized", `{}`))
	return e
}

func note(method, params string) message {
	return message{Method: method, Params: json.RawMessage(params)}
}

func request(id int, method, params string) message {
	return message{ID: &id, Method: method, Params: json.RawMessage(params)}
}

// send writes the messages at once, so that the server has all of them before it
// answers the first.
func (e editor) send(t *testing.T, messages ...message) {
	t.Helper()
	var frames strings.Builder
	for _, m := range messages {
		body, err := json.Marshal(struct {
			Version string `json:"jsonrpc"`
			message
		}{Version: "2.0", message: m})
		require.NoError(t, err)
		_, _ = fmt.Fprintf(&frames, "Content-Length: %d\r\n\r\n%s", len(body), body)
	}
	go func() { _, _ = io.WriteString(e.stdin, frames.String()) }()
}

// next reads the next message of the server.
func (e editor) next(t *testing.T) message {
	t.Helper()
	got := make(chan message, 1)
	go func() {
		var m message
		if body, err := e.frame(); err == nil && json.Unmarshal(body, &m) == nil {
			got <- m
		}
	}()
	select {
	case m := <-got:
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("the server sent nothing")
		return message{}
	}
}

func (e editor) frame() ([]byte, error) {
	header, err := e.stdout.ReadString('\n')
	if err != nil {
		return nil, err
	}
	size, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(header, "Content-Length:")))
	if err != nil {
		return nil, err
	}
	if _, err = e.stdout.ReadString('\n'); err != nil {
		return nil, err
	}
	body := make([]byte, size)
	_, err = io.ReadFull(e.stdout, body)
	return body, err
}

func (e editor) call(t *testing.T, method, params string) message {
	t.Helper()
	e.send(t, request(1, method, params))
	return e.next(t)
}

// ended returns the result of serve.
func (e editor) ended(t *testing.T) error {
	t.Helper()
	select {
	case err := <-e.served:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("the server still runs")
		return nil
	}
}

const (
	hoverA1    = `{"textDocument":{"uri":"file:///a.tsvt"},"position":{"line":0,"character":0}}`
	openA1     = `{"textDocument":{"uri":"file:///a.tsvt","languageId":"tsvsheet","version":1,"text":"0\n"}}`
	closeA1    = `{"textDocument":{"uri":"file:///a.tsvt"}}`
	methodOpen = "textDocument/didOpen"
	methodHov  = "textDocument/hover"
)

func change(version int, text string) message {
	return note("textDocument/didChange", fmt.Sprintf(
		`{"textDocument":{"uri":"file:///a.tsvt","version":%d},"contentChanges":[{"text":%q}]}`, version, text,
	))
}

// TestEditsApplyInOrder: an editor sends an edit for each key, without a wait. The
// diagnostics come in the order of the edits, and a request sees each edit before it.
func TestEditsApplyInOrder(t *testing.T) {
	t.Parallel()
	const edits = 200
	e := ready(t)
	messages := []message{note(methodOpen, openA1)}
	for version := 2; version <= edits; version++ {
		text := fmt.Sprintf("%d\n", version)
		if version%2 == 1 {
			text = "=nope()\n"
		}
		messages = append(messages, change(version, text))
	}
	e.send(t, append(messages, request(7, methodHov, hoverA1))...)

	for version := 1; version <= edits; version++ {
		var published struct {
			Diagnostics []any
			Version     int
		}
		require.NoError(t, json.Unmarshal(e.next(t).Params, &published))
		require.Equal(t, version, published.Version)
		require.Len(t, published.Diagnostics, version%2*min(version-1, 1))
	}
	reply := e.next(t)
	require.Equal(t, 7, *reply.ID)
	assert.Contains(t, string(reply.Result), fmt.Sprintf("`%d`", edits))
}

// TestCloseClearsTheDiagnostics: the text is gone too, so a hover finds nothing.
func TestCloseClearsTheDiagnostics(t *testing.T) {
	t.Parallel()
	e := ready(t)
	e.send(t, note(methodOpen, openA1), note("textDocument/didClose", closeA1), request(2, methodHov, hoverA1))
	_ = e.next(t)
	assert.JSONEq(t, `{"uri":"file:///a.tsvt","diagnostics":[]}`, string(e.next(t).Params))
	assert.Equal(t, "null", string(e.next(t).Result))
}

func TestARequestBeforeInitializeIsRefused(t *testing.T) {
	t.Parallel()
	e := start(t)
	e.send(t, note(methodOpen, openA1))
	reply := e.call(t, methodHov, hoverA1)
	require.NotNil(t, reply.Error, "and the notification had no effect")
	assert.Equal(t, jsonrpc2.ServerNotInitialized, reply.Error.Code)
}

func TestInitializeComesOnce(t *testing.T) {
	t.Parallel()
	reply := ready(t).call(t, "initialize", `{"capabilities":{}}`)
	require.NotNil(t, reply.Error)
	assert.Equal(t, jsonrpc2.InvalidRequest, reply.Error.Code)
}

func TestARequestAfterShutdownIsRefused(t *testing.T) {
	t.Parallel()
	e := ready(t)
	require.Nil(t, e.call(t, "shutdown", `null`).Error)
	reply := e.call(t, methodHov, hoverA1)
	require.NotNil(t, reply.Error)
	assert.Equal(t, jsonrpc2.InvalidRequest, reply.Error.Code)
}

// TestUnknownMessagesDoNotEndTheSession: an editor sends messages that a server did not
// ask for, such as its configuration, and some clients send a wrong one.
func TestUnknownMessagesDoNotEndTheSession(t *testing.T) {
	t.Parallel()
	for _, method := range []string{"textDocument/definition", "textDocument/unheard"} {
		e := ready(t)
		reply := e.call(t, method, hoverA1)
		require.NotNil(t, reply.Error, method)
		assert.Equal(t, jsonrpc2.MethodNotFound, reply.Error.Code, method)
		e.send(t,
			note("workspace/didChangeConfiguration", `{"settings":{}}`),
			note("textDocument/didSave", closeA1),
			note("$/unheard", `{}`),
			note("$/setTrace", `{"value":"off"}`),
			note(methodOpen, `{"textDocument":7}`),
			note("$/cancelRequest", `{"id":{}}`),
			note("$/cancelRequest", `{"id":99}`),
			note(methodOpen, openA1),
		)
		assert.Equal(t, "textDocument/publishDiagnostics", e.next(t).Method, method)
		assert.Contains(t, string(e.call(t, methodHov, hoverA1).Result), "`0`", method)
	}
}

// TestExitEndsTheServer: the client can keep the streams open after exit, so the
// server does not wait for their end.
func TestExitEndsTheServer(t *testing.T) {
	t.Parallel()
	e := ready(t)
	require.Nil(t, e.call(t, "shutdown", `null`).Error)
	e.send(t, note("exit", `null`))
	require.NoError(t, e.ended(t))
}

func TestExitWithoutShutdownIsAFailure(t *testing.T) {
	t.Parallel()
	for name, e := range map[string]editor{"new": start(t), "ready": ready(t)} {
		e.send(t, note("exit", `null`))
		require.ErrorIs(t, e.ended(t), constants.ErrExitEarly, name)
	}
}

func TestTheEndOfTheInputEndsTheServer(t *testing.T) {
	t.Parallel()
	e := ready(t)
	require.NoError(t, e.stdin.Close())
	require.NoError(t, e.ended(t))
}

// TestEveryServedMethodHasAnImplementation: a method in the list without a method on the
// server type would call the nil interface and end the connection.
func TestEveryServedMethodHasAnImplementation(t *testing.T) {
	t.Parallel()
	for _, method := range []string{methodHov, "textDocument/codeAction", "textDocument/completion"} {
		params := strings.TrimSuffix(hoverA1, "}") +
			`,"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":0}},"context":{"diagnostics":[]}}`
		assert.Nil(t, ready(t).call(t, method, params).Error, method)
	}
}

// TestCancelledContextIsACleanEnd covers a signal while a session is open.
func TestCancelledContextIsACleanEnd(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	stdin, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })
	time.AfterFunc(10*time.Millisecond, cancel)
	require.NoError(t, serve(ctx, newServer("9.9.9", discardLogger()), stdin, io.Discard))
}
