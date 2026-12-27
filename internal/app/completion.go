package app

import (
	"strings"

	tsvsheet "github.com/tsvsheet/go-tsvsheet"
	"go.lsp.dev/protocol"
)

// Completion for the two identifier vocabularies a formula speaks: function
// names from the engine's own enumerable catalog (tsvsheet.Functions — the
// registry the evaluator dispatches on, so the offer cannot drift from what
// computes), and the sheet's declared value names after an `@` sigil
// (tsvsheet.Sheet.Names, SPECIFICATION §5.6). Only formula cells complete:
// a literal cell's text is data, and offering syntax inside data would teach
// the marker rule backwards.

// nameCharacters are the characters of a name after its first one (SPECIFICATION §5.6).
const nameCharacters = "_0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// completions answers a completion request at a position: `@`-names when the
// cursor follows a sigil, function names otherwise. It offers nothing outside a
// formula, before its `=`, or in a string.
func completions(text documentText, pos protocol.Position) []protocol.CompletionItem {
	typed := buildGridMap(text).typedAt(pos)
	switch {
	case !strings.HasPrefix(string(typed), "="), isInString(typed):
		return nil
	case isInName(typed):
		return nameItems(text, pos)
	default:
		return functionItems()
	}
}

// isInString reports whether the text ends inside a string literal. A quote in a
// string is written as two, so it does not change the parity.
func isInString(typed cellText) bool {
	return strings.Count(string(typed), `"`)%2 == 1
}

// isInName reports whether the text ends with a sigil, or with a part of a name after
// a sigil. That selects the name vocabulary over the function one.
func isInName(typed cellText) bool {
	return strings.HasSuffix(strings.TrimRight(string(typed), nameCharacters), "@")
}

// nameItems offers the sheet's declared value names, in binding order, each in
// its declared spelling. The cell being edited is blanked before the parse:
// at the very moment `@`-completion matters — right after the sigil is typed —
// that cell is a transient syntax error (`=@` alone does not parse), and the
// names live in OTHER cells — the edited one declares nothing for its own
// completion (TestCompletions_TheEditedCellsOwnErrorDoesNotBlock). A document
// unreadable beyond the edited cell offers nothing
// (TestCompletions_UnreadableDocumentOffersNoNames).
func nameItems(text documentText, pos protocol.Position) []protocol.CompletionItem {
	sheet, err := tsvsheet.ParseWith([]byte(blankFieldAt(text, pos)), tsvsheet.DefaultLimits())
	if err != nil {
		return nil
	}
	names := sheet.Names()
	items := make([]protocol.CompletionItem, len(names))
	for i, name := range names {
		items[i] = protocol.CompletionItem{
			Label:  name,
			Kind:   protocol.CompletionItemKindVariable,
			Detail: protocol.NewOptional("named value (SPECIFICATION §5.6)"),
		}
	}
	return items
}

// blankFieldAt returns the document with the TAB-separated field under pos
// emptied, every other byte — and so every other cell's declarations — left
// as written. The caller (completions) has already resolved pos to a grid
// cell, so the line and field indices hold by that check.
func blankFieldAt(text documentText, pos protocol.Position) documentText {
	grid := buildGridMap(text)
	addr, _ := grid.cellAt(pos)
	lines := strings.Split(string(text), "\n")
	cells := strings.Split(lines[pos.Line], "\t")
	cells[addr.Col] = ""
	lines[pos.Line] = strings.Join(cells, "\t")
	return documentText(strings.Join(lines, "\n"))
}

// functionItems offers every callable builtin from the engine's catalog. The
// meta function `named` is absent by the catalog's own contract — it is not
// callable, and offering it would teach the misplacement Check refuses.
func functionItems() []protocol.CompletionItem {
	fns := tsvsheet.Functions()
	items := make([]protocol.CompletionItem, len(fns))
	for i, fn := range fns {
		items[i] = protocol.CompletionItem{
			Label: string(fn),
			Kind:  protocol.CompletionItemKindFunction,
		}
	}
	return items
}
