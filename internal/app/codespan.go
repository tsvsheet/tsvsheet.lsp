package app

import "strings"

// spanLimit is the most characters of a value that a hover shows. A formula can read
// a range of a million cells, and a hover is a small window.
const spanLimit = 200

// emptySpan stands for the empty value, for which Markdown has no code span.
const emptySpan = "*(empty)*"

// codeSpan returns a value as an inline code span of Markdown, so that the editor shows
// the value and does not read it as Markdown.
//
// Contract:
//   - H1: the fence is longer than each run of backticks in the value.
//   - H2: the span is one line. A line break shows as ↵, and a TAB as ⇥.
//   - H3: a value of more than spanLimit characters ends with an ellipsis.
func codeSpan(value cellText) string {
	if value == "" {
		return emptySpan
	}
	text := visible(shortened(value))
	fence := strings.Repeat("`", longestRun(text)+1)
	if needsPadding(text) {
		return fence + " " + string(text) + " " + fence
	}
	return fence + string(text) + fence
}

// needsPadding reports whether Markdown would read an end of the value as a part of the
// fence, or remove a space at each end. A span with a space at each end loses these two.
func needsPadding(value cellText) bool {
	text := string(value)
	if strings.Trim(text, "`") != text {
		return true
	}
	return strings.HasPrefix(text, " ") && strings.HasSuffix(text, " ") && strings.Trim(text, " ") != ""
}

// shortened cuts a value to spanLimit characters.
func shortened(value cellText) cellText {
	runes := []rune(string(value))
	if len(runes) <= spanLimit {
		return value
	}
	return cellText(runes[:spanLimit]) + "…"
}

// visible replaces the characters that would end the line of a span.
func visible(value cellText) cellText {
	return cellText(strings.NewReplacer("\r\n", "↵", "\n", "↵", "\r", "↵", "\t", "⇥").Replace(string(value)))
}

// longestRun returns the length of the longest run of backticks.
func longestRun(value cellText) int {
	longest, run := 0, 0
	for _, r := range string(value) {
		if r != '`' {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	return longest
}
