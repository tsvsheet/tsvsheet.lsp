// Package tsvsheetlsp is the module root for tsvsheet-lsp — the Language Server
// Protocol server for the .tsvt single-file spreadsheet. The runnable entry
// point is cmd/tsvsheet-lsp; all logic lives under internal/ (internal/command for
// the command line; internal/app for the session, the handlers, and the
// position↔cell mapping; internal/constants for the error sentinels).
//
// The server speaks LSP over stdio (JSON-RPC) and consumes the go-tsvsheet
// engine as its single source of semantics. It handles the messages of the editor
// one at a time, in their order. It publishes diagnostics on every change, and it
// answers hover, completion and code action requests.
package tsvsheetlsp
