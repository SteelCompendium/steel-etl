package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pantherCompanionBody is the verbatim base region (table + abilities, no
// advancement section) of a generated companion leaf body.
const pantherCompanionBody = `| Animal, Companion |           -           |                        Level 1                        |          -          |            -             |
|:-----------------:|:---------------------:|:-----------------------------------------------------:|:-------------------:|:------------------------:|
|  **1M**<br>Size   |    **7**<br>Speed     |                **= yours**<br>Stamina                 | **1**<br>Stability  | **1 + M**<br>Free Strike |
| **—**<br>Immunity | **Climb**<br>Movement | **[Sneak](../../../skill/intrigue/sneak.md)**<br>Skills |                     |                          |
|  **+2**<br>Might  |   **+2**<br>Agility   |                   **−1**<br>Reason                    | **+2**<br>Intuition |    **+1**<br>Presence    |

## Pounce {data-scc="mcdm.beastheart.v1/feature.ability.companion.beastheart.panther.level-1/pounce"}

*The panther bunches up, then uncoils into a deadly leap.*

| **Companion, Melee, Weapon** |     **Maneuver** |
|------------------------------|-----------------:|
| **📏 Melee 1**               | **🎯 One enemy** |

**Effect:** The target takes damage equal to 3 + the panther's Might score.

**Spend 1 Ferocity:** The panther can jump up to a number of squares equal to their speed.

## Mighty Spring {data-scc="mcdm.beastheart.v1/feature.companion.beastheart.panther.level-1/mighty-spring"}

Whenever the panther takes the Advance move action, they can jump up to a number of squares equal to their speed.`

// pantherCompanionFM is the frontmatter a generated panther leaf carries.
const pantherCompanionFM = `name: Panther
level: 1
companion: panther
type: statblock
scc: mcdm.beastheart.v1/monster.companion.beastheart.statblock/panther
organization: Companion
keywords:
    - Animal
    - Companion
size: 1M
speed: 7
stamina: = yours
stability: 1
free_strike: 1 + M
movement: Climb
skills:
    - Sneak
might: 2
agility: 2
reason: -1
intuition: 2
presence: 1`

func TestCompanionFeatures_Panther(t *testing.T) {
	feats := companionFeatures(pantherCompanionBody)
	if len(feats) != 2 {
		t.Fatalf("features = %d, want 2", len(feats))
	}
	pounce := feats[0]
	if pounce.Name != "Pounce" || pounce.Action != "maneuver" || pounce.Kind != "ability" {
		t.Errorf("pounce name/action/kind = %q/%q/%q", pounce.Name, pounce.Action, pounce.Kind)
	}
	if strings.Join(pounce.Keywords, ",") != "Companion,Melee,Weapon" {
		t.Errorf("pounce keywords = %v", pounce.Keywords)
	}
	if pounce.Distance != "Melee 1" || pounce.Target != "One enemy" {
		t.Errorf("pounce dist/target = %q/%q", pounce.Distance, pounce.Target)
	}
	// The italic flavor line above the spec table is not an effects entry.
	if len(pounce.Effects) != 2 {
		t.Fatalf("pounce effects = %+v, want 2 entries (Effect, Spend enhancement)", pounce.Effects)
	}
	if pounce.Effects[0].Name != "Effect" {
		t.Errorf("pounce effects[0] = %+v, want the Effect entry", pounce.Effects[0])
	}
	if !strings.Contains(pounce.Effects[1].Cost, "Spend 1 Ferocity") {
		t.Errorf("pounce effects[1] = %+v, want the Spend cost entry", pounce.Effects[1])
	}
	spring := feats[1]
	if spring.Name != "Mighty Spring" || spring.Kind != "passive" || spring.Body == "" {
		t.Errorf("mighty spring = %+v", spring)
	}
}

func TestBuildCompanionStatblockIsland_Panther(t *testing.T) {
	d := buildCompanionStatblockIsland(pantherCompanionFM, pantherCompanionBody)
	if d.Name != "Panther" || d.ID != "panther" {
		t.Errorf("name/id = %q/%q", d.Name, d.ID)
	}
	if d.Eyebrow != "Animal, Companion" || d.Level != "1" {
		t.Errorf("eyebrow/level = %q/%q", d.Eyebrow, d.Level)
	}
	// The shared builder would say "Companion"; the card has no kind eyebrow.
	if d.KindNoun != "" {
		t.Errorf("kindNoun = %q, want empty", d.KindNoun)
	}
	if d.Role != "Companion" || d.RoleKey != "leader" {
		t.Errorf("role/roleKey = %q/%q, want Companion/leader", d.Role, d.RoleKey)
	}
	if d.EV != "" {
		t.Errorf("ev = %q, want empty", d.EV)
	}
	if len(d.Defenses) != 5 || d.Defenses[0].V != "1M" || d.Defenses[2].V != "= yours" {
		t.Fatalf("defenses = %+v", d.Defenses)
	}
	if d.Meta.Movement != "Climb" || d.Meta.Immunity != "—" || d.Meta.Weakness != "—" || d.Meta.Captain.Label != "Skills" {
		t.Errorf("meta = %+v", d.Meta)
	}
	if d.Meta.Captain.Value != "[Sneak](../../../skill/intrigue/sneak.md)" {
		t.Errorf("skills value = %q", d.Meta.Captain.Value)
	}
	wantChars := map[string]string{"Might": "+2", "Reason": "-1", "Presence": "+1"}
	for _, c := range d.Characteristics {
		if w, ok := wantChars[c.L]; ok && c.V != w {
			t.Errorf("char %s = %q, want %q", c.L, c.V, w)
		}
	}
	if len(d.Features) != 2 {
		t.Fatalf("features = %d, want 2", len(d.Features))
	}
	if d.Features[0].Name != "Pounce" || d.Features[1].Name != "Mighty Spring" {
		t.Errorf("feature names = %q / %q", d.Features[0].Name, d.Features[1].Name)
	}
}

func TestBuildCompanionStatblockPage_Panther(t *testing.T) {
	page := "---\n" + pantherCompanionFM + `
---

# Panther

---

` + pantherCompanionBody + `

## Panther Advancement Features {data-scc="mcdm.beastheart.v1/monster.companion.beastheart.advancement-features/panther"}

### Cat and Mouse {data-scc="mcdm.beastheart.v1/feature.companion.beastheart.panther.level-3/cat-and-mouse"}

Whenever the panther makes a strike while rampaging, the panther can knock the target prone.`

	statblockFeatureCache = map[string][]sbFeature{}
	companionStatblockCache = map[string]sbIsland{}

	out, ok := buildCompanionStatblockPage([]byte(page))
	if !ok {
		t.Fatal("buildCompanionStatblockPage returned ok=false for a companion page")
	}
	s := string(out)
	if !strings.Contains(s, `class="sb-wrap"`) || strings.Contains(s, "<br>Size") {
		t.Errorf("expected .sb-wrap card and no raw stat table; got:\n%s", s)
	}
	if !strings.HasPrefix(s, "---\n") || !strings.Contains(s, "type: statblock") {
		t.Error("frontmatter not preserved verbatim")
	}
	if !strings.Contains(s, "## Panther Advancement Features") || !strings.Contains(s, "### Cat and Mouse") {
		t.Error("advancement-features section was dropped")
	}
	if _, hit := companionStatblockCache["mcdm.beastheart.v1/monster.companion.beastheart.statblock/panther"]; !hit {
		t.Error("companion island not cached by scc")
	}
}

// SC-779: the italic line under an ability's name is its flavor line. The card
// prints it as the class ability cards do, without stars and above the keywords.
func TestBuildCompanionStatblockPage_FlavorLine(t *testing.T) {
	const plain = "The panther bunches up, then uncoils into a deadly leap."
	const linked = "The [panther](../../../rule/panther.md) bunches up, then uncoils."
	for name, tc := range map[string]struct{ source, want string }{
		"plain": {plain, plain},
		"with a link": {linked, `The <a class="sb-term" href="` + cardHref("../../../rule/panther.md") +
			`">panther</a> bunches up, then uncoils.`},
	} {
		body := strings.Replace(pantherCompanionBody, plain, tc.source, 1)
		out, ok := buildCompanionStatblockPage([]byte("---\n" + pantherCompanionFM + "\n---\n\n" + body))
		if !ok {
			t.Fatalf("%s: not treated as a companion page", name)
		}
		s := string(out)
		flavor := `<p class="sc-ability__flavor">` + tc.want + `</p>`
		if n := strings.Count(s, flavor); n != 1 {
			t.Errorf("%s: %q found %d times, want once:\n%s", name, flavor, n, s)
			continue
		}
		if strings.Contains(s, "*The") || strings.Contains(s, ".*") {
			t.Errorf("%s: literal asterisks left in the card:\n%s", name, s)
		}
		if strings.Index(s, flavor) > strings.Index(s, `<div class="sb__ku">`) {
			t.Errorf("%s: flavor line is not above the keywords:\n%s", name, s)
		}
	}
}

// flavorTestTable is a feature's 2x2 keyword table.
const flavorTestTable = "| **Melee** | **Maneuver** |\n|---|---:|\n| **📏 Melee 1** | **🎯 One enemy** |"

// Only a wholly italic paragraph above a feature's keyword table, with nothing
// before it, is a flavor line. Anything else prints where and as it did before,
// except that a line opening with "* " is a list item.
func TestParseStatblockIslandFeature_NotAFlavorLine(t *testing.T) {
	const table = flavorTestTable
	for name, tc := range map[string]struct{ body, want string }{
		"trait without a table": {"*It watches.*",
			`<p class="sb__feat-body">*It watches.*</p>`},
		"after an effect": {table + "\n\n**Effect:** Damage.\n\n*It watches.*",
			`<p class="sb__feat-trailing">*It watches.*</p>`},
		"between the table and an effect": {table + "\n\n*It watches.*\n\n**Effect:** Damage.",
			`<p class="sb__feat-trailing">*It watches.*</p>`},
		"space inside the stars": {"* a *\n\n" + table,
			`<div class="sb__feat-trailing"><ul><li>a *</li></ul></div>`},
		"after prose above the table": {"It waits.\n\n*It watches.*\n\n" + table,
			`<p class="sb__feat-trailing">*It watches.*</p>`},
		"two italic runs": {"*One* and *two*\n\n" + table,
			`<p class="sb__feat-trailing">*One* and *two*</p>`},
		"italic then bold": {"*One* and **two**\n\n" + table,
			`<p class="sb__feat-trailing">*One* and <b>two</b></p>`},
		"bullet ending in italics": {"* one *two*\n\n" + table,
			`<div class="sb__feat-trailing"><ul><li>one *two*</li></ul></div>`},
	} {
		f, ok := parseStatblockIslandFeature("• **Watcher**\n\n" + tc.body)
		if !ok {
			t.Fatalf("%s: not parsed", name)
		}
		got := renderStatblockFeature(f)
		if strings.Contains(got, "sc-ability__flavor") || strings.Count(got, tc.want) != 1 {
			t.Errorf("%s: want %q once and no flavor line:\n%s", name, tc.want, got)
		}
	}
}

// A flavor line may hold bold, and a second italic paragraph above the table
// does not replace the first.
func TestParseStatblockIslandFeature_FlavorLineEdges(t *testing.T) {
	for name, tc := range map[string]struct {
		body  string
		wants []string
	}{
		"bold inside": {"*a **b** c*\n\n" + flavorTestTable,
			[]string{`<p class="sc-ability__flavor">a <b>b</b> c</p>`}},
		"second italic paragraph": {"*One.*\n\n*Two.*\n\n" + flavorTestTable,
			[]string{`<p class="sc-ability__flavor">One.</p>`, `<p class="sb__feat-trailing">*Two.*</p>`}},
	} {
		f, ok := parseStatblockIslandFeature("• **Watcher**\n\n" + tc.body)
		if !ok {
			t.Fatalf("%s: not parsed", name)
		}
		got := renderStatblockFeature(f)
		for _, want := range tc.wants {
			if strings.Count(got, want) != 1 {
				t.Errorf("%s: want %q once:\n%s", name, want, got)
			}
		}
	}
}

// Since SC-390 a companion page is `type: statblock` and carries the stats in
// frontmatter, which is exactly what the generic statblock page would claim. The
// companion adapter (SCC-gated) must win in buildSection so the card keeps its
// Skills slot and ability sections; the generic path must NOT run
// (it would cache the page's features and render a features-less card).
func TestBuild_CompanionStatblockTakesCompanionPath(t *testing.T) {
	const code = "mcdm.beastheart.v1/monster.companion.beastheart.statblock/panther"
	srcDir := t.TempDir()
	docsDir := filepath.Join(t.TempDir(), "docs")
	page := "---\nname: Panther\nscc: " + code + "\ntype: statblock\nlevel: 1\ncompanion: panther\n" +
		"organization: Companion\nsize: 1M\nspeed: 7\nstamina: = yours\nstability: 1\nfree_strike: 1 + M\n" +
		"movement: Climb\nskills:\n    - Sneak\nmight: 2\nagility: 2\nreason: -1\nintuition: 2\npresence: 1\n---\n\n" +
		pantherCompanionBody + "\n\n## Panther Advancement Features {data-scc=\"x/monster.companion.beastheart.advancement-features/panther\"}\n\nAdvancement body."
	path := filepath.Join(srcDir, "monster/companion/beastheart/statblock/panther.md")
	os.MkdirAll(filepath.Dir(path), 0755)
	os.WriteFile(path, []byte(page), 0644)

	result, err := Build(&Config{
		SourceDir: srcDir, DocsDir: docsDir,
		Sections: []SectionConfig{{Name: "Browse", Include: []string{"monster/"}}},
	})
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	for _, e := range result.Errors {
		t.Errorf("Error: %s", e)
	}
	data, err := os.ReadFile(filepath.Join(docsDir, "Browse/monster/companion/beastheart/panther.md"))
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	if !strings.Contains(out, `class="sb-wrap"`) || !strings.Contains(out, "Skills") || !strings.Contains(out, "Pounce") || !strings.Contains(out, "Mighty Spring") {
		t.Errorf("expected the companion card with Skills + both abilities:\n%s", out)
	}
	if !strings.Contains(out, "type: statblock") || !strings.Contains(out, "## Panther Advancement Features") {
		t.Errorf("frontmatter type / advancement section not preserved:\n%s", out)
	}
	if _, hit := companionStatblockCache[code]; !hit {
		t.Error("companion adapter did not run (island not cached)")
	}
	if _, hit := statblockFeatureCache[code]; hit {
		t.Error("generic statblock page ran for a companion (feature cache populated)")
	}
}

func TestBuildCompanionStatblockPage_NonCompanion(t *testing.T) {
	page := "---\ntype: statblock\nscc: mcdm.monsters.v1/monster.devils.statblock/x\n---\n\nbody"
	if _, ok := buildCompanionStatblockPage([]byte(page)); ok {
		t.Error("non-companion page must return ok=false")
	}
}

// The drake's Immunity points at one of its own features. Frontmatter is
// link-free, so the link comes back from the body above the first ## section —
// and only from there.
func TestBuildCompanionStatblockIsland_DrakeImmunityLink(t *testing.T) {
	fm := "name: Drake\nscc: mcdm.beastheart.v1/monster.companion.beastheart.statblock/drake\norganization: Companion\n" +
		"immunities:\n    - Attuned damage type 3 (see Elementally Attuned)"
	body := "\n| **Attuned damage type 3 (see [Elementally Attuned](../drake/elementally-attuned.md))**<br>Immunity |\n" +
		"|:---:|\n\n## Drake Breath\n\nDeals [damage](../../../rule/damage.md)."
	d := buildCompanionStatblockIsland(fm, body)
	want := "Attuned damage type 3 (see [Elementally Attuned](../drake/elementally-attuned.md))"
	if d.Meta.Immunity != want {
		t.Errorf("immunity = %q, want %q", d.Meta.Immunity, want)
	}
	if d.Meta.Captain.Label != "Skills" || d.Meta.Captain.Value != "—" {
		t.Errorf("skills cell = %+v, want an em-dash for no skills", d.Meta.Captain)
	}
}

func TestBuildCompanionStatblockIsland_FrontmatterWinsOverBodyTable(t *testing.T) {
	body := strings.NewReplacer("**7**<br>Speed", "**99**<br>Speed", "**Climb**<br>Movement", "**Swim**<br>Movement").
		Replace(pantherCompanionBody)
	d := buildCompanionStatblockIsland(pantherCompanionFM, body)
	if d.Defenses[1].V != "7" || d.Meta.Movement != "Climb" {
		t.Errorf("speed/movement = %q/%q, want the frontmatter's 7/Climb", d.Defenses[1].V, d.Meta.Movement)
	}
}

func TestRelinkFromPreamble(t *testing.T) {
	const pre = "| **[Hide](hide.md)**, [Sneak](sneak.md) and [Sneak](sneak.md) again |"
	for name, tc := range map[string]struct{ value, want string }{
		"each link's text":       {"Sneak, Hide", "[Sneak](sneak.md), [Hide](hide.md)"},
		"first occurrence only":  {"Sneak or Sneak", "[Sneak](sneak.md) or Sneak"},
		"not in a longer word":   {"Hidebound, RawHide, Hideé, Hide2", "Hidebound, RawHide, Hideé, Hide2"},
		"skips the longer word":  {"Hidebound (Hide)", "Hidebound ([Hide](hide.md))"},
		"already linked":         {"[Hide in plain sight](other.md)", "[Hide in plain sight](other.md)"},
		"next unlinked one":      {"[Hide](other.md) Hide", "[Hide](other.md) [Hide](hide.md)"},
		"no matching link text":  {"Poison 3", "Poison 3"},
		"nothing to put back on": {"—", "—"},
	} {
		if got := relinkFromPreamble(tc.value, pre); got != tc.want {
			t.Errorf("%s: relinkFromPreamble(%q) = %q, want %q", name, tc.value, got, tc.want)
		}
	}
}
