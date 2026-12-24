package content

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/context"
	"github.com/SteelCompendium/steel-etl/internal/parser"
)

func pipeIssuesOf(body string) []string {
	var out []string
	for _, is := range ScanBrokenPipeTables(body) {
		out = append(out, fmt.Sprintf("%d: %s", is.Line, is.Problem))
	}
	return out
}

// The broken cases are the rows as the Monsters book had them before SC-748.
func TestScanBrokenPipeTables_BrokenRows(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "iron jaws: data row without its closing pipe",
			body: "> 🔳 **Iron Jaws (3 Malice)**\n" +
				">\n" +
				"> | **Area, Ranged, Weapon** |   **Maneuver** |\n" +
				"> |--------------------------|---------------:|\n" +
				"> | **📏 1 cube within 3**   | **🎯 Special** \n",
			want: []string{"5: table row is missing its closing `|`"},
		},
		{
			name: "net trap: header row without its opening pipe",
			body: "> 🔳 **Net Trap (3 Malice)**\n" +
				">\n" +
				">  **Area, Ranged, Weapon** |   **Maneuver** |\n" +
				"> |--------------------------|---------------:|\n" +
				"> | **📏 1 cube within 3**   | **🎯 Special** |\n",
			want: []string{"3: table row is missing its opening `|`"},
		},
		{
			name: "absence of all light: separator row without its closing pipe",
			body: "> | **-**          |          **-** |\n" +
				"> |----------------|---------------:\n" +
				"> | **📏 Special** | **🎯 Special** | \n",
			want: []string{"2: table row is missing its closing `|`"},
		},
		{
			name: "cell count differs from the separator row",
			body: "| a | b |\n|---|---|\n| c |\n| d | e | f |\n",
			want: []string{
				"3: table row has 1 cells, its separator row has 2",
				"4: table row has 3 cells, its separator row has 2",
			},
		},
		{
			name: "nested blockquote row without its opening pipe",
			body: "> > | a | b |\n> > |---|---|\n> >  c | d |\n",
			want: []string{"3: table row is missing its opening `|`"},
		},
		{
			name: "last line of the file without its closing pipe",
			body: "| a | b |\n|---|---|\n| c | d",
			want: []string{"3: table row is missing its closing `|`"},
		},
		{
			name: "bare quote line between the separator and the body row",
			body: "> | a | b |\n> |---|---|\n>\n> | c | d |\n",
			want: []string{"4: table rows have no valid separator row"},
		},
		{
			name: "separator row deleted",
			body: "> Effect text.\n>\n> | a | b |\n> | c | d |\n",
			want: []string{"3: table rows have no valid separator row"},
		},
		{
			name: "separator row without its inner pipe",
			body: "> | a | b |\n> |---   ---:|\n> | c | d |\n",
			want: []string{"1: table rows have no valid separator row"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pipeIssuesOf(tc.body); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("findings = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestScanBrokenPipeTables_LegitimateShapes(t *testing.T) {
	cases := map[string]string{
		"escaped pipe inside a cell": "| **1S**<br>Size | **5 \\| 5**<br>Stamina |\n" +
			"|----------------|------------------------:|\n",
		"annotation comment against a table": "<!-- @type: skill | @id: alchemy -->\n" +
			"| a | b |\n|---|---|\n| c | d |\n" +
			"<!-- @type: skill | @id: architecture | @group: crafting -->\n",
		"blockquoted table":           "> | a | b |\n> |:--|--:|\n> | c | d |\n>\n> Effect text.\n",
		"nested blockquote table":     "> > | a | b |\n> > |---|---|\n> > | c | d |\n",
		"prose containing a pipe":     "Choose fire | cold.\n\n| a | b |\n|---|---|\n\nOr acid | sonic.\n",
		"prose with a pipe, no table": "Choose fire | cold.\n\nOr acid | sonic.\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if got := pipeIssuesOf(body); len(got) != 0 {
				t.Errorf("expected no findings, got %q", got)
			}
		})
	}
}

// The regression gate over the real book sources.
func TestScanBrokenPipeTables_RealCorpusIsClean(t *testing.T) {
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
		for _, is := range ScanBrokenPipeTables(string(data)) {
			t.Errorf("%s:%d: %s", filepath.Base(path), is.Line, is.Problem)
		}
	}
}

// Each of the two abilities SC-748 broke must parse, from the real source, as one
// feature with its whole spec table and its effects.
func TestFeatureblockParser_SC748AbilitiesFromSource(t *testing.T) {
	data, err := os.ReadFile("../../input/monsters/Draw Steel Monsters.md")
	if err != nil {
		t.Skipf("skipping book-source test: %v", err)
	}
	doc, err := parser.ParseDocument(data)
	if err != nil {
		t.Fatalf("ParseDocument: %v", err)
	}

	cases := []struct{ block, ability, usage string }{
		{"Gnoll Malice", "Iron Jaws", "Maneuver"},
		{"Lizardfolk Malice", "Net Trap", "Maneuver"},
	}
	for _, tc := range cases {
		t.Run(tc.ability, func(t *testing.T) {
			var block *parser.Section
			for _, top := range doc.Sections {
				for _, sec := range top.AllSections() {
					if sec.Type() == "featureblock" && strings.HasPrefix(sec.Heading, tc.block+" (") {
						block = sec
					}
				}
			}
			if block == nil {
				t.Fatalf("featureblock %q not found", tc.block)
			}
			parsed, err := (&FeatureblockParser{}).Parse(context.NewContextStack(nil), block)
			if err != nil {
				t.Fatal(err)
			}

			features, _ := parsed.Frontmatter["features"].([]map[string]any)
			var matches []map[string]any
			for _, f := range features {
				name, _ := f["name"].(string)
				if strings.Contains(name, "📏") {
					t.Errorf("a table row was parsed as a feature: %q", name)
				}
				if name == tc.ability {
					matches = append(matches, f)
				}
			}
			if len(matches) != 1 {
				t.Fatalf("got %d features named %q, want 1", len(matches), tc.ability)
			}
			f := matches[0]

			if want := []string{"Area", "Ranged", "Weapon"}; !reflect.DeepEqual(f["keywords"], want) {
				t.Errorf("keywords = %v, want %v", f["keywords"], want)
			}
			usage, _ := f["usage"].(string)
			if linkDisplay(usage) != tc.usage {
				t.Errorf("usage = %q, want %q", usage, tc.usage)
			}
			if f["distance"] != "1 cube within 3" || f["target"] != "Special" {
				t.Errorf("distance = %v, target = %v", f["distance"], f["target"])
			}
			effects, _ := f["effects"].([]map[string]any)
			if len(effects) != 2 {
				t.Fatalf("effects = %v, want 2 entries", effects)
			}
			if effects[0]["name"] != "Effect" || effects[0]["tier1"] == nil || effects[0]["tier3"] != "No effect." {
				t.Errorf("first effect is missing its test tiers: %v", effects[0])
			}
			if effects[1]["name"] != "Effect" {
				t.Errorf("second effect = %v", effects[1])
			}
		})
	}
}
