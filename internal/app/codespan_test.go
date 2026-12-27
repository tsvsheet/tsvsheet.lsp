package app

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCodeSpan(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		value cellText
		want  string
	}{
		{name: "plain", value: "42", want: "`42`"},
		{name: "empty", value: "", want: "*(empty)*"},
		{name: "a backtick", value: "a`b", want: "``a`b``"},
		{name: "runs of backticks", value: "a``b`c", want: "```a``b`c```"},
		{name: "a backtick at an end", value: "`x", want: "`` `x ``"},
		{name: "a space at each end", value: " x ", want: "`  x  `"},
		{name: "a space at one end", value: " x", want: "` x`"},
		{name: "only spaces", value: "  ", want: "`  `"},
		{name: "line breaks and a TAB", value: "a\r\nb\nc\rd\te", want: "`a↵b↵c↵d⇥e`"},
		{name: "the limit", value: cellText(strings.Repeat("é", 200)), want: "`" + strings.Repeat("é", 200) + "`"},
		{name: "over the limit", value: cellText(strings.Repeat("é", 201)), want: "`" + strings.Repeat("é", 200) + "…`"},
	} {
		assert.Equal(t, tt.want, codeSpan(tt.value), tt.name)
	}
}

// FuzzCodeSpan reads the span back by the rule of CommonMark: the fence is the run of
// backticks at the start, and the span ends at the next run of that length.
func FuzzCodeSpan(f *testing.F) {
	for _, seed := range []string{"x", "`", "``", " ` ", "a`b``c", "\n", " x ", "  ", "  \f "} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		if value == "" {
			return
		}
		span := codeSpan(cellText(value))
		fence := span[:len(span)-len(strings.TrimLeft(span, "`"))]
		inner := strings.TrimSuffix(strings.TrimPrefix(span, fence), fence)
		require.NotContains(t, inner, "\n")
		require.NotContains(t, strings.ReplaceAll(" "+inner+" ", fence+"`", ""), fence)
		if strings.HasPrefix(inner, " ") && strings.HasSuffix(inner, " ") && strings.Trim(inner, " ") != "" {
			inner = inner[1 : len(inner)-1]
		}
		require.Equal(t, string(visible(shortened(cellText(value)))), inner)
	})
}
