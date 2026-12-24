package content_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/pipeline"
)

// Links on the word "enhancement" (SC-772).
//
// rule.treasure/enhancement is the code of the Imbue Armor section, so a link to
// it on the word opens the armor rules even in weapon and implement text. The
// general rules on enhancements are the Imbue Treasure project's text: link the
// word to project/imbue-treasure.

// armorEnhancementLinkRe matches a link to Imbue Armor whose text has the word.
var armorEnhancementLinkRe = regexp.MustCompile(`(?i)\[[^\]]*\benhancements?\b[^\]]*\]\(scc[^)]*/rule\.treasure/enhancement[)#]`)

// armorEnhancementLinks reports, as "line: link", every such link.
func armorEnhancementLinks(body string) (issues []string) {
	for i, line := range strings.Split(body, "\n") {
		for _, m := range armorEnhancementLinkRe.FindAllString(line, -1) {
			issues = append(issues, fmt.Sprintf("%d: %s", i+1, m))
		}
	}
	return issues
}

func TestArmorEnhancementLinks(t *testing.T) {
	body := strings.Join([]string{
		"A [enhancement](scc.v1:mcdm.heroes.v1/rule.treasure/enhancement) here.",
		"**[Enhancements](scc:mcdm.heroes.v1/rule.treasure/enhancement):** there.",
		"[enhancement](scc.v1:mcdm.heroes.v1/project/imbue-treasure) and [Imbue Armor](scc.v1:mcdm.heroes.v1/rule.treasure/enhancement)",
	}, "\n")
	want := []string{
		"1: [enhancement](scc.v1:mcdm.heroes.v1/rule.treasure/enhancement)",
		"2: [Enhancements](scc:mcdm.heroes.v1/rule.treasure/enhancement)",
	}
	if got := armorEnhancementLinks(body); !reflect.DeepEqual(got, want) {
		t.Errorf("findings = %q, want %q", got, want)
	}
}

// The regression gate over the real book sources.
func TestArmorEnhancementLinks_RealCorpusIsClean(t *testing.T) {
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
		for _, is := range armorEnhancementLinks(string(data)) {
			t.Errorf("%s:%s", filepath.Base(path), is)
		}
	}
}

// Each of the three item types Imbue Treasure names has its own code, and so its
// own page. Codes are permalinks: the armor one keeps its old name.
func TestImbueItemTypeCodes_RealCorpus(t *testing.T) {
	path := filepath.Join("..", "..", "input", "heroes", "Draw Steel Heroes.md")
	if _, err := os.Stat(path); err != nil {
		t.Skip("skipping: heroes source not available")
	}
	result, err := pipeline.CollectSCCCodes(&pipeline.Config{}, path)
	if err != nil {
		t.Fatalf("collect %s: %v", path, err)
	}
	for _, id := range []string{"enhancement", "implement", "imbue-weapon"} {
		if code := "mcdm.heroes.v1/rule.treasure/" + id; !slices.Contains(result.Codes, code) {
			t.Errorf("code %s not collected", code)
		}
	}
}
