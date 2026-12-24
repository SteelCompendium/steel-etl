package site

import (
	"html"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// quotedScalars are the raw frontmatter shapes a plain quote trim reads wrongly.
var quotedScalars = []struct {
	name, raw, want string
}{
	{"plain, ending in a quoted word", `meaning "ice."`, `meaning "ice."`},
	{"single-quoted, ending in a quoted word", `'meaning "ice."'`, `meaning "ice."`},
	{"wholly in quote marks", `'"I know what you fear."'`, `"I know what you fear."`},
	{"doubled apostrophes", `'the dogs'' dog''s bone'''`, `the dogs' dog's bone'`},
	{"double-quoted escapes", `"\U0001D160 sing \"la\""`, "\U0001D160 sing \"la\""},
	{"quoted string starting with a link", `'[Might](a.md), or "less"'`, `[Might](a.md), or "less"`},
}

func TestParseFrontmatterField_QuotedValues(t *testing.T) {
	for _, tc := range quotedScalars {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseFrontmatterField("flavor: "+tc.raw, "flavor"); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Unquoted values are not typed by YAML: they come back as written.
func TestParseFrontmatterField_UnquotedAndMissing(t *testing.T) {
	for _, raw := range []string{"10", "true", "null", "[a, b]", "it's a: test # not a comment", ""} {
		if got := parseFrontmatterField("key: "+raw, "key"); got != raw {
			t.Errorf("parseFrontmatterField(%q) = %q, want it unchanged", raw, got)
		}
	}
	if got := parseFrontmatterField("key: x", "absent"); got != "" {
		t.Errorf("missing key = %q, want empty", got)
	}
	if got := parseFrontmatterList("key: x", "absent"); got != nil {
		t.Errorf("missing list = %q, want nil", got)
	}
	if got := parseFrontmatterList("key: [a, b]", "key"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("inline list = %q", got)
	}
}

// A value that only starts with a quoted word is not a quoted value: nothing
// after the closing mark may be dropped. synthAbilityFM builds such frontmatter
// from a raw book heading.
func TestScalarValue_TextAfterClosingQuoteIsKept(t *testing.T) {
	for _, raw := range []string{`"Fire" and "Ice"`, `'Tis the Ranger's Way`, `"Halt!" She Cried`} {
		if got := scalarValue(raw); got != raw {
			t.Errorf("scalarValue(%q) = %q, want it unchanged", raw, got)
		}
		card := renderAbilityCard(synthAbilityFM(&traitNode{name: raw}, false), "Text.", "")
		if want := ">" + html.EscapeString(raw) + "</h3>"; !strings.Contains(card, want) {
			t.Errorf("card for heading %q lost part of the name, want %q in:\n%s", raw, want, card)
		}
	}
}

func TestParseFrontmatterList_QuotedItems(t *testing.T) {
	block := "effects:"
	var want []string
	for _, tc := range quotedScalars {
		block += "\n    - " + tc.raw
		want = append(want, tc.want)
	}
	if got := parseFrontmatterList(block, "effects"); !reflect.DeepEqual(got, want) {
		t.Errorf("block list = %q, want %q", got, want)
	}

	inline := `effects: ['it''s, here', "say \"no\", ok", '"whole"', [x](u,v.md) and more, plain "q"]`
	want = []string{`it's, here`, `say "no", ok`, `"whole"`, `[x](u,v.md) and more`, `plain "q"`}
	if got := parseFrontmatterList(inline, "effects"); !reflect.DeepEqual(got, want) {
		t.Errorf("inline list = %q, want %q", got, want)
	}
}

// A quoted string that starts with a link also starts with "[" once decoded; it
// is a string, not an inline list, so joinField falls back to the whole value.
func TestParseFrontmatterList_QuotedLinkStringIsNotAList(t *testing.T) {
	fm := `skills: '[Nature](a.md), plus "one"'`
	if got := parseFrontmatterList(fm, "skills"); got != nil {
		t.Errorf("list = %q, want nil", got)
	}
	if got, want := joinField(fm, "skills"), `[Nature](a.md), plus "one"`; got != want {
		t.Errorf("joinField = %q, want %q", got, want)
	}
}

func TestTerrainStat_QuotedValues(t *testing.T) {
	fm := "stats:\n    - name: 'Hero''s Size'\n      value: 'one \"square\"'"
	if got, want := terrainStat(fm, "Hero's Size"), `one "square"`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestGenerateIndexes_TreasureCardKeepsClosingQuote(t *testing.T) {
	root := t.TempDir()
	leaf := filepath.Join(root, "treasure", "1st-echelon", "trinket")
	if err := os.MkdirAll(leaf, 0755); err != nil {
		t.Fatal(err)
	}
	item := "---\nflavor: 'A cloak named with a word meaning \"ice.\"'\nname: Color Cloak (Blue)\ntype: treasure\ntreasure_type: trinket\n---\n\nBody.\n"
	if err := os.WriteFile(filepath.Join(leaf, "color-cloak-blue.md"), []byte(item), 0644); err != nil {
		t.Fatal(err)
	}
	if _, errs := generateIndexesRecursive(root, root); len(errs) > 0 {
		t.Fatal(errs)
	}
	index := readFile(filepath.Join(leaf, "index.md"))
	if !strings.Contains(index, "meaning &#34;ice.&#34;</div>") {
		t.Errorf("card description lost its closing quote mark:\n%s", index)
	}
}

// The book prints a few ability names in quote marks. The data keeps them; the
// site shows the name without, and keeps a mark that only ends a name.
func TestDisplayedName_QuotedAbilityName(t *testing.T) {
	fm := "name: '\"Strike Now!\"'\ntype: ability"
	if got := parseFrontmatterField(fm, "name"); got != `"Strike Now!"` {
		t.Errorf("field = %q, want the quote marks kept", got)
	}

	page := string(injectH1([]byte("---\n" + fm + "\n---\n\nText.")))
	if !strings.Contains(page, "\n# Strike Now!\n") {
		t.Errorf("H1 should show the name without quote marks:\n%s", page)
	}
	if card := renderAbilityCard(fm, "Text.", ""); !strings.Contains(card, ">Strike Now!</h3>") {
		t.Errorf("card should show the name without quote marks:\n%s", card)
	}

	for raw, want := range map[string]string{
		`'The Word "Ice"'`:     `The Word "Ice"`,
		`'"Fire" and "Ice"'`:   `"Fire" and "Ice"`,
		`'Kit ("Strike Now")'`: `Kit ("Strike Now")`,
	} {
		page := string(injectH1([]byte("---\nname: " + raw + "\n---\n\nText.")))
		if !strings.Contains(page, "\n# "+want+"\n") {
			t.Errorf("name %s: want H1 %q, got:\n%s", raw, want, page)
		}
	}
}

func TestYamlScalar_EscapesBackslash(t *testing.T) {
	in := `a "b": c\`
	var got map[string]string
	if err := yaml.Unmarshal([]byte("title: "+yamlScalar(in)), &got); err != nil {
		t.Fatal(err)
	}
	if got["title"] != in {
		t.Errorf("round trip = %q, want %q", got["title"], in)
	}
}
