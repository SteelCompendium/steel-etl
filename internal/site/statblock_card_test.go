package site

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A minion: organization "Minion", a single passive trait + one ability.
const minionPage = `---
name: Goblin Cutter
organization: Minion
role: Harrier
level: 1
ev: "3"
size: 1S
speed: 6
stamina: "5"
stability: "0"
free_strike: "2"
might: "1"
agility: "2"
reason: "-1"
intuition: "0"
presence: "-1"
keywords:
    - Goblin
type: statblock
---

> 🗡️ **Cutting Strike**
>
> | **Melee, Strike** | **Main action** |
> |-------------------|----------------:|
> | **📏 Melee 1**    | **🎯 One creature** |
>
> **Power Roll + 2:**
>
> - **≤11:** 2 damage
> - **12-16:** 4 damage
> - **17+:** 6 damage

> ⭐️ **Mob Tactics**
>
> The cutter deals 1 extra damage for each other goblin adjacent to its target.
`

// A summoner signature with the dice-in-title power-roll form: the dice live in
// the title and the three tiers are bare digit-led paragraphs below the table.
const summonerDicePage = `---
name: Bound Imp
organization: ""
role: Support
level: 1
ev: "4"
size: 1T
speed: 5
stamina: "8"
stability: "0"
free_strike: "1"
might: "0"
agility: "2"
reason: "1"
intuition: "1"
presence: "0"
keywords:
    - Demon
type: statblock
---

> 🏹 **Spirit Bolt 2d10 + R**
>
> | **Magic, Ranged** | **Main action** |
> |-------------------|----------------:|
> | **📏 Ranged 10**  | **🎯 One creature** |
>
> 11 damage
>
> 16 damage; pushed 1
>
> 21 damage; pushed 2
`

// goldenFixtures maps a golden basename to its source page markdown. The two
// reused constants live in statblock_page_test.go.
var goldenFixtures = map[string]string{
	"devil-high-judge": devilHighJudgePage,
	"link-test":        linkedFieldsPage,
	"minion":           minionPage,
	"summoner-dice":    summonerDicePage,
}

const goldenDir = "testdata/statblock_golden"

// islandFor reproduces exactly what buildStatblockIslandPage feeds the renderer:
// split frontmatter, then build the island from the full body.
func islandFor(page string) sbIsland {
	fm, body := splitFrontmatter(page)
	return buildStatblockIsland(fm, body)
}

// TestStatblockGolden_WriteIslandInputs regenerates the committed island JSON
// inputs the Brave capture script consumes. It only writes when
// STEEL_UPDATE_GOLDEN=1; otherwise it asserts the committed JSON still matches
// the current parser output (so a parser change that drifts the inputs fails
// loudly, telling you to regenerate + recapture).
func TestStatblockGolden_WriteIslandInputs(t *testing.T) {
	update := os.Getenv("STEEL_UPDATE_GOLDEN") == "1"
	for name, page := range goldenFixtures {
		isl := islandFor(page)
		got, err := json.MarshalIndent(isl, "", "  ")
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		got = append(got, '\n')
		path := filepath.Join(goldenDir, name+".island.json")
		if update {
			if err := os.MkdirAll(goldenDir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, got, 0644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v (run STEEL_UPDATE_GOLDEN=1 go test to generate)", name, err)
		}
		if string(got) != string(want) {
			t.Errorf("%s.island.json drifted from parser output — regenerate with STEEL_UPDATE_GOLDEN=1 and recapture golden.html", name)
		}
	}
}

// normalizeStatblockHTML drops insignificant whitespace so a Go single-line
// build matches the browser's outerHTML serialization. Neither side emits
// inter-tag whitespace (the JS html string is fully concatenated; Go uses a
// single Builder), so stripping newlines/tabs + trimming is sufficient.
func normalizeStatblockHTML(s string) string {
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\t", "")
	return strings.TrimSpace(s)
}

// TestStatblockCard_GoldenEquivalence locks renderStatblockCard's DOM against the
// committed golden.html snapshots. The goldens were ORIGINALLY browser-captured from
// the (now-retired) JS render() to prove the build-time port matched it byte-for-byte;
// since that JS renderer is gone, the goldens are now a committed snapshot of the Go
// renderer itself and serve as a regression lock. After an INTENTIONAL DOM change
// (e.g. the <details> bands), regenerate with STEEL_UPDATE_GOLDEN=1 and eyeball the
// diff. (capture-statblock-golden.cjs is a historical relic — it calls the deleted
// window.SCStatblock.render and no longer runs.)
func TestStatblockCard_GoldenEquivalence(t *testing.T) {
	update := os.Getenv("STEEL_UPDATE_GOLDEN") == "1"
	for name, page := range goldenFixtures {
		t.Run(name, func(t *testing.T) {
			got := renderStatblockCard(islandFor(page))
			path := filepath.Join(goldenDir, name+".golden.html")
			if update {
				if err := os.WriteFile(path, []byte(got+"\n"), 0644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (regenerate with STEEL_UPDATE_GOLDEN=1)", err)
			}
			if g, w := normalizeStatblockHTML(got), normalizeStatblockHTML(string(want)); g != w {
				t.Errorf("renderStatblockCard != golden for %s\n--- got ---\n%s\n--- want ---\n%s", name, g, w)
			}
		})
	}
}

// flavorPage is a summoner portfolio summon with a flavor paragraph under the
// heading (in the `flavor` frontmatter field, where the parser lifts it).
const flavorPage = `---
name: Ensnarer
organization: Minion
role: Brute
flavor: This vaguely humanoid form is warped and distorted by a demon nestled inside them.
size: 1M
speed: 5
stamina: "2"
stability: "0"
free_strike: "2"
might: "2"
agility: "0"
reason: "-1"
intuition: "-1"
presence: "-1"
keywords:
    - Demon
type: statblock
---

> ⭐️ **Soulsight**
>
> Each creature adjacent to the ensnarer can't be hidden from them.
`

// TestStatblockCard_RendersFlavor locks the fix for the missing summon flavor
// text: buildStatblockIsland must read `flavor` from frontmatter and
// renderStatblockCard must emit it as an .sb__flavor block between the head and
// the stat row (matching the book layout: flavor under the name, before stats).
func TestStatblockCard_RendersFlavor(t *testing.T) {
	isl := islandFor(flavorPage)
	if isl.Flavor == "" {
		t.Fatal("buildStatblockIsland did not populate Flavor from frontmatter")
	}
	html := renderStatblockCard(isl)
	if !strings.Contains(html, `class="sb__flavor"`) {
		t.Errorf("card missing sb__flavor block:\n%s", html)
	}
	if !strings.Contains(html, "vaguely humanoid form") {
		t.Errorf("card missing flavor text:\n%s", html)
	}
	headIdx := strings.Index(html, "sc-head")
	flavorIdx := strings.Index(html, "sb__flavor")
	defIdx := strings.Index(html, "sb__defenses")
	if headIdx < 0 || flavorIdx < 0 || defIdx < 0 || !(headIdx < flavorIdx && flavorIdx < defIdx) {
		t.Errorf("sb__flavor not positioned between head and defenses (head=%d flavor=%d def=%d)", headIdx, flavorIdx, defIdx)
	}
	if !strings.Contains(html, ` id="sc-feat-`) {
		t.Errorf("statblock feature heads must carry sc-feat- ids (SC-306):\n%s", html)
	}
}

// TestStatblockCard_NoFlavorBlockWhenAbsent guards against an empty .sb__flavor
// shell on the many statblocks that have no flavor paragraph.
func TestStatblockCard_NoFlavorBlockWhenAbsent(t *testing.T) {
	if strings.Contains(renderStatblockCard(islandFor(minionPage)), "sb__flavor") {
		t.Error("card emitted sb__flavor block when no flavor present")
	}
}

func TestRenderStatblockHead_OmitsEmptyEV(t *testing.T) {
	withEV := renderStatblockHead(sbIsland{Name: "X", Level: "1", Role: "Brute", RoleKey: "brute", EV: "32"})
	if !strings.Contains(withEV, "EV 32") {
		t.Errorf("expected EV when present: %s", withEV)
	}
	noEV := renderStatblockHead(sbIsland{Name: "Panther", Level: "1", Role: "Companion", RoleKey: "leader", EV: ""})
	if strings.Contains(noEV, "sc-head__right-deck") {
		t.Errorf("expected no right-deck slot when EV/cost empty: %s", noEV)
	}
}

func TestRenderStatblockHead_SixSlot(t *testing.T) {
	d := sbIsland{
		KindNoun: "Monster", Name: "Goblin Cutter", Eyebrow: "Goblin, Humanoid",
		Level: "1", Role: "Minion Harrier", RoleKey: "harrier", EV: "4",
	}
	got := renderStatblockHead(d)
	for _, want := range []string{
		`<header class="sc-head sb__head">`,
		`sc-head__left-eyebrow sc-head__slot--line">Monster</div>`,
		`<h2 class="sc-head__slot sc-head__left-primary sc-head__slot--line">Goblin Cutter</h2>`,
		`sc-head__left-deck sc-head__slot--line">Goblin, Humanoid</div>`,
		`sc-head__right-eyebrow sc-head__slot--chip">Level 1</div>`,
		`sc-head__right-primary sc-head__slot--mini" data-role="harrier">Minion Harrier</div>`,
		`sc-head__right-deck sc-head__slot--chip">EV 4</div>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestStatblockKindNoun(t *testing.T) {
	cases := map[string]string{
		"mcdm.monsters.v1/monster.rival.1st-echelon.statblock/rival-fury":               "Monster",
		"mcdm.summoner.v1/monster.rival.1st-echelon.statblock/rival-summoner":           "Monster",
		"mcdm.summoner.v1/monster.rival.1st-echelon.summoner.minion.statblock/skeleton": "Summon",
		"mcdm.monsters.v1/monster.goblin.statblock/cutter":                              "Monster",
		"mcdm.beastheart.v1/monster.companion.beastheart.statblock/wolf":                "Companion",
		"mcdm.monsters.v1/monster.retainer.statblock/squire":                            "Retainer",
		"mcdm.summoner.v1/monster.minion.summoner.fire.statblock/x":                     "Summon",
		"mcdm.summoner.v1/monster.retainer.summoner.minion.statblock/gorrre":            "Summon",
		"mcdm.summoner.v1/monster.retainer.statblock/devil-detective":                   "Retainer",
		"mcdm.heroes.v1/monster.summon.elementalist.statblock/source-of-earth":          "Summon",
	}
	for scc, want := range cases {
		if got := statblockKindNoun(scc); got != want {
			t.Errorf("statblockKindNoun(%q) = %q, want %q", scc, got, want)
		}
	}
}

func TestStatblockFeature_SixSlotHead(t *testing.T) {
	f := sbFeature{Name: "Cleave", Action: "main", Usage: "Main Action", Cost: "Signature", Kind: "ability"}
	got := renderStatblockFeature(f)
	for _, want := range []string{
		`sc-head__left-primary sc-head__slot--line">Cleave</h3>`,
		// cost rides the right primary lane as a chip (not the mini-title)
		`sc-head__right-primary sc-head__slot--chip">Signature</div>`,
		// the little action glyph, no decorative crest shield
		`<span class="sb__feat-icon"><span class="sb__feat-glyph">`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// scope the negative checks to the head; usage (action type) legitimately
	// still renders in the body keyword/action block below.
	head := got
	if i := strings.Index(got, "</header>"); i >= 0 {
		head = got[:i]
	}
	for _, notWant := range []string{
		"sc-crest",              // crest shield retired on sub-features
		"sc-head__slot--mini",   // cost is a chip now, not the big mini-title
		"Main Action",           // usage is not in the head (it reads in sb__ku below)
		"sc-head__left-eyebrow", // sub-feature must not emit eyebrow lanes
		"sc-head__right-eyebrow",
	} {
		if strings.Contains(head, notWant) {
			t.Errorf("head should not contain %q:\n%s", notWant, head)
		}
	}
}

// snackiesPage is the Wode Hag's "Snackies for Sweeties" villain action
// (SC-308): a labeled poison-damage roll, an Effect section, a Special section
// naming an "Agility test", and a header-less second tier list with the PC
// outcomes. Before the fix the second list silently overwrote the first.
const snackiesPage = `---
name: Wode Hag
organization: Solo
role: Controller
level: "5"
ev: "56"
size: 1M
speed: 5
stamina: "100"
stability: "1"
free_strike: "3"
might: "0"
agility: "2"
reason: "1"
intuition: "1"
presence: "2"
type: statblock
---

> ☠️ **Snackies for Sweeties (Villain Action 1)**
>
> | **Area, Magic** |                            **-** |
> |-----------------|---------------------------------:|
> | **📏 5 burst**  | **🎯 Each creature in the area** |
>
> **Effect:** The hag attaches an ornate explosive pastry to each target who has A < 2. At the end of the round, the hag makes one power roll against each creature with a pastry attached to them.
>
> **Power Roll + 3:**
>
> - **≤11:** 6 poison damage
> - **12-16:** 10 poison damage
> - **17+:** 13 poison damage
>
> **Special:** A creature wearing a pastry or adjacent to a creature wearing a pastry can attempt an **Agility test** to remove the pastry as a maneuver.
>
> - **≤11:** The hag makes the power roll for all pastries.
> - **12-16:** The pastry is not removed.
> - **17+:** The pastry is removed and can no longer explode.
`

// TestStatblockCard_MultiRoll_Snackies locks the SC-308 fix end to end: the
// rendered card must show BOTH tier tables — the poison-damage roll in the
// first .sc-ability__pr and an "Agility Test" head (pre span, no chars span)
// on the second — with the Special section between them, in that DOM order.
func TestStatblockCard_MultiRoll_Snackies(t *testing.T) {
	got := renderStatblockCard(islandFor(snackiesPage))

	firstPR := strings.Index(got, `<div class="sc-ability__pr">`)
	poisonIdx := strings.Index(got, "6 poison damage")
	specialIdx := strings.Index(got, `<span class="tag">Special</span>`)
	agilityHeadIdx := strings.Index(got, `<span class="pre">Agility Test</span>`)
	pcOutcomeIdx := strings.Index(got, "The hag makes the power roll for all pastries.")

	// Guard every index BEFORE deriving secondPanelStart from agilityHeadIdx
	// (SC-308 review L-5) — slicing got[:agilityHeadIdx] with agilityHeadIdx
	// == -1 would panic on a slice-bounds error instead of failing cleanly
	// with the diagnostic message below.
	for name, idx := range map[string]int{
		"first .sc-ability__pr": firstPR, "poison damage tier": poisonIdx,
		"Special section tag": specialIdx, "Agility Test head": agilityHeadIdx,
		"PC test outcome tier": pcOutcomeIdx,
	} {
		if idx < 0 {
			t.Fatalf("missing %s in:\n%s", name, got)
		}
	}
	secondPanelStart := strings.LastIndex(got[:agilityHeadIdx], `<div class="sc-ability__pr">`)
	if secondPanelStart < 0 {
		t.Fatalf("missing second .sc-ability__pr before the Agility Test head in:\n%s", got)
	}
	if !(firstPR < poisonIdx && poisonIdx < specialIdx && specialIdx < secondPanelStart &&
		secondPanelStart < agilityHeadIdx && agilityHeadIdx < pcOutcomeIdx) {
		t.Errorf("wrong DOM order (want: first pr < poison tier < Special < second pr < Agility Test head < PC outcome):\n%s", got)
	}
	// The derived-label head reuses the existing pr-head markup with the label
	// in the `pre` span and no `chars` span (no new CSS class).
	secondHead := got[secondPanelStart:agilityHeadIdx] + `<span class="pre">Agility Test</span></div>`
	if strings.Contains(secondHead, `class="chars"`) {
		t.Errorf("derived-label head should have no chars span:\n%s", secondHead)
	}
}

// The scroll-in mini header is aria-hidden plain text: a linked meta value shows
// its link text there, never raw markdown or an anchor.
func TestRenderStatblockSticky_MetaLinksAsPlainText(t *testing.T) {
	got := renderStatblockSticky(sbIsland{Meta: sbMeta{
		Immunity: "Attuned 3 (see [Elementally Attuned](../ea.md))",
		Weakness: "[Fire](../fire.md) 2",
		Movement: "[Fly](../fly.md)",
		Captain:  sbCaptain{Label: "Skills", Value: "[Sneak](../sneak.md), [Hide](../hide.md)"},
	}})
	want := `<div class="sb__sticky-row2"><span class="sm"><b>Movement</b>Fly</span>` +
		`<span class="sm"><b>Skills</b>Sneak, Hide</span>` +
		`<span class="sm"><b>Immunity</b>Attuned 3 (see Elementally Attuned)</span>` +
		`<span class="sm"><b>Weakness</b>Fire 2</span></div>`
	if !strings.Contains(got, want) {
		t.Errorf("sticky row2 should carry link text only; got:\n%s", got)
	}
}

// A list in a statblock feature is a real <ul>, in every entry kind; its wrapper
// is a <div> of the same class, since a <p> or <span> cannot hold one.
func TestStatblockCard_RendersLists(t *testing.T) {
	render := func(body string) string {
		t.Helper()
		f, ok := parseStatblockIslandFeature("• **Watcher**\n\n" + body)
		if !ok {
			t.Fatal("not parsed")
		}
		return renderStatblockFeature(f)
	}
	const list = "- One.\n- Two\n  wraps here."
	const ul = `<ul><li>One.</li><li>Two wraps here.</li></ul>`

	got := render(flavorTestTable + "\n\n**Effect:** Pick:\n" + list +
		"\n\n**2 Malice:** Also:\n" + list +
		"\n\n" + list +
		"\n\n- **≤11:** 2 damage\n- **17+:** 6 damage" +
		"\n\nIt takes 8 - the number of squares.")
	for _, want := range []string{
		`<div class="sc-ability__section-body"><p>Pick:</p>` + ul + `</div>`,
		`<div class="txt"><p>Also:</p>` + ul + `</div>`,
		`<div class="sb__feat-trailing">` + ul + `</div><div class="sc-ability__pr">`,
		`<p class="sb__feat-trailing">It takes 8 - the number of squares.</p>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, got)
		}
	}

	got = render("Lead.\n" + list)
	if want := `<div class="sb__feat-body"><p>Lead.</p>` + ul + `</div>`; !strings.Contains(got, want) {
		t.Errorf("passive body: want %q in:\n%s", want, got)
	}
}
