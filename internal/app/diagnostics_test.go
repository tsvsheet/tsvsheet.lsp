package app

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tsvsheet "github.com/tsvsheet/go-tsvsheet"
	"go.lsp.dev/protocol"
)

func TestDiagnoseSyntaxError(t *testing.T) {
	t.Parallel()
	want, must := assert.New(t), require.New(t)

	// B2 (row 1, col 1) holds a formula the engine rejects.
	diags := diagnose("a\tb\n1\t=1+\n")
	must.Len(diags, 1)

	d := diags[0]
	want.Equal(protocol.DiagnosticSeverityError, d.Severity)
	want.Equal(protocol.NewOptional(diagnosticSource), d.Source)
	want.Equal(protocol.String("syntax error in formula: =1+"), d.Message)
	want.Equal(protocol.Range{
		Start: protocol.Position{Line: 1, Character: 2},
		End:   protocol.Position{Line: 1, Character: 5},
	}, d.Range)
}

func TestDiagnoseMultipleSyntaxErrors(t *testing.T) {
	t.Parallel()
	// Every offending cell is reported, not only the first the whole-sheet
	// parse would reject.
	diags := diagnose("=1+\t=*\n")
	assert.New(t).Len(diags, 2)
}

func TestDiagnoseReadError(t *testing.T) {
	t.Parallel()
	want, must := assert.New(t), require.New(t)

	// A single row past the engine's 1 MiB scan bound fails to parse with
	// ErrReadInput — a whole-document read error, not a per-cell syntax error.
	// It must surface as one visible diagnostic, never be silently dropped by
	// the per-cell fallback (each field parses fine on its own).
	oversized := documentText(strings.Repeat("x", (1<<20)+1) + "\n")
	diags := diagnose(oversized)
	must.Len(diags, 1)

	d := diags[0]
	want.Equal(protocol.DiagnosticSeverityError, d.Severity)
	want.Equal(protocol.NewOptional(diagnosticSource), d.Source)
	msg, ok := d.Message.(protocol.String)
	must.True(ok)
	want.True(strings.HasPrefix(string(msg), readMessage))
	want.Equal(protocol.Range{}, d.Range)
}

func TestDiagnoseCheckFinding(t *testing.T) {
	t.Parallel()
	want, must := assert.New(t), require.New(t)

	// A comment line shifts the grid; the unknown function lands on document
	// line 1, column 1.
	diags := diagnose("# header\nx\t=BADFUNC(1)\n")
	must.Len(diags, 1)

	d := diags[0]
	want.Equal(protocol.DiagnosticSeverityWarning, d.Severity)
	want.Equal(protocol.String("unknown function: BADFUNC"), d.Message)
	want.Equal(uint32(1), d.Range.Start.Line)
	want.Equal(uint32(2), d.Range.Start.Character)
}

func TestDiagnoseCleanSheet(t *testing.T) {
	t.Parallel()
	diags := diagnose("1\t2\n=A1\t=B1\n")
	assert.New(t).Empty(diags)
}

func TestIsFormulaSyntaxError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		field cellText
		want  bool
	}{
		{name: "bad formula", field: "=1+", want: true},
		{name: "valid formula", field: "=SUM(A1:A2)", want: false},
		{name: "literal", field: "hello", want: false},
		{name: "empty", field: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.New(t).Equal(tt.want, isFormulaSyntaxError(tt.field))
		})
	}
}

func TestSeverityOf(t *testing.T) {
	t.Parallel()
	want := assert.New(t)
	want.Equal(protocol.DiagnosticSeverityError, severityOf(fatalFlag(true)))
	want.Equal(protocol.DiagnosticSeverityWarning, severityOf(fatalFlag(false)))
}

func TestCheckDiagnosticInvalidCellDegradesToOrigin(t *testing.T) {
	t.Parallel()
	// Check guarantees a valid A1 cell; a hypothetical malformed cell must not
	// drop the finding — it degrades to the document origin.
	m := buildGridMap("x\ty")
	d := m.checkDiagnostic(tsvsheet.Diagnostic{Cell: "not-a-cell", Message: "boom", IsFatal: true})
	want := assert.New(t)
	want.Equal(protocol.String("boom"), d.Message)
	want.Equal(protocol.DiagnosticSeverityError, d.Severity)
	want.Equal(uint32(0), d.Range.Start.Line)
}

// TestErrSyntaxIsWhatRoutesToPerCellPinpointing asserts the sentinel this
// package branches on, with errors.Is, rather than trusting that the branch it
// selects happens to be reached. The routing is the whole design: a syntax
// error means "some cell is broken", and only a per-cell pass can say WHICH —
// a whole-document parse reports the first and stops, so an author fixing a
// sheet would learn about their mistakes one round-trip at a time.
func TestErrSyntaxIsWhatRoutesToPerCellPinpointing(t *testing.T) {
	t.Parallel()
	_, err := tsvsheet.Parse([]byte("=1+\n"))

	require.Error(t, err)
	assert.ErrorIs(t, err, tsvsheet.ErrSyntax, "a bad formula is a syntax error, matchable as one")

	_, clean := tsvsheet.Parse([]byte("1\t2\n"))
	assert.NotErrorIs(t, clean, tsvsheet.ErrSyntax)
}

// TestSyntaxDiagnosticsReportsEveryOffendingCellNotOnlyTheFirst pins why each
// cell is compiled in isolation, exactly as the engine compiles them. Reporting
// only the cell the whole-sheet parse tripped on would make fixing a sheet an
// iterative guessing game.
func TestSyntaxDiagnosticsReportsEveryOffendingCellNotOnlyTheFirst(t *testing.T) {
	t.Parallel()
	diags := diagnose("=1+\t=2*\t=ok\n")

	require.Len(t, diags, 2, "both broken cells are reported: %v", diags)
	assert.NotEqual(t, diags[0].Range, diags[1].Range, "each at its own cell")
}

// TestDiagnoseNamedValueVerdicts pins the 023 seam in the editor: the
// engine's naming verdicts surface as diagnostics on their cells, so an
// editor cannot silently lose the feature's findings.
func TestDiagnoseNamedValueVerdicts(t *testing.T) {
	t.Parallel()

	diags := diagnose("=1 |@ named(X)\t=2 |@ named(x)\t=@Missing\n")
	messages := make([]protocol.InlayHintTooltip, 0, len(diags))
	for _, d := range diags {
		messages = append(messages, d.Message)
	}
	assert.Contains(t, messages, protocol.String("name x is already bound at A1"))
	assert.Contains(t, messages, protocol.String("unknown name: @Missing"))
	assert.Contains(t, messages, protocol.String("name X is bound but never used"))

	assert.Empty(t, diagnose("=0.08 |@ named(Rate)\t=@Rate * 100\n"),
		"the canonical named sheet is clean")
}

// TestDiagnoseDirective: a view directive has no cell, so its finding covers its line,
// and not the cell A1.
func TestDiagnoseDirective(t *testing.T) {
	t.Parallel()
	for before, line := range map[documentText]uint32{"": 0, "1\n": 1} {
		diags := diagnose(before + "#.header\t😀nope(1)\n2\n")
		require.Len(t, diags, 1)
		assert.Equal(t, protocol.Range{
			Start: protocol.Position{Line: line, Character: 0},
			End:   protocol.Position{Line: line, Character: 18},
		}, diags[0].Range)
	}
}
