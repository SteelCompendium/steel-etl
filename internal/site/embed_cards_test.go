package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbedCardSectionsDefault(t *testing.T) {
	if got := embedCardSections(&Config{}); len(got) != 1 || got[0] != "Browse" {
		t.Errorf("default = %v, want [Browse]", got)
	}
	cfg := &Config{EmbedCardSections: []string{"Browse", "Read"}}
	if got := embedCardSections(cfg); len(got) != 2 || got[1] != "Read" {
		t.Errorf("explicit = %v, want [Browse Read]", got)
	}
}

func TestLeafCard(t *testing.T) {
	// A card-able leaf as buildSection writes it: frontmatter + injected H1
	// + hr + the finished card HTML.
	ability := "---\nname: Repent\nscc: x/feature.ability.censor.level-1/repent\ntype: ability\n---\n\n# Repent\n\n---\n\n<article class=\"sc-ability\">REPENT CARD</article>"
	scc, entry, ok := leafCard(ability)
	if !ok {
		t.Fatal("expected card-able ability leaf")
	}
	if scc != "x/feature.ability.censor.level-1/repent" {
		t.Errorf("scc = %q", scc)
	}
	if entry.html != `<article class="sc-ability">REPENT CARD</article>` {
		t.Errorf("card = %q (H1/hr not stripped?)", entry.html)
	}
	if entry.standalone {
		t.Error("ability is a recursive-container type, not standalone")
	}

	// A statblock leaf is card-able AND standalone (a feature card can't hold it).
	statblock := "---\nname: Ensnarer\nscc: x/monster.minion.summoner.demon.statblock/ensnarer\ntype: statblock\n---\n\n# Ensnarer\n\n---\n\n<div class=\"sb-wrap\">SB</div>"
	if _, e, ok := leafCard(statblock); !ok || !e.standalone {
		t.Errorf("statblock should be card-able + standalone (ok=%v standalone=%v)", ok, e.standalone)
	}

	// A beastheart companion (type: statblock) leaf keeps its advancement-features
	// section (a separately-carded standalone entity) inline below the .sb-wrap on
	// its own page. The card captured for inline embedding must be ONLY the
	// .sb-wrap — the advancement section is embedded on its own under its sibling
	// heading, so leaving it here would duplicate it and, at the leaf's native ##
	// depth, break TOC nesting on container pages.
	companion := "---\nname: Bear\nscc: x/monster.companion.beastheart.statblock/bear\ntype: statblock\n---\n\n# Bear\n\n---\n\n<div class=\"sb-wrap\">BEAR-SB</div>\n\n" +
		`## Bear Advancement Features {data-scc="x/monster.companion.beastheart.advancement-features/bear"}` +
		"\n\n<div class=\"fb-wrap\">BEAR-FEATUREBLOCK</div>"
	_, e, ok := leafCard(companion)
	if !ok || !e.standalone {
		t.Fatalf("companion statblock should be card-able + standalone (ok=%v standalone=%v)", ok, e.standalone)
	}
	if e.html != `<div class="sb-wrap">BEAR-SB</div>` {
		t.Errorf("companion card should be just the .sb-wrap, got:\n%s", e.html)
	}

	// A non-card-able type (a class container page) is rejected.
	class := "---\nname: Censor\nscc: x/class.censor\ntype: class\n---\n\n# Censor\n\nbody"
	if _, _, ok := leafCard(class); ok {
		t.Error("class type should not be card-able")
	}

	// A page with no scc is rejected.
	noscc := "---\nname: X\ntype: ability\n---\n\n# X\n\n---\n\ncard"
	if _, _, ok := leafCard(noscc); ok {
		t.Error("missing scc should be rejected")
	}
}

func TestSpliceCards(t *testing.T) {
	body := strings.Join([]string{
		"",
		"# Censor",
		"",
		"---",
		"",
		"## Basics",
		"",
		"Class flavor paragraph.",
		"",
		"## 1st-Level Features",
		"",
		`### Wrath {data-scc="W"}`,
		"",
		"wrath inlined body",
		"",
		"#### Wrath in Combat",
		"",
		"combat sub body",
		"",
		`### Judgment {data-scc="J"}`,
		"",
		`#### Judgment {data-scc="JA"}`,
		"",
		"ability inlined body",
		"",
		`### Unknown {data-scc="U"}`,
		"",
		"unknown body",
		"",
		`### Portfolio {data-scc="P"}`,
		"",
		"portfolio flavor prose",
		"",
		"#### Demon Signature Minion",
		"",
		`##### Ensnarer {data-scc="M"}`,
		"",
		"ensnarer inlined statblock markdown",
		"",
		`### Censor Order {data-scc="CO"}`,
		"",
		"order inlined body",
	}, "\n")

	cards := map[string]cardEntry{
		"W":  {html: "<section>WRATH-CARD</section>"},
		"J":  {html: "<section>JUDGMENT-CARD</section>"},
		"JA": {html: "<section>JUDGMENT-ABILITY-CARD</section>"}, // present, but swallowed under J (recursive feature card already holds it)
		"CO": {html: "<section>ORDER-CARD</section>"},
		"P":  {html: "<section>PORTFOLIO-CARD</section>"},        // a feature whose sub-tree holds a standalone statblock
		"M":  {html: "<div>ENSNARER-SB</div>", standalone: true}, // minion statblock
		// "U" intentionally absent — not card-able.
	}

	got, n := spliceCards(body, "x/class.censor", "", cards)
	if n != 4 { // W, J, CO, M (P is descended, not carded)
		t.Fatalf("spliced %d cards, want 4", n)
	}

	// Structural headings + page body preserved.
	for _, keep := range []string{"# Censor", "## Basics", "Class flavor paragraph.", "## 1st-Level Features"} {
		if !strings.Contains(got, keep) {
			t.Errorf("dropped structural content %q", keep)
		}
	}
	// Card-able headings kept (TOC + permalink anchor) and cards inserted.
	for _, keep := range []string{
		`### Wrath {data-scc="W"}`, "WRATH-CARD",
		`### Judgment {data-scc="J"}`, "JUDGMENT-CARD",
		`### Censor Order {data-scc="CO"}`, "ORDER-CARD",
	} {
		if !strings.Contains(got, keep) {
			t.Errorf("missing kept heading/card %q", keep)
		}
	}
	// Inlined markdown bodies of replaced items are gone (swallowed). The nested
	// ability under Judgment is swallowed and NOT separately carded (no dup).
	for _, gone := range []string{
		"wrath inlined body", "combat sub body", "#### Wrath in Combat",
		"ability inlined body", `#### Judgment {data-scc="JA"}`, "JUDGMENT-ABILITY-CARD",
		"order inlined body",
	} {
		if strings.Contains(got, gone) {
			t.Errorf("inlined body %q should have been swallowed", gone)
		}
	}
	// Unknown (non-card-able) heading + its body left untouched.
	if !strings.Contains(got, `### Unknown {data-scc="U"}`) || !strings.Contains(got, "unknown body") {
		t.Error("non-card-able heading must be left intact with its body")
	}
	// Portfolio (a feature with a standalone statblock descendant) is NOT carded
	// monolithically — it is descended so the inner statblock gets its own card.
	if strings.Contains(got, "PORTFOLIO-CARD") {
		t.Error("Portfolio should be descended, not carded (would hide its minion statblock)")
	}
	for _, keep := range []string{
		`### Portfolio {data-scc="P"}`, "portfolio flavor prose",
		"#### Demon Signature Minion", `##### Ensnarer {data-scc="M"}`, "ENSNARER-SB",
	} {
		if !strings.Contains(got, keep) {
			t.Errorf("descend-mode should keep %q", keep)
		}
	}
	// The minion statblock's own inlined markdown is swallowed by ITS card.
	if strings.Contains(got, "ensnarer inlined statblock markdown") {
		t.Error("statblock inlined markdown should be replaced by its card")
	}
}

func TestSpliceCards_NestedStandalone(t *testing.T) {
	// A companion statblock (standalone) with its abilities AND a nested
	// advancement-features featureblock (also standalone) under it. The statblock
	// card holds the abilities but NOT the featureblock, so the swallow must stop
	// at the featureblock, which then gets its own card.
	body := strings.Join([]string{
		`### Bear {data-scc="S"}`, "",
		"raw statblock grid markdown", "",
		`#### Backhand {data-scc="A"}`, "",
		"ability markdown", "",
		`#### Bear Advancement Features {data-scc="F"}`, "",
		`##### Foe Thresher {data-scc="FT"}`, "",
		"foe thresher markdown with a [link](../../bad/path.md)", "",
		`### Boar {data-scc="S2"}`, "",
		"boar grid markdown",
	}, "\n")
	cards := map[string]cardEntry{
		"S":  {html: "<div>BEAR-SB</div>", standalone: true},
		"A":  {html: "<article>BACKHAND</article>"}, // ability, in the statblock card
		"F":  {html: "<div>BEAR-FEATUREBLOCK</div>", standalone: true},
		"S2": {html: "<div>BOAR-SB</div>", standalone: true},
		// "FT" has no leaf (embedded in the featureblock) — absent from the map.
	}
	got, n := spliceCards(body, "", "", cards)
	if n != 3 { // Bear statblock, Bear featureblock, Boar statblock
		t.Fatalf("spliced %d, want 3", n)
	}
	for _, want := range []string{"BEAR-SB", "BEAR-FEATUREBLOCK", "BOAR-SB",
		`### Bear {data-scc="S"}`, `#### Bear Advancement Features {data-scc="F"}`, `### Boar {data-scc="S2"}`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// The featureblock was NOT eaten by the statblock; the orphaned Foe Thresher
	// markdown (and its broken link) is swallowed by the featureblock card.
	for _, gone := range []string{"raw statblock grid markdown", "ability markdown",
		`##### Foe Thresher`, "foe thresher markdown", "bad/path.md"} {
		if strings.Contains(got, gone) {
			t.Errorf("should have been swallowed: %q", gone)
		}
	}
}

func TestRebaseLinks(t *testing.T) {
	// Leaf URL dir Browse/monster/companion/beastheart/basilisk (file dir
	// Browse/monster/companion/beastheart); container Browse/class/beastheart
	// (file dir Browse/class).
	from, to := "Browse/monster/companion/beastheart/basilisk", "Browse/class/beastheart"

	// (1) Directory-style href (a final URL): rebased against the URL dir.
	//     leaf 4-up -> Browse/movement/teleport ; from container URL dir -> ../../movement/teleport/
	if got := rebaseLinks(`<a href="../../../../movement/teleport/">x</a>`, from, to); !strings.Contains(got, `href="../../movement/teleport/"`) {
		t.Errorf("directory href not URL-rebased: %s", got)
	}
	// (2) Markdown directory link (final URL): rebased against the URL dir.
	if got := rebaseLinks(`[t](../../../../movement/teleport/)`, from, to); !strings.Contains(got, `](../../movement/teleport/)`) {
		t.Errorf("markdown directory link not URL-rebased: %s", got)
	}
	// (3) Markdown .md link: MkDocs resolves it from the FILE dir. leaf file dir
	//     3-up -> Browse/movement/forced-movement.md ; from container file dir (Browse/class) -> ../movement/forced-movement.md
	if got := rebaseLinks(`[m](../../../movement/forced-movement.md)`, from, to); !strings.Contains(got, `](../movement/forced-movement.md)`) {
		t.Errorf("markdown .md link not file-rebased: %s", got)
	}
	// (4) href .md link: also file-dir based.
	if got := rebaseLinks(`<a href="../../../condition/prone.md">p</a>`, from, to); !strings.Contains(got, `href="../condition/prone.md"`) {
		t.Errorf("href .md link not file-rebased: %s", got)
	}
	// (5) Anchor-only and external links untouched.
	ext := `<a href="#frag">f</a> <a href="https://x.io/">e</a>`
	if got := rebaseLinks(ext, from, to); !strings.Contains(got, `href="#frag"`) || !strings.Contains(got, `href="https://x.io/"`) {
		t.Errorf("anchor/external altered: %s", got)
	}
	// (6) Identical dirs: a no-op.
	if s := `<a href="../x/">y</a>`; rebaseLinks(s, "a/b", "a/b") != s {
		t.Error("same-dir rebase should be a no-op")
	}
}

// TestBuildLeafCardIndex covers the SC-115 extraction of embedItemCards'
// former private "Pass A" into its own function: it must return every
// card-able leaf's finished card HTML keyed by scc, with entry.dir set to the
// leaf's docs-relative directory — the exact map kitCard (cards.go) also
// consumes to splice a kit's signature-ability card inline on the Browse
// index tile.
func TestBuildLeafCardIndex(t *testing.T) {
	docs := t.TempDir()
	leafDir := filepath.Join(docs, "Browse", "feature", "ability", "Kits")
	if err := os.MkdirAll(leafDir, 0755); err != nil {
		t.Fatal(err)
	}
	leaf := "---\nname: Panther (Devastating Rush)\nscc: mcdm.heroes.v1/feature.ability.panther/devastating-rush\ntype: ability\n---\n\n# Panther (Devastating Rush)\n\n---\n\n<article class=\"sc-ability\">DEVASTATING RUSH CARD</article>\n"
	if err := os.WriteFile(filepath.Join(leafDir, "panther-devastating-rush.md"), []byte(leaf), 0644); err != nil {
		t.Fatal(err)
	}

	cards, errs := buildLeafCardIndex(&Config{DocsDir: docs})
	if len(errs) != 0 {
		t.Fatalf("errs: %v", errs)
	}
	entry, ok := cards["mcdm.heroes.v1/feature.ability.panther/devastating-rush"]
	if !ok {
		t.Fatalf("expected leaf indexed by its scc, got keys: %v", cards)
	}
	if entry.html != `<article class="sc-ability">DEVASTATING RUSH CARD</article>` {
		t.Errorf("entry.html = %q", entry.html)
	}
	if want := "Browse/feature/ability/Kits/panther-devastating-rush"; entry.dir != want {
		t.Errorf("entry.dir = %q, want %q", entry.dir, want)
	}
}

func TestEmbedItemCards(t *testing.T) {
	docs := t.TempDir()
	browse := filepath.Join(docs, "Browse")
	leafDir := filepath.Join(browse, "feature", "ability", "censor", "level-1")
	classDir := filepath.Join(browse, "class")
	for _, d := range []string{leafDir, classDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}

	// The leaf is at Browse/feature/ability/censor/level-1/repent (URL dir depth
	// 6); its link is relative to that. Spliced into Browse/class/censor (depth
	// 3) the link must be rebased.
	leaf := "---\nname: Repent\nscc: x/feature.ability.censor.level-1/repent\ntype: ability\n---\n\n# Repent\n\n---\n\n<article class=\"sc-ability\"><a href=\"../../../../../rule/combat/ranged/\">ranged</a> REPENT-CARD</article>\n"
	if err := os.WriteFile(filepath.Join(leafDir, "repent.md"), []byte(leaf), 0644); err != nil {
		t.Fatal(err)
	}

	class := strings.Join([]string{
		"---", "name: Censor", "scc: x/class.censor", "type: class", "---", "",
		"# Censor", "", "---", "",
		"## 1st-Level Features", "",
		`### Repent {data-scc="x/feature.ability.censor.level-1/repent"}`, "",
		"repent inlined markdown body", "",
	}, "\n")
	classPath := filepath.Join(classDir, "censor.md")
	if err := os.WriteFile(classPath, []byte(class), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := &Config{DocsDir: docs}
	cards, cardErrs := buildLeafCardIndex(cfg)
	if len(cardErrs) != 0 {
		t.Fatalf("cardErrs: %v", cardErrs)
	}
	count, errs := embedItemCards(cfg, cards)
	if len(errs) != 0 {
		t.Fatalf("errs: %v", errs)
	}
	if count != 1 {
		t.Fatalf("rewrote %d container pages, want 1", count)
	}

	got, _ := os.ReadFile(classPath)
	gs := string(got)
	if !strings.Contains(gs, "REPENT-CARD") {
		t.Error("class page should contain the transcluded card")
	}
	// Link rebased from the leaf's depth-6 URL dir to the container's depth-3:
	// both resolve to Browse/rule/combat/ranged, so from class/censor it is ../../rule/...
	if !strings.Contains(gs, `href="../../rule/combat/ranged/"`) {
		t.Errorf("transcluded link not rebased to container depth:\n%s", gs)
	}
	if strings.Contains(gs, "repent inlined markdown body") {
		t.Error("inlined markdown should have been replaced")
	}
	if !strings.Contains(gs, `### Repent {data-scc="x/feature.ability.censor.level-1/repent"}`) {
		t.Error("item heading should be kept")
	}
	if !strings.HasPrefix(gs, "---\nname: Censor") {
		t.Error("frontmatter must be preserved")
	}

	// The leaf page itself is not a container and is left byte-for-byte.
	gotLeaf, _ := os.ReadFile(filepath.Join(leafDir, "repent.md"))
	if string(gotLeaf) != leaf {
		t.Error("leaf page should be untouched")
	}
}

// TestEmbedItemCards_ReflectsLeafMutationAfterEarlyIndex guards the
// pass-ordering invariant that HIGH-1 (SC-116 review round 1) broke: Build()
// takes an early leaf-card index for kitSignatureCardIndex (SC-115), then
// several augment-* passes (augmentRivalSummonerPages,
// augmentSummonerRetainerPages, buildBestiarySearchPage) rewrite card-able
// leaves — e.g. adding an sb-backlink line — before embedItemCards splices
// leaf cards into container pages. Handing embedItemCards that STALE early
// index reproduces the regression (the container never sees the mutation);
// the fix is to hand it a freshly re-walked index taken after those passes.
func TestEmbedItemCards_ReflectsLeafMutationAfterEarlyIndex(t *testing.T) {
	setup := func(t *testing.T) (cfg *Config, classPath string, earlyCards map[string]cardEntry) {
		docs := t.TempDir()
		leafDir := filepath.Join(docs, "Browse", "feature", "ability", "censor", "level-1")
		classDir := filepath.Join(docs, "Browse", "class")
		for _, d := range []string{leafDir, classDir} {
			if err := os.MkdirAll(d, 0755); err != nil {
				t.Fatal(err)
			}
		}

		leaf := "---\nname: Repent\nscc: x/feature.ability.censor.level-1/repent\ntype: ability\n---\n\n# Repent\n\n---\n\n<article class=\"sc-ability\">ORIGINAL-CARD</article>\n"
		leafPath := filepath.Join(leafDir, "repent.md")
		if err := os.WriteFile(leafPath, []byte(leaf), 0644); err != nil {
			t.Fatal(err)
		}

		class := strings.Join([]string{
			"---", "name: Censor", "scc: x/class.censor", "type: class", "---", "",
			"# Censor", "", "---", "",
			"## 1st-Level Features", "",
			`### Repent {data-scc="x/feature.ability.censor.level-1/repent"}`, "",
			"repent inlined markdown body", "",
		}, "\n")
		classPath = filepath.Join(classDir, "censor.md")
		if err := os.WriteFile(classPath, []byte(class), 0644); err != nil {
			t.Fatal(err)
		}

		cfg = &Config{DocsDir: docs}
		var errs []string
		earlyCards, errs = buildLeafCardIndex(cfg)
		if len(errs) != 0 {
			t.Fatalf("early index errs: %v", errs)
		}

		// Simulate an augment-* pass rewriting the leaf after the early index
		// was taken (mirrors augmentSummonerRetainerPages adding a back-link).
		mutated := strings.Replace(leaf, "ORIGINAL-CARD", `ORIGINAL-CARD<p class="sb-backlink">Summoned by X</p>`, 1)
		if err := os.WriteFile(leafPath, []byte(mutated), 0644); err != nil {
			t.Fatal(err)
		}
		return cfg, classPath, earlyCards
	}

	t.Run("stale early index misses the post-index mutation", func(t *testing.T) {
		cfg, classPath, earlyCards := setup(t)
		if _, errs := embedItemCards(cfg, earlyCards); len(errs) != 0 {
			t.Fatalf("errs: %v", errs)
		}
		got, _ := os.ReadFile(classPath)
		if strings.Contains(string(got), "sb-backlink") {
			t.Fatal("test premise invalid: stale early index should NOT see the post-index leaf mutation")
		}
	})

	t.Run("fresh re-walked index sees the mutation", func(t *testing.T) {
		cfg, classPath, _ := setup(t)
		freshCards, errs := buildLeafCardIndex(cfg)
		if len(errs) != 0 {
			t.Fatalf("fresh index errs: %v", errs)
		}
		if _, errs := embedItemCards(cfg, freshCards); len(errs) != 0 {
			t.Fatalf("errs: %v", errs)
		}
		got, _ := os.ReadFile(classPath)
		if !strings.Contains(string(got), "sb-backlink") {
			t.Error("container should carry the post-index leaf mutation when embedItemCards is handed a freshly re-walked index (build.go's HIGH-1 fix)")
		}
	})
}

// SC-174 — headings whose attr list carries MORE than the data-scc code
// (`data-subclass`, `data-cost`, …) must still be recognized by the splice pass.
// The original dataSCCHeadingRe required `}` immediately after the code, so every
// such heading was silently skipped: never carded, its inlined markdown rendered
// as raw prose (60 headings across Beastheart/Summoner/Fury; the Elementalist
// 8th-level subtree regressed the same way once SC-180 moved it onto the descend
// path). Reverting the regex widening makes this test fail on every assertion.
func TestSpliceCards_HeadingWithExtraAttributes(t *testing.T) {
	body := strings.Join([]string{
		"# Elementalist",
		"",
		`### 8th-Level Specialization Feature {data-scc="SPEC"}`,
		"",
		"spec intro prose",
		"",
		`#### Summon Source of Earth {data-scc="F" data-subclass="earth"}`,
		"",
		"feature inlined body",
		"",
		`##### Summon Source of Earth {data-scc="A" data-subclass="earth"}`,
		"",
		"ability inlined body",
		"",
		`##### Source of Earth {data-scc="SB" data-subclass="earth"}`,
		"",
		"statblock inlined markdown",
	}, "\n")

	cards := map[string]cardEntry{
		"SPEC": {html: "<section>SPEC-CARD</section>"},
		"F":    {html: "<section>FEATURE-CARD</section>"},
		"A":    {html: "<section>ABILITY-CARD</section>"}, // swallowed under F
		"SB":   {html: "<div>SOURCE-SB</div>", standalone: true},
	}

	got, n := spliceCards(body, "x/class.elementalist", "", cards)
	// SPEC and F are descended (both have the standalone statblock in their
	// subtree — descend-mode is what lets the statblock get its own card); the
	// ability A and the statblock SB are carded.
	if n != 2 {
		t.Fatalf("spliced %d cards, want 2 (A + SB)", n)
	}
	// The attr-bearing headings are all RECOGNIZED: the descended ones keep
	// their heading + intro prose, the carded ones keep their heading and gain
	// their card.
	for _, keep := range []string{
		`#### Summon Source of Earth {data-scc="F" data-subclass="earth"}`, "feature inlined body",
		`##### Summon Source of Earth {data-scc="A" data-subclass="earth"}`, "ABILITY-CARD",
		`##### Source of Earth {data-scc="SB" data-subclass="earth"}`, "SOURCE-SB",
		"spec intro prose",
	} {
		if !strings.Contains(got, keep) {
			t.Errorf("missing kept heading/card/prose %q", keep)
		}
	}
	for _, gone := range []string{
		"ability inlined body", "statblock inlined markdown",
		"FEATURE-CARD", "SPEC-CARD",
	} {
		if strings.Contains(got, gone) {
			t.Errorf("%q should have been swallowed / not rendered", gone)
		}
	}
}

// SC-306: a container page's embedded card is a copy of a leaf the index
// already holds, and its id-less card heading pollutes the enclosing section
// title in Material's indexer. Spliced copies are flagged data-search-exclude
// and lose their nested feature ids (no duplicate DOM ids on pages that embed
// several blocks). The {data-sb-inline} branch is NOT touched — those
// statblocks have no leaf and must stay indexed.
func TestSpliceCards_SearchExcludesEmbeddedCards(t *testing.T) {
	cards := map[string]cardEntry{
		"W": {
			html: "<section class=\"sc-trait\" data-action=\"trait\">\n" +
				"<h3 class=\"sc-head__slot\">Wrath</h3>\n" +
				"<article class=\"sc-ability sb__feat\"><h3 class=\"sc-head__slot\" id=\"sc-feat-judgment\">Judgment</h3></article>\n" +
				"</section>",
			dir: "Browse/feature/censor/level-1/wrath",
		},
	}
	body := "\n# Censor\n\n### Wrath {data-scc=\"W\"}\n\nwrath inlined body\n"
	got, n := spliceCards(body, "", "Browse/class/censor", cards)
	if n != 1 {
		t.Fatalf("spliced %d, want 1:\n%s", n, got)
	}
	if !strings.Contains(got, "<address class=\"sc-embed\" data-search-exclude=\"\">\n"+`<section class="sc-trait"`) {
		t.Errorf("embedded card must be wrapped in the sc-embed address:\n%s", got)
	}
	if !strings.Contains(got, "</section>\n</address>") {
		t.Errorf("wrapper must close after the card's own closing tag:\n%s", got)
	}
	if strings.Contains(got, `id="sc-feat-`) {
		t.Errorf("embedded copy must not carry nested feature ids:\n%s", got)
	}
	if strings.Count(got, "data-search-exclude") != 1 {
		t.Errorf("attribute must appear exactly once, on the wrapper:\n%s", got)
	}
}

func TestMarkSearchExcluded(t *testing.T) {
	cases := map[string]string{
		`<section class="a">x</section>`:  "<address class=\"sc-embed\" data-search-exclude=\"\">\n" + `<section class="a">x</section>` + "\n</address>",
		`<article data-k="1">x</article>`: "<address class=\"sc-embed\" data-search-exclude=\"\">\n" + `<article data-k="1">x</article>` + "\n</address>",
		`plain text with no root`:         "<address class=\"sc-embed\" data-search-exclude=\"\">\n" + `plain text with no root` + "\n</address>",
	}
	for in, want := range cases {
		if got := markSearchExcluded(in); got != want {
			t.Errorf("markSearchExcluded(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

// SC-346: Material opens an index section at every heading with an id, even
// inside the skipped wrapper, so each such heading is marked itself. The id and
// the other attributes stay.
func TestMarkSearchExcluded_HeadingsWithIDs(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"id", `<h3 id="a">A</h3>`, `<h3 id="a" data-search-exclude="">A</h3>`},
		{"every level", `<h1 id="a">A</h1><h6 id="b">B</h6>`,
			`<h1 id="a" data-search-exclude="">A</h1><h6 id="b" data-search-exclude="">B</h6>`},
		{"capitals", `<H3 ID="a">A</H3>`, `<H3 ID="a" data-search-exclude="">A</H3>`},
		{"other attributes", `<h2 class="x" id="a" data-scc="s/t/i" title="a > b">A</h2>`,
			`<h2 class="x" id="a" data-scc="s/t/i" title="a > b" data-search-exclude="">A</h2>`},
		{"no id", `<h3 class="sc-head__slot">A</h3>`, `<h3 class="sc-head__slot">A</h3>`},
		{"id-like names and values", `<h3 data-id="a" title="x id=y">A</h3>`, `<h3 data-id="a" title="x id=y">A</h3>`},
		{"already marked", `<h3 id="a" data-search-exclude="">A</h3>`, `<h3 id="a" data-search-exclude="">A</h3>`},
		{"escaped code", `<code>&lt;h3 id="a"&gt;</code>`, `<code>&lt;h3 id="a"&gt;</code>`},
	}
	for _, c := range cases {
		want := "<address class=\"sc-embed\" data-search-exclude=\"\">\n" + c.want + "\n</address>"
		if got := markSearchExcluded(c.in); got != want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, want)
		}
	}
}
