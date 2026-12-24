package content

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/context"
	"github.com/SteelCompendium/steel-etl/internal/parser"
)

// An ability's cost comes from its @cost annotation, else from the heading's
// trailing "(N Resource)" parenthetical (SC-753).
func TestAbilityParser_CostSources(t *testing.T) {
	tests := []struct {
		label, heading string
		extra          map[string]string // annotations beside @type
		want           any               // nil = no cost key
	}{
		{"heading only", "Call Forth (1+ Essence)", nil, "1+ Essence"},
		{"annotation only", "Call Forth", map[string]string{"cost": "3 Essence"}, "3 Essence"},
		{"annotation wins", "Call Forth (1+ Essence)", map[string]string{"cost": "3 Essence"}, "3 Essence"},
		{"empty annotation", "Call Forth (1+ Essence)", map[string]string{"cost": ""}, "1+ Essence"},
		{"neither", "Call Forth", nil, nil},
	}

	for _, tt := range tests {
		ann := map[string]string{"type": "ability"}
		for k, v := range tt.extra {
			ann[k] = v
		}
		section := &parser.Section{Heading: tt.heading, HeadingLevel: 6, Annotation: ann}
		ctx := context.NewContextStack(context.Metadata{"book": "mcdm.summoner.v1"})

		parsed, err := (&AbilityParser{}).Parse(ctx, section)
		if err != nil {
			t.Fatalf("%s: Parse failed: %v", tt.label, err)
		}
		if parsed.Frontmatter["name"] != "Call Forth" {
			t.Errorf("%s: name = %q, want Call Forth", tt.label, parsed.Frontmatter["name"])
		}
		got, has := parsed.Frontmatter["cost"]
		if has != (tt.want != nil) || got != tt.want {
			t.Errorf("%s: cost = %v (present=%v), want %v", tt.label, got, has, tt.want)
		}
	}
}

// The structured copy of an ability embedded in its feature carries the same
// name and cost as the standalone record.
func TestFeatureParser_EmbeddedAbilityHeadingCost(t *testing.T) {
	section := &parser.Section{
		Heading:      "Call Forth",
		HeadingLevel: 5,
		Annotation:   map[string]string{"type": "feature"},
		BodySource:   "You have the following ability.",
		Children: []*parser.Section{{
			Heading:      "Call Forth (1+ Essence)",
			HeadingLevel: 6,
			Annotation:   map[string]string{"type": "ability"},
		}},
	}
	ctx := context.NewContextStack(context.Metadata{"book": "mcdm.summoner.v1"})
	ctx.Push(2, context.Metadata{"type": "class", "id": "summoner"})

	parsed, err := (&FeatureParser{}).Parse(ctx, section)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	ability := parsed.Children["ability"]
	if ability == nil {
		t.Fatal("feature should embed its single ability")
	}
	if ability.Frontmatter["name"] != "Call Forth" || ability.Frontmatter["cost"] != "1+ Essence" {
		t.Errorf("name, cost = %v, %v; want Call Forth, 1+ Essence",
			ability.Frontmatter["name"], ability.Frontmatter["cost"])
	}
}

// Corpus guard: in the real books, no ability keeps a cost in its name or loses
// it on the way to `cost`. The patterns here are deliberately looser than
// costSuffixRe, so a cost shape the parser does not know yet fails this test.
func TestBookSources_AbilityHeadingCosts(t *testing.T) {
	books := []string{
		"../../input/heroes/Draw Steel Heroes.md",
		"../../input/monsters/Draw Steel Monsters.md",
		"../../input/beastheart/Draw Steel Beastheart.md",
		"../../input/summoner/Draw Steel Summoner.md",
	}
	numericSuffixRe := regexp.MustCompile(`\((\d[^()]*)\)\s*$`)

	checked := 0
	var walk func(path string, sections []*parser.Section)
	walk = func(path string, sections []*parser.Section) {
		for _, s := range sections {
			walk(path, s.Children)
			if s.Type() != "ability" {
				continue
			}
			ctx := context.NewContextStack(context.Metadata{})
			parsed, err := (&AbilityParser{}).Parse(ctx, s)
			if err != nil {
				t.Errorf("%s: %q: %v", path, s.Heading, err)
				continue
			}
			name, _ := parsed.Frontmatter["name"].(string)
			if numericSuffixRe.MatchString(name) {
				t.Errorf("%s: ability name still carries a cost: %q", path, name)
			}
			m := numericSuffixRe.FindStringSubmatch(s.Heading)
			if m == nil {
				continue
			}
			checked++
			if want := strings.TrimSpace(numericSuffixRe.ReplaceAllString(s.Heading, "")); name != want {
				t.Errorf("%s: %q: name = %q, want %q", path, s.Heading, name, want)
			}
			if cost, _ := parsed.Frontmatter["cost"].(string); cost != m[1] {
				t.Errorf("%s: %q: cost = %q, want %q", path, s.Heading, cost, m[1])
			}
		}
	}

	for _, path := range books {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Skipf("skipping corpus guard: %v", err)
		}
		doc, err := parser.ParseDocument(data)
		if err != nil {
			t.Fatalf("%s: ParseDocument failed: %v", path, err)
		}
		walk(path, doc.Sections)
	}
	if checked < 300 {
		t.Errorf("only %d ability headings with a cost were checked; the guard is not seeing the corpus", checked)
	}
}
