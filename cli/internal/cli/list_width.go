package cli

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/datapointchris/gotermstyle"
)

// listWidth is the number of columns a list table fits in: $COLUMNS where it is
// set, else the width the terminal reports, else 80. A row wider than the
// terminal wraps back to column 0 and breaks the table's alignment, so a long
// cell wraps inside its own column instead.
func listWidth() int {
	return gotermstyle.Columns()
}

// columnGap is the padding the list tables' tabwriter puts after each column.
const columnGap = 2

// minFreeTextWidth keeps a free-text column readable when the columns before
// it are unusually wide, at the cost of that row running past listWidth.
const minFreeTextWidth = 12

// leadingWidth is how many columns a table's cells take before its free-text
// columns: each column's widest cell, header included, plus the gap after it.
func leadingWidth(header []string, rows [][]string) int {
	total := 0
	for col, title := range header {
		widest := utf8.RuneCountInString(title)
		for _, row := range rows {
			widest = max(widest, utf8.RuneCountInString(row[col]))
		}
		total += widest + columnGap
	}
	return total
}

// cellWidth is the widest of values in runes, which is the width a tabwriter
// gives the column holding them.
func cellWidth(values ...string) int {
	widest := 0
	for _, value := range values {
		widest = max(widest, utf8.RuneCountInString(value))
	}
	return widest
}

// wrapCell breaks text into lines of at most width runes, between words where
// it can, and folds a word longer than width inside the column. It collapses
// the text onto one line first: scraped article titles carry the source page's
// newlines and tabs, which would otherwise break the tabwriter's alignment.
// Empty text is one empty line, so its row still prints.
func wrapCell(text string, width int) []string {
	width = max(width, 1)
	var lines []string
	var line []rune
	for _, field := range strings.Fields(text) {
		word := []rune(field)
		if len(line) > 0 && len(line)+1+len(word) <= width {
			line = append(append(line, ' '), word...)
			continue
		}
		if len(line) > 0 {
			lines = append(lines, string(line))
		}
		for len(word) > width {
			lines = append(lines, string(word[:width]))
			word = word[width:]
		}
		line = append([]rune(nil), word...)
	}
	if len(line) > 0 || len(lines) == 0 {
		lines = append(lines, string(line))
	}
	return lines
}

// oneLine is a cell that never wraps, for writeRow.
func oneLine(values ...string) [][]string {
	cells := make([][]string, len(values))
	for i, value := range values {
		cells[i] = []string{value}
	}
	return cells
}

// writeRow writes one table row to a tabwriter, each cell given as its lines.
// The row takes as many lines as its tallest cell. Every other cell is empty on
// the lines past its own, so a wrapped cell's continuation lines start under
// the cell rather than back at column 0.
func writeRow(w io.Writer, cells ...[]string) {
	height := 0
	for _, cell := range cells {
		height = max(height, len(cell))
	}
	parts := make([]string, len(cells))
	for line := range height {
		for i, cell := range cells {
			parts[i] = ""
			if line < len(cell) {
				parts[i] = cell[line]
			}
		}
		_, _ = fmt.Fprintln(w, strings.Join(parts, "\t"))
	}
}
