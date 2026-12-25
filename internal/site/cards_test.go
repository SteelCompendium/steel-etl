package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// inlineMD renders the small subset of inline markdown (links + emphasis) that
// frontmatter card values carry, and rewrites ".md" link targets to the served
// directory-URL form. The card markup nests these values inside non-attributed
// raw-HTML divs where md_in_html will not process them, so they are pre-rendered
// to HTML here. See inlineMD / dirURL in cards.go.
func TestInlineMD(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"link rewritten to dir url", "[Brag](../skill/brag.md)", `<a href="../skill/brag/">Brag</a>`},
		{"emphasis", "*Quick Build:*", "<em>Quick Build:</em>"},
		{
			"mixed",
			"One skill (*Quick Build:* [Brag](../skill/brag.md), [Society](../skill/society.md).)",
			`One skill (<em>Quick Build:</em> <a href="../skill/brag/">Brag</a>, <a href="../skill/society/">Society</a>.)`,
		},
		{"plain", "Two skills from the crafting skill group", "Two skills from the crafting skill group"},
		{"empty", "", ""},
		{"escapes html", "a < b & c", "a &lt; b &amp; c"},
		{"no p wrapper", "hello", "hello"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := inlineMD(tc.in)
			if got != tc.want {
				t.Errorf("inlineMD(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestDirURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"agent.md", "agent/"},
		{"../skill/sneak.md", "../skill/sneak/"},
		{"../skill/sneak.md#quick", "../skill/sneak/#quick"},
		{"index.md", ""},
		{"../skill/index.md", "../skill/"},
		{"already/dir/", "already/dir/"},
		{"https://example.com/x.md", "https://example.com/x.md"},
		{"#anchor", "#anchor"},
		{"mailto:a@b.c", "mailto:a@b.c"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := dirURL(tc.in); got != tc.want {
			t.Errorf("dirURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// docsRelDir must produce the SAME docs-relative form buildLeafCardIndex's
// cardEntry.dir uses (e.g. "Browse/kit"), and degrade to "" when docsRootDir
// isn't set (a direct unit test, outside a full Build()) — the signal
// kitSignatureCardHTML/kitCard rely on to no-op cleanly.
func TestDocsRelDir(t *testing.T) {
	t.Cleanup(func() { docsRootDir = "" })

	docsRootDir = "/x/v2/docs"
	if got, want := docsRelDir("/x/v2/docs/Browse/kit"), "Browse/kit"; got != want {
		t.Errorf("docsRelDir = %q, want %q", got, want)
	}

	docsRootDir = ""
	if got := docsRelDir("/x/v2/docs/Browse/kit"); got != "" {
		t.Errorf("docsRelDir with no docsRootDir = %q, want \"\"", got)
	}
}

// careerCard's Skills line must emit a real, resolvable anchor (directory URL),
// not literal markdown — the regression the md_in_html-not-firing bug produced.
func TestCareerCardSkillsRendersLink(t *testing.T) {
	fm := "---\nname: Agent\ntype: career\nskills:\n" +
		"    - One skill from the interpersonal group (*Quick Build:* [Brag](../skill/brag.md).)\n---"
	out := careerCard(fm, "", "agent.md", "Agent")
	if !strings.Contains(out, `<a href="../skill/brag/">Brag</a>`) {
		t.Errorf("expected rendered directory-URL link in Skills line, got:\n%s", out)
	}
	if strings.Contains(out, "[Brag](") {
		t.Errorf("Skills line still contains literal markdown link:\n%s", out)
	}
	if strings.Contains(out, "*Quick Build:*") {
		t.Errorf("Skills line still contains literal emphasis markup:\n%s", out)
	}
	if strings.Contains(out, ".md") {
		t.Errorf("Skills line still contains a dead .md link:\n%s", out)
	}
}

// careerFlavor must drop the trailing "In defining your career…" prompt and
// keep only the lead-in flavor sentence.
func TestCareerFlavorStripsPrompt(t *testing.T) {
	body := "\nYou worked as a spy for a government or organization. In defining your career, think about the following questions:\n\n- Who did you work for?\n"
	if got, want := careerFlavor(body), "You worked as a spy for a government or organization."; got != want {
		t.Errorf("careerFlavor = %q, want %q", got, want)
	}
}

func TestCareerLanguageCount(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Two languages", "Two"},
		{"One language", "One"},
		{"three Languages", "three"},
		{"2", "2"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := careerLanguageCount(tc.in); got != tc.want {
			t.Errorf("careerLanguageCount(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// careerCard reads the singular `language` key and shows the count word, not a dash.
func TestCareerCardLanguages(t *testing.T) {
	fm := "---\nname: Agent\ntype: career\nlanguage: Two languages\n---"
	out := careerCard(fm, "", "agent.md", "Agent")
	if !strings.Contains(out, ">Two<") {
		t.Errorf("expected Languages stat value 'Two', got:\n%s", out)
	}
}

// cultureCard must surface the body's "**Skill Options:**" line as a link.
func TestCultureCardSkillOptions(t *testing.T) {
	body := "\nRaised by scholars.\n\n**Skill Options:** One skill from the lore skill group. (*Quick Build:* [History](../skill/history.md).)\n"
	out := cultureCard("---\nname: Academic\ntype: culture\n---", body, "academic.md", "Academic")
	if !strings.Contains(out, "Skill Options") {
		t.Errorf("expected a Skill Options line, got:\n%s", out)
	}
	if !strings.Contains(out, `<a href="../skill/history/">History</a>`) {
		t.Errorf("expected rendered Skill Options link, got:\n%s", out)
	}
}

// treasureCard's Prerequisite and Source lines come from frontmatter, then from
// the body, where the labels are cross-reference links (SC-775).
func TestTreasureCardPrerequisiteAndSource(t *testing.T) {
	const pre, src = "[Item Prerequisite](../../../rule/downtime/item-prerequisite.md)",
		"[Project Source](../../../rule/downtime/project-source.md)"
	line := func(label, value string) string {
		return `<div class="sc-card__line"><b>` + label + "</b> " + value + "</div>"
	}
	tests := []struct {
		name, fm, body string
		want           []string // nil: the card has neither line
	}{
		{
			name: "body fallback with linked labels",
			body: "**" + pre + ":** A [size](../../../rule/character/size.md) 3 snake\n\n**" + src + ":** Texts in Anjali\n",
			want: []string{
				line("Prerequisite", `A <a href="../../../rule/character/size/">size</a> 3 snake`),
				line("Source", "Texts in Anjali"),
			},
		},
		{
			name: "frontmatter wins over a run-together body line",
			fm:   "item_prerequisite: One collar\nproject_source: Texts in Vaslorian\n",
			body: "**" + pre + ":** One collar **" + src + ":** Texts in Vaslorian\n",
			want: []string{line("Prerequisite", "One collar"), line("Source", "Texts in Vaslorian")},
		},
		{name: "neither has a value", body: "A blade.\n\n**Keywords:** Magic\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := treasureCard("---\n"+tc.fm+"type: treasure\n---", tc.body, "x.md", "X")
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q in:\n%s", w, out)
				}
			}
			if tc.want == nil && (strings.Contains(out, ">Prerequisite<") || strings.Contains(out, ">Source<")) {
				t.Errorf("expected no Prerequisite or Source line, got:\n%s", out)
			}
		})
	}
}

// SC-781: a keyword that is a cross-reference link shows as its text on the index card.
func TestTreasureIndexCardLinkedKeywordTag(t *testing.T) {
	docs := buildIndexPages(t, map[string]string{
		"treasure/leveled/implement/abjurers-bastion.md": "---\nname: Abjurer's Bastion\ntype: treasure\n" +
			"keywords:\n    - '[Implement](../../../rule/treasure/implement.md)'\n    - Magic\n---\n\nA ring.\n",
	})
	index := readFile(filepath.Join(docs, "Browse/treasure/leveled/implement/index.md"))
	want := `<div class="sc-card__tags"><span class="sc-tag">Implement</span><span class="sc-tag">Magic</span></div>`
	if !strings.Contains(index, want) || strings.Contains(index, "](") {
		t.Errorf("want %s and no raw link in:\n%s", want, index)
	}
}

func TestTagsBlockPlainTags(t *testing.T) {
	got := tagsBlock([]string{"Magic", "Sword & Board", "Devil's"})
	want := "  <div class=\"sc-card__tags\"><span class=\"sc-tag\">Magic</span>" +
		"<span class=\"sc-tag\">Sword &amp; Board</span><span class=\"sc-tag\">Devil&#39;s</span></div>\n"
	if got != want {
		t.Errorf("tagsBlock = %q, want %q", got, want)
	}
}

// kitCard shows raw equipment text, the per-echelon stamina label, and all four
// offense stats (melee/ranged damage + melee/ranged distance).
func TestKitCardStatsAndEquipment(t *testing.T) {
	fm := "---\nname: Guisarmier\ntype: kit\nequipment_text: You wear medium armor and wield a polearm.\n" +
		"melee_damage_bonus: +2/+2/+2\nmelee_distance_bonus: \"+1\"\nstamina_bonus: +6 per echelon\n---"
	out := kitCard(fm, "", "guisarmier.md", "Guisarmier", "")
	for _, want := range []string{
		"You wear medium armor and wield a polearm.",
		"Stamina per Echelon",
		"Melee Dmg", "Ranged Dmg", "Melee Dist", "Ranged Dist",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("kit card missing %q in:\n%s", want, out)
		}
	}
	// Unpopulated offense stats render an em-dash, not a zero.
	if !strings.Contains(out, "—") {
		t.Errorf("expected em-dash for empty offense stats, got:\n%s", out)
	}
}

// kitCard always uses the backpack crest (matching the Kits card on the Browse
// landing) regardless of martial/magic/psionic kind, and surfaces the body's
// first flavor line as a brief description.
func TestKitCardIconAndDescription(t *testing.T) {
	body := "The [Ranger](ranger.md) kit outfits you with medium armor and weapons for every challenge.\n\n## Equipment\n"
	out := kitCard("---\nname: Ranger\ntype: kit\n---", body, "ranger.md", "Ranger", "")
	if !strings.Contains(out, iconPaths["kit"]) {
		t.Errorf("kit card must use the backpack (kit) crest icon, got:\n%s", out)
	}
	if !strings.Contains(out, "The Ranger kit outfits you") {
		t.Errorf("kit card missing brief description line, got:\n%s", out)
	}
}

// TestKitCardAbsentBonusesAreDashes is the SC-119 regression: kitCard (the
// Browse kit index tile) must show "—" for EVERY absent bonus slot in BOTH
// stat rows — matching kitBonus()'s "the approved all-8 grid uses '—' for
// every absent bonus" convention already used by the kit detail page
// (renderKitPlate, kit_page.go) and the DSE plugin's Steel composition. Before
// the fix, row 1 (Stamina/Speed/Stability/Disengage) used bonusShort/orZero,
// which rendered an absent bonus as "0" — inconsistent with row 2's dashes on
// the very same tile.
func TestKitCardAbsentBonusesAreDashes(t *testing.T) {
	// Boren: a real stormwight kit with NO bonus fields set at all (see the
	// live corpus — v2/docs/Browse/kit/boren.md pre-fix showed "0" x4 on row 1
	// and "—" x4 on row 2 for exactly this kit).
	fm := "---\nname: Boren\ntype: kit\n---"
	out := kitCard(fm, "", "boren.md", "Boren", "")
	if strings.Contains(out, `<div class="v">0</div>`) {
		t.Errorf("kit card must not show \"0\" for an absent bonus (SC-119), got:\n%s", out)
	}
	if got := strings.Count(out, `<div class="v">—</div>`); got != 8 {
		t.Errorf("expected all 8 stat slots to show \"—\" for an all-absent kit, got %d dashes in:\n%s", got, out)
	}
}

// TestKitCardMixedBonusesRow1Dashes: row 1 must dash a specific absent bonus
// even when SOME row-1 bonuses are present (guards against a fix that only
// blanket-dashes an entirely-empty kit).
func TestKitCardMixedBonusesRow1Dashes(t *testing.T) {
	fm := "---\nname: Panther\ntype: kit\nspeed_bonus: \"+1\"\nstability_bonus: \"+1\"\n---"
	out := kitCard(fm, "", "panther.md", "Panther", "")
	if !strings.Contains(out, `<div class="v">—</div><div class="l">Stamina per Echelon</div>`) {
		t.Errorf("absent Stamina bonus should render as an em dash, not 0/blank, got:\n%s", out)
	}
	if !strings.Contains(out, `<div class="v">—</div><div class="l">Disengage</div>`) {
		t.Errorf("absent Disengage bonus should render as an em dash, not 0/blank, got:\n%s", out)
	}
	if !strings.Contains(out, `<div class="v">+1</div><div class="l">Speed</div>`) {
		t.Errorf("present Speed bonus should render its value, got:\n%s", out)
	}
}

// TestKitCardSpliceSignatureAbility is the SC-115 regression: kitCard (the
// Browse kit index tile) must splice the kit's full signature-ability card —
// adopted from the DSE plugin's `ds-kit` sub-render — not the old one-line
// type+name. It reads the {data-scc} marker buildKitPage preserves after the
// closed plate, looks it up in the build's leaf-card index
// (kitSignatureCardIndex, populated by buildLeafCardIndex in Build()), and
// rebases the leaf's links from its own docs-relative dir to the tile's.
func TestKitCardSpliceSignatureAbility(t *testing.T) {
	t.Cleanup(func() { kitSignatureCardIndex = nil })
	kitSignatureCardIndex = map[string]cardEntry{
		"mcdm.heroes.v1/feature.ability.panther/devastating-rush": {
			html: `<article class="sc-ability sc-fil" data-action="main">` +
				`<a href="../../../../rule/combat/melee/">Melee</a>REPENT-CARD</article>`,
			dir: "Browse/feature/ability/Kits/panther-devastating-rush",
		},
	}
	body := "<section class=\"sc-kit sc-fil\">plate</section>\n\n" +
		`### Devastating Rush {data-scc="mcdm.heroes.v1/feature.ability.panther/devastating-rush"}` + "\n"
	out := kitCard("---\nname: Panther\ntype: kit\n---", body, "panther.md", "Panther", "Browse/kit")

	if !strings.Contains(out, `<div class="sc-card__sig-card">`) {
		t.Fatalf("expected the spliced signature-ability card wrapper, got:\n%s", out)
	}
	if !strings.Contains(out, "REPENT-CARD") {
		t.Errorf("expected the leaf's finished ability card HTML spliced in, got:\n%s", out)
	}
	// Rebased from "Browse/feature/ability/Kits/panther-devastating-rush" (depth
	// 5) to "Browse/kit" (depth 2): the link must shorten from 4 to 1 "../".
	if !strings.Contains(out, `href="../rule/combat/melee/"`) {
		t.Errorf("expected the ability card's link rebased to the tile's directory, got:\n%s", out)
	}
	if strings.Contains(out, `href="../../../../rule/combat/melee/"`) {
		t.Errorf("ability card link was not rebased (still points at the leaf's own depth), got:\n%s", out)
	}
}

// TestKitSignatureCardHTMLExcludedFromSearch is the SC-306 fix-wave
// regression: the kit index tile's splice (kitSignatureCardHTML) must get the
// same search-index and duplicate-id treatment embedItemCards gives every
// other transcluded leaf card (embed_cards.go) — wrapped in the
// data-search-exclude <address> so Material's indexer skips the embedded
// copy, and stripped of the leaf's own sc-feat- id.
func TestKitSignatureCardHTMLExcludedFromSearch(t *testing.T) {
	t.Cleanup(func() { kitSignatureCardIndex = nil })
	kitSignatureCardIndex = map[string]cardEntry{
		"mcdm.heroes.v1/feature.ability.panther/devastating-rush": {
			html: `<article id="sc-feat-devastating-rush" class="sc-ability sc-fil" data-action="main">REPENT-CARD</article>`,
			dir:  "Browse/feature/ability/Kits/panther-devastating-rush",
		},
	}
	body := "<section class=\"sc-kit sc-fil\">plate</section>\n\n" +
		`### Devastating Rush {data-scc="mcdm.heroes.v1/feature.ability.panther/devastating-rush"}` + "\n"
	out := kitSignatureCardHTML(body, "Browse/kit")

	if !strings.HasPrefix(strings.TrimSpace(out), `<div class="sc-card__sig-card"><address class="sc-embed" data-search-exclude="">`) {
		t.Fatalf("expected the spliced ability card wrapped in the search-excluded <address>, got:\n%s", out)
	}
	if strings.Contains(out, `id="sc-feat-`) {
		t.Errorf("expected the leaf's sc-feat- id stripped from the embedded copy, got:\n%s", out)
	}
	if !strings.Contains(out, "REPENT-CARD") {
		t.Errorf("expected the leaf's ability card content still present, got:\n%s", out)
	}
}

// TestKitCardNoSpliceWithoutIndex: kitCard must not blow up or emit an empty
// wrapper when the leaf-card index isn't populated (e.g. a direct unit test,
// or a kit with no signature ability at all) — matching pre-SC-115 behavior.
func TestKitCardNoSpliceWithoutIndex(t *testing.T) {
	t.Cleanup(func() { kitSignatureCardIndex = nil })
	kitSignatureCardIndex = nil
	body := "<section class=\"sc-kit sc-fil\">plate</section>\n\n" +
		`### Devastating Rush {data-scc="mcdm.heroes.v1/feature.ability.panther/devastating-rush"}` + "\n"
	out := kitCard("---\nname: Panther\ntype: kit\n---", body, "panther.md", "Panther", "Browse/kit")
	if strings.Contains(out, "sc-card__sig-card") {
		t.Errorf("expected no signature-ability splice without a populated index, got:\n%s", out)
	}
}

// kitCard must always emit the equipment line (a non-breaking space when the
// kit has none) so cards reserve the same vertical space and stay aligned.
func TestKitCardEquipmentAlwaysPresent(t *testing.T) {
	out := kitCard("---\nname: Boren\ntype: kit\n---", "", "boren.md", "Boren", "")
	if !strings.Contains(out, `<div class="sc-card__equip">&nbsp;</div>`) {
		t.Errorf("expected a placeholder equipment line, got:\n%s", out)
	}
}

// classIntro must recognize a "Basics" header even when it carries a stamped
// attr_list (the Beastheart class — a master class — classifies its Basics
// section, so the page render appends ` {data-scc="…"}`).
func TestClassIntroBasicsWithAttrList(t *testing.T) {
	body := "Intro flavor.\n\n## Basics {data-scc=\"mcdm.beastheart.v1/feature.trait.beastheart.level-1/basics\"}\n\n**Starting Characteristics:** Might 2.\n"
	got := classIntro(body)
	if got != "Intro flavor." {
		t.Errorf("classIntro = %q, want %q (Basics attr_list not matched → whole body leaked)", got, "Intro flavor.")
	}
}

// signatureFromBody must strip the trailing {data-scc=…} attr_list the
// heading-permalink pass stamps onto the ability heading.
func TestSignatureNameStripsAttrList(t *testing.T) {
	body := "## Signature Ability\n\n### Fade {data-scc=\"mcdm.heroes.v1/feature.ability.cloak-and-dagger/fade\"}\n\n| **Melee, Strike** | x |\n"
	name, _, _ := signatureFromBody(body)
	if name != "Fade" {
		t.Errorf("signature name = %q, want %q", name, "Fade")
	}
}

// classCard renders the full intro section (before "Basics"), preserving the
// flavor blockquote and dropping the Basics content.
func TestClassCardFullIntro(t *testing.T) {
	// Body as it appears post-render: injected "# Censor" H1 + rule, then flavor.
	body := "\n# Censor\n\n---\n\nDemons fear you.\n\nAs a [censor](censor.md), you fight.\n\n> \"We FIGHT!\"\n\n## Basics\n\n**Starting Characteristics:** Might 2.\n"
	out := classCard("---\nname: Censor\ntype: class\n---", body, "censor.md", "Censor")
	if !strings.Contains(out, "Demons fear you.") || !strings.Contains(out, "As a") {
		t.Errorf("expected full intro paragraphs, got:\n%s", out)
	}
	if strings.Contains(out, "<h1>") || strings.Contains(out, "<hr>") {
		t.Errorf("injected title/rule leaked into class card:\n%s", out)
	}
	if !strings.Contains(out, "<blockquote>") {
		t.Errorf("expected intro blockquote preserved, got:\n%s", out)
	}
	if strings.Contains(out, "Starting Characteristics") {
		t.Errorf("Basics content leaked into class card:\n%s", out)
	}
	if !strings.Contains(out, `<a href="censor/">censor</a>`) {
		t.Errorf("expected rewritten intro link, got:\n%s", out)
	}
}

// proseBlock preserves paragraph breaks and truncates at the rune budget.
func TestProseBlock(t *testing.T) {
	body := "\nFirst para.\n\nSecond para.\n\n## Heading\n\nNot included.\n"
	if got, want := proseBlock(body, 0), "First para.\n\nSecond para."; got != want {
		t.Errorf("proseBlock = %q, want %q", got, want)
	}
}

// card() must use the stretched-link structure: a <div> wrapper (never an <a>
// wrapping the whole card, which would nest the inner links) plus one overlay
// anchor pointing at the directory URL of the card's page.
func TestCardStretchedLinkStructure(t *testing.T) {
	out := card("agent.md", "briefcase", "Career", "Agent", "  <div class=\"sc-card__line\">x</div>\n")
	if !strings.HasPrefix(out, `<div class="sc-card sc-fil">`) {
		t.Errorf("card must be a <div> wrapper, got:\n%s", out)
	}
	if strings.Contains(out, `<a class="sc-card sc-fil"`) || strings.Contains(out, `<a class="sc-card sc-card--wide`) {
		t.Errorf("card wrapper must not be an <a> (breaks inner links):\n%s", out)
	}
	if !strings.Contains(out, `<a class="sc-card__link" href="agent/" aria-label="Agent"></a>`) {
		t.Errorf("expected stretched overlay link to directory URL, got:\n%s", out)
	}
}

func TestBuildCardsContentNestedSkillLeaf(t *testing.T) {
	root := t.TempDir()
	leaf := filepath.Join(root, "skill", "crafting")
	if err := os.MkdirAll(leaf, 0755); err != nil {
		t.Fatal(err)
	}
	// The group landing now lives in index.md (relocated from skill.group/crafting)
	// and is folded in by mergeGroupLanding — generateIndexesRecursive excludes
	// index.md from the file list, so buildCardsContent only sees the leaf skills.
	os.WriteFile(filepath.Join(leaf, "alchemy.md"),
		[]byte("---\nname: Alchemy\ntype: skill\n---\n\nMake bombs and potions.\n"), 0644)
	os.WriteFile(filepath.Join(leaf, "carpentry.md"),
		[]byte("---\nname: Carpentry\ntype: skill\n---\n\nCreate items out of wood.\n"), 0644)

	content, ok := buildCardsContent(leaf, "crafting",
		[]string{"alchemy.md", "carpentry.md"}, nil)
	if !ok {
		t.Fatalf("buildCardsContent ok=false, want true for nested skill leaf")
	}
	if !strings.Contains(content, ">Alchemy<") || !strings.Contains(content, ">Carpentry<") {
		t.Errorf("expected skill cards for Alchemy and Carpentry; got:\n%s", content)
	}
	// No self-named "Crafting Skills" card — the landing is the index, not a card.
	if strings.Contains(content, "Crafting Skills") {
		t.Errorf("group landing should not appear as a card; got:\n%s", content)
	}
}

func TestBuildCardsContent_TreasureLeaf(t *testing.T) {
	root := t.TempDir()
	leaf := filepath.Join(root, "treasure", "1st-echelon", "consumable")
	if err := os.MkdirAll(leaf, 0755); err != nil {
		t.Fatal(err)
	}
	item := "---\nname: Black Ash Dart\ntype: treasure\ntreasure_type: consumable\nechelon: \"1\"\nkeywords:\n  - Magic\n---\n\n*A dart of compressed black ash.*\n\n**Keywords:** Magic\n\n**Item Prerequisite:** A pinch of black ash\n\n**Project Source:** Texts in Caelian\n\n**Project Roll Characteristic:** Reason\n\n**Project Goal:** 45\n\n**Effect:** As a maneuver, you make a ranged free strike using a black ash dart.\n"
	if err := os.WriteFile(filepath.Join(leaf, "black-ash-dart.md"), []byte(item), 0644); err != nil {
		t.Fatal(err)
	}

	content, ok := buildCardsContent(leaf, "consumable", []string{"black-ash-dart.md"}, nil)
	if !ok {
		t.Fatalf("buildCardsContent ok=false, want true for treasure leaf dir")
	}
	if !strings.Contains(content, "sc-cards") {
		t.Errorf("expected sc-cards wrapper, got:\n%s", content)
	}
	if !strings.Contains(content, "Black Ash Dart") {
		t.Errorf("expected item name in cards, got:\n%s", content)
	}
	// Leaf title comes from the dirName.
	if !strings.Contains(content, "# Consumable") {
		t.Errorf("expected '# Consumable' title, got:\n%s", content)
	}
	// Keywords render as tags.
	if !strings.Contains(content, "sc-card__tags") {
		t.Errorf("expected keyword tags, got:\n%s", content)
	}
	// Flavor is the first prose line, shown in full (no effect blurb), with the
	// fixed-height clamp class so cards stay the same height.
	if !strings.Contains(content, "A dart of compressed black ash.") {
		t.Errorf("expected flavor line, got:\n%s", content)
	}
	if !strings.Contains(content, "sc-card__flavor--clamp") {
		t.Errorf("expected fixed-height flavor clamp class, got:\n%s", content)
	}
	// Project goal & roll characteristic become stat sub-cards.
	if !strings.Contains(content, "Project Goal") || !strings.Contains(content, ">45<") {
		t.Errorf("expected Project Goal stat, got:\n%s", content)
	}
	if !strings.Contains(content, "Roll Characteristic") {
		t.Errorf("expected Roll Characteristic stat, got:\n%s", content)
	}
	// Item prerequisite & project source become wrapping label lines.
	if !strings.Contains(content, "A pinch of black ash") || !strings.Contains(content, "Texts in Caelian") {
		t.Errorf("expected prerequisite/source lines, got:\n%s", content)
	}
}

// A title's prerequisite is free text that may embed an scc link (rendered as a
// markdown link in the body). The card must render it as a real <a>, not escape
// the markdown syntax into plaintext.
func TestBuildCardsContent_TitlePrerequisiteLink(t *testing.T) {
	root := t.TempDir()
	leaf := filepath.Join(root, "title")
	if err := os.MkdirAll(leaf, 0755); err != nil {
		t.Fatal(err)
	}
	doc := "---\nname: Reborn\ntype: title\necholon: \"1\"\nprerequisite: \"You die at the hands of your greatest foe, and you aren't a [revenant](../ancestry/revenant.md).\"\n---\n\n*You have returned from death.*\n"
	if err := os.WriteFile(filepath.Join(leaf, "reborn.md"), []byte(doc), 0644); err != nil {
		t.Fatal(err)
	}

	content, ok := buildCardsContent(leaf, "title", []string{"reborn.md"}, nil)
	if !ok {
		t.Fatalf("buildCardsContent ok=false, want true for title leaf dir")
	}
	if !strings.Contains(content, `href="../ancestry/revenant/"`) {
		t.Errorf("expected prerequisite link rendered as <a>, got:\n%s", content)
	}
	if strings.Contains(content, "[revenant]") {
		t.Errorf("prerequisite markdown link leaked as plaintext, got:\n%s", content)
	}
}

// The Browse title index groups its cards under "## <N>th Echelon" sub-headers
// (matching the book's 1st–4th Echelon Titles sections and the monster group
// landings), keyed by the `echelon` frontmatter the TitleParser emits. Titles
// missing an echelon fall into a trailing "## Other Titles" group so they are
// never silently dropped. URLs stay flat — grouping is index-page-only.
func TestBuildCardsContent_TitleEchelonGrouping(t *testing.T) {
	root := t.TempDir()
	leaf := filepath.Join(root, "title")
	if err := os.MkdirAll(leaf, 0755); err != nil {
		t.Fatal(err)
	}
	write := func(file, name, echelon string) {
		doc := "---\nname: " + name + "\ntype: title\n"
		if echelon != "" {
			doc += "echelon: \"" + echelon + "\"\n"
		}
		doc += "---\n\n*Flavor.*\n"
		if err := os.WriteFile(filepath.Join(leaf, file), []byte(doc), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("zealot.md", "Zealot", "1")
	write("arena-fighter.md", "Arena Fighter", "1")
	write("dwarf-legionnaire.md", "Dwarven Legionnaire", "2")
	write("monarch.md", "Monarch", "4")
	write("mystery.md", "Mystery", "")

	content, ok := buildCardsContent(leaf, "title",
		[]string{"zealot.md", "arena-fighter.md", "dwarf-legionnaire.md", "monarch.md", "mystery.md"}, nil)
	if !ok {
		t.Fatalf("buildCardsContent ok=false, want true for title leaf dir")
	}
	// Echelon groups appear as ordered sub-headers; unassigned titles trail.
	i1 := strings.Index(content, "## 1st Echelon")
	i2 := strings.Index(content, "## 2nd Echelon")
	i4 := strings.Index(content, "## 4th Echelon")
	iOther := strings.Index(content, "## Other Titles")
	if i1 < 0 || i2 < 0 || i4 < 0 || iOther < 0 {
		t.Fatalf("expected echelon sub-headers (1st/2nd/4th/Other), got:\n%s", content)
	}
	if !(i1 < i2 && i2 < i4 && i4 < iOther) {
		t.Errorf("echelon headers out of order: 1st=%d 2nd=%d 4th=%d other=%d", i1, i2, i4, iOther)
	}
	// No header for an echelon with no titles.
	if strings.Contains(content, "## 3rd Echelon") {
		t.Errorf("unexpected empty 3rd Echelon header, got:\n%s", content)
	}
	// Cards land inside their echelon's section (alphabetical within the group).
	iArena := strings.Index(content, ">Arena Fighter<")
	iZealot := strings.Index(content, ">Zealot<")
	iDwarf := strings.Index(content, ">Dwarven Legionnaire<")
	iMystery := strings.Index(content, ">Mystery<")
	if !(i1 < iArena && iArena < iZealot && iZealot < i2) {
		t.Errorf("1st-echelon cards misplaced: h1=%d arena=%d zealot=%d h2=%d\n%s", i1, iArena, iZealot, i2, content)
	}
	if !(i2 < iDwarf && iDwarf < i4) {
		t.Errorf("2nd-echelon card misplaced: h2=%d dwarf=%d h4=%d", i2, iDwarf, i4)
	}
	if iMystery < iOther {
		t.Errorf("unassigned title should trail under Other Titles: other=%d mystery=%d", iOther, iMystery)
	}
}

// A title index where no title carries an echelon keeps the flat single-grid
// layout (no sub-headers) — the pre-echelon behavior.
func TestBuildCardsContent_TitleNoEchelonsStaysFlat(t *testing.T) {
	root := t.TempDir()
	leaf := filepath.Join(root, "title")
	if err := os.MkdirAll(leaf, 0755); err != nil {
		t.Fatal(err)
	}
	doc := "---\nname: Reborn\ntype: title\n---\n\n*You returned.*\n"
	if err := os.WriteFile(filepath.Join(leaf, "reborn.md"), []byte(doc), 0644); err != nil {
		t.Fatal(err)
	}
	content, ok := buildCardsContent(leaf, "title", []string{"reborn.md"}, nil)
	if !ok {
		t.Fatalf("buildCardsContent ok=false, want true")
	}
	if strings.Contains(content, "## ") {
		t.Errorf("expected no sub-headers for echelon-less titles, got:\n%s", content)
	}
	if !strings.Contains(content, ">Reborn<") {
		t.Errorf("expected Reborn card, got:\n%s", content)
	}
}

func TestBuildCardsContent_RuleLeaf(t *testing.T) {
	root := t.TempDir()
	leaf := filepath.Join(root, "rule", "dice")
	if err := os.MkdirAll(leaf, 0755); err != nil {
		t.Fatal(err)
	}
	term := "---\nname: Power Rolls\nscc: mcdm.heroes.v1/rule.dice/power-roll\ntype: rule\n---\n\n# Power Rolls\n\n---\n\nA power roll is a 2d10 roll you make to determine the impact of an ability.\n"
	if err := os.WriteFile(filepath.Join(leaf, "power-roll.md"), []byte(term), 0644); err != nil {
		t.Fatal(err)
	}

	content, ok := buildCardsContent(leaf, "dice", []string{"power-roll.md"}, nil)
	if !ok {
		t.Fatalf("buildCardsContent ok=false, want true for rule leaf dir")
	}
	for _, want := range []string{
		"# Dice", // title from the group dirName
		`<div class="sc-cards">`,
		`href="power-roll/"`,                    // .md → directory URL
		`<div class="sc-card__type">Dice</div>`, // group is the type label
		`<div class="sc-card__name">Power Rolls</div>`,
		"A power roll is a 2d10 roll", // definition blurb from the body
		`<path d="M12 21.5`,           // the rule (book) crest glyph
	} {
		if !strings.Contains(content, want) {
			t.Errorf("rule leaf index missing %q\n%s", want, content)
		}
	}
}

// A rule group whose name collides with a rich card type (treasure, negotiation)
// must still render as rule cards — the rule-tree check precedes richCardTypes.
func TestBuildCardsContent_RuleGroupNameCollision(t *testing.T) {
	root := t.TempDir()
	leaf := filepath.Join(root, "rule", "treasure")
	if err := os.MkdirAll(leaf, 0755); err != nil {
		t.Fatal(err)
	}
	term := "---\nname: Leveled Treasure\nscc: mcdm.heroes.v1/rule.treasure/leveled-treasure\ntype: rule\n---\n\nLeveled treasures grow more powerful as their wielder gains levels.\n"
	if err := os.WriteFile(filepath.Join(leaf, "leveled-treasure.md"), []byte(term), 0644); err != nil {
		t.Fatal(err)
	}

	content, ok := buildCardsContent(leaf, "treasure", []string{"leveled-treasure.md"}, nil)
	if !ok {
		t.Fatal("buildCardsContent ok=false, want true for rule/treasure leaf")
	}
	// The group is the type label and the rule (book) crest is used — NOT the
	// treasure-chest crest or a treasureCard layout (no Project Goal stat boxes).
	if !strings.Contains(content, `<div class="sc-card__type">Treasure</div>`) {
		t.Errorf("expected the group as type label, got:\n%s", content)
	}
	if !strings.Contains(content, `<path d="M12 21.5`) {
		t.Errorf("expected the rule (book) crest, got:\n%s", content)
	}
	if strings.Contains(content, "Project Goal") || strings.Contains(content, "sc-card__flavor--clamp") {
		t.Errorf("rule term rendered as a treasure card (treasure-only markup present):\n%s", content)
	}
}

// A rule's tile names its group in the singular (SC-369). monster, treasure and
// negotiation are also typeTitles keys, whose plurals stay for page titles.
func TestRuleCardGroupLabelIsSingular(t *testing.T) {
	tests := []struct{ dir, label, title string }{
		{"monster", "Monster", "Monsters"},
		{"treasure", "Treasure", "Treasures"},
		{"negotiation", "Negotiation", "Negotiations"},
		{"dice", "Dice", "Dice"},
	}
	for _, tc := range tests {
		out := ruleCard("", "", "term.md", "Term", tc.dir)
		if !strings.Contains(out, `<div class="sc-card__type">`+tc.label+`</div>`) {
			t.Errorf("ruleCard(%q): want type label %q, got:\n%s", tc.dir, tc.label, out)
		}
		if got := dirToTitle(tc.dir); got != tc.title {
			t.Errorf("dirToTitle(%q) = %q, want %q", tc.dir, got, tc.title)
		}
	}
}

func TestGoalStat(t *testing.T) {
	cases := []struct {
		in, wantDisplay, wantTooltip string
	}{
		{"45", "45", ""},       // plain number → no tooltip
		{"450", "450", ""},     // multi-digit plain
		{"3,000", "3,000", ""}, // thousands separator is part of the number
		{"1,500 (see below)", "1,500*", "1,500 (see below)"},
		{"45 (yields 1d3 darts)", "45*", "45 (yields 1d3 darts)"}, // parenthetical → abbreviated + tooltip
		{"30 or 45 (see below)", "30*", "30 or 45 (see below)"},   // extra text after the leading number
		{"450 1st Level: ...", "450*", "450 1st Level: ..."},      // trailing prose (data quirk)
		{"see entry", "see entry", ""},                            // no leading number → passthrough
	}
	for _, c := range cases {
		gotD, gotT := goalStat(c.in)
		if gotD != c.wantDisplay || gotT != c.wantTooltip {
			t.Errorf("goalStat(%q) = (%q, %q), want (%q, %q)", c.in, gotD, gotT, c.wantDisplay, c.wantTooltip)
		}
	}
}

func TestBuildCardsContent_TreasureIntermediateFallsBack(t *testing.T) {
	root := t.TempDir()
	mid := filepath.Join(root, "treasure", "1st-echelon")
	if err := os.MkdirAll(filepath.Join(mid, "consumable"), 0755); err != nil {
		t.Fatal(err)
	}
	// Intermediate dir has a subdir → not a leaf → no cards.
	_, ok := buildCardsContent(mid, "1st-echelon", nil, []string{"consumable"})
	if ok {
		t.Errorf("buildCardsContent ok=true for intermediate dir, want false")
	}
}

func TestCardFlavor_PrefersFrontmatter(t *testing.T) {
	fm := "flavor: From the frontmatter field\n"
	body := "From the body prose paragraph.\n"
	if got := cardFlavor(fm, body); got != "From the frontmatter field" {
		t.Errorf("cardFlavor = %q, want frontmatter value", got)
	}
}

func TestCardFlavor_FallsBackToBody(t *testing.T) {
	fm := "name: Thing\n"
	body := "From the body prose paragraph.\n"
	if got := cardFlavor(fm, body); got != "From the body prose paragraph." {
		t.Errorf("cardFlavor = %q, want body fallback", got)
	}
}

// bodyLabeledLineLoose matches a "**<label…>:**" line whose label, markdown
// stripped, equals the target — so labels that embed links resolve too.
func TestBodyLabeledLineLoose(t *testing.T) {
	body := "**Project Goal:** 3,000\n" +
		"**[Item Prerequisite](../rule/downtime/item-prerequisite.md):** Wind Crystal\n" +
		"**[Project Roll](../x.md) [Characteristic](../y.md):** [Might](../m.md), [Reason](../r.md)\n"
	for _, tc := range []struct{ label, want string }{
		{"Project Goal", "3,000"},
		{"Item Prerequisite", "Wind Crystal"},
		{"Project Roll Characteristic", "[Might](../m.md), [Reason](../r.md)"}, // raw value (links preserved)
		{"Missing", ""},
	} {
		if got := bodyLabeledLineLoose(body, tc.label); got != tc.want {
			t.Errorf("bodyLabeledLineLoose(%q) = %q, want %q", tc.label, got, tc.want)
		}
	}
}

// firstUnlabeledProse skips leading bold "**Label:**" stat lines and returns the
// first real flavor paragraph (god/project bodies lead with stat lines).
func TestFirstUnlabeledProse(t *testing.T) {
	body := "**Domains:** Creation, Life\n\nAdûn believes in hard work.\n"
	if got := firstUnlabeledProse(body); got != "Adûn believes in hard work." {
		t.Errorf("firstUnlabeledProse = %q, want the flavor paragraph", got)
	}
}

const godBody = "**Domains:** Creation, Life, Love, Protection\n\nAdûn believes that truth and hard work are virtues."

func TestGodCard(t *testing.T) {
	got := godCard("name: Adûn\ntype: god\n", godBody, "adun.md", "Adûn")
	for _, want := range []string{
		`class="sc-card sc-fil"`,
		`href="adun/"`,
		`<div class="sc-card__type">God</div>`,
		`<div class="sc-card__name">Adûn</div>`,
		`<b>Domains</b>`,
		`Creation, Life, Love, Protection`,
		`Adûn believes that truth`, // flavor, not the Domains line
	} {
		if !strings.Contains(got, want) {
			t.Errorf("godCard missing %q in:\n%s", want, got)
		}
	}
}

const projectBody = "**[Item Prerequisite](../rule/downtime/item-prerequisite.md):** Wind Crystal of Quintessence\n\n" +
	"**[Project Source](../rule/downtime/project-source.md):** Texts or lore in Low Rhyvian\n\n" +
	"**[Project Roll](../rule/downtime/project-roll.md) [Characteristic](../rule/character/characteristic.md):** [Might](../rule/character/might.md), or [Presence](../rule/character/presence.md)\n\n" +
	"**Project Goal:** 3,000\n\n" +
	"When you start this project, you hire a crew of carpenters."

func TestProjectCard(t *testing.T) {
	got := projectCard("name: Build Airship\ntype: project\n", projectBody, "build-airship.md", "Build Airship")
	for _, want := range []string{
		`<div class="sc-card__type">Downtime Project</div>`,
		`<div class="sc-card__name">Build Airship</div>`,
		`>Project Goal</div>`,             // stat label
		`>3,000</div>`,                    // the goal, not "3*" (goalStat)
		`Wind Crystal of Quintessence`,    // Item Prerequisite line
		`Texts or lore in Low Rhyvian`,    // Project Source line
		`When you start this project`,     // flavor (not a stat line)
		`href="../rule/character/might/"`, // a link in the roll value resolved to dir URL
	} {
		if !strings.Contains(got, want) {
			t.Errorf("projectCard missing %q in:\n%s", want, got)
		}
	}
}

// god and project leaf dirs must render as sc-card grids, not the browse-index list.
func TestBuildCardsContent_GodAndProject(t *testing.T) {
	root := t.TempDir()
	gd := filepath.Join(root, "god")
	writeMD(t, filepath.Join(gd, "adun.md"), "name: Adûn\ntype: god\n")
	got, ok := buildCardsContent(gd, "god", []string{"adun.md"}, nil)
	if !ok || !strings.Contains(got, `class="sc-cards"`) || !strings.Contains(got, `>God</div>`) {
		t.Errorf("god leaf dir should render sc-card grid:\n%s", got)
	}

	pj := filepath.Join(root, "project")
	writeMD(t, filepath.Join(pj, "build-airship.md"), "name: Build Airship\ntype: project\n")
	got, ok = buildCardsContent(pj, "project", []string{"build-airship.md"}, nil)
	if !ok || !strings.Contains(got, `class="sc-cards"`) || !strings.Contains(got, `>Downtime Project</div>`) {
		t.Errorf("project leaf dir should render sc-card grid:\n%s", got)
	}
}

func TestSaintCard(t *testing.T) {
	fm := "name: Llewellyn the Valiant\ntype: saint\npatron: cavall\n"
	body := "**Domains:** Life, Protection\n\nA legendary knight of Cavall."
	out := saintCard(fm, body, "llewellyn-the-valiant.md", "Llewellyn the Valiant")
	if !strings.Contains(out, "Llewellyn the Valiant") {
		t.Errorf("saintCard missing name:\n%s", out)
	}
	if !strings.Contains(out, "Saint") {
		t.Errorf("saintCard missing type label:\n%s", out)
	}
	if !strings.Contains(out, "Domains") {
		t.Errorf("saintCard missing Domains line:\n%s", out)
	}
}

// A stormwight kit page carries feature headings beside the signature ability's
// (SC-761): the tile takes the ability, and shows the linked equipment sentence
// as plain text.
func TestKitCardStormwightTile(t *testing.T) {
	t.Cleanup(func() { kitSignatureCardIndex = nil })
	kitSignatureCardIndex = map[string]cardEntry{
		"mcdm.heroes.v1/feature.fury.vuken/aspect-benefits": {
			html: `<div class="sc-trait">ASPECT-CARD</div>`, dir: "Browse/feature/fury/vuken/aspect-benefits",
		},
		"mcdm.heroes.v1/feature.ability.vuken/unbalancing-attack": {
			html: `<article class="sc-ability">SIGNATURE-CARD</article>`, dir: "Browse/feature/ability/Kits/vuken-unbalancing-attack",
		},
	}
	body := "<section class=\"sc-kit sc-fil\">plate</section>\n\n" +
		"## Aspect Benefits {data-scc=\"mcdm.heroes.v1/feature.fury.vuken/aspect-benefits\"}\n\n" +
		"### Unbalancing Attack {data-scc=\"mcdm.heroes.v1/feature.ability.vuken/unbalancing-attack\"}\n"
	fm := "---\nname: Vuken\ntype: kit\nequipment_text: You wield only your unarmed [strikes](../rule/combat/strike.md).\n---"
	out := kitCard(fm, body, "vuken.md", "Vuken", "Browse/kit")

	if !strings.Contains(out, "SIGNATURE-CARD") || strings.Contains(out, "ASPECT-CARD") {
		t.Errorf("tile must splice the signature ability card, got:\n%s", out)
	}
	if !strings.Contains(out, `<div class="sc-card__equip">You wield only your unarmed strikes.</div>`) {
		t.Errorf("tile equipment must carry no markdown, got:\n%s", out)
	}
}

func TestKitCardEquipmentLinkIsPlainText(t *testing.T) {
	fm := "---\n" + linkedEquipmentFM + "\n---"
	out := kitCard(fm, "", "pugilist.md", "Pugilist", "Browse/kit")
	if !strings.Contains(out, `<div class="sc-card__equip">You wield only your unarmed strikes.</div>`) {
		t.Errorf("tile equipment must carry no markdown, got:\n%s", out)
	}
}
