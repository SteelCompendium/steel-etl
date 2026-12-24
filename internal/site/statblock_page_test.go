package site

import (
	"reflect"
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/content"
	"gopkg.in/yaml.v3"
)

// A representative md-linked statblock page (verbatim shape from
// data-bestiary/en/md-linked): Signature ability w/ labeled power roll +
// Malice enhancement, a test-result ability (no power-roll header), passive
// traits, and villain actions.
const devilHighJudgePage = `---
agility: 3
ev: "32"
free_strike: 6
immunities:
    - Fire 5
intuition: 1
keywords:
    - Devil
    - Infernal
level: 6
might: 1
movement: Fly
name: Devil High Judge
organization: Leader
presence: 2
reason: 0
scc: mcdm.monsters.v1/monster.devils.statblock/devil-high-judge
size: 1M
speed: 7
stability: 2
stamina: "181"
type: statblock
---

|    Devil, Infernal     |          -          |      Level 6       |        Leader         |        EV 32         |
|:----------------------:|:-------------------:|:------------------:|:---------------------:|:--------------------:|
|     **1M**<br>Size     |   **7**<br>Speed    | **181**<br>Stamina |  **2**<br>Stability   | **6**<br>Free Strike |
| **Fire 5**<br>Immunity | **Fly**<br>Movement |         -          | **-**<br>With Captain |  **-**<br>Weakness   |
|    **+1**<br>Might     |  **+3**<br>Agility  |  **+0**<br>Reason  |  **+1**<br>Intuition  |  **+2**<br>Presence  |

> 🏹 **Infernal Decree (Signature Ability)**
>
> | **Magic, Ranged, Strike** |                   **Main action** |
> |---------------------------|----------------------------------:|
> | **📏 Ranged 12**          | **🎯 Three creatures or objects** |
>
> **Power Roll + 4:**
>
> - **≤11:** 10 damage; P < 2 the target can't hide (save ends)
> - **12-16:** 15 damage; P < 3 the target can't hide (save ends)
> - **17+:** 19 damage; P < 4 the target can't hide (save ends)
>
> **2 Malice:** While a target is unable to hide this way, any strike against them made by a devil gains an edge.

> ❗️ **Devilish Suggestion (2 Malice)**
>
> | **Magic, Ranged** |           **[Triggered action](../../rule/combat/triggered-action.md)** |
> |-------------------|-------------------------------:|
> | **📏 Ranged 5**   | **🎯 The triggering creature** |
>
> **Trigger:** A creature targets the high judge with a strike.
>
> **Effect:** The target makes a **Presence test**.
>
> - **≤11:** The target is charmed (save ends).
> - **12-16:** The high judge chooses a new target for the strike.
> - **17+:** The target takes a bane on the strike.
>
> While charmed this way, a creature treats the high judge as an ally.

> ⭐️ **True Name**
>
> If a creature within 10 squares speaks the high judge's true name, the high judge loses their damage immunities until the end of the encounter.

> ☠️ **All Rise (Villain Action 1)**
>
> | **Area, Magic** |                         **-** |
> |-----------------|------------------------------:|
> | **📏 3 burst**  | **🎯 Each enemy in the area** |
>
> **Effect:** The target makes a **Presence test**.
>
> - **≤11:** 15 psychic damage; the target is charmed (save ends)
> - **12-16:** 12 psychic damage; the target is charmed (save ends)
> - **17+:** 7 psychic damage
`

func featureByName(feats []sbFeature, name string) *sbFeature {
	for i := range feats {
		if feats[i].Name == name {
			return &feats[i]
		}
	}
	return nil
}

func TestBuildStatblockIsland_DevilHighJudge(t *testing.T) {
	fm, body := splitFrontmatter(devilHighJudgePage)
	isl := buildStatblockIsland(fm, body)

	if isl.Name != "Devil High Judge" {
		t.Errorf("name = %q", isl.Name)
	}
	if isl.Eyebrow != "Devil, Infernal" {
		t.Errorf("eyebrow = %q, want %q", isl.Eyebrow, "Devil, Infernal")
	}
	if isl.Role != "Leader" || isl.RoleKey != "leader" {
		t.Errorf("role/roleKey = %q/%q, want Leader/leader", isl.Role, isl.RoleKey)
	}
	if isl.EV != "32" || isl.Level != "6" {
		t.Errorf("ev/level = %q/%q", isl.EV, isl.Level)
	}
	if isl.ID != "devil-high-judge" {
		t.Errorf("id = %q", isl.ID)
	}

	// Defenses (5) + characteristics (5, signed).
	if got := len(isl.Defenses); got != 5 {
		t.Fatalf("defenses len = %d", got)
	}
	if isl.Defenses[2] != (sbLV{L: "Stamina", V: "181"}) {
		t.Errorf("stamina cell = %+v", isl.Defenses[2])
	}
	wantChars := map[string]string{"Might": "+1", "Agility": "+3", "Reason": "+0", "Intuition": "+1", "Presence": "+2"}
	for _, c := range isl.Characteristics {
		if wantChars[c.L] != c.V {
			t.Errorf("char %s = %q, want %q", c.L, c.V, wantChars[c.L])
		}
	}

	// Meta 2×2.
	if isl.Meta.Immunity != "Fire 5" || isl.Meta.Movement != "Fly" || isl.Meta.Weakness != "—" {
		t.Errorf("meta = %+v", isl.Meta)
	}
	// The high judge is a Leader (no captain bonus in the grid, no with_captain
	// frontmatter) — statblockMeta4 drops the cell rather than showing a blank
	// "With Captain" (FOLLOWUPS #7 piece 2).
	if isl.Meta.Captain != (sbCaptain{}) {
		t.Errorf("captain = %+v, want zero value (no captain bonus)", isl.Meta.Captain)
	}

	// ── Signature ability: labeled power roll + Malice enhancement ──
	dec := featureByName(isl.Features, "Infernal Decree")
	if dec == nil {
		t.Fatal("Infernal Decree feature missing")
	}
	if dec.Kind != "ability" || dec.Action != "main" {
		t.Errorf("decree kind/action = %q/%q", dec.Kind, dec.Action)
	}
	if dec.Cost != "Signature" {
		t.Errorf("decree cost = %q, want Signature", dec.Cost)
	}
	if dec.Usage != "Main action" {
		t.Errorf("decree usage = %q", dec.Usage)
	}
	if want := []string{"Magic", "Ranged", "Strike"}; strings.Join(dec.Keywords, ",") != strings.Join(want, ",") {
		t.Errorf("decree keywords = %v", dec.Keywords)
	}
	if dec.Distance != "Ranged 12" || dec.Target != "Three creatures or objects" {
		t.Errorf("decree dist/target = %q / %q", dec.Distance, dec.Target)
	}
	// SC-308 round 3b: Effects = [roll-only (table-adjacent, nothing to attach
	// to), cost enhancement (nothing follows it)].
	if len(dec.Effects) != 2 {
		t.Fatalf("decree effects = %+v, want 2 entries (roll, cost enhancement)", dec.Effects)
	}
	if dec.Effects[0].Roll == nil || dec.Effects[0].Roll.Formula != "+ 4" {
		t.Fatalf("decree effects[0].Roll = %+v", dec.Effects[0].Roll)
	}
	if dec.Effects[0].Roll.Tiers["low"] == "" || dec.Effects[0].Roll.Tiers["high"] == "" {
		t.Errorf("decree tiers = %+v", dec.Effects[0].Roll.Tiers)
	}
	if dec.Effects[1].Cost != "2 Malice" {
		t.Errorf("decree effects[1] = %+v, want the 2 Malice cost entry", dec.Effects[1])
	}

	// ── Test-result ability: no power-roll header → formula "" + sections + trailing ──
	sug := featureByName(isl.Features, "Devilish Suggestion")
	if sug == nil {
		t.Fatal("Devilish Suggestion missing")
	}
	if sug.Action != "triggered" {
		t.Errorf("suggestion action = %q", sug.Action)
	}
	// A linked usage cell keeps its raw markdown link (same treatment as
	// distance/target) — not stripped to text; richSb resolves it at render.
	if want := "[Triggered action](../../rule/combat/triggered-action.md)"; sug.Usage != want {
		t.Errorf("suggestion usage = %q, want %q", sug.Usage, want)
	}
	if sug.Cost != "2 Malice" {
		t.Errorf("suggestion cost = %q", sug.Cost)
	}
	// SC-308 round 3b: Effects = [Trigger, Effect+header-less roll (attaches to
	// the paragraph immediately before it), trailing bare prose] — exact
	// document order, nothing hoisted.
	if len(sug.Effects) != 3 {
		t.Fatalf("suggestion effects = %+v, want 3 entries (Trigger, Effect+roll, trailing prose)", sug.Effects)
	}
	if sug.Effects[0].Name != "Trigger" {
		t.Errorf("suggestion effects[0] = %+v, want the Trigger entry FIRST", sug.Effects[0])
	}
	if sug.Effects[1].Name != "Effect" || sug.Effects[1].Roll == nil || sug.Effects[1].Roll.Formula != "" {
		t.Fatalf("suggestion effects[1] = %+v, want Effect+header-less roll", sug.Effects[1])
	}
	if sug.Effects[1].Roll.Label != "Presence Test" {
		t.Errorf("suggestion effects[1].Roll.Label = %q, want 'Presence Test' (derived from its own Effect text)", sug.Effects[1].Roll.Label)
	}
	if !strings.HasPrefix(sug.Effects[2].Effect, "While charmed") {
		t.Errorf("suggestion effects[2] = %+v, want the trailing prose", sug.Effects[2])
	}

	// ── Passive trait: no table → kind passive, body set ──
	tn := featureByName(isl.Features, "True Name")
	if tn == nil {
		t.Fatal("True Name missing")
	}
	if tn.Kind != "passive" || tn.Action != "passive" {
		t.Errorf("true name kind/action = %q/%q", tn.Kind, tn.Action)
	}
	// SC-308 review r3, C-1: Effects is no longer nulled for an all-bare-prose
	// passive — Body stays the render path for this case (unchanged rendering),
	// but the underlying data now also carries the same text as one effects
	// entry (harmless; a table-less feature with any LABELED section instead
	// falls through to the Effects walk, covered by TestBuildStatblockIsland_
	// SoloMonsterTrait below).
	if !strings.Contains(tn.Body, "true name") {
		t.Errorf("true name body = %q", tn.Body)
	}
	if len(tn.Effects) != 1 || tn.Effects[0].Effect != tn.Body {
		t.Errorf("true name effects = %+v, want 1 entry mirroring Body", tn.Effects)
	}

	// ── Villain action: cost "Villain Action 1" → kind villain ──
	ar := featureByName(isl.Features, "All Rise")
	if ar == nil {
		t.Fatal("All Rise missing")
	}
	if ar.Kind != "villain" || ar.Action != "villain" {
		t.Errorf("all rise kind/action = %q/%q", ar.Kind, ar.Action)
	}
	if ar.Cost != "Villain Action 1" {
		t.Errorf("all rise cost = %q", ar.Cost)
	}
}

// TestBuildStatblockIsland_SoloMonsterTrait locks SC-308 review r3's C-1 fix:
// a table-less trait whose ENTIRE body is labeled paragraphs (no bare prose at
// all — the "Solo Monster" shape: End Effect + Solo Turns) must keep both
// sections on the site card. Verbatim shape from the Monsters book (arixx,
// ashen-hoarder, …) — the SITE parser reads already-link-swept md-linked pages
// (relative-path links only), so this fixture is unlinked; the source book's
// linked "**[End Effect](scc.v1:…):**" label is covered for the DATA path by
// TestParseStatblockFeatures_SoulSteal_LinkedCost / the Effect-label case in
// internal/content (I-1).
const soloMonsterTrait = "> ☠️ **Solo Monster**\n" +
	">\n" +
	"> **End Effect:** At the end of each of their turns, the creature can take 5 damage to end one effect on them that can be ended by a saving throw. This damage can't be reduced in any way.\n" +
	">\n" +
	"> **Solo Turns:** The creature can take two turns each round. They can't take turns consecutively.\n"

func TestBuildStatblockIsland_SoloMonsterTrait(t *testing.T) {
	feats := parseStatblockIslandFeatures(soloMonsterTrait)
	if len(feats) != 1 {
		t.Fatalf("got %d features, want 1", len(feats))
	}
	f := feats[0]
	if f.Kind != "passive" || f.Action != "passive" {
		t.Errorf("kind/action = %q/%q, want passive/passive", f.Kind, f.Action)
	}
	if f.Body != "" {
		t.Errorf("Body = %q, want empty (a labeled-section trait renders through Effects, not Body)", f.Body)
	}
	if len(f.Effects) != 2 {
		t.Fatalf("Effects = %+v, want 2 named entries (End Effect, Solo Turns)", f.Effects)
	}
	if f.Effects[0].Name != "End Effect" {
		t.Errorf("Effects[0].Name = %q, want 'End Effect'", f.Effects[0].Name)
	}
	if !strings.Contains(f.Effects[0].Effect, "take 5 damage to end one effect") {
		t.Errorf("Effects[0].Effect = %q", f.Effects[0].Effect)
	}
	if f.Effects[1].Name != "Solo Turns" {
		t.Errorf("Effects[1].Name = %q, want 'Solo Turns'", f.Effects[1].Name)
	}

	// Render: both sections must appear on the card (the actual bug — the
	// data was already correct; only the site render dropped them).
	html := renderStatblockFeature(f)
	if !strings.Contains(html, `<span class="tag">End Effect</span>`) {
		t.Errorf("rendered card is missing the End Effect section:\n%s", html)
	}
	if !strings.Contains(html, `<span class="tag">Solo Turns</span>`) {
		t.Errorf("rendered card is missing the Solo Turns section:\n%s", html)
	}
}

// A value ending in its own cell label ("Your maximum Stamina" under
// "Stamina") prints without it; every other value prints as written (SC-452).
func TestBuildStatblockIsland_DefenseValueDropsOwnLabel(t *testing.T) {
	d := buildStatblockIsland("name: Aspect\nsize: \"2\"\nfree_strike: = yours\nstamina: Your maximum Stamina\nmovement: Teleport", "")
	want := []sbLV{
		{L: "Size", V: "2"}, {L: "Speed", V: "—"}, {L: "Stamina", V: "Your maximum"},
		{L: "Stability", V: "—"}, {L: "Free Strike", V: "= yours"},
	}
	if !reflect.DeepEqual(d.Defenses, want) {
		t.Errorf("defenses: got %+v, want %+v", d.Defenses, want)
	}
}

func TestBuildStatblockIslandPage_EmitsCard(t *testing.T) {
	out, ok := buildStatblockIslandPage([]byte(devilHighJudgePage))
	if !ok {
		t.Fatal("expected statblock page to be rewritten")
	}
	s := string(out)
	// Build-time .sb-wrap card, no JSON island.
	if !strings.Contains(s, `<div class="sb-wrap" data-role="leader" data-creature="devil-high-judge">`) {
		t.Fatal("sb-wrap card missing")
	}
	if strings.Contains(s, "sc-statblock-mount") || strings.Contains(s, "sc-statblock-data") {
		t.Error("JSON island markup should be gone")
	}
	// Frontmatter preserved.
	if !strings.HasPrefix(s, "---\n") || !strings.Contains(s, "type: statblock") {
		t.Error("frontmatter not preserved")
	}
	// A representative rendered feature is present.
	if !strings.Contains(s, "Infernal Decree") || !strings.Contains(s, `class="sb__features"`) {
		t.Error("rendered features missing")
	}

	// Non-statblock pages pass through untouched.
	if _, ok := buildStatblockIslandPage([]byte("---\ntype: ability\nname: X\n---\n\nbody")); ok {
		t.Error("non-statblock page should not be rewritten")
	}
}

// linkedFieldsPage exercises every feature field that can carry a source link:
// the title's parenthetical (Signature / Malice cost / Villain Action — with the
// link's own "(…)" nested inside the group), the enhancement cost, a section
// label, and a feature name that is itself a link. Links arrive as relative ".md"
// links (the gen link-sweep) and are stored RAW in the island; richSb resolves
// them to directory URLs at render (asserted at the end of the test).
const linkedFieldsPage = `---
name: Link Test Monster
organization: ""
role: Brute
level: 1
type: statblock
---

> 🏹 **Accursed Bite ([Signature Ability](signature-ability.md))**
>
> | **Magic** |        **Main action** |
> |-----------|-----------------------:|
> | **📏 Melee 1** | **🎯 One creature** |
>
> **Power Roll + 3:**
>
> - **≤11:** 5 damage
> - **12-16:** 8 damage
> - **17+:** 11 damage
>
> **2 [Malice](malice.md):** The target is weakened.
>
> **[End Effect](end-effect.md):** The effect ends.

> ☠️ **Final Judgment ([Villain Action](villain-action.md) 3)**
>
> | **Magic** |   **-** |
> |-----------|--------:|
> | **📏 5 burst** | **🎯 Each enemy** |
>
> **Effect:** Massive damage.

> ⭐️ **[Solo](solo.md) Monster**
>
> This creature acts alone.

> ⭐️ **[End Effect](end-effect.md)**
>
> At the end of each turn, the creature can take damage to end an effect.
`

func TestBuildStatblockIsland_PreservesRawLinksInAllFields(t *testing.T) {
	fm, body := splitFrontmatter(linkedFieldsPage)
	isl := buildStatblockIsland(fm, body)

	// ── name parenthetical: Signature → cost "Signature", name cleaned ──
	bite := featureByName(isl.Features, "Accursed Bite")
	if bite == nil {
		t.Fatal("Accursed Bite missing (linked signature paren broke title split)")
	}
	if bite.Cost != "Signature" {
		t.Errorf("bite cost = %q, want Signature", bite.Cost)
	}
	// SC-308 round 3b: Effects = [roll-only, cost enhancement, End Effect
	// section] — the table-adjacent roll has nothing to attach to; the cost and
	// section paragraphs each have nothing following them.
	if len(bite.Effects) != 3 {
		t.Fatalf("bite effects = %+v, want 3 entries (roll, cost, End Effect)", bite.Effects)
	}
	// ── enhancement cost: "2 [Malice](…)" link kept raw, not stripped ──
	if want := "2 [Malice](malice.md)"; bite.Effects[1].Cost != want {
		t.Errorf("enhancement cost = %q, want %q", bite.Effects[1].Cost, want)
	}
	// ── section label: "[End Effect](…)" link kept raw ──
	var endEff *sbEffect
	for i := range bite.Effects {
		if strings.Contains(bite.Effects[i].Name, "End Effect") {
			endEff = &bite.Effects[i]
		}
	}
	if endEff == nil {
		t.Fatalf("End Effect entry missing; effects = %+v", bite.Effects)
	}
	if want := "[End Effect](end-effect.md)"; endEff.Name != want {
		t.Errorf("section label = %q, want %q", endEff.Name, want)
	}

	// ── villain action: linked "[Villain Action](…) 3" still classifies villain,
	//    cost keeps the raw link, name cleaned ──
	vj := featureByName(isl.Features, "Final Judgment")
	if vj == nil {
		t.Fatal("Final Judgment missing (linked villain paren broke title split)")
	}
	if vj.Kind != "villain" || vj.Action != "villain" {
		t.Errorf("villain kind/action = %q/%q", vj.Kind, vj.Action)
	}
	if want := "[Villain Action](villain-action.md) 3"; vj.Cost != want {
		t.Errorf("villain cost = %q, want %q", vj.Cost, want)
	}

	// ── feature name that is itself a link (no paren) is kept raw ──
	solo := featureByName(isl.Features, "[Solo](solo.md) Monster")
	if solo == nil {
		t.Fatalf("link-named trait missing; names = %v", featureNames(isl.Features))
	}

	// ── feature whose ENTIRE title is a link: the link's own "(url)" must not be
	//    mistaken for a trailing cost parenthetical (would yield name "[End Effect]"
	//    + a bare-URL cost). Name stays the raw link; no cost. ──
	ee := featureByName(isl.Features, "[End Effect](end-effect.md)")
	if ee == nil {
		t.Fatalf("link-only-titled trait missing; names = %v", featureNames(isl.Features))
	}
	if ee.Cost != "" {
		t.Errorf("link-only title produced spurious cost = %q", ee.Cost)
	}

	// ── render resolves the raw targets to served directory URLs (richSb →
	//    cardHref), the single resolve point that replaced the old parse-time
	//    resolveSbLinks pre-pass. ──
	card := renderStatblockCard(isl)
	for _, want := range []string{
		`href="../malice/"`,
		`href="../end-effect/"`,
		`href="../villain-action/"`,
		`href="../solo/"`,
	} {
		if !strings.Contains(card, want) {
			t.Errorf("rendered card missing resolved link %s", want)
		}
	}
	if strings.Contains(card, ".md\"") {
		t.Error("rendered card still contains an unresolved .md href")
	}
}

func featureNames(feats []sbFeature) []string {
	var out []string
	for _, f := range feats {
		out = append(out, f.Name)
	}
	return out
}

func TestBuildStatblockIsland_ProvenanceEyebrowOverridesKeywords(t *testing.T) {
	// A rival summoner minion: keywords say "—", but the scc carries echelon +
	// rival context, so the Eyebrow field must be the derived provenance.
	fm := "name: Zombie Titan\n" +
		"organization: Minion\n" +
		"role: Defender\n" +
		"keywords:\n    - —\n" +
		"scc: mcdm.summoner.v1/monster.rival.4th-echelon.summoner.minion/zombie-titan\n"
	got := buildStatblockIsland(fm, "")
	if got.Eyebrow != "Rival Summoner Summon · Echelon 4" {
		t.Errorf("Eyebrow = %q, want %q", got.Eyebrow, "Rival Summoner Summon · Echelon 4")
	}
}

func TestBuildStatblockIsland_ElementalDomainsAppendedToEyebrow(t *testing.T) {
	// A summoner elemental minion: keywords arrive distributed per-domain
	// ("Elemental (Air)", "Elemental (Earth)"). The provenance eyebrow stays,
	// with the book-faithful domain parenthetical appended so the head reads
	// like the sourcebook ("Summoner Minion · Elemental (Air, Earth)").
	fm := "name: Desolation of Sand\n" +
		"organization: Minion\n" +
		"role: Hexer\n" +
		"keywords:\n    - Elemental (Air)\n    - Elemental (Earth)\n" +
		"scc: mcdm.summoner.v1/monster.minion.summoner.elemental.statblock/desolation-of-sand\n"
	got := buildStatblockIsland(fm, "")
	if got.Eyebrow != "Summoner Minion · Elemental (Air, Earth)" {
		t.Errorf("Eyebrow = %q, want %q", got.Eyebrow, "Summoner Minion · Elemental (Air, Earth)")
	}
}

func TestCollapseKeywords(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want string
	}{
		{"distributed domains recollapse", []string{"Elemental (Air)", "Elemental (Earth)"}, "Elemental (Air, Earth)"},
		{"single domain", []string{"Elemental (Fire)"}, "Elemental (Fire)"},
		{"plain multi keyword", []string{"Humanoid", "Goblin"}, "Humanoid, Goblin"},
		{"bare keyword", []string{"Undead"}, "Undead"},
		{"base and qualified mix preserves order", []string{"Dragon", "Elemental (Fire)", "Elemental (Air)"}, "Dragon, Elemental (Fire, Air)"},
		{"empty", nil, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := collapseKeywords(tc.in); got != tc.want {
				t.Errorf("collapseKeywords(%v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestBuildStatblockIsland_NonSummonerKeepsKeywords(t *testing.T) {
	// A Monsters-book statblock keeps its real keyword-derived ancestry.
	fm := "name: Goblin Warrior\n" +
		"organization: Minion\n" +
		"role: Harrier\n" +
		"keywords:\n    - Humanoid\n    - Goblin\n" +
		"scc: mcdm.monsters.v1/monster.goblins.statblock/goblin-warrior\n"
	got := buildStatblockIsland(fm, "")
	if got.Eyebrow != "Humanoid, Goblin" {
		t.Errorf("Eyebrow = %q, want %q", got.Eyebrow, "Humanoid, Goblin")
	}
}

// TestStatblockMeta4 locks the fix for FOLLOWUPS #7 piece 2: the 4th .sb__meta
// cell is context-driven instead of an always-"With Captain" label that
// previously never picked up a real captain bonus (buildStatblockIsland used
// to derive it from a body-prose regex that only ever matched the corpus's
// one illustrative @classify:false example — real grid values live in the
// `with_captain` frontmatter field ParseStatblockFields already parses).
func TestStatblockMeta4(t *testing.T) {
	tests := []struct {
		name      string
		fm        string
		body      string
		wantLabel string
		wantValue string
	}{
		{
			name:      "Monsters-book minion with a real captain bonus (goblin-sniper shape)",
			fm:        "scc: mcdm.monsters.v1/monster.goblin.statblock/goblin-sniper\nwith_captain: +5 bonus to ranged distance\n",
			wantLabel: "With Captain",
			wantValue: "+5 bonus to ranged distance",
		},
		{
			name:      "Monsters-book leader/solo with no captain bonus drops the cell",
			fm:        "scc: mcdm.monsters.v1/monster.devil/devil-legate\n",
			wantLabel: "",
			wantValue: "",
		},
		{
			name:      "Summoner-book statblock always shows Free Strike Damage Type",
			fm:        "scc: mcdm.summoner.v1/monster.minion.summoner.demon.statblock/rasquine\nfree_strike_damage_type: Poison\n",
			wantLabel: "Free Strike Damage Type",
			wantValue: "Poison",
		},
		{
			name:      "Summoner-book statblock with no damage type still shows the cell, dashed",
			fm:        "scc: mcdm.summoner.v1/monster.minion.summoner.demon.statblock/ensnarer\n",
			wantLabel: "Free Strike Damage Type",
			wantValue: "—",
		},
		{
			name:      "the one illustrative @classify:false inline example keeps its body-prose convention",
			fm:        "",
			body:      "With Captain: +2 bonus to speed\n",
			wantLabel: "With Captain",
			wantValue: "+2 bonus to speed",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := statblockMeta4(tc.fm, tc.body)
			if got.Label != tc.wantLabel || got.Value != tc.wantValue {
				t.Errorf("statblockMeta4() = %+v, want {%q %q}", got, tc.wantLabel, tc.wantValue)
			}
		})
	}
}

// angulotlCleaverBody is a verbatim excerpt of the Angulotl Cleaver's raw book
// source (input/monsters/Draw Steel Monsters.md) — a real corpus captained
// minion whose "With Captain" grid cell carries an actual bonus ("+1 damage
// bonus to strikes"), not the usual "-" placeholder.
const angulotlCleaverBody = `|    Angulotl, Humanoid    |              -              |                     Level 1                      |                Minion Ambusher                 |  EV 3 for 4 minions  |
|:------------------------:|:---------------------------:|:------------------------------------------------:|:----------------------------------------------:|:--------------------:|
|      **1S**<br>Size      |       **6**<br>Speed        |                 **4**<br>Stamina                 |               **0**<br>Stability               | **2**<br>Free Strike |
| **Poison 2**<br>Immunity | **Climb, swim**<br>Movement |                        -                         | **+1 damage bonus to strikes**<br>With Captain |  **-**<br>Weakness   |
|      **0**<br>Might      |      **+2**<br>Agility      |                 **+0**<br>Reason                 |              **+1**<br>Intuition               |  **+0**<br>Presence  |

> 🗡 **Hop and Chop (Signature Ability)**
>
> | **Melee, Strike, Weapon** |                          **[Main action](scc.v1:mcdm.heroes.v1/rule.combat/turn)** |
> |---------------------------|-----------------------------------------:|
> | **📏 Melee 1**            | **🎯 One creature or object per minion** |
>
> **Power Roll + 2:**
>
> - **≤11:** 2 damage
> - **12-16:** 4 damage
> - **17+:** 5 damage
`

// TestCaptainedMinion_EndToEnd is the SC-157 regression: a captained minion's
// "With Captain" bonus must survive the FULL parse → render pipeline, not just
// the statblockMeta4 unit above. It starts from a raw book-source stat grid
// (the same shape content.StatblockParser.Parse feeds ParseStatblockFields —
// see internal/content/monster.go), marshals the resulting fields to YAML
// frontmatter exactly as the real pipeline does (mirrors
// inlineStatblockCard in embed_cards.go), and runs the actual site build
// entry point (buildStatblockIslandPage) that a `type: statblock` md-linked
// page goes through. Before FOLLOWUPS #7 piece 2 / 68887ab, buildStatblockIsland
// never read the `with_captain` frontmatter field at all, so this exact bonus
// ("+1 damage bonus to strikes") silently rendered as a blank "With Captain -"
// cell; this test locks in that the site's captain cell tracks the DSE
// plugin's secondary-stats ledger (statblockMetaCells/statblockStickyParts in
// draw-steel-elements/src/elements/statblock/view.ts): same label, same value,
// present in both the full card's .sb__meta grid and the .sb__sticky-row2 bar.
func TestCaptainedMinion_EndToEnd(t *testing.T) {
	fields := content.ParseStatblockFields("Angulotl Cleaver", angulotlCleaverBody)
	if fields["with_captain"] != "+1 damage bonus to strikes" {
		t.Fatalf("content.ParseStatblockFields dropped with_captain: got %v", fields["with_captain"])
	}

	fmBytes, err := yaml.Marshal(fields)
	if err != nil {
		t.Fatalf("yaml.Marshal(fields): %v", err)
	}
	page := "---\n" + string(fmBytes) + "---\n\n" + angulotlCleaverBody

	out, ok := buildStatblockIslandPage([]byte(page))
	if !ok {
		t.Fatal("expected statblock page to be rewritten")
	}
	s := string(out)

	// Full card's .sb__meta grid.
	if !strings.Contains(s, `<span class="sb__field-l">With Captain</span><span class="sb__field-v">+1 damage bonus to strikes</span>`) {
		t.Errorf("With Captain missing/wrong from .sb__meta grid; got:\n%s", s)
	}
	// Sticky mini-header's row2 (site order: Movement, With Captain, Immunity,
	// Weakness — matches the DSE plugin's statblockStickyParts).
	if !strings.Contains(s, `<span class="sm"><b>With Captain</b>+1 damage bonus to strikes</span>`) {
		t.Errorf("With Captain missing/wrong from sticky row2; got:\n%s", s)
	}
}
