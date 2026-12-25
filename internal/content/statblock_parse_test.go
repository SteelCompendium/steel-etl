package content

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/parser"
)

const cursespitterGrid = "" +
	"| Goblin, Humanoid  |           -           |      Level 1      |      Horde Hexer      |         EV 3         |\n" +
	"|:-----------------:|:---------------------:|:-----------------:|:---------------------:|:--------------------:|\n" +
	"|  **1S**<br>Size   |    **5**<br>Speed     | **10**<br>Stamina |  **0**<br>Stability   | **1**<br>Free Strike |\n" +
	"| **-**<br>Immunity | **Climb**<br>Movement |         -         | **-**<br>With Captain |  **-**<br>Weakness   |\n" +
	"|  **-2**<br>Might  |   **+1**<br>Agility   |  **0**<br>Reason  |  **+2**<br>Intuition  |  **0**<br>Presence   |\n"

// TestParseStatGridKeywordDomains covers the Summoner-book elemental keyword
// cell shape "Elemental (Air, Earth)": the comma inside the parenthetical is a
// domain qualifier, not a keyword separator, so it must be distributed onto the
// base keyword ("Elemental (Air)", "Elemental (Earth)") rather than naively
// split into the broken "Elemental (Air" / "Earth)" pair. Top-level commas
// (outside parentheses) still separate distinct keywords.
func TestParseStatGridKeywordDomains(t *testing.T) {
	tests := []struct {
		name   string
		header string
		wantKW []string
	}{
		{
			name:   "domains distributed onto base keyword",
			header: "| Elemental (Air, Earth) | - | - | Minion Hexer | 3 essence for two minions |",
			wantKW: []string{"Elemental (Air)", "Elemental (Earth)"},
		},
		{
			name:   "single domain stays single",
			header: "| Elemental (Fire) | - | - | Minion Artillery | - |",
			wantKW: []string{"Elemental (Fire)"},
		},
		{
			name:   "four domains all distributed",
			header: "| Elemental (Air, Green, Fire, Void) | - | - | Minion Support | - |",
			wantKW: []string{"Elemental (Air)", "Elemental (Green)", "Elemental (Fire)", "Elemental (Void)"},
		},
		{
			name:   "top-level commas still separate keywords",
			header: "| Abyssal, Demon | - | - | Minion Brute | - |",
			wantKW: []string{"Abyssal", "Demon"},
		},
		{
			name:   "bare keyword unchanged",
			header: "| Undead | - | - | Minion Defender | - |",
			wantKW: []string{"Undead"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			grid := tc.header + "\n|:-:|:-:|:-:|:-:|:-:|\n"
			got := parseStatGrid(grid).header.keywords
			if !reflect.DeepEqual(got, tc.wantKW) {
				t.Errorf("keywords: got %v, want %v", got, tc.wantKW)
			}
		})
	}
}

func TestParseStatGrid(t *testing.T) {
	got := parseStatGrid(cursespitterGrid)

	wantHeader := statHeader{
		keywords:     []string{"Goblin", "Humanoid"},
		level:        1,
		organization: "Horde",
		role:         "Hexer",
		ev:           "3",
	}
	if !reflect.DeepEqual(got.header, wantHeader) {
		t.Errorf("header: got %+v, want %+v", got.header, wantHeader)
	}

	wantLabels := map[string]string{
		"Size": "1S", "Speed": "5", "Stamina": "10", "Stability": "0", "Free Strike": "1",
		"Immunity": "-", "Movement": "Climb", "With Captain": "-", "Weakness": "-",
		"Might": "-2", "Agility": "+1", "Reason": "0", "Intuition": "+2", "Presence": "0",
	}
	if !reflect.DeepEqual(got.labels, wantLabels) {
		t.Errorf("labels: got %+v, want %+v", got.labels, wantLabels)
	}
}

// TestParseStatblockFields_FreeStrikeDamageType verifies the Summoner-book
// grid's "Free Strike Damage Type" 4th-meta-cell label (parallel to Monsters'
// "With Captain") is captured into frontmatter — consumed site-side by
// statblockMeta4 (FOLLOWUPS #7 piece 2). Site-only: deliberately absent from
// statblockScalarKeys, so it never reaches the SDK JSON/schema.
func TestParseStatblockFields_FreeStrikeDamageType(t *testing.T) {
	const grid = "" +
		"| Fey | - | Level 3 | Minion Support | EV 5 for Four minions |\n" +
		"|:-:|:---:|:----------------------:|:-:|:---------------------:|\n" +
		"| **1T**<br>Size | **5**<br>Speed | **7**<br>Stamina | **0**<br>Stability | **2**<br>Free Strike |\n" +
		"| **—**<br>Immunity | **Fly, hover**<br>Movement | - | **—**<br>Weakness | **Poison**<br>Free Strike Damage Type |\n" +
		"| **-3**<br>Might | **+1**<br>Agility | **0**<br>Reason | **0**<br>Intuition | **+2**<br>Presence |\n"
	fm := ParseStatblockFields("Pixie Bellringer", grid)
	if fm["free_strike_damage_type"] != "Poison" {
		t.Errorf("free_strike_damage_type = %v, want Poison", fm["free_strike_damage_type"])
	}
	if _, ok := fm["with_captain"]; ok {
		t.Errorf("with_captain should be absent for a Summoner-book grid, got %v", fm["with_captain"])
	}
}

// TestParseStatblockFields_FreeStrikeDamageType_Dash verifies a dash/em-dash
// value (no damage type) is dropped from frontmatter, like Immunity/Weakness —
// the site layer redefaults it to "—" for display (orDash), but only for
// statblocks it already knows are Summoner-sourced (scc prefix), so a bare
// presence/absence signal here is enough.
func TestParseStatblockFields_FreeStrikeDamageType_Dash(t *testing.T) {
	const grid = "" +
		"| Abyssal, Demon | - | - | Signature Minion Brute | 1 essence per minion summoned |\n" +
		"|:--------:|:--------------:|:----------------------:|:-:|:-----------------------------:|\n" +
		"| **1M**<br>Size | **5**<br>Speed | **2**<br>Stamina | **0**<br>Stability | **2**<br>Free Strike |\n" +
		"| **—**<br>Immunity | **—**<br>Movement | - | **Holy 1**<br>Weakness | **—**<br>Free Strike Damage Type |\n" +
		"| **+2**<br>Might | **0**<br>Agility | **-1**<br>Reason | **-1**<br>Intuition | **-1**<br>Presence |\n"
	fm := ParseStatblockFields("Ensnarer", grid)
	if _, ok := fm["free_strike_damage_type"]; ok {
		t.Errorf("free_strike_damage_type should be dropped for a dash value, got %v", fm["free_strike_damage_type"])
	}
}

// TestParseStatblockFields_DashStringCells pins SC-412: the book prints a lone
// dash for "none", so a stat cell holding any of the three dashes leaves its key
// out. A real value survives, including one with a hyphen inside it.
func TestParseStatblockFields_DashStringCells(t *testing.T) {
	cells := map[string]string{
		"Stamina":                 "stamina",
		"Size":                    "size",
		"Movement":                "movement",
		"With Captain":            "with_captain",
		"Free Strike Damage Type": "free_strike_damage_type",
	}
	parse := func(label, value string) map[string]any {
		grid := "" +
			"| Fey | - | Level 3 | Minion Support | EV 5 |\n" +
			"|:-:|:-:|:-:|:-:|:-:|\n" +
			"| **" + value + "**<br>" + label + " |\n"
		return ParseStatblockFields("Pixie", grid)
	}
	for label, key := range cells {
		for _, dash := range []string{"-", "–", "—"} {
			if v, ok := parse(label, dash)[key]; ok {
				t.Errorf("%s %q cell: %s should be absent, got %#v", label, dash, key, v)
			}
		}
		for _, value := range []string{"Climb", "Half-size"} {
			if got := parse(label, value)[key]; got != value {
				t.Errorf("%s %q cell: %s = %#v, want it kept", label, value, key, got)
			}
		}
	}
}

// TestParseStatblockFields_Flavor verifies the leading prose paragraph (the
// flavor text under a statblock heading, before the stat grid) is lifted into the
// `flavor` frontmatter field so it survives the v2 .sb-wrap card render — first
// seen on Summoner-book portfolio summons (e.g. the Ensnarer).
func TestParseStatblockFields_Flavor(t *testing.T) {
	const flavor = "This vaguely humanoid form is warped and distorted by a demon nestled inside them."
	body := flavor + "\n\n" + cursespitterGrid
	fm := ParseStatblockFields("Ensnarer", body)
	if fm["flavor"] != flavor {
		t.Errorf("flavor: got %q, want %q", fm["flavor"], flavor)
	}
}

func TestParseStatblockFields_NoFlavorWhenAbsent(t *testing.T) {
	fm := ParseStatblockFields("Cursespitter", cursespitterGrid)
	if v, ok := fm["flavor"]; ok {
		t.Errorf("flavor present when body has no leading prose: %q", v)
	}
}

// championGrid is the Summoner-book champion shape: a SPECIAL stat cell whose
// footnote is a plain "<Label>: <text>" line after the grid (SC-452).
const championGrid = "" +
	"| Abyssal, Demon | - | - | Champion | 9 essence for one champion |\n" +
	"|:-:|:--------------:|:--------:|:-:|:--------------------------:|\n" +
	"| **2**<br>Size | **5**<br>Speed | **SPECIAL**<br>Stamina | **2**<br>Stability | **9**<br>Free Strike |\n"

func TestParseStatblockFields_SpecialCellFootnote(t *testing.T) {
	fm := ParseStatblockFields("Aspect", championGrid+"\nStamina: Your maximum Stamina\n")
	if fm["stamina"] != "Your maximum Stamina" {
		t.Errorf("stamina: got %q, want the footnote text", fm["stamina"])
	}
	if v, ok := fm["flavor"]; ok {
		t.Errorf("footnote taken as flavor: %q", v)
	}
}

func TestParseStatblockFields_SpecialCellWithoutFootnote(t *testing.T) {
	fm := ParseStatblockFields("Aspect", championGrid)
	if fm["stamina"] != "SPECIAL" {
		t.Errorf("stamina: got %q, want SPECIAL", fm["stamina"])
	}
}

func TestParseStatblockFields_FlavorAndSpecialCellFootnote(t *testing.T) {
	const flavor = "The demon lord's Aspect enjoys bringing enemies in close."
	fm := ParseStatblockFields("Aspect", flavor+"\n\n"+championGrid+"\nStamina: Your maximum Stamina\n")
	if fm["flavor"] != flavor {
		t.Errorf("flavor: got %q, want %q", fm["flavor"], flavor)
	}
	if fm["stamina"] != "Your maximum Stamina" {
		t.Errorf("stamina: got %q, want the footnote text", fm["stamina"])
	}
}

// Only a line after the grid whose label names a SPECIAL cell is a footnote.
// Any other "Label: …" line is ordinary prose.
func TestParseStatblockFields_LabelProseIsNotAFootnote(t *testing.T) {
	const line = "Speed: faster than you would think."
	fm := ParseStatblockFields("Aspect", championGrid+"\n"+line+"\n")
	if fm["speed"] != 5 || fm["stamina"] != "SPECIAL" {
		t.Errorf("speed/stamina: got %v/%v, want 5/SPECIAL", fm["speed"], fm["stamina"])
	}
	if fm["flavor"] != line {
		t.Errorf("flavor: got %q, want %q", fm["flavor"], line)
	}

	const before = "Stamina: a word about endurance."
	fm = ParseStatblockFields("Aspect", before+"\n\n"+championGrid)
	if fm["stamina"] != "SPECIAL" || fm["flavor"] != before {
		t.Errorf("line before the grid: got stamina %q, flavor %q", fm["stamina"], fm["flavor"])
	}
}

// A bold "**Label:** …" line is a structured stat line, not a plain footnote.
func TestParseStatblockFields_BoldLineIsNotAFootnote(t *testing.T) {
	fm := ParseStatblockFields("Aspect", championGrid+"\n**Stamina:** Your maximum Stamina\n")
	if fm["stamina"] != "SPECIAL" {
		t.Errorf("stamina: got %q, want SPECIAL", fm["stamina"])
	}
}

func TestParseStatblockFields_SpecialCellFootnoteAnyLabel(t *testing.T) {
	grid := strings.Replace(championGrid, "**9**<br>Free Strike", "**SPECIAL**<br>Free Strike", 1)
	fm := ParseStatblockFields("Aspect", grid+"\nFree Strike: Your [free strike](scc:x)\n")
	if fm["free_strike"] != "Your free strike" {
		t.Errorf("free_strike: got %q, want the link-free footnote text", fm["free_strike"])
	}
	if v, ok := fm["flavor"]; ok {
		t.Errorf("footnote taken as flavor: %q", v)
	}
}

// TestBookSources_ChampionStaminaFootnote guards the real Summoner book: each
// champion's "SPECIAL" Stamina cell resolves to its footnote, not to flavor.
func TestBookSources_ChampionStaminaFootnote(t *testing.T) {
	data, err := os.ReadFile("../../input/summoner/Draw Steel Summoner.md")
	if err != nil {
		t.Skipf("skipping corpus guard: %v", err)
	}
	doc, err := parser.ParseDocument(data)
	if err != nil {
		t.Fatalf("ParseDocument failed: %v", err)
	}
	champions := 0
	var walk func(sections []*parser.Section)
	walk = func(sections []*parser.Section) {
		for _, s := range sections {
			walk(s.Children)
			if s.Type() != "statblock" {
				continue
			}
			name := CleanHeading(s.Heading)
			fm := ParseStatblockFields(name, s.FullBodySource())
			if fm["organization"] != "Champion" {
				continue
			}
			champions++
			if fm["stamina"] != "Your maximum Stamina" {
				t.Errorf("%s stamina: got %q", name, fm["stamina"])
			}
			if v, ok := fm["flavor"]; ok {
				t.Errorf("%s flavor: got %q, want none", name, v)
			}
		}
	}
	walk(doc.Sections)
	if champions != 4 {
		t.Errorf("champions: got %d, want 4", champions)
	}
}

// escapedPipeGrid models a summoner minion grid where Stamina holds three
// echelon values joined by escaped pipes ("4 \| 4 \| 4"). The escaped pipes are
// literal cell content, not column separators.
const escapedPipeGrid = "" +
	"| — | Humanoid | Level 1 | Minion | EV 1 |\n" +
	"|:-:|:--------:|:-------:|:------:|:----:|\n" +
	"| **1M**<br>Size | **5**<br>Speed | **4 \\| 4 \\| 4**<br>Stamina | **0**<br>Stability | **3**<br>Free Strike |\n"

func TestParseStatGridEscapedPipeStamina(t *testing.T) {
	got := parseStatGrid(escapedPipeGrid)
	if got.labels["Stamina"] != "4 | 4 | 4" {
		t.Errorf("Stamina: got %q, want %q", got.labels["Stamina"], "4 | 4 | 4")
	}
}

// summonerCostGrids exercise the Summoner-book header column layout (canonical,
// post column-fix): the trailing cell holds an in-play summon cost ("N essence …",
// "N Malice …") rather than an Encounter Value, so it lands in `cost`, not `ev`.
// Rivals keep a real "EV …" cell, which must still resolve to `ev` (not `cost`).
func TestParseStatGridCostVsEV(t *testing.T) {
	tests := []struct {
		name     string
		header   string
		wantEV   string
		wantCost string
		wantOrg  string
		wantRole string
		wantLvl  int
		wantKW   []string
	}{
		{
			name:     "summoner minion essence cost",
			header:   "| Abyssal, Demon | - | - | Minion Brute | 3 essence for two minions |",
			wantCost: "3 essence for two minions",
			wantOrg:  "Minion", wantRole: "Brute",
			wantKW: []string{"Abyssal", "Demon"},
		},
		{
			name:    "rival keeps EV",
			header:  "| Humanoid, Rival | - | Level 2 | Elite Controller | EV 16 |",
			wantEV:  "16",
			wantOrg: "Elite", wantRole: "Controller", wantLvl: 2,
			wantKW: []string{"Humanoid", "Rival"},
		},
		{
			name:    "retainer has neither",
			header:  "| Devil, Infernal | - | Level 1 | Retainer Controller | - |",
			wantOrg: "Retainer", wantRole: "Controller", wantLvl: 1,
			wantKW: []string{"Devil", "Infernal"},
		},
		{
			name:     "rival minion malice cost",
			header:   "| Undead | - | - | Minion Defender | 2 Malice for two minions |",
			wantCost: "2 Malice for two minions",
			wantOrg:  "Minion", wantRole: "Defender",
			wantKW: []string{"Undead"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			grid := tc.header + "\n|:-:|:-:|:-:|:-:|:-:|\n"
			got := parseStatGrid(grid).header
			if got.ev != tc.wantEV {
				t.Errorf("ev: got %q, want %q", got.ev, tc.wantEV)
			}
			if got.cost != tc.wantCost {
				t.Errorf("cost: got %q, want %q", got.cost, tc.wantCost)
			}
			if got.organization != tc.wantOrg {
				t.Errorf("org: got %q, want %q", got.organization, tc.wantOrg)
			}
			if got.role != tc.wantRole {
				t.Errorf("role: got %q, want %q", got.role, tc.wantRole)
			}
			if got.level != tc.wantLvl {
				t.Errorf("level: got %d, want %d", got.level, tc.wantLvl)
			}
			if !reflect.DeepEqual(got.keywords, tc.wantKW) {
				t.Errorf("keywords: got %v, want %v", got.keywords, tc.wantKW)
			}
		})
	}
}

const cursespitterFeatures = "" +
	"> 🏹 **Eye of Surlach (Signature Ability)**\n" +
	">\n" +
	"> | **Magic, Ranged, Strike** |     **Main action** |\n" +
	"> |---------------------------|--------------------:|\n" +
	"> | **📏 Ranged 15**          | **🎯 One creature** |\n" +
	">\n" +
	"> **Power Roll + 2:**\n" +
	">\n" +
	"> - **≤11:** 3 corruption damage; I < 0 weakened (save ends)\n" +
	"> - **12-16:** 4 corruption damage; I < 1 weakened (save ends)\n" +
	"> - **17+:** 5 corruption damage; I < 2 weakened (save ends)\n" +
	"\n" +
	"> ⭐️ **Crafty**\n" +
	">\n" +
	"> The cursespitter doesn't provoke opportunity attacks by moving.\n"

func TestParseStatblockFeatures(t *testing.T) {
	got := ParseStatblockFeatures(cursespitterFeatures)
	if len(got) != 2 {
		t.Fatalf("got %d features, want 2", len(got))
	}

	ability := got[0]
	if ability["name"] != "Eye of Surlach" {
		t.Errorf("name: got %v", ability["name"])
	}
	// Monster actions stay feature_type=ability; passives stay trait (Crafty,
	// below). The taxonomy refactor must not disturb the statblock split.
	if ability["feature_type"] != "ability" {
		t.Errorf("feature_type: got %v, want ability", ability["feature_type"])
	}
	if ability["ability_type"] != "Signature Ability" {
		t.Errorf("ability_type: got %v", ability["ability_type"])
	}
	if ability["icon"] != "🏹" {
		t.Errorf("icon: got %v", ability["icon"])
	}
	if ability["usage"] != "Main action" {
		t.Errorf("usage: got %v", ability["usage"])
	}
	if ability["distance"] != "Ranged 15" {
		t.Errorf("distance: got %v", ability["distance"])
	}
	if ability["target"] != "One creature" {
		t.Errorf("target: got %v", ability["target"])
	}
	kw, _ := ability["keywords"].([]string)
	if len(kw) != 3 || kw[0] != "Magic" {
		t.Errorf("keywords: got %v", ability["keywords"])
	}
	effects, _ := ability["effects"].([]map[string]any)
	if len(effects) != 1 || effects[0]["tier1"] != "3 corruption damage; I < 0 weakened (save ends)" {
		t.Errorf("effects: got %v", ability["effects"])
	}

	trait := got[1]
	if trait["name"] != "Crafty" || trait["feature_type"] != "trait" {
		t.Errorf("trait: got %+v", trait)
	}
	teff, _ := trait["effects"].([]map[string]any)
	if len(teff) != 1 || teff[0]["effect"] != "The cursespitter doesn't provoke opportunity attacks by moving." {
		t.Errorf("trait effect: got %v", trait["effects"])
	}
}

// Summoner minion/fixture/champion signature abilities encode the power roll in
// the TITLE as dice notation ("Nd10 + <char>"), followed by three bare digit-led
// tier outcome lines (no "≤11:"/"12-16:" labels). The parser must strip the dice
// to effects.roll, clean the name, and map the three lines to tier1/2/3.
const moltenStrikeFeature = "" +
	"> 🏹 **Molten Strike 2d10 + R (Signature Ability)**\n" +
	">\n" +
	"> | **Magic, Melee, Strike** |        **Main action** |\n" +
	"> |--------------------------|----------------:|\n" +
	"> | **📏 Melee 2** | **🎯 One creature or object per minion** |\n" +
	">\n" +
	"> 4 fire damage; shift 3\n" +
	">\n" +
	"> 6 fire damage; shift 4\n" +
	">\n" +
	"> 8 fire damage; shift 5\n" +
	">\n" +
	"> **Effect:** Each square that the flow shifts into becomes wreathed in flames.\n"

func TestParseStatblockFeatureDiceInTitle(t *testing.T) {
	got := ParseStatblockFeatures(moltenStrikeFeature)
	if len(got) != 1 {
		t.Fatalf("got %d features, want 1", len(got))
	}
	a := got[0]
	if a["name"] != "Molten Strike" {
		t.Errorf("name: got %v, want Molten Strike (dice stripped)", a["name"])
	}
	if a["ability_type"] != "Signature Ability" {
		t.Errorf("ability_type: got %v", a["ability_type"])
	}
	if a["feature_type"] != "ability" {
		t.Errorf("feature_type: got %v, want ability", a["feature_type"])
	}
	// SC-309 fold-in: the trailing Effect paragraph is now its own entry
	// instead of being silently dropped (the pre-SC-308 behavior).
	effects, _ := a["effects"].([]map[string]any)
	if len(effects) != 2 {
		t.Fatalf("effects: got %v, want 2 entries (roll, Effect)", a["effects"])
	}
	e := effects[0]
	if e["roll"] != "2d10 + R" {
		t.Errorf("roll: got %v, want '2d10 + R'", e["roll"])
	}
	if e["tier1"] != "4 fire damage; shift 3" {
		t.Errorf("tier1: got %v", e["tier1"])
	}
	if e["tier2"] != "6 fire damage; shift 4" {
		t.Errorf("tier2: got %v", e["tier2"])
	}
	if e["tier3"] != "8 fire damage; shift 5" {
		t.Errorf("tier3: got %v", e["tier3"])
	}
	if effects[1]["name"] != "Effect" || effects[1]["effect"] != "Each square that the flow shifts into becomes wreathed in flames." {
		t.Errorf("effects[1] = %+v, want the Effect entry", effects[1])
	}
}

func TestParseStatblockFeatureCost(t *testing.T) {
	block := "" +
		"> 🏹 **Dizzying Hex (1 Malice)**\n" +
		">\n" +
		"> | **Magic, Ranged, Strike** |        **Maneuver** |\n" +
		"> |---------------------------|--------------------:|\n" +
		"> | **📏 Ranged 10**          | **🎯 One creature** |\n" +
		">\n" +
		"> **Power Roll + 2:**\n" +
		">\n" +
		"> - **≤11:** I < 0 prone\n" +
		"> - **12-16:** I < 1 prone and can't stand (EoT)\n" +
		"> - **17+:** Prone; I < 2 can't stand (save ends)\n"
	got := ParseStatblockFeatures(block)
	if len(got) != 1 {
		t.Fatalf("got %d, want 1", len(got))
	}
	if got[0]["cost"] != "1 Malice" {
		t.Errorf("cost: got %v", got[0]["cost"])
	}
	if got[0]["usage"] != "Maneuver" {
		t.Errorf("usage: got %v", got[0]["usage"])
	}
}

// A feature title may carry scc links in name-position: a linked word in the name
// ("[Solo](scc:…) Monster"), a linked Malice cost ("(2 [Malice](scc:…))"), or a
// linked "(Signature Ability)". The structured name/cost/ability_type fields must be
// link-free (display text only). Critically, the markdown link's own ")" must not
// break the cost-paren split (sbParenRe).
func TestParseStatblockFeature_LinkedTitle_FieldsAreLinkFree(t *testing.T) {
	// Linked Malice cost.
	cost := ParseStatblockFeatures("> 🏹 **Devilish Charm (2 [Malice](scc:mcdm.monsters.v1/rule.monster/malice))**\n>\n> The target is charmed.\n")
	if len(cost) != 1 {
		t.Fatalf("cost feature: got %d, want 1", len(cost))
	}
	if cost[0]["name"] != "Devilish Charm" {
		t.Errorf("name = %v, want 'Devilish Charm' (link + cost paren stripped from name)", cost[0]["name"])
	}
	if cost[0]["cost"] != "2 Malice" {
		t.Errorf("cost = %v, want '2 Malice' (linked Malice must split + strip; the link's ) must not break sbParenRe)", cost[0]["cost"])
	}

	// Linked word in the name proper.
	solo := ParseStatblockFeatures("> ☠️ **[Solo](scc:mcdm.monsters.v1/rule.organization/solo) Monster**\n>\n> Acts alone.\n")
	if solo[0]["name"] != "Solo Monster" {
		t.Errorf("name = %v, want 'Solo Monster' (link stripped from name)", solo[0]["name"])
	}

	// Linked "(Signature Ability)" must still classify as ability_type, link-free.
	sig := ParseStatblockFeatures("> 🗡 **Blade of the Gol King ([Signature Ability](scc:mcdm.heroes.v1/rule.combat/signature-ability))**\n>\n> **Power Roll + 4:**\n>\n> - **≤11:** 5 damage\n> - **12-16:** 8 damage\n> - **17+:** 11 damage\n")
	if sig[0]["name"] != "Blade of the Gol King" {
		t.Errorf("name = %v, want 'Blade of the Gol King'", sig[0]["name"])
	}
	if sig[0]["ability_type"] != "Signature Ability" {
		t.Errorf("ability_type = %v, want 'Signature Ability' (link-free)", sig[0]["ability_type"])
	}
}

// The ability-table cells (keywords / usage / distance / target) are structured
// fields and must be link-free even when the source links a term inside them
// (e.g. a linked "Triggered Action" in the usage cell).
func TestParseStatblockFeature_LinkedTableCells_AreLinkFree(t *testing.T) {
	block := "> 🩸 **Blood Drain**\n" +
		">\n" +
		"> | **[Magic](scc:mcdm.heroes.v1/x), Strike** | **Free [triggered action](scc:mcdm.heroes.v1/rule.combat/triggered-action)** |\n" +
		"> |---|---|\n" +
		"> | **📏 [Melee](scc:mcdm.heroes.v1/x) 1** | **🎯 One creature** |\n" +
		">\n" +
		"> The target is [bleeding](scc:mcdm.heroes.v1/condition/bleeding).\n"
	got := ParseStatblockFeatures(block)
	if len(got) != 1 {
		t.Fatalf("got %d, want 1", len(got))
	}
	if u, _ := got[0]["usage"].(string); strings.Contains(u, "scc:") {
		t.Errorf("usage = %q, want link-free", u)
	}
	if d, _ := got[0]["distance"].(string); strings.Contains(d, "scc:") {
		t.Errorf("distance = %q, want link-free", d)
	}
	for _, k := range got[0]["keywords"].([]string) {
		if strings.Contains(k, "scc:") {
			t.Errorf("keyword %q contains a link, want link-free", k)
		}
	}
}

// Item A: dice-in-title with a link-wrapped characteristic (e.g. [R](scc:…)) in
// the roll suffix. The parser must strip links to display text in the roll field
// but preserve them verbatim in tier values.
func TestStatblock_DiceTitle_ToleratesLinkedCharacteristic(t *testing.T) {
	block := "" +
		"> 🏹 **Mind Twist 2d10 + [R](scc:mcdm.heroes.v1/rule.character/reason) (Signature Ability)**\n" +
		">\n" +
		"> | **Magic, Ranged, Strike** | **Main action** |\n" +
		"> |---------------------------|----------------:|\n" +
		"> | **📏 Ranged 5** | **🎯 One creature** |\n" +
		">\n" +
		"> 4 damage; P < WEAK [slowed](scc:mcdm.heroes.v1/condition/slowed) (save ends)\n" +
		"> 6 damage; P < AVERAGE slowed (save ends)\n" +
		"> 8 damage; P < STRONG slowed (save ends)\n"
	got := ParseStatblockFeatures(block)
	if len(got) != 1 {
		t.Fatalf("got %d features, want 1", len(got))
	}
	a := got[0]
	if a["name"] != "Mind Twist" {
		t.Errorf("name = %v, want Mind Twist (dice + linked characteristic stripped from title)", a["name"])
	}
	effects, _ := a["effects"].([]map[string]any)
	if len(effects) != 1 {
		t.Fatalf("effects = %v, want 1", a["effects"])
	}
	e := effects[0]
	if e["roll"] != "2d10 + R" {
		t.Errorf("roll = %v, want '2d10 + R' (link stripped to display in the structured roll)", e["roll"])
	}
	// Tier VALUES keep the raw link verbatim (data-field convention).
	if e["tier1"] != "4 damage; P < WEAK [slowed](scc:mcdm.heroes.v1/condition/slowed) (save ends)" {
		t.Errorf("tier1 = %v (linked tier value must be preserved verbatim)", e["tier1"])
	}
}

// Item B: tier lines (labeled and bare) must accept link-wrapped values verbatim.
// These are regression guards — no code change expected.
func TestStatblock_TierLines_PreserveLinks(t *testing.T) {
	bare := "4 damage; the target is [prone](scc:mcdm.heroes.v1/condition/prone)"
	if !sbBareTierRe.MatchString(bare) {
		t.Errorf("bare tier line no longer recognized after linking its value")
	}
	labeled := "- **≤11:** 2 damage; [grabbed](scc:mcdm.heroes.v1/condition/grabbed)"
	m := sbTierRe.FindStringSubmatch(labeled)
	if m == nil {
		t.Fatalf("labeled tier line not matched: %q", labeled)
	}
	if want := "2 damage; [grabbed](scc:mcdm.heroes.v1/condition/grabbed)"; m[2] != want {
		t.Errorf("tier value = %q, want %q (verbatim)", m[2], want)
	}
}

// Item C: stat-grid cell with a link-wrapped value. cellRe must still match, and
// linkDisplay must recover the display text. The stat-grid consumer strips links
// from structured stat values (size/speed/stamina/movement/etc.).
func TestStatblock_Cell_ToleratesLinkedValue(t *testing.T) {
	cell := "**[Teleport](scc:mcdm.heroes.v1/movement/teleport)**<br>Movement"
	m := cellRe.FindStringSubmatch(cell)
	if m == nil {
		t.Fatalf("linked stat-grid cell not matched: %q", cell)
	}
	if got := linkDisplay(m[1]); got != "Teleport" {
		t.Errorf("cell value display = %q, want Teleport", got)
	}
	if m[2] != "Movement" {
		t.Errorf("cell label = %q, want Movement", m[2])
	}
}

func TestStatblock_LabeledPowerRoll_ToleratesLinkedHeader(t *testing.T) {
	// A future editor links "Power Roll" in the labeled header form. The parser
	// must still find the power-roll block and its tiers.
	block := "" +
		"> 🗡 **Hop and Chop (Signature Ability)**\n" +
		">\n" +
		"> | **Melee, Strike, Weapon** | **Main action** |\n" +
		"> |---------------------------|----------------:|\n" +
		"> | **📏 Melee 1** | **🎯 One creature** |\n" +
		">\n" +
		"> **[Power Roll](scc:mcdm.heroes.v1/rule.dice/power-roll) + 2:**\n" +
		">\n" +
		"> - **≤11:** 2 damage\n" +
		"> - **12-16:** 4 damage\n" +
		"> - **17+:** 5 damage\n"

	got := ParseStatblockFeatures(block)
	if len(got) != 1 {
		t.Fatalf("got %d features, want 1", len(got))
	}
	effects, _ := got[0]["effects"].([]map[string]any)
	if len(effects) != 1 {
		t.Fatalf("effects = %v, want 1 (linked Power Roll header must still be recognized)", got[0]["effects"])
	}
	e := effects[0]
	if e["tier1"] == nil || e["tier1"] == "" || e["tier3"] == nil || e["tier3"] == "" {
		t.Errorf("tiers not extracted after linking the header (tier1=%v tier3=%v)", e["tier1"], e["tier3"])
	}
	// The roll must be recognized and stored as link-free display text.
	// Without the hardened regex, sbPowerRollRe does NOT match the linked header,
	// so roll stays "" (empty) — this assertion is what catches the regression.
	if e["roll"] != "Power Roll + 2" {
		t.Errorf("roll = %v, want 'Power Roll + 2' (linked header must be recognized and link stripped)", e["roll"])
	}
}

func TestSplitRoleCell(t *testing.T) {
	tests := []struct{ in, org, role string }{
		{"Horde Hexer", "Horde", "Hexer"},
		{"Elite Brute", "Elite", "Brute"},
		{"Leader", "Leader", ""},
		{"Solo", "Solo", ""},
		{"Harrier Retainer", "Retainer", "Harrier"},
		{"Minion Artillery", "Minion", "Artillery"},
	}
	for _, tt := range tests {
		org, role := splitRoleCell(tt.in)
		if org != tt.org || role != tt.role {
			t.Errorf("%q: got (%q,%q), want (%q,%q)", tt.in, org, role, tt.org, tt.role)
		}
	}
}

// sbTitleStartRe matches the OPENING of a statblock/featureblock feature title
// inside a blockquote — an icon glyph followed by a bold name. Deliberately
// looser than sbTitleRe (no end anchor): it identifies lines that are MEANT to
// be feature titles so the guard below can assert sbTitleRe accepts them. The
// leading class excludes `|` (spec-table rows), `-` (tier list items), digits
// (bare tier lines) and `[` (prose opening with a link, e.g. the monsters book's
// "[**End Effect:**](…)" line) — none of which are titles.
var sbTitleStartRe = regexp.MustCompile(`^([^\s|\-*\[A-Za-z0-9][^*|]*?)\s*\*\*`)

// TestBookSources_StatblockFeatureTitlesParse guards against the SC-137 class of
// bug: a feature title sbTitleRe does not match is not "rendered plainly", it is
// dropped WHOLESALE — parseRichFeature / parseStatblockIslandFeature return
// ok=false and the entire blockquote vanishes from every rendered format with no
// warning. That silently deleted 9 Circle of Storms minions' essence-cost traits,
// which were transcribed as "**Name** 1 Essence" instead of the corpus-wide
// "**Name (1 Essence)**" cost parenthetical. Scanning the real book sources costs
// milliseconds and catches the next transcription slip at `go test` time.
func TestBookSources_StatblockFeatureTitlesParse(t *testing.T) {
	books := []string{
		"../../input/heroes/Draw Steel Heroes.md",
		"../../input/monsters/Draw Steel Monsters.md",
		"../../input/beastheart/Draw Steel Beastheart.md",
		"../../input/summoner/Draw Steel Summoner.md",
	}
	checked := 0
	for _, path := range books {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Skipf("skipping corpus guard: %v", err)
		}
		for i, raw := range strings.Split(string(data), "\n") {
			line := strings.TrimSpace(raw)
			if !strings.HasPrefix(line, ">") {
				continue
			}
			// Strip every blockquote marker: heroes-book abilities nest ">>".
			line = strings.TrimSpace(strings.TrimLeft(line, "> "))
			if !sbTitleStartRe.MatchString(line) {
				continue
			}
			checked++
			if !sbTitleRe.MatchString(line) {
				t.Errorf("%s:%d: feature title is not parseable, so the WHOLE feature is dropped from every output: %q\n"+
					"\thint: a cost belongs inside the bold as a parenthetical — \"**Name (1 Essence)**\", not \"**Name** 1 Essence\"",
					path, i+1, line)
			}
		}
	}
	if checked < 500 {
		t.Errorf("only %d feature titles scanned; the guard is not seeing the corpus", checked)
	}
}

// --- SC-308: a statblock ability with more than one tier list must keep every
// roll in the `effects[]` output, in document order, instead of the second
// list silently overwriting the first (the Wode Hag "Snackies for Sweeties"
// bug). ---

// Snackies-shaped: a labeled roll, then a Special section whose prose names an
// "Agility test", then a header-less second list. Both must appear as separate
// {roll, tier1..3} entries in document order; the second derives its `roll`
// label from the Special text it follows.
const snackiesFeature = "" +
	"> ☠️ **Snackies for Sweeties (Villain Action 1)**\n" +
	">\n" +
	"> | **Area, Magic** |                            **-** |\n" +
	"> |-----------------|---------------------------------:|\n" +
	"> | **📏 5 burst**  | **🎯 Each creature in the area** |\n" +
	">\n" +
	"> **Effect:** The hag attaches an ornate explosive pastry to each target.\n" +
	">\n" +
	"> **Power Roll + 3:**\n" +
	">\n" +
	"> - **≤11:** 6 poison damage\n" +
	"> - **12-16:** 10 poison damage\n" +
	"> - **17+:** 13 poison damage\n" +
	">\n" +
	"> **Special:** A creature wearing a pastry can attempt an **Agility test** to remove the pastry as a maneuver.\n" +
	">\n" +
	"> - **≤11:** The hag makes the power roll for all pastries.\n" +
	"> - **12-16:** The pastry is not removed.\n" +
	"> - **17+:** The pastry is removed and can no longer explode.\n"

// TestParseStatblockFeatures_MultiRoll_Snackies locks the exact expected
// wode-hag.yaml shape from the SC-308 round 3b brief: the Effect paragraph and
// the poison roll merge into ONE entry (the tier list attaches to the
// paragraph immediately before it), and likewise the Special paragraph and
// its header-less Agility-test roll merge into a second entry with no `roll`
// key at all (the site derives the "Agility Test" head from this SAME
// entry's own `effect` text at render time, never stored in data).
func TestParseStatblockFeatures_MultiRoll_Snackies(t *testing.T) {
	got := ParseStatblockFeatures(snackiesFeature)
	if len(got) != 1 {
		t.Fatalf("got %d features, want 1", len(got))
	}
	effects, _ := got[0]["effects"].([]map[string]any)
	if len(effects) != 2 {
		t.Fatalf("effects = %+v, want 2 entries (Effect+roll, Special+roll)", got[0]["effects"])
	}
	e0 := effects[0]
	if e0["name"] != "Effect" || e0["effect"] != "The hag attaches an ornate explosive pastry to each target." {
		t.Errorf("effects[0] name/effect = %+v", e0)
	}
	if e0["roll"] != "Power Roll + 3" || e0["tier1"] != "6 poison damage" || e0["tier2"] != "10 poison damage" || e0["tier3"] != "13 poison damage" {
		t.Errorf("effects[0] roll/tiers = %+v", e0)
	}
	e1 := effects[1]
	if e1["name"] != "Special" {
		t.Errorf("effects[1].name = %v, want Special", e1["name"])
	}
	if _, hasRoll := e1["roll"]; hasRoll {
		t.Errorf("effects[1] has roll = %v, want omitted (header-less; site derives the label from effect prose)", e1["roll"])
	}
	if e1["tier1"] != "The hag makes the power roll for all pastries." {
		t.Errorf("effects[1].tier1 = %v", e1["tier1"])
	}
	if e1["tier2"] != "The pastry is not removed." || e1["tier3"] != "The pastry is removed and can no longer explode." {
		t.Errorf("effects[1] tier2/tier3 = %+v", e1)
	}
}

// Soul Steal-shaped: a table-adjacent roll (no preceding paragraph — its own
// {roll, tier1..3} entry, unchanged), then an Effect paragraph with no
// trailing roll, then a cost-labeled enhancement paragraph ("3 Malice:").
// Locks the brief's `[{roll, tiers}, {name: Effect, effect}, {cost: "3
// Malice", effect}]` shape — SC-309 folded in: the statblock data path used
// to drop the Effect/cost prose entirely.
const soulStealFeature = "" +
	"> 🔳 **Soul Steal**\n" +
	">\n" +
	"> | **Area, Magic**        |               **Main action** |\n" +
	"> |------------------------|------------------------------:|\n" +
	"> | **📏 4 cube within 1** | **🎯 Each enemy in the area** |\n" +
	">\n" +
	"> **Power Roll + 3:**\n" +
	">\n" +
	"> - **≤11:** 5 corruption damage\n" +
	"> - **12-16:** 8 corruption damage\n" +
	"> - **17+:** 10 corruption damage\n" +
	">\n" +
	"> **Effect:** This ability gains an edge against a target who has a soul.\n" +
	">\n" +
	"> **3 Malice:** The hag regains Stamina equal to half the damage dealt.\n"

func TestParseStatblockFeatures_SoulSteal(t *testing.T) {
	got := ParseStatblockFeatures(soulStealFeature)
	if len(got) != 1 {
		t.Fatalf("got %d features, want 1", len(got))
	}
	effects, _ := got[0]["effects"].([]map[string]any)
	if len(effects) != 3 {
		t.Fatalf("effects = %+v, want 3 entries (roll, Effect, cost)", got[0]["effects"])
	}
	if _, hasName := effects[0]["name"]; hasName {
		t.Errorf("effects[0] should have no name (table-adjacent roll, nothing to attach to): %+v", effects[0])
	}
	if effects[0]["roll"] != "Power Roll + 3" || effects[0]["tier1"] != "5 corruption damage" {
		t.Errorf("effects[0] = %+v", effects[0])
	}
	if effects[1]["name"] != "Effect" || effects[1]["effect"] != "This ability gains an edge against a target who has a soul." {
		t.Errorf("effects[1] = %+v", effects[1])
	}
	if _, hasRoll := effects[1]["roll"]; hasRoll {
		t.Errorf("effects[1] should have no roll (nothing follows it): %+v", effects[1])
	}
	if effects[2]["cost"] != "3 Malice" || effects[2]["effect"] != "The hag regains Stamina equal to half the damage dealt." {
		t.Errorf("effects[2] = %+v, want cost entry", effects[2])
	}
	if _, hasName := effects[2]["name"]; hasName {
		t.Errorf("effects[2] should have no name (cost, not name): %+v", effects[2])
	}
}

// TestParseStatblockFeatures_SoulSteal_LinkedLabels locks SC-308 review r3's
// I-1 fix, using the ACTUAL book source (the brief's own worked example,
// which review found wrong in production): the Malice cost label links
// "Malice" ("**3 [Malice](scc.v1:…):**"), and the End Effect trait elsewhere
// links its whole label ("**[End Effect](scc.v1:…):**"). An scc.v1: URL
// carries a colon that the unwidened fbLabelRe stopped at, silently falling
// the whole paragraph through to bare prose — the entry's `effect` then kept
// the raw "**3 [Malice](…):**" markdown inline instead of extracting `cost`.
func TestParseStatblockFeatures_SoulSteal_LinkedLabels(t *testing.T) {
	body := "" +
		"> 🔳 **Soul Steal**\n" +
		">\n" +
		"> | **Area, Magic**        |               **Main action** |\n" +
		"> |------------------------|------------------------------:|\n" +
		"> | **📏 4 cube within 1** | **🎯 Each enemy in the area** |\n" +
		">\n" +
		"> **Power Roll + 3:**\n" +
		">\n" +
		"> - **≤11:** 5 corruption damage\n" +
		"> - **12-16:** 8 corruption damage\n" +
		"> - **17+:** 10 corruption damage\n" +
		">\n" +
		"> **Effect:** This ability gains an edge against a target who has a soul.\n" +
		">\n" +
		"> **3 [Malice](scc.v1:mcdm.monsters.v1/rule.monster/malice):** The hag regains Stamina equal to half the damage dealt.\n"

	got := ParseStatblockFeatures(body)
	if len(got) != 1 {
		t.Fatalf("got %d features, want 1", len(got))
	}
	effects, _ := got[0]["effects"].([]map[string]any)
	if len(effects) != 3 {
		t.Fatalf("effects = %+v, want 3 entries (roll, Effect, cost) — a linked label must not fall through to bare prose", got[0]["effects"])
	}
	if effects[2]["cost"] != "3 Malice" {
		t.Errorf("effects[2].cost = %v, want '3 Malice' (link-free)", effects[2]["cost"])
	}
	if effects[2]["effect"] != "The hag regains Stamina equal to half the damage dealt." {
		t.Errorf("effects[2].effect = %v, want the prose WITHOUT the raw '**3 [Malice](…):**' markdown inline", effects[2]["effect"])
	}
}

// TestParseStatblockFeatures_LinkedEndEffectName locks I-1 for a linked NAME
// label (not a cost) — the arixx/ashen-hoarder "Solo Monster" trait's
// "**[End Effect](scc.v1:…):**" paragraph.
func TestParseStatblockFeatures_LinkedEndEffectName(t *testing.T) {
	body := "> ☠️ **Solo Monster**\n" +
		">\n" +
		"> **[End Effect](scc.v1:mcdm.monsters.v1/rule.monster/end-effect):** At the end of each of their turns, the creature can take 5 damage to end one effect on them that can be ended by a saving throw.\n" +
		">\n" +
		"> **Solo Turns:** The creature can take two turns each round.\n"

	got := ParseStatblockFeatures(body)
	if len(got) != 1 {
		t.Fatalf("got %d features, want 1", len(got))
	}
	effects, _ := got[0]["effects"].([]map[string]any)
	if len(effects) != 2 {
		t.Fatalf("effects = %+v, want 2 named entries", got[0]["effects"])
	}
	if effects[0]["name"] != "End Effect" {
		t.Errorf("effects[0].name = %v, want 'End Effect' (link-free)", effects[0]["name"])
	}
	if effects[1]["name"] != "Solo Turns" {
		t.Errorf("effects[1].name = %v, want 'Solo Turns'", effects[1]["name"])
	}
}

// Corrosive Claws-shaped: table → Power Roll header → tiers, nothing else.
// Stays a single roll-only entry, exactly as before SC-308 round 3b.
const corrosiveClawsFeature = "" +
	"> 🗡 **Corrosive Claws (Signature Ability)**\n" +
	">\n" +
	"> | **Melee, Strike, Weapon** |                 **Main action** |\n" +
	"> |---------------------------|--------------------------------:|\n" +
	"> | **📏 Melee 1**            | **🎯 Two creatures or objects** |\n" +
	">\n" +
	"> **Power Roll + 3:**\n" +
	">\n" +
	"> - **≤11:** 9 corruption damage\n" +
	"> - **12-16:** 13 corruption damage\n" +
	"> - **17+:** 16 corruption damage\n"

func TestParseStatblockFeatures_CorrosiveClaws(t *testing.T) {
	got := ParseStatblockFeatures(corrosiveClawsFeature)
	if len(got) != 1 {
		t.Fatalf("got %d features, want 1", len(got))
	}
	effects, _ := got[0]["effects"].([]map[string]any)
	if len(effects) != 1 {
		t.Fatalf("effects = %+v, want exactly 1 roll-only entry (unchanged)", got[0]["effects"])
	}
	e := effects[0]
	if _, hasName := e["name"]; hasName {
		t.Errorf("effects[0] should have no name: %+v", e)
	}
	if e["roll"] != "Power Roll + 3" || e["tier1"] != "9 corruption damage" || e["tier2"] != "13 corruption damage" || e["tier3"] != "16 corruption damage" {
		t.Errorf("effects[0] = %+v", e)
	}
}

// Turned Upside Down-shaped: a single-roll triggered action whose Trigger
// paragraph precedes the roll header, and an Effect paragraph follows the
// tiers. Trigger must route to the top-level `trigger` field (statblock.
// schema.json's features[] inherit it via feature.schema.json's $ref), NOT
// into the effects list — and it must NOT reset which entry a later prose
// paragraph is eligible to be, i.e. it doesn't interfere with the ordinary
// attachment rule for what follows.
const turnedUpsideDownFeature = "" +
	"> ❗️ **Turned Upside Down (2 Malice)**\n" +
	">\n" +
	"> | **Area, Magic** |          **Triggered action** |\n" +
	"> |-----------------|------------------------------:|\n" +
	"> | **📏 1 burst**  | **🎯 Each enemy in the area** |\n" +
	">\n" +
	"> **Trigger:** A creature targets the hag with a melee strike.\n" +
	">\n" +
	"> **Power Roll + 3:**\n" +
	">\n" +
	"> - **≤11:** Slide 2\n" +
	"> - **12-16:** Slide 3\n" +
	"> - **17+:** Vertical slide 5\n" +
	">\n" +
	"> **Effect:** While restrained this way, a creature is suspended in midair.\n"

func TestParseStatblockFeatures_TriggerRoutesTopLevel(t *testing.T) {
	got := ParseStatblockFeatures(turnedUpsideDownFeature)
	if len(got) != 1 {
		t.Fatalf("got %d features, want 1", len(got))
	}
	f := got[0]
	if f["trigger"] != "A creature targets the hag with a melee strike." {
		t.Errorf("trigger = %v, want the Trigger paragraph text", f["trigger"])
	}
	effects, _ := f["effects"].([]map[string]any)
	if len(effects) != 2 {
		t.Fatalf("effects = %+v, want 2 entries (roll, Effect) — Trigger must NOT be one of them", f["effects"])
	}
	for _, e := range effects {
		if e["effect"] == "A creature targets the hag with a melee strike." {
			t.Errorf("Trigger text leaked into effects: %+v", e)
		}
	}
	if _, hasName := effects[0]["name"]; hasName {
		t.Errorf("effects[0] should have no name (table-adjacent roll): %+v", effects[0])
	}
	if effects[0]["roll"] != "Power Roll + 3" || effects[0]["tier1"] != "Slide 2" {
		t.Errorf("effects[0] = %+v", effects[0])
	}
	if effects[1]["name"] != "Effect" {
		t.Errorf("effects[1] = %+v, want the Effect entry", effects[1])
	}
}

// No Escape-shaped: two LABELED power rolls (each its own header) with a bare
// prose paragraph between them. Both keep their own header label; neither
// derives one from prose.
const noEscapeFeature = "" +
	"> ☠️ **No Escape (Villain Action 3)**\n" +
	">\n" +
	"> | **Ranged**       |                           **-** |\n" +
	"> |------------------|--------------------------------:|\n" +
	"> | **📏 Ranged 10** | **🎯 Two creatures or objects** |\n" +
	">\n" +
	"> **Effect:** The cryptic makes an initial power roll that calls down stone pillars from the ceiling.\n" +
	">\n" +
	"> **Power Roll + 3:**\n" +
	">\n" +
	"> - **≤11:** 5 damage; prone\n" +
	"> - **12-16:** 9 damage; prone\n" +
	"> - **17+:** 12 damage; prone\n" +
	">\n" +
	"> The cryptic then makes a second power roll that raises stone pillars from the floor.\n" +
	">\n" +
	"> **Power Roll + 3:**\n" +
	">\n" +
	"> - **≤11:** 2 damage; vertical slide 2\n" +
	"> - **12-16:** 3 damage; vertical slide 4\n" +
	"> - **17+:** 4 damage; vertical slide 6\n"

func TestParseStatblockFeatures_MultiRoll_NoEscape(t *testing.T) {
	got := ParseStatblockFeatures(noEscapeFeature)
	if len(got) != 1 {
		t.Fatalf("got %d features, want 1", len(got))
	}
	effects, _ := got[0]["effects"].([]map[string]any)
	if len(effects) != 2 {
		t.Fatalf("effects = %+v, want 2 entries (Effect+roll, prose+roll)", got[0]["effects"])
	}
	// The Effect paragraph and the first roll merge (attachment rule).
	if effects[0]["name"] != "Effect" || effects[0]["roll"] != "Power Roll + 3" || effects[0]["tier1"] != "5 damage; prone" {
		t.Errorf("effects[0] = %+v", effects[0])
	}
	// The bare prose lead-in to the second roll merges with it too — both
	// already have their own header, so neither derives a label from prose.
	if _, hasName := effects[1]["name"]; hasName {
		t.Errorf("effects[1] should have no name (bare prose, not a labeled section): %+v", effects[1])
	}
	if effects[1]["effect"] != "The cryptic then makes a second power roll that raises stone pillars from the floor." {
		t.Errorf("effects[1].effect = %v", effects[1]["effect"])
	}
	if effects[1]["roll"] != "Power Roll + 3" || effects[1]["tier1"] != "2 damage; vertical slide 2" {
		t.Errorf("effects[1] roll/tiers = %+v, want the second roll's own header label", effects[1])
	}
}

func TestParseStatblockEffects_ListItemsKeepTheirLines(t *testing.T) {
	got, _ := parseStatblockEffects(strings.Split(listShapesBody, "\n"), "")
	if want := wantListShapes(); !reflect.DeepEqual(got, want) {
		t.Errorf("effects = %q, want %q", got, want)
	}
}
