package content

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Links that cover part of a word (SC-705).
//
// Cross-reference links are typed into the book sources, and scripted passes have
// left some that split a word: `l[and prone](scc…)`, `[bonus](scc…)es`,
// `WEAK[, prone](scc…)`. The pages then underline a fragment, and every data
// format ships the same broken markup. The source is only reported, never
// rewritten; see docs/linking-guide.md.

// sccLinkRe matches a markdown link to an SCC code. The text may hold one level
// of square brackets.
var sccLinkRe = regexp.MustCompile(`\[((?:[^\[\]]|\[[^\[\]]*\])*)\]\(scc(?:\.v\d+)?:[^)]*\)`)

// LinkBoundaryIssue is one link whose edges do not fall between words.
type LinkBoundaryIssue struct {
	Line    int // 1-based line number within the scanned body
	Problem string
}

// ScanLinkBoundaries reports SCC links that start or end inside a word, or whose
// text begins with a space or with `,;:.`, or ends with a space. Each link is
// reported once.
func ScanLinkBoundaries(body string) []LinkBoundaryIssue {
	var out []LinkBoundaryIssue
	for i, line := range strings.Split(body, "\n") {
		for _, m := range sccLinkRe.FindAllStringSubmatchIndex(line, -1) {
			text := line[m[2]:m[3]]
			head := line[:m[0]]
			head = head[len(strings.TrimRightFunc(head, isWordRune)):]
			tail := line[m[1]:]
			tail = tail[:len(tail)-len(strings.TrimLeftFunc(tail, isWordRune))]

			first, _ := utf8.DecodeRuneInString(text)
			last, _ := utf8.DecodeLastRuneInString(text)
			var problem string
			switch {
			case head != "":
				problem = "link starts mid-word"
			case tail != "":
				problem = "link ends mid-word"
			case unicode.IsSpace(first) || strings.ContainsRune(",;:.", first):
				problem = "link text starts with a space or punctuation"
			case unicode.IsSpace(last):
				problem = "link text ends with a space"
			default:
				continue
			}
			out = append(out, LinkBoundaryIssue{
				Line:    i + 1,
				Problem: fmt.Sprintf(`%s: "%s[%s]%s"`, problem, head, text, tail),
			})
		}
	}
	return out
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
