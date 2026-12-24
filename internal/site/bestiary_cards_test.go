package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const goblinWarriorFM = `agility: 2
ev: "3"
keywords:
    - Goblin
    - Humanoid
level: 1
name: Goblin Warrior
organization: Horde
role: Harrier
size: 1S
speed: 6
type: statblock
`

func TestStatblockCard(t *testing.T) {
	got := statblockPreviewCard(goblinWarriorFM, "", "goblin-warrior.md", "Goblin Warrior")
	for _, want := range []string{
		`class="sb-wrap sb-prev"`,
		`class="sb-prev__link" href="goblin-warrior/"`,
		`<h2 class="sc-head__slot sc-head__left-primary sc-head__slot--line">Goblin Warrior</h2>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("statblockPreviewCard missing %q in:\n%s", want, got)
		}
	}
}

func TestBestiarySourceMarking(t *testing.T) {
	summonerFM := goblinWarriorFM + "scc: mcdm.summoner.v1/minion.demon.statblock/hulking-chimor\n"
	card := statblockPreviewCard(summonerFM, "", "hulking-chimor.md", "Hulking Chimor")
	if !strings.Contains(card, `class="sb-prev__src">Summoner<`) {
		t.Errorf("summoner statblock should carry a Summoner source chip:\n%s", card)
	}
	if strings.Contains(statblockPreviewCard(goblinWarriorFM, "", "goblin-warrior.md", "Goblin Warrior"), "sb-prev__src") {
		t.Errorf("monster-book statblock must have no source chip")
	}
}

func TestIsBestiaryGroupDir(t *testing.T) {
	for _, tc := range []struct {
		dir  string
		want bool
	}{
		{"monster/goblins", true},
		{"minion/demon", true},
		{"monster/fixture/elemental", true}, // Plan 5c: fixtures now under monster/fixture/
		{"rival/summoner", true},
		{"retainer/summoner", true},
		{"monster", false}, // a type root, not a group dir
		{"minion", false},
		{"feature/ability", false},
	} {
		if got := isBestiaryGroupDir(tc.dir); got != tc.want {
			t.Errorf("isBestiaryGroupDir(%q) = %v, want %v", tc.dir, got, tc.want)
		}
	}
}

const pillarFM = `ev: "3"
level: "2"
name: Pillar
size: One square that can't be moved through
`

func TestTerrainCard(t *testing.T) {
	got := terrainCard(pillarFM, "This stone pillar can be toppled.", "pillar.md", "Pillar")
	// Stats render as a label↔value ledger — compact and descriptive alike.
	for _, want := range []string{`href="pillar/"`, `Dynamic Terrain`,
		`<div class="sc-card__name">Pillar</div>`, `<div class="sc-card__ledger">`,
		`<span class="k">Level</span><span class="v">2</span>`,
		`<span class="k">EV</span><span class="v">3</span>`,
		`<span class="k">Size</span><span class="v">One square that can&#39;t be moved through</span>`,
		`<div class="sc-card__flavor">`, `stone pillar`} {
		if !strings.Contains(got, want) {
			t.Errorf("terrainCard missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "sc-card__stats") {
		t.Errorf("terrain card should use the ledger, not the fixed stat grid:\n%s", got)
	}
}

const hopperFM = `ev: '-'
immunities:
    - Poison 2
keywords:
    - Angulotl
    - Humanoid
level: 1
name: Angulotl Hopper
role: Harrier
size: 1S
type: statblock
`

func TestRetainerPreviewCard(t *testing.T) {
	// Retainer leaves now render as rich .sb-prev cards (same as monster group landings).
	got := statblockPreviewCard(hopperFM, "", "angulotl-hopper.md", "Angulotl Hopper")
	for _, want := range []string{
		`class="sb-wrap sb-prev"`,
		`class="sb-prev__link" href="angulotl-hopper/"`,
		`<h2 class="sc-head__slot sc-head__left-primary sc-head__slot--line">Angulotl Hopper</h2>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("retainer statblockPreviewCard missing %q in:\n%s", want, got)
		}
	}
}

func writeMD(t *testing.T, path, fm string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("---\n"+fm+"---\n\n# x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

const goblinMaliceFM = "name: Goblin Malice\ntype: featureblock\n"

func TestMonsterGroupContent_Flat(t *testing.T) {
	root := t.TempDir()
	grp := filepath.Join(root, "monster", "goblins")
	// statblock/ is hoisted away: statblock + malice are sibling files in the group dir.
	writeMD(t, filepath.Join(grp, "goblin-malice.md"), goblinMaliceFM)
	writeMD(t, filepath.Join(grp, "goblin-warrior.md"), goblinWarriorFM)

	got, ok := buildMonsterGroupContent(grp, "goblins",
		[]string{"goblin-malice.md", "goblin-warrior.md"}, nil)
	if !ok {
		t.Fatal("expected goblins to be a monster group")
	}
	for _, want := range []string{
		"# Goblins\n\n---\n\n",  // strippable head for mergeGroupLanding
		`href="goblin-malice/"`, // featureblock card
		`>Goblin Malice<`,
		`href="goblin-warrior/"`, // statblock card — hoisted href (no statblock/ segment)
		`Horde Harrier`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("flat group missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "statblock/") {
		t.Errorf("hoisted group landing should carry no statblock/ hrefs:\n%s", got)
	}
}

func TestMonsterGroupContent_Echelon(t *testing.T) {
	root := t.TempDir()
	grp := filepath.Join(root, "monster", "demons")
	// statblock/ hoisted: statblock + malice are siblings inside each echelon dir.
	writeMD(t, filepath.Join(grp, "1st-echelon", "demon-malice-level-1.md"), "name: Demon Malice (Level 1)\ntype: featureblock\n")
	writeMD(t, filepath.Join(grp, "1st-echelon", "spite.md"), goblinWarriorFM)
	writeMD(t, filepath.Join(grp, "2nd-echelon", "wrath.md"), goblinWarriorFM)

	// subdirs deliberately passed out of order to exercise the natural sort.
	got, ok := buildMonsterGroupContent(grp, "demons", nil, []string{"2nd-echelon", "1st-echelon"})
	if !ok {
		t.Fatal("expected demons to be a monster group")
	}
	for _, want := range []string{
		"## 1st Echelon", // per-echelon sub-header
		"## 2nd Echelon",
		`href="1st-echelon/demon-malice-level-1/"`, // echelon-relative featureblock href
		`href="1st-echelon/spite/"`,                // echelon-relative statblock href (hoisted)
		`href="2nd-echelon/wrath/"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("echelon group missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "/statblock/") {
		t.Errorf("hoisted echelon landing should carry no statblock/ hrefs:\n%s", got)
	}
	// natural sort: 1st Echelon header must precede 2nd Echelon header.
	if strings.Index(got, "## 1st Echelon") > strings.Index(got, "## 2nd Echelon") {
		t.Errorf("echelons not natural-sorted (1st should precede 2nd):\n%s", got)
	}
}

// mergedLanding writes lore as dir's relocated group-landing page and folds it
// into the generated card listing, as buildSection + index generation do.
func mergedLanding(t *testing.T, dir, lore string, files, subdirs []string) (string, string) {
	t.Helper()
	listing, ok := buildMonsterGroupContent(dir, filepath.Base(dir), files, subdirs)
	if !ok {
		t.Fatalf("%s is not a monster group", dir)
	}
	page := "---\nscc: mcdm.monsters.v1/monster.group/x\n---\n# X\n\n---\n\n" + lore
	if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	return mergeGroupLanding(dir, listing), listing
}

// assertInOrder fails unless every want appears in got, each after the last.
func assertInOrder(t *testing.T, got string, wants ...string) {
	t.Helper()
	at := 0
	for _, want := range wants {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("missing (or out of order) %q in:\n%s", want, got)
		}
		at += i + len(want)
	}
}

// Each echelon's prose sits under the generated echelon heading, above its cards
// (SC-345). An echelon's part runs to the next echelon heading, so the
// same-level "### Bonecage" stays with the 4th echelon.
func TestMergeGroupLanding_EchelonProse(t *testing.T) {
	grp := filepath.Join(t.TempDir(), "monster", "undead")
	writeMD(t, filepath.Join(grp, "1st-echelon", "shade.md"), goblinWarriorFM)
	writeMD(t, filepath.Join(grp, "4th-echelon", "lich.md"), goblinWarriorFM)

	got, _ := mergedLanding(t, grp, "Group lore.\n\n### Dark Places\n\nDark lore.\n\n"+
		"### Undead-1st Echelon\n\nFirst lore.\n\n#### Mummies\n\nMummy lore.\n\n"+
		"### Undead-4th Echelon\n\nFourth lore.\n\n### Bonecage\n\nBonecage lore.\n\n### Lithgekh\n\nLithgekh lore.\n",
		nil, []string{"1st-echelon", "4th-echelon"})

	assertInOrder(t, got,
		"Group lore.", "### Dark Places", "Dark lore.", "\n---\n\n",
		"## 1st Echelon\n\nFirst lore.", "#### Mummies", "Mummy lore.", `href="1st-echelon/shade/"`,
		"## 4th Echelon\n\nFourth lore.", "### Bonecage", "Bonecage lore.", "### Lithgekh", "Lithgekh lore.", `href="4th-echelon/lich/"`)
	if strings.Contains(got, "Undead-1st Echelon") || strings.Contains(got, "Undead-4th Echelon") {
		t.Errorf("the book's echelon heading must not be repeated:\n%s", got)
	}
}

// Prose and card sections that do not pair up lose nothing.
func TestMergeGroupLanding_UnmatchedEchelons(t *testing.T) {
	grp := filepath.Join(t.TempDir(), "monster", "demon")
	writeMD(t, filepath.Join(grp, "2nd-echelon", "wrath.md"), goblinWarriorFM)

	got, _ := mergedLanding(t, grp, "Group lore.\n\n"+
		"### Demons-1st Echelon\n\nFirst lore.\n\n### Demons-3rd Echelon\n\nThird lore.\n",
		nil, []string{"2nd-echelon"})

	assertInOrder(t, got,
		"Group lore.",
		"## 1st Echelon\n\nFirst lore.",
		"## 2nd Echelon\n\n<div", `href="2nd-echelon/wrath/"`,
		"## 3rd Echelon\n\nThird lore.")
}

// A group without echelon sections merges as before: lore, rule, card listing.
func TestMergeGroupLanding_FlatGroupUnchanged(t *testing.T) {
	grp := filepath.Join(t.TempDir(), "monster", "goblin")
	writeMD(t, filepath.Join(grp, "warrior.md"), goblinWarriorFM)

	got, listing := mergedLanding(t, grp, "Goblin lore.\n\n### Goblin Tactics\n\nTactics.\n",
		[]string{"warrior.md"}, nil)

	want := "---\nscc: mcdm.monsters.v1/monster.group/x\n---\n# X\n\n---\n\n" +
		"Goblin lore.\n\n### Goblin Tactics\n\nTactics.\n\n---\n\n" +
		stripLeadingHeading(listing)
	if got != want {
		t.Errorf("flat group landing changed:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

// A group with echelon folders still lists what sits in its own folder (the
// Rivals page's "Rival Malice" featureblock), once, above the first echelon (SC-765).
func TestMonsterGroupContent_EchelonWithOwnFiles(t *testing.T) {
	root := t.TempDir()
	grp := filepath.Join(root, "monster", "rival")
	writeMD(t, filepath.Join(grp, "rival-malice.md"), "name: Rival Malice\ntype: featureblock\n")
	writeMD(t, filepath.Join(grp, "loner.md"), goblinWarriorFM)
	writeMD(t, filepath.Join(grp, "summoner", "minion.md"), goblinWarriorFM)
	writeMD(t, filepath.Join(grp, "1st-echelon", "rival-fury.md"), goblinWarriorFM)
	writeMD(t, filepath.Join(grp, "2nd-echelon", "rival-null.md"), goblinWarriorFM)

	got, ok := buildMonsterGroupContent(grp, "rival",
		[]string{"loner.md", "rival-malice.md"}, []string{"1st-echelon", "2nd-echelon", "summoner"})
	if !ok {
		t.Fatal("expected rival to be a monster group")
	}
	firstEchelon := strings.Index(got, "## 1st Echelon")
	for _, href := range []string{`href="rival-malice/"`, `href="loner/"`, `href="summoner/"`} {
		if n := strings.Count(got, href); n != 1 {
			t.Errorf("%s appears %d times, want 1:\n%s", href, n, got)
		}
		if i := strings.Index(got, href); i < 0 || i > firstEchelon {
			t.Errorf("%s should precede the first echelon heading:\n%s", href, got)
		}
	}
}

// An echelon's subfolder (the Rival Summoner's minions) gets a folder card in
// that echelon's section of the group landing, as on the echelon's own page (SC-766).
func TestMonsterGroupContent_EchelonSubfolder(t *testing.T) {
	grp := filepath.Join(t.TempDir(), "monster", "rival")
	ech := filepath.Join(grp, "1st-echelon")
	writeMD(t, filepath.Join(ech, "rival-fury.md"), goblinWarriorFM)
	for _, f := range []string{"ensnarer.md", "rasquine.md", "shrieker.md"} {
		writeMD(t, filepath.Join(ech, "summoner", "minion", f), goblinWarriorFM)
	}
	writeMD(t, filepath.Join(grp, "2nd-echelon", "rival-null.md"), goblinWarriorFM)

	got, ok := buildMonsterGroupContent(grp, "rival", nil, []string{"1st-echelon", "2nd-echelon"})
	if !ok {
		t.Fatal("expected rival to be a monster group")
	}
	first, _, _ := strings.Cut(got, "## 2nd Echelon")
	stat := strings.Index(first, `href="1st-echelon/rival-fury/"`)
	folder := strings.Index(first, `<a class="sc-folder" href="1st-echelon/summoner/">`)
	if stat < 0 || folder < stat || strings.Count(got, `class="sc-folder"`) != 1 {
		t.Errorf("want one folder card, after the statblock cards of the 1st echelon:\n%s", got)
	} else if !strings.Contains(first[folder:], `<span class="sc-folder__count">3</span>`) {
		t.Errorf("folder card should count 3 statblocks:\n%s", first[folder:])
	}

	page, ok := buildMonsterGroupContent(ech, "1st-echelon", []string{"rival-fury.md"}, []string{"summoner"})
	if !ok {
		t.Fatal("expected an echelon subdir to render as a monster group landing")
	}
	for _, want := range []string{`<a class="sc-folder" href="summoner/">`, `<span class="sc-folder__count">3</span>`} {
		if !strings.Contains(page, want) {
			t.Errorf("echelon page missing %q in:\n%s", want, page)
		}
	}
}

func TestIsBestiaryEchelonDir(t *testing.T) {
	for _, tc := range []struct {
		dir  string
		want bool
	}{
		{"monster/demons/1st-echelon", true},
		{"monster/war-dogs/4th-echelon", true},
		{"monster/rival/2nd-echelon", true},
		{"monster/demons", false},  // the group dir itself
		{"monster", false},         // type root
		{"monster/goblins", false}, // a non-echelon group
		{"feature/ability/level-1", false},
	} {
		if got := isBestiaryEchelonDir(tc.dir); got != tc.want {
			t.Errorf("isBestiaryEchelonDir(%q) = %v, want %v", tc.dir, got, tc.want)
		}
	}
}

// An echelon SUB-DIRECTORY index page (monster/demons/1st-echelon/index.md) must
// render its own statblock + featureblock preview cards — not fall through to the
// old browse-index flat list. Files sit directly in the dir (relPrefix ""), so
// hrefs are bare (no echelon prefix).
func TestMonsterGroupContent_EchelonSubdir(t *testing.T) {
	root := t.TempDir()
	ech := filepath.Join(root, "monster", "demons", "1st-echelon")
	writeMD(t, filepath.Join(ech, "demon-malice-level-1.md"), "name: Demon Malice (Level 1)\ntype: featureblock\n")
	writeMD(t, filepath.Join(ech, "spite.md"), goblinWarriorFM)

	got, ok := buildMonsterGroupContent(ech, "1st-echelon",
		[]string{"demon-malice-level-1.md", "spite.md"}, nil)
	if !ok {
		t.Fatal("expected an echelon subdir to render as a monster group landing")
	}
	for _, want := range []string{
		"# 1st Echelon\n\n---\n\n",     // strippable head
		`class="sb-cards"`,             // statblock preview grid
		`class="sb-wrap sb-prev"`,      // rich statblock card
		`href="spite/"`,                // bare (no echelon prefix) statblock href
		`href="demon-malice-level-1/"`, // bare featureblock href
		`>Demon Malice (Level 1)<`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("echelon subdir landing missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "browse-index") {
		t.Errorf("echelon subdir must not render the old browse-index list:\n%s", got)
	}
}

func TestSplitByType(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, filepath.Join(dir, "goblin-warrior.md"), goblinWarriorFM) // type: statblock
	writeMD(t, filepath.Join(dir, "goblin-malice.md"), goblinMaliceFM)   // type: featureblock
	sb, feat := splitByType(dir, "", []string{"goblin-malice.md", "goblin-warrior.md"})
	if len(sb) != 1 || sb[0] != "goblin-warrior.md" {
		t.Errorf("statblocks = %v, want [goblin-warrior.md]", sb)
	}
	if len(feat) != 1 || feat[0] != "goblin-malice.md" {
		t.Errorf("features = %v, want [goblin-malice.md]", feat)
	}
}

func TestHoistStatblockPath(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"monster/goblins/statblock/goblin-warrior.md", "monster/goblins/goblin-warrior.md"},
		{"monster/demons/1st-echelon/statblock/spite.md", "monster/demons/1st-echelon/spite.md"},
		{"retainer/statblock/angulotl-hopper.md", "retainer/angulotl-hopper.md"},
		// Fixtures (Plan 5c): the base drops its non-leaf featureblock/ segment;
		// the advancement-features/ subfolder is kept (mirrors companions).
		{"monster/fixture/demon/featureblock/the-boil.md", "monster/fixture/demon/the-boil.md"},
		{"monster/fixture/demon/advancement-features/the-boil.md", "monster/fixture/demon/advancement-features/the-boil.md"},
		// featureblock hoist is fixture-scoped: a featureblock/ segment in any
		// other bestiary tree is left intact.
		{"retainer/summoner/featureblock/x.md", "retainer/summoner/featureblock/x.md"},
		{"monster/goblins/goblin-malice.md", "monster/goblins/goblin-malice.md"},         // malice leaf untouched
		{"dynamic-terrain/mechanisms/pillar.md", "dynamic-terrain/mechanisms/pillar.md"}, // not bestiary statblock
		{"class/fury.md", "class/fury.md"},                                               // unrelated tree untouched
	} {
		if got := hoistStatblockPath(tc.in); got != tc.want {
			t.Errorf("hoistStatblockPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFeatureblockLabel(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"Goblin Malice", "Malice"},
		{"Tactical Stance", "Tactical Stance"},
		{"Something Else", "Feature"},
	} {
		if got := featureblockLabel(tc.name); got != tc.want {
			t.Errorf("featureblockLabel(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestMonsterGroupContent_NotAGroup(t *testing.T) {
	// the monster/ root itself and a statblock/ leaf are NOT groups
	if _, ok := buildMonsterGroupContent("/x/monster", "monster", nil, []string{"goblins"}); ok {
		t.Error("monster root should not be a group")
	}
	if _, ok := buildMonsterGroupContent("/x/monster/goblins/statblock", "statblock", []string{"a.md"}, nil); ok {
		t.Error("statblock leaf should not be a group")
	}
}

// terrainStatsFM uses the NEW stats[] shape (no scalar ev:/size:).
const terrainStatsFM = `name: Angry Beehive
type: dynamic-terrain
level: 2
terrain_type: Hazard
role: Hexer
stats:
    - name: EV
      value: "2"
    - name: Stamina
      value: "3"
    - name: Size
      value: 1S
`

func TestTerrainStat(t *testing.T) {
	if got := terrainStat(terrainStatsFM, "EV"); got != "2" {
		t.Errorf("terrainStat EV = %q, want 2", got)
	}
	if got := terrainStat(terrainStatsFM, "Size"); got != "1S" {
		t.Errorf("terrainStat Size = %q, want 1S", got)
	}
	if got := terrainStat(terrainStatsFM, "Stamina"); got != "3" {
		t.Errorf("terrainStat Stamina = %q, want 3", got)
	}
	if got := terrainStat(terrainStatsFM, "Missing"); got != "" {
		t.Errorf("terrainStat Missing = %q, want empty", got)
	}
}

// Mixed stats: compact Level alongside descriptive EV/Size phrases. All render
// as ledger rows — short and long values sit together cleanly, no fixed grid.
const terrainMixedFM = `level: 3
name: Lava
stats:
    - name: EV
      value: 4 per 10 x 10 patch
    - name: Size
      value: One or more squares of difficult terrain
`

func TestTerrainCard_LedgerRows(t *testing.T) {
	got := terrainCard(terrainMixedFM, "Molten rock.", "lava.md", "Lava")
	for _, want := range []string{
		`<div class="sc-card__ledger">`,
		`<span class="k">Level</span><span class="v">3</span>`,
		`<span class="k">EV</span><span class="v">4 per 10 x 10 patch</span>`,
		`<span class="k">Size</span><span class="v">One or more squares of difficult terrain</span>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("terrainCard (mixed) missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "sc-card__stats") {
		t.Errorf("terrain card should not use the fixed stat grid:\n%s", got)
	}
}

func TestTerrainCard_StatsShape(t *testing.T) {
	got := terrainCard(terrainStatsFM, "An angry beehive hovers nearby.", "angry-beehive.md", "Angry Beehive")
	// Even all-compact terrain uses the ledger (consistent register).
	for _, want := range []string{
		`href="angry-beehive/"`,
		`Dynamic Terrain`,
		`<div class="sc-card__name">Angry Beehive</div>`,
		`<span class="k">EV</span><span class="v">2</span>`,
		`<span class="k">Size</span><span class="v">1S</span>`,
		`<span class="k">Level</span><span class="v">2</span>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("terrainCard (stats shape) missing %q in:\n%s", want, got)
		}
	}
}

// A dynamic-terrain Size stat can be a descriptive value carrying a markdown
// link (e.g. lava's "One or more squares of [difficult terrain](…)"). The card's
// stat grid must render that link as a real <a> — not leak the escaped markdown
// as plaintext. The link target is dirURL-rewritten (no extra "../"): the index
// page sits in the same dir as the leaf source, so a leaf-relative link is valid
// from the index verbatim.
const terrainLinkedSizeFM = `level: 3
name: Lava
terrain_type: Hazard
role: Hexer
stats:
    - name: EV
      value: "4"
    - name: Size
      value: One or more squares of [difficult terrain](../../movement/difficult-terrain.md)
`

func TestTerrainCard_SizeLinkRendered(t *testing.T) {
	got := terrainCard(terrainLinkedSizeFM, "Molten rock wells up.", "lava.md", "Lava")
	// The link-bearing Size renders as a ledger row value with a real <a>.
	if !strings.Contains(got, `<span class="k">Size</span><span class="v">One or more squares of <a href="../../movement/difficult-terrain/">difficult terrain</a></span>`) {
		t.Errorf("terrainCard Size link not rendered as a ledger row in:\n%s", got)
	}
	if strings.Contains(got, "[difficult terrain]") {
		t.Errorf("terrainCard leaked escaped markdown link as plaintext in:\n%s", got)
	}
}

func TestUsesFolderIndex_Bestiary(t *testing.T) {
	for _, dir := range []string{"/x/monster", "/x/dynamic-terrain", "/x/retainer"} {
		if !usesFolderIndex(dir) {
			t.Errorf("usesFolderIndex(%q) = false, want true", dir)
		}
	}
}

func TestBuildFolderIndex_Monster(t *testing.T) {
	out := buildFolderIndex("/x/monster", "monster", []string{"goblins", "dragons"})
	for _, want := range []string{`class="sc-folder"`, `>Goblins</h3>`, `>Dragons</h3>`} {
		if !strings.Contains(out, want) {
			t.Errorf("monster folder index missing %q in:\n%s", want, out)
		}
	}
}

// The echelon group dir (files=0, subdirs=echelons) must NOT be captured by the
// folder-index branch — it must fall through to buildMonsterGroupContent.
func TestFeatureIndex_SkipsMonsterGroup(t *testing.T) {
	if _, ok := buildFeatureIndexContent("/x/monster/demons", "demons", nil, []string{"1st-echelon"}); ok {
		t.Error("monster group dir should NOT be handled by buildFeatureIndexContent's folder branch")
	}
	// but the monster ROOT (a non-group index-of-indexes) SHOULD be:
	if _, ok := buildFeatureIndexContent("/x/monster", "monster", nil, []string{"goblins"}); !ok {
		t.Error("monster root SHOULD render as folder index")
	}
}

func TestBuildCardsContent_Bestiary(t *testing.T) {
	root := t.TempDir()
	// Monster statblocks are NOT a leaf-dir card type — they render on the group
	// landing (buildMonsterGroupContent), so buildCardsContent declines them.
	sb := filepath.Join(root, "monster", "goblins")
	writeMD(t, filepath.Join(sb, "goblin-warrior.md"), goblinWarriorFM)
	if _, ok := buildCardsContent(sb, "goblins", []string{"goblin-warrior.md"}, nil); ok {
		t.Error("a monster group dir should not be handled by buildCardsContent")
	}

	// Retainers are a flat leaf dir (statblock/ hoisted away) → rich .sb-prev cards
	// inside an .sb-cards grid (same as monster group landings, not generic .sc-card).
	rt := filepath.Join(root, "retainer")
	writeMD(t, filepath.Join(rt, "angulotl-hopper.md"), hopperFM)
	got, ok := buildCardsContent(rt, "retainer", []string{"angulotl-hopper.md"}, nil)
	if !ok {
		t.Fatal("retainer leaf dir should be handled by buildCardsContent")
	}
	for _, want := range []string{
		`class="sb-cards"`,
		`class="sb-wrap sb-prev"`,
		`<h2 class="sc-head__slot sc-head__left-primary sc-head__slot--line">Angulotl Hopper</h2>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("retainer leaf card missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, `class="sc-card`) {
		t.Errorf("retainer leaf must not render as .sc-card (got legacy card):\n%s", got)
	}

	dt := filepath.Join(root, "dynamic-terrain", "mechanisms")
	writeMD(t, filepath.Join(dt, "pillar.md"), pillarFM)
	got, ok = buildCardsContent(dt, "mechanisms", []string{"pillar.md"}, nil)
	if !ok || !strings.Contains(got, "Dynamic Terrain") {
		t.Errorf("terrain leaf wrong:\n%s", got)
	}
}

// The retainer role-advancement landing (monster/retainer/role-advancement/) is a
// leaf dir of type:featureblock role pages. It must render as featureblock cards,
// NOT statblock .sb-prev preview cards — the buildCardsContent "retainer" case
// keys on the path segment "retainer", which an ancestor supplies, so it must not
// claim a featureblock leaf dir (which has no statblock stat grid to show).
func TestRoleAdvancementRendersFeatureblockCards(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "monster", "retainer", "role-advancement")
	role := func(name, file string) {
		fm := "name: " + name + "\ntype: featureblock\nscc: mcdm.monsters.v1/monster.retainer.role-advancement/" + strings.TrimSuffix(file, ".md") +
			"\nfeatures:\n  - name: Go for the Jugular\n    level: 4\n"
		writeMD(t, filepath.Join(dir, file), fm)
	}
	role("Ambusher Abilities", "ambusher.md")
	role("Artillery Abilities", "artillery.md")

	got := buildIndexContent(dir, "role-advancement",
		[]string{"ambusher.md", "artillery.md"}, nil)
	if strings.Contains(got, "sb-prev") || strings.Contains(got, "sb-wrap") {
		t.Errorf("role-advancement featureblocks rendered as statblock preview cards:\n%s", got)
	}
	if !strings.Contains(got, "Ambusher Abilities") || !strings.Contains(got, "Artillery Abilities") {
		t.Errorf("expected both role names in cards:\n%s", got)
	}
	if !strings.Contains(got, `class="sc-card`) {
		t.Errorf("expected featureblock .sc-card surface:\n%s", got)
	}
}
