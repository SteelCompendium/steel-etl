package content

import (
	"fmt"
	"regexp"
	"strings"
)

// Broken pipe tables (SC-748).
//
// An ability's keywords, usage, distance and target are a two-row pipe table, and
// one typo at the edge of a row publishes silently as a wrong ability. In the
// Monsters book:
//
//	> | **📏 1 cube within 3**   | **🎯 Special**
//
// Without its closing `|`, a row that ends in bold text looks like a feature
// title (sbTitleRe) and starts a new feature: Gnoll Malice's "Iron Jaws" split
// into an "Iron Jaws" with no effects and a second feature, named after the table
// cell, that held the real effect and test. And
//
//	>  **Area, Ranged, Weapon** |   **Maneuver** |
//
// the parsers recognise a table by its leading `|`, so the missing one on this
// header row turned Lizardfolk Malice's whole "Net Trap" table into effect text,
// leaving no keywords, usage, distance or target.
//
// The rows are only reported, not accepted: many places test for the leading `|`,
// and the md formats would still ship the row as written.

// pipeTableQuoteRe matches the blockquote prefix of a line, at any nesting depth.
var pipeTableQuoteRe = regexp.MustCompile(`^\s*(?:>\s*)*`)

// pipeTableCommentRe matches an HTML comment. Annotation comments
// (`<!-- @type: x | @id: y -->`) contain pipes and can sit directly against a
// table, but are not rows of it.
var pipeTableCommentRe = regexp.MustCompile(`<!--.*?-->`)

// pipeTableDelimiterRe matches one cell of a separator row (`---`, `---:`).
var pipeTableDelimiterRe = regexp.MustCompile(`^\s*:?-+:?\s*$`)

// PipeTableIssue is one malformed row or table.
type PipeTableIssue struct {
	Line    int // 1-based line number within the scanned body
	Problem string
}

type pipeTableRow struct {
	line           int
	cells          []string
	opened, closed bool // has its leading / trailing `|`
}

// ScanBrokenPipeTables reports pipe-table rows that lack an outer `|` or whose
// cell count differs from their separator row, and tables with no valid separator
// row. A table is a run of consecutive lines containing an unescaped `|`.
func ScanBrokenPipeTables(body string) []PipeTableIssue {
	var out []PipeTableIssue
	var run []pipeTableRow

	for i, raw := range strings.Split(body, "\n") {
		line := pipeTableCommentRe.ReplaceAllString(raw, "")
		line = strings.TrimSpace(pipeTableQuoteRe.ReplaceAllString(line, ""))

		parts := splitPipeCells(line)
		if len(parts) == 1 { // no pipe: the run, if any, has ended
			out = append(out, checkPipeTable(run)...)
			run = nil
			continue
		}
		row := pipeTableRow{line: i + 1, cells: parts}
		if row.opened = parts[0] == ""; row.opened {
			row.cells = row.cells[1:]
		}
		if row.closed = parts[len(parts)-1] == ""; row.closed {
			row.cells = row.cells[:len(row.cells)-1]
		}
		run = append(run, row)
	}
	return append(out, checkPipeTable(run)...)
}

// splitPipeCells splits a line on its unescaped pipes; `\|` stays in its cell.
func splitPipeCells(line string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '|':
			parts = append(parts, line[start:i])
			start = i + 1
		}
	}
	return append(parts, line[start:])
}

// checkPipeTable checks one run of pipe-bearing lines. A run without a valid
// separator row is reported once, at its first line that opens with `|`; with no
// such line it is prose and yields nothing.
func checkPipeTable(run []pipeTableRow) []PipeTableIssue {
	width := -1
	for _, row := range run {
		if isPipeSeparatorRow(row) {
			width = len(row.cells)
			break
		}
	}
	if width < 0 {
		for _, row := range run {
			if row.opened {
				return []PipeTableIssue{{Line: row.line, Problem: "table rows have no valid separator row"}}
			}
		}
		return nil
	}

	var out []PipeTableIssue
	report := func(line int, format string, args ...any) {
		out = append(out, PipeTableIssue{Line: line, Problem: fmt.Sprintf(format, args...)})
	}
	for _, row := range run {
		if !row.opened {
			report(row.line, "table row is missing its opening `|`")
		}
		if !row.closed {
			report(row.line, "table row is missing its closing `|`")
		}
		if len(row.cells) != width {
			report(row.line, "table row has %d cells, its separator row has %d", len(row.cells), width)
		}
	}
	return out
}

func isPipeSeparatorRow(row pipeTableRow) bool {
	for _, c := range row.cells {
		if !pipeTableDelimiterRe.MatchString(c) {
			return false
		}
	}
	return len(row.cells) > 0
}
