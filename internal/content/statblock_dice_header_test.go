package content

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/parser"
)

// diceHeaderFeature is a statblock ability headed like Laser Lancet (SC-751): a
// bold dice line instead of "**Power Roll + N:**".
func diceHeaderFeature(header string) string {
	return "> 🏹 **Laser Lancet (Signature Ability)**\n" +
		">\n" +
		"> | **Ranged, Strike, Weapon** | **Main action** |\n" +
		"> |----------------------------|----------------:|\n" +
		"> | **📏 Ranged 3** | **🎯 One creature or object** |\n" +
		">\n" +
		"> " + header + "\n" +
		">\n" +
		"> - **≤11:** 5 fire damage\n" +
		"> - **12-16:** 8 fire damage\n" +
		"> - **17+:** 11 fire damage\n" +
		">\n" +
		"> **Effect:** The target takes 2d10 + 5 damage.\n"
}

func TestParseStatblockFeatures_DiceHeader(t *testing.T) {
	cases := map[string]string{
		"plain":       "**2d10 + highest characteristic:**",
		"linked text": "**2d10 + [highest characteristic](scc.v1:mcdm.heroes.v1/rule.character/characteristic):**",
	}
	for name, header := range cases {
		t.Run(name, func(t *testing.T) {
			effects, _ := ParseStatblockFeatures(diceHeaderFeature(header))[0]["effects"].([]map[string]any)
			if len(effects) != 2 {
				t.Fatalf("effects = %v, want 2 entries (roll, Effect)", effects)
			}
			roll := effects[0]
			if roll["roll"] != "2d10 + highest characteristic" {
				t.Errorf("roll = %v", roll["roll"])
			}
			if roll["tier1"] != "5 fire damage" || roll["tier2"] != "8 fire damage" || roll["tier3"] != "11 fire damage" {
				t.Errorf("tiers = %v", roll)
			}
			if effects[1]["name"] != "Effect" || effects[1]["effect"] != "The target takes 2d10 + 5 damage." {
				t.Errorf("effects[1] = %v, want the Effect entry", effects[1])
			}
		})
	}
}

func TestDiceHeaderRoll_Rejects(t *testing.T) {
	for name, line := range map[string]string{
		"prose with dice":        "The target takes 2d10 + 5 damage.",
		"text before the bold":   "Roll **2d10 + 5:**",
		"labeled paragraph":      "**Effect:** The target takes 2d10 + 5 damage.",
		"text after the bold":    "**2d10 + 5:** fire damage",
		"two bold spans":         "**2d10 + 5** or **Special:**",
		"no colon":               "**2d10 + highest characteristic**",
		"colon outside the bold": "**2d10 + highest characteristic**:",
		"cost label":             "**2 Malice:**",
		"power roll header":      "**Power Roll + 2:**",
	} {
		if roll, ok := DiceHeaderRoll(line); ok {
			t.Errorf("%s: %q matched as roll %q", name, line, roll)
		}
	}
}

// Corpus guard: no statblock in the real books publishes a dice header as effect
// text, every dice header line in the sources ends up as a roll (one with no tier
// list after it would be dropped), and the two retainer abilities carry theirs.
func TestBookSources_StatblockDiceHeaders(t *testing.T) {
	books := []string{
		"../../input/heroes/Draw Steel Heroes.md",
		"../../input/monsters/Draw Steel Monsters.md",
		"../../input/beastheart/Draw Steel Beastheart.md",
		"../../input/summoner/Draw Steel Summoner.md",
	}
	bareHeaderRe := regexp.MustCompile(`^\*\*[^*]*\d+d\d+[^*]*\*\*:?$`)
	want := map[string]bool{"Laser Lancet": true, "Flashing Fangs": true}
	diceRe := regexp.MustCompile(`\d+d\d+\s*\+`)

	checked, headerLines, headedRolls := 0, 0, 0
	var walk func(path string, sections []*parser.Section)
	walk = func(path string, sections []*parser.Section) {
		for _, s := range sections {
			walk(path, s.Children)
			if s.Type() != "statblock" {
				continue
			}
			for _, block := range splitBlockquoteBlocks(s.FullBodySource()) {
				block = strings.TrimSpace(block)
				f := parseOneFeature(block)
				if f == nil {
					continue
				}
				checked++
				name, _ := f["name"].(string)
				effects, _ := f["effects"].([]map[string]any)
				// Dice in the title also make a dice roll; those are not from a header.
				title, _, _ := strings.Cut(block, "\n")
				for _, e := range effects {
					if roll, _ := e["roll"].(string); diceRe.MatchString(roll) && !diceRe.MatchString(title) {
						headedRolls++
					}
					if text, _ := e["effect"].(string); bareHeaderRe.MatchString(strings.TrimSpace(text)) {
						t.Errorf("%s: %s / %s: dice header published as effect text: %q", path, s.Heading, name, text)
					}
				}
				if !want[name] {
					continue
				}
				delete(want, name)
				if len(effects) != 2 {
					t.Errorf("%s: effects = %v, want 2 entries (roll, Effect)", name, effects)
					continue
				}
				roll := effects[0]
				if roll["roll"] != "2d10 + highest characteristic" {
					t.Errorf("%s: roll = %v", name, roll["roll"])
				}
				if roll["tier1"] == nil || roll["tier2"] == nil || roll["tier3"] == nil {
					t.Errorf("%s: missing tiers: %v", name, roll)
				}
				if effects[1]["name"] != "Effect" {
					t.Errorf("%s: effects[1] = %v, want the Effect entry", name, effects[1])
				}
			}
		}
	}
	for _, path := range books {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Skipf("skipping corpus guard: %v", err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if _, ok := DiceHeaderRoll(strings.TrimLeft(line, "> ")); ok {
				headerLines++
			}
		}
		doc, err := parser.ParseDocument(data)
		if err != nil {
			t.Fatalf("%s: ParseDocument failed: %v", path, err)
		}
		walk(path, doc.Sections)
	}
	for name := range want {
		t.Errorf("ability %q not found in any statblock", name)
	}
	if headedRolls != headerLines {
		t.Errorf("%d dice header lines in the sources but %d dice-headed rolls in statblocks: a header was dropped or is outside a statblock ability", headerLines, headedRolls)
	}
	if checked < 500 {
		t.Errorf("only %d statblock features checked; the guard is not seeing the corpus", checked)
	}
}
