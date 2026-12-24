package content

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func linkIssuesOf(body string) []string {
	var out []string
	for _, is := range ScanLinkBoundaries(body) {
		out = append(out, fmt.Sprintf("%d: %s", is.Line, is.Problem))
	}
	return out
}

func TestScanLinkBoundaries_BrokenLinks(t *testing.T) {
	const c = "(scc.v1:mcdm.heroes.v1/condition/prone)"
	cases := []struct {
		name string
		body string
		want []string
	}{
		{"starts mid-word", "You fall.\nThen l[and prone]" + c + ".", []string{`2: link starts mid-word: "l[and prone]"`}},
		{"comma inside, after a word", "M < WEAK[, prone]" + c, []string{`1: link starts mid-word: "WEAK[, prone]"`}},
		{"ends mid-word", "Smaller [bonus]" + c + "es apply.", []string{`1: link ends mid-word: "[bonus]es"`}},
		{"both edges", "un[link]" + c + "ed", []string{`1: link starts mid-word: "un[link]ed"`}},
		{"non-ASCII letter before", "é[prone]" + c, []string{`1: link starts mid-word: "é[prone]"`}},
		{"non-ASCII letter after", "[prone]" + c + "ß", []string{`1: link ends mid-word: "[prone]ß"`}},
		{"digit after", "[prone]" + c + "2", []string{`1: link ends mid-word: "[prone]2"`}},
		{"bare scc: link", "[bonus](scc:mcdm.heroes.v1/condition/prone)es", []string{`1: link ends mid-word: "[bonus]es"`}},
		{"later scheme version", "[bonus](scc.v2:mcdm.heroes.v1/condition/prone)es", []string{`1: link ends mid-word: "[bonus]es"`}},
		{"comma after a link", "[frightened]" + c + "[, prone]" + c, []string{`1: link text starts with a space or punctuation: "[, prone]"`}},
		{"leading space", "a [ prone]" + c, []string{`1: link text starts with a space or punctuation: "[ prone]"`}},
		{"leading semicolon, colon, full stop", "[; a]" + c + " [: b]" + c + " [. c]" + c, []string{
			`1: link text starts with a space or punctuation: "[; a]"`,
			`1: link text starts with a space or punctuation: "[: b]"`,
			`1: link text starts with a space or punctuation: "[. c]"`,
		}},
		{"trailing space", "[prone ]" + c + " creature", []string{`1: link text ends with a space: "[prone ]"`}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := linkIssuesOf(tc.body); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("findings = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestScanLinkBoundaries_LegitimateShapes(t *testing.T) {
	const c = "(scc.v1:mcdm.heroes.v1/class/fury)"
	cases := map[string]string{
		"possessive":            "[Fury]" + c + "'s rage, the [Fury]" + c + "’s rage",
		"hyphen":                "[Fury]" + c + "-like, non-[Fury]" + c,
		"dash":                  "[Fury]" + c + "—and more—[Fury]" + c,
		"emphasis markers":      "**[Fury]" + c + "** *[Fury]" + c + "* _[Fury]" + c + "_",
		"links side by side":    "[Fury]" + c + "[Fury]" + c,
		"punctuation around":    "([Fury]" + c + "), [Fury]" + c + ". |[Fury]" + c + "|",
		"not an scc link":       "see[this](https://example.com)page",
		"brackets in link text": "[Fury [1]]" + c,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if got := linkIssuesOf(body); len(got) != 0 {
				t.Errorf("expected no findings, got %q", got)
			}
		})
	}
}

// The regression gate over the real book sources.
func TestScanLinkBoundaries_RealCorpusIsClean(t *testing.T) {
	books, err := filepath.Glob(filepath.Join("..", "..", "input", "*", "*.md"))
	if err != nil {
		t.Fatalf("glob input: %v", err)
	}
	if len(books) == 0 {
		t.Skip("skipping: no book sources available")
	}
	for _, path := range books {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, is := range ScanLinkBoundaries(string(data)) {
			t.Errorf("%s:%d: %s", filepath.Base(path), is.Line, is.Problem)
		}
	}
}
