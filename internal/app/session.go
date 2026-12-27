package app

import (
	"context"
	"log/slog"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"

	"github.com/tsvsheet/tsvsheet.lsp/internal/constants"
)

// phase is a stage of the life of a session.
type phase int

const (
	// phaseNew waits for the initialize request.
	phaseNew phase = iota
	// phaseReady serves the document.
	phaseReady
	// phaseDown had the shutdown request, and waits for the exit notification.
	phaseDown
)

// methodName is the name of an LSP method.
type methodName string

// session is the life of one client connection, by the lifecycle rules of LSP.
//
// Contract:
//   - L1: before initialize, a request gets the error ServerNotInitialized.
//   - L2: after shutdown, and for a second initialize, a request gets InvalidRequest.
//   - L3: a request for a method that the server does not have gets MethodNotFound.
//   - L4: a notification that L1 to L3 refuse is dropped.
//   - L5: exit ends the connection. It is a failure if no shutdown came first.
//
// The connection calls the session for one message at a time, in the order of the
// client, so the session needs no lock.
type session struct {
	end   context.CancelCauseFunc
	phase phase
}

// newSession returns a session that calls end for the exit notification.
func newSession(end context.CancelCauseFunc) *session {
	return &session{end: end, phase: phaseNew}
}

// guard returns a handler that gives next only the messages that the session admits.
func (s *session) guard(next jsonrpc2.Handler) jsonrpc2.Handler {
	return func(ctx context.Context, req *jsonrpc2.Request) (any, error) {
		if err := s.admit(methodName(req.Method())); err != nil {
			return nil, err
		}
		return next(ctx, req)
	}
}

// admit moves the session to its next phase, or returns the error for a method that
// the phase does not permit.
func (s *session) admit(method methodName) error {
	switch {
	case method == protocol.MethodExit:
		s.exit()
		return jsonrpc2.ErrInvalidRequest // no handler runs for exit
	case s.phase == phaseNew && method != protocol.MethodInitialize:
		return jsonrpc2.NewError(jsonrpc2.ServerNotInitialized, "the server waits for initialize")
	case s.phase == phaseDown, s.phase == phaseReady && method == protocol.MethodInitialize:
		return jsonrpc2.NewError(jsonrpc2.InvalidRequest, "not permitted at this point of the session: "+string(method))
	case !isServed(method):
		return jsonrpc2.NewError(jsonrpc2.MethodNotFound, "method not found: "+string(method))
	}
	s.phase = after(s.phase, method)
	return nil
}

// after returns the phase that follows an admitted method.
func after(now phase, method methodName) phase {
	switch method {
	case protocol.MethodInitialize:
		return phaseReady
	case protocol.MethodShutdown:
		return phaseDown
	default:
		return now
	}
}

// exit ends the connection. The cause tells whether a shutdown came first.
func (s *session) exit() {
	switch s.phase {
	case phaseNew, phaseReady:
		s.end(constants.ErrExitEarly)
	case phaseDown:
		s.end(nil)
	}
}

// isServed reports whether the server type has a method. Its embedded interface is nil,
// so a call of any other method would panic.
func isServed(method methodName) bool {
	switch method {
	case protocol.MethodInitialize, protocol.MethodInitialized, protocol.MethodShutdown,
		protocol.MethodSetTrace,
		protocol.MethodTextDocumentDidOpen, protocol.MethodTextDocumentDidChange,
		protocol.MethodTextDocumentDidClose, protocol.MethodTextDocumentHover,
		protocol.MethodTextDocumentCodeAction, protocol.MethodTextDocumentCompletion:
		return true
	default:
		return false
	}
}

// tolerant returns a handler that logs the error of a notification and continues. The
// connection ends on such an error, and one bad message is no reason to end the session.
func tolerant(logger *slog.Logger, next jsonrpc2.Handler) jsonrpc2.Handler {
	return func(ctx context.Context, req *jsonrpc2.Request) (any, error) {
		method := string(append([]byte(nil), req.Method()...))
		result, err := next(ctx, req)
		if err == nil || req.IsCall() {
			return result, err
		}
		logger.DebugContext(ctx, "notification dropped", slog.String("method", method), slog.Any("error", err))
		return nil, nil
	}
}
