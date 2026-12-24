package cli

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestWrapCell_KeepsEveryWordInsideTheColumn(t *testing.T) {
	if got := wrapCell("\n\tRAG on   structured data\n", 60); !slices.Equal(got, []string{"RAG on structured data"}) {
		t.Errorf("wrapCell = %q, want the scraped newlines, tabs and runs collapsed onto one line", got)
	}

	title := "Designing Data-Intensive Applications: The Big Ideas Behind Reliable Systems"
	lines := wrapCell(title, 20)
	for _, line := range lines {
		if n := utf8.RuneCountInString(line); n > 20 {
			t.Errorf("line %q is %d runes, past the 20-rune column", line, n)
		}
	}
	if got := strings.Join(lines, " "); got != title {
		t.Errorf("wrapped lines rejoin as %q, want the title whole", got)
	}

	if got := wrapCell("abcdefghij", 4); !slices.Equal(got, []string{"abcd", "efgh", "ij"}) {
		t.Errorf("wrapCell = %q, want a word longer than the column folded inside it", got)
	}
}
