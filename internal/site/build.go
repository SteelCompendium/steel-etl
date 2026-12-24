package site

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/SteelCompendium/steel-etl/internal/scc"
)

// SCCMapEntry matches the output of SCCMapGenerator.
type SCCMapEntry struct {
	SCC  string `json:"scc"`
	Path string `json:"path"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// BuildResult holds the outcome of a site build.
type BuildResult struct {
	CopiedFiles            int
	Sections               int
	NavFiles               int
	SearchExclude          int
	SearchUncoveredPages   int
	SearchExcludedHeadings int
	IndexPages             int
	SCCStubs               int
	PrintingStamps         int
	EmbeddedCards          int
	Errors                 []string
}

// Build generates the MkDocs site structure from steel-etl output.
func Build(cfg *Config) (*BuildResult, error) {
	// reset the build-scoped statblock feature cache (statblock_preview.go)
	statblockFeatureCache = map[string][]sbFeature{}
	companionStatblockCache = map[string]sbIsland{}
	kitSignatureCardIndex = nil
	docsRootDir = cfg.DocsDir
	result := &BuildResult{}

	if err := validateDocsDir(cfg); err != nil {
		return nil, err
	}

	// Clean docs dir (except protected paths)
	if err := cleanDocsDir(cfg.DocsDir); err != nil {
		return nil, fmt.Errorf("clean docs: %w", err)
	}

	// Read scc-to-path.json if available (for metadata), but primarily
	// we walk the source directory to copy files
	entries, err := walkSourceDirs(cfg.SourceDirList())
	if err != nil {
		return nil, fmt.Errorf("walk source: %w", err)
	}

	// Codes whose own page is a standalone card (statblock/featureblock/…). A
	// feature/trait container holding one of these as a descendant is left uncarded
	// in buildSection so the embedItemCards post-pass renders it. Built once over
	// every entry (the set must be complete before any section renders, since a
	// Browse feature references Browse fixture leaves in arbitrary walk order).
	standalone := standaloneCodeSet(entries)

	// Family Malice bands (FOLLOWUPS #7 piece 1): pre-scan for `kind: malice`
	// featureblocks and render each into its finished band HTML, keyed by SCC
	// type-path, BEFORE any entry's raw body is replaced by a card transform
	// (see buildMaliceBandCache — mirrors standalone's "must be complete first"
	// reasoning). Spliced into sibling statblocks by augmentMonsterMaliceBands
	// much later, after embedItemCards (see that pass's own doc comment for why).
	maliceBands := buildMaliceBandCache(cfg, entries)

	// Map files to sections
	for _, section := range cfg.Sections {
		count, errs := buildSection(cfg, section, entries, standalone)
		result.CopiedFiles += count
		result.Errors = append(result.Errors, errs...)
		result.Sections++
	}

	// Leaf card index: scc -> finished card HTML (+ its docs-relative dir, for
	// rebasing links elsewhere), built once every leaf page is on disk. Taken
	// before generateIndexPages so kitCard (cards.go) can splice a kit's
	// signature-ability leaf card inline on the Browse kit index tile (SC-115);
	// embedItemCards below splices from the same index. INVARIANT: the index is
	// a snapshot, so every embedded copy shows its leaf as it reads here. What
	// belongs on an entry's own page only (added sections, back-links, bands)
	// is added after embedItemCards; what every copy must carry has to be on
	// the leaf before this line.
	leafCards, leafCardErrs := buildLeafCardIndex(cfg)
	result.Errors = append(result.Errors, leafCardErrs...)
	kitSignatureCardIndex = leafCards

	// Write .nav.yml files
	for _, section := range cfg.Sections {
		if section.GroupByBook {
			continue // ordered per-book nav is written by writeBookNavAndIndexes
		}
		if err := writeNavYaml(cfg.DocsDir, section); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("nav %s: %v", section.Name, err))
		} else {
			result.NavFiles++
		}
	}

	// Per-book ordered nav + indexes for GroupByBook sections.
	for _, section := range cfg.Sections {
		if !section.GroupByBook {
			continue
		}
		n, errs := writeBookNavAndIndexes(cfg, section)
		result.NavFiles += n
		result.Errors = append(result.Errors, errs...)
	}

	// Generate index pages for type directories (skip GroupByBook sections —
	// those get ordered indexes from writeBookNavAndIndexes).
	var genericSections []SectionConfig
	for _, s := range cfg.Sections {
		if !s.GroupByBook {
			genericSections = append(genericSections, s)
		}
	}
	indexCount, indexErrs := generateIndexPages(cfg.DocsDir, genericSections)
	result.IndexPages = indexCount
	result.Errors = append(result.Errors, indexErrs...)

	// Bestiary Search & Filter landing (Plan B): emit the faceted-finder data
	// island over the Browse monster/terrain/retainer pages. No-op when the
	// Monsters book isn't present in this build.
	if ok, err := buildBestiarySearchPage(cfg.DocsDir); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("bestiary search: %v", err))
	} else if ok {
		result.IndexPages++
	}

	// Inline item cards: over the configured sections (default Browse), replace
	// each embeddable item inlined in a container page (its {data-scc} heading)
	// with that item's finished leaf card. Runs after every leaf + index page is
	// written; before the passes below that add to an entry's own page only.
	// Site-only — the data/ repos are produced by the pipeline and are
	// unaffected.
	embedCount, embedErrs := embedItemCards(cfg, leafCards)
	result.EmbeddedCards = embedCount
	result.Errors = append(result.Errors, embedErrs...)

	// Rival Summoner ⇄ summons cross-references: a "## Summons" card block on each
	// Rival Summoner page + a back-link on each summon page. Runs after pages are
	// written (it reads the sibling summon pages from disk) and AFTER
	// embedItemCards (SC-777): the Read "Other Summoners" chapter embeds these
	// cards with every minion's stat block right below its summoner, and a
	// markdown heading inside an embedded card's raw HTML wrapper shows as plain
	// text. No-op when there is no monster/rival tree (e.g. Monsters book
	// absent). Scoped to generic sections (the bestiary lives in Browse).
	for _, s := range genericSections {
		if _, rErrs := augmentRivalSummonerPages(filepath.Join(cfg.DocsDir, s.Name)); len(rErrs) > 0 {
			result.Errors = append(result.Errors, rErrs...)
		}
	}

	// Summoner Retainer ⇄ summons + advancement-features cross-references, mirroring
	// the Rival Summoner pass: a "## Advancement Features" card + "## Summons" grid on
	// the detective page, and a back-link on each summon page. Runs AFTER
	// embedItemCards for the same reason as the rival pass. No-op without a summoner
	// monster/retainer tree.
	for _, s := range genericSections {
		if _, rErrs := augmentSummonerRetainerPages(filepath.Join(cfg.DocsDir, s.Name)); len(rErrs) > 0 {
			result.Errors = append(result.Errors, rErrs...)
		}
	}

	// Class-owned back-links: a "Companion/fixture of <class>" back-link on every
	// beastheart companion and summoner fixture page (base + advancement-features),
	// linking back to its owning class landing page. Derived from each page's scc
	// type-path (FOLLOWUPS #15); no-op without a monster/companion or
	// monster/fixture tree. Runs AFTER embedItemCards: these leaf cards are
	// themselves inlined into their owning class's landing page (and other feature
	// pages), so adding the back-link before embedding would propagate a redundant
	// self-referential "owned by this class" line onto the class page that already
	// houses it — and double it up on the leaf page itself (its own inline
	// advancement-features embed would carry a second copy). Running after it
	// means only the two real class-owned pages (base + advancement-features)
	// ever gain the back-link.
	for _, s := range genericSections {
		if _, cErrs := augmentClassOwnedBackLinks(filepath.Join(cfg.DocsDir, s.Name)); len(cErrs) > 0 {
			result.Errors = append(result.Errors, cErrs...)
		}
	}

	// Common-action ⇄ ability cross-references (SC-179): append a preview-card
	// grid of the abilities that implement a common action to that action's rule
	// page — today the two standard free strikes on Browse → Feature → Common →
	// Main Actions → Free Strike, which the book prints eight chapters apart from
	// the rule. Runs AFTER embedItemCards for the same reason as
	// augmentClassOwnedBackLinks above: the Free Strike leaf card is transcluded
	// into container pages (the Read Combat chapter, the Main Actions landing), so
	// appending the grid earlier would copy it into every one of them. No-op when
	// the Heroes book isn't in this build.
	for _, s := range genericSections {
		if _, aErrs := augmentActionAbilityPages(filepath.Join(cfg.DocsDir, s.Name)); len(aErrs) > 0 {
			result.Errors = append(result.Errors, aErrs...)
		}
	}

	// Family Malice bands (FOLLOWUPS #7 piece 1): splice each Monsters-book
	// statblock's own card with its family's shared Malice band (maliceBands,
	// precomputed above). Runs AFTER embedItemCards for the same reason as
	// augmentClassOwnedBackLinks just above, but more acutely: the Read tab's
	// book-faithful chapter pages (embed_card_sections: [Browse, Read])
	// separately embed a family's Malice featureblock as its own section
	// alongside that family's statblocks, so baking the band into the shared
	// .sb-wrap renderer (reused verbatim by every transclusion) would duplicate
	// it once per embedded statblock PLUS once standalone per Read chapter.
	// Running last, and only ever touching a statblock's own canonical Browse
	// leaf file, means the band appears exactly once — see monster_malice.go's
	// doc comment for the full reasoning.
	for _, s := range genericSections {
		if _, mErrs := augmentMonsterMaliceBands(filepath.Join(cfg.DocsDir, s.Name), maliceBands); len(mErrs) > 0 {
			result.Errors = append(result.Errors, mErrs...)
		}
	}

	// Apply search exclusion
	for _, sectionName := range cfg.SearchExclude {
		count, errs := applySearchExclusion(cfg.DocsDir, sectionName)
		result.SearchExclude += count
		result.Errors = append(result.Errors, errs...)
	}

	// SC-329: uncovered-only sections are indexed minus every heading that a
	// fully-indexed section (Browse) already carries (search_coverage.go).
	if len(cfg.SearchUncoveredOnly) > 0 {
		covered := map[string]bool{}
		for _, s := range cfg.Sections {
			if searchExcluded(cfg.SearchExclude, s.Name) || searchExcluded(cfg.SearchUncoveredOnly, s.Name) {
				continue
			}
			result.Errors = append(result.Errors, collectIndexedCodes(filepath.Join(cfg.DocsDir, s.Name), covered)...)
		}
		for _, sectionName := range cfg.SearchUncoveredOnly {
			pages, headings, errs := applyUncoveredOnlySearch(cfg.DocsDir, sectionName, covered)
			result.SearchUncoveredPages += pages
			result.SearchExcludedHeadings += headings
			result.Errors = append(result.Errors, errs...)
		}
	}

	// Copy static content overrides
	if cfg.StaticContent != "" {
		count, err := copyStaticContent(cfg.StaticContent, cfg.DocsDir)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("static content: %v", err))
		}
		result.CopiedFiles += count
	}

	// Same-folder links become "./name.md" so the mkdocs roamlinks plugin cannot
	// redirect them to another page of the same name (bare_links.go). Runs after
	// every pass that writes page bodies, static overrides included.
	result.Errors = append(result.Errors, applyDotSlashLinks(cfg.DocsDir)...)

	// Generate SCC permalink stubs. Runs last so it sees the final, post-static
	// frontmatter (static_content overrides may inject scc values too).
	stubCount, stubErrs := generateSCCStubs(cfg.DocsDir)
	result.SCCStubs = stubCount
	result.Errors = append(result.Errors, stubErrs...)

	// Printing provenance stamps: inject non-identity printing/printing_book
	// frontmatter from the classification registry (rendered by the v2 theme's
	// content partial). Runs after static overrides so every page is covered.
	stampCount, stampErrs := applyPrintingStamps(cfg)
	result.PrintingStamps = stampCount
	result.Errors = append(result.Errors, stampErrs...)

	return result, nil
}

// sourceEntry represents a markdown file found in a source directory.
type sourceEntry struct {
	relPath   string // relative to its source dir (e.g., "class/fury.md")
	absPath   string
	sourceDir string // the source dir this entry came from
}

func walkSourceDir(dir string) ([]sourceEntry, error) {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, nil // a configured book may not have generated output yet
	}
	var entries []sourceEntry
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		entries = append(entries, sourceEntry{relPath: rel, absPath: path, sourceDir: dir})
		return nil
	})
	return entries, err
}

// walkSourceDirs merges entries from multiple source dirs (later dirs append).
func walkSourceDirs(dirs []string) ([]sourceEntry, error) {
	var all []sourceEntry
	for _, d := range dirs {
		entries, err := walkSourceDir(d)
		if err != nil {
			return nil, err
		}
		all = append(all, entries...)
	}
	return all, nil
}

// standaloneCodeSet scans the source entries for pages whose own frontmatter type
// is a standalone card (statblock/featureblock/dynamic-terrain, per
// standaloneType in embed_cards.go) and returns the set of their scc codes. Used
// by buildAbilityCardPage to leave feature/trait containers that hold such a
// descendant for the embedItemCards post-pass instead of carding them inline.
func standaloneCodeSet(entries []sourceEntry) map[string]bool {
	set := map[string]bool{}
	for _, e := range entries {
		data, err := os.ReadFile(e.absPath)
		if err != nil {
			continue
		}
		fm, _ := splitFrontmatter(string(data))
		if fm == "" || !standaloneType[strings.TrimSpace(parseFrontmatterField(fm, "type"))] {
			continue
		}
		if scc := strings.TrimSpace(parseFrontmatterField(fm, "scc")); scc != "" {
			set[scc] = true
		}
	}
	return set
}

// buildSection copies matching files from source into the section directory.
func buildSection(cfg *Config, section SectionConfig, entries []sourceEntry, standalone map[string]bool) (int, []string) {
	sectionDir := filepath.Join(cfg.DocsDir, section.Name)
	count := 0
	var errs []string

	for _, entry := range entries {
		if !matchesSection(entry.relPath, section) {
			continue
		}

		data, err := os.ReadFile(entry.absPath)
		if err != nil {
			errs = append(errs, fmt.Sprintf("read %s: %v", entry.absPath, err))
			continue
		}

		// The page's book folder (from its scc prefix) — used both for
		// GroupByBook placement and for resolving links that target chapters in
		// a GroupByBook section (see linkedBookFolder).
		fm, _ := splitFrontmatter(string(data))
		srcBookFolder := ""
		if book, ok := cfg.BookByKey(bookKeyFromSCC(parseFrontmatterField(fm, "scc"))); ok {
			srcBookFolder = book.Folder
		}

		// Determine destination path within the section (pageDest, page_path.go).
		destRel, parentName, missingBook := pageDest(entry.relPath, section, srcBookFolder, sourceHasPage(entry.sourceDir))
		if missingBook {
			key := bookKeyFromSCC(parseFrontmatterField(fm, "scc"))
			errs = append(errs, fmt.Sprintf("no book config for scc prefix %q (%s)", key, entry.relPath))
			continue
		}
		destPath := filepath.Join(sectionDir, destRel)

		if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
			errs = append(errs, fmt.Sprintf("mkdir %s: %v", destPath, err))
			continue
		}

		data = []byte(rewriteSectionLinks(string(data), entry.relPath, destRel, section.Name, srcBookFolder, cfg.Sections, cfg.SourceDirList(), cfg.Books...))

		// When a group flattens parent/child into one file, rewrite the
		// frontmatter "name" to combine parent + original name so the H1
		// and mkdocs nav title both show the combined form.
		if parentName != "" {
			data = combineFrontmatterName(data, parentName)
		}

		// Original body, captured before the card transforms below replace it —
		// carded pages stash it in a sc-src template for the export control and
		// the rule/project index cards.
		_, origBody := splitFrontmatter(string(data))
		wasCarded := false

		// Ability/trait pages → high-fantasy steel `.sc-ability` card (site-only;
		// shared data repos untouched). Runs before injectH1 so the card becomes
		// the page body and injectH1 still prepends the "# Name" MkDocs needs.
		if card, ok := buildAbilityCardPage(data, standalone); ok {
			data = card
			wasCarded = true
		}

		// Beastheart companion pages (type: statblock since SC-390, keyed on their
		// SCC code) → the .sb-wrap statblock card built from frontmatter stats and
		// the body's ## ability sections, keeping the advancement-features section.
		// MUST run before the generic statblock page below: that path would claim
		// the page first and render a features-less card with no Skills. Site-only;
		// runs before injectH1.
		if card, ok := buildCompanionStatblockPage(data); ok {
			data = card
			wasCarded = true
		} else if card, ok := buildStatblockIslandPage(data); ok {
			// Statblock pages → the High-Fantasy Steel .sb-wrap card, rendered to
			// HTML at build time (renderStatblockCard); steel-statblock.js only wires
			// runtime behavior. Site-only; runs before injectH1 like the cards above.
			data = card
			wasCarded = true
		}

		// Featureblock / dynamic-terrain pages → the High-Fantasy Steel
		// .fb-wrap "Forged Band" card (build-time HTML, frontmatter-driven).
		// Site-only; runs before injectH1 like the cards above.
		if card, ok := buildFeatureblockPage(data); ok {
			data = card
			wasCarded = true
		}

		// Kit pages → the High-Fantasy Steel .sc-kit plate (header + equipment +
		// bonus grid + Signature Ability band). The signature-ability card is
		// spliced beneath by the embedItemCards post-pass via the preserved
		// {data-scc} marker. Site-only; runs before injectH1 like the cards above.
		if card, ok := buildKitPage(data); ok {
			data = card
			wasCarded = true
		}

		// Projects and their enhancement groups use nested Steel plates.
		if card, ok := buildProjectCardPage(data); ok {
			data = card
			wasCarded = true
		}

		// Class pages → landing header card + section jump bar. NOT counted as
		// carded — the full body stays on the page, so there is no lost source
		// for the export control to recover.
		if card, ok := buildClassLandingPage(data, cfg); ok {
			data = card
		}

		// Title pages → "**Echelon:** Nth" line above the Prerequisite (the flat
		// Browse leaf loses the book's echelon group header). NOT counted as
		// carded — the body stays plain markdown. Site-only; data repos untouched.
		if page, ok := buildTitleEchelonPage(data); ok {
			data = page
		}

		// Fixture + champion base pages → embed their sibling advancement-features
		// (build-time on-page embedding; the embed_cards post-pass does the transclude).
		data = embedSiblingAdvancement(data)

		// Stash the pre-card markdown for the client-side export control
		// (sc-export.js reads the sc-src template) and for the rule/project
		// index cards (sourceMarkdown).
		if wasCarded {
			data = appendSourceTemplate(data, origBody)
		}

		// Per-type search ranking boost — skipped for search_exclude sections
		// (applySearchExclusion later prepends its own `search:` key and YAML
		// forbids duplicate keys). search_uncovered_only sections (Read) get the
		// normal per-type boost; their `chapter` type is unmapped, so default 1.
		if !searchExcluded(cfg.SearchExclude, section.Name) {
			data = applySearchBoost(data)
		}

		// Inject h1 header from frontmatter "name" field if the body lacks one
		data = injectH1(data)

		// Chapter pages: centered book-style opening (eyebrow + tagged title).
		// Runs after injectH1 — it annotates the h1 line injectH1 guarantees.
		data = buildChapterHead(data, cfg)

		if err := os.WriteFile(destPath, data, 0644); err != nil {
			errs = append(errs, fmt.Sprintf("write %s: %v", destPath, err))
			continue
		}
		count++
	}

	return count, errs
}

// chapterRef is a chapter file with its display name and source order.
type chapterRef struct {
	file  string // basename, e.g. "rewards.md"
	name  string // frontmatter name, e.g. "Rewards"
	order int
	blurb string // first prose paragraph of the chapter body (for the card)
}

// writeBookNavAndIndexes emits, for a GroupByBook section: one ordered .nav.yml
// + index.md per book folder, and a top-level section .nav.yml + index.md that
// lists the books in Book.Order.
func writeBookNavAndIndexes(cfg *Config, section SectionConfig) (int, []string) {
	sectionDir := filepath.Join(cfg.DocsDir, section.Name)
	var errs []string
	navCount := 0

	// Books that actually produced a folder, in Book.Order.
	books := append([]BookConfig(nil), cfg.Books...)
	sort.SliceStable(books, func(i, j int) bool { return books[i].Order < books[j].Order })

	// A search-excluded section gets its `search:` key from applySearchExclusion
	// and must not carry a second one.
	head := bookLandingFrontmatter
	if searchExcluded(cfg.SearchExclude, section.Name) {
		head = ""
	}

	// Every configured book is shown (in Book.Order). A book with no generated
	// chapters still gets a folder + placeholder index so it appears in the tab.
	present := books
	for _, b := range books {
		bookDir := filepath.Join(sectionDir, b.Folder)
		if err := os.MkdirAll(bookDir, 0755); err != nil {
			errs = append(errs, fmt.Sprintf("book dir %s: %v", b.Folder, err))
			continue
		}

		// Collect chapter files (skip index.md) with name + order.
		var chapters []chapterRef
		dirEntries, _ := os.ReadDir(bookDir)
		for _, e := range dirEntries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == "index.md" {
				continue
			}
			fm, body := splitFrontmatter(readFile(filepath.Join(bookDir, e.Name())))
			name := displayName(fm)
			if name == "" {
				name = fileToTitle(e.Name())
			}
			chapters = append(chapters, chapterRef{
				file:  e.Name(),
				name:  name,
				order: parseFrontmatterInt(fm, "order", 1<<30),
				blurb: bodyBlurb(body, 200),
			})
		}
		sort.SliceStable(chapters, func(i, j int) bool {
			if chapters[i].order != chapters[j].order {
				return chapters[i].order < chapters[j].order
			}
			return naturalLess(chapters[i].file, chapters[j].file)
		})

		// Per-book .nav.yml: explicit ordered list (index first).
		var nb strings.Builder
		nb.WriteString("title: " + yamlScalar(b.Label) + "\n")
		nb.WriteString("nav:\n")
		nb.WriteString("  - index.md\n")
		for _, c := range chapters {
			nb.WriteString("  - " + c.file + "\n")
		}
		if err := os.WriteFile(filepath.Join(bookDir, ".nav.yml"), []byte(nb.String()), 0644); err != nil {
			errs = append(errs, fmt.Sprintf("book nav %s: %v", b.Folder, err))
		} else {
			navCount++
		}

		// Per-book index.md: ordered chapter cards, or a placeholder when the
		// book has no chapters yet.
		var ib strings.Builder
		ib.WriteString(head + "# " + b.Label + "\n\n---\n\n")
		if len(chapters) == 0 {
			ib.WriteString("*Chapters for this book haven't been added to the compendium yet.*\n")
		} else {
			var grid strings.Builder
			for _, c := range chapters {
				grid.WriteString(chapterCard(c.file, c.name, c.blurb))
			}
			ib.WriteString(bookLandingGrid(grid.String()))
		}
		if err := os.WriteFile(filepath.Join(bookDir, "index.md"), []byte(ib.String()), 0644); err != nil {
			errs = append(errs, fmt.Sprintf("book index %s: %v", b.Folder, err))
		}
	}

	// Section-level .nav.yml: title + ordered book folders (index first).
	title := section.Title
	if title == "" {
		title = section.Name
	}
	var sb strings.Builder
	sb.WriteString("title: " + yamlScalar(title) + "\n")
	sb.WriteString("nav:\n")
	sb.WriteString("  - index.md\n")
	for _, b := range present {
		sb.WriteString("  - " + b.Folder + "\n")
	}
	if err := os.WriteFile(filepath.Join(sectionDir, ".nav.yml"), []byte(sb.String()), 0644); err != nil {
		errs = append(errs, fmt.Sprintf("section nav %s: %v", section.Name, err))
	} else {
		navCount++
	}

	// Section landing index.md: a card per book. (Search exclusion frontmatter
	// is injected later by applySearchExclusion for search-excluded sections.)
	var lb strings.Builder
	lb.WriteString("# " + title + "\n\n---\n\n<div class=\"sc-cards\">\n")
	for _, b := range present {
		lb.WriteString(bookCard(b))
	}
	lb.WriteString("</div>\n")
	if err := os.WriteFile(filepath.Join(sectionDir, "index.md"), []byte(lb.String()), 0644); err != nil {
		errs = append(errs, fmt.Sprintf("section index %s: %v", section.Name, err))
	}

	return navCount, errs
}

// bookLandingFrontmatter ranks a book landing above a chapter that shares its
// name. With the grid out of search only the landing's title is indexed, and the
// Summoner book's "The summoner" chapter then came first for "the summoner".
const bookLandingFrontmatter = "---\nsearch:\n  boost: 2\n---\n\n"

// bookLandingGrid wraps a book landing's chapter cards in their grid and keeps
// the grid out of the search index (SC-346): a chapter card repeats the
// chapter's opening text, so it must not be a second hit for it. The page and
// its title stay indexed, so a search for the book's name still finds it. The
// section landing's grid stays indexed: its cards carry the book descriptions,
// which are on no other page.
func bookLandingGrid(cards string) string {
	return markSearchExcluded("<div class=\"sc-cards\">\n"+cards+"</div>") + "\n"
}

// readFile reads a file, returning "" on error (best-effort frontmatter reads).
func readFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

// yamlScalar quotes a YAML scalar if it contains characters that need quoting.
func yamlScalar(s string) string {
	if strings.ContainsAny(s, ":#\"'{}[],&*?|<>=!%@`") {
		return "\"" + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + "\""
	}
	return s
}

// applyGroups remaps a file's relative path based on group rules.
// For example, "feature/ability/arcane-archer/exploding-arrow.md" becomes
// "feature/ability/Kits/arcane-archer/exploding-arrow.md" if arcane-archer
// matches a file in the kit/ source directory.
//
// When the matched group has Flatten=true, parent/child paths collapse to
// "parent-child.md" directly under Label/, and the parent component name
// is returned so callers can rewrite the file's frontmatter name accordingly.
// parentName is empty when no flattening occurred.
//
// exists reports whether a source-relative page ("kit/arcane-archer.md") exists.
func applyGroups(relPath string, groups []GroupConfig, exists func(string) bool) (newPath string, parentName string) {
	if len(groups) == 0 {
		return relPath, ""
	}

	normalized := filepath.ToSlash(relPath)

	for _, g := range groups {
		prefix := g.From + "/"
		if !strings.HasPrefix(normalized, prefix) {
			continue
		}

		// Extract the first path component after the prefix (e.g., "arcane-archer")
		rest := normalized[len(prefix):]
		component := rest
		if idx := strings.Index(rest, "/"); idx >= 0 {
			component = rest[:idx]
		}

		// Cross-reference: does {match_type}/{component}.md exist in source?
		if !exists(g.MatchType + "/" + component + ".md") {
			continue
		}

		if g.Flatten {
			// Collapse parent/child.md → parent-child.md under Label/.
			// If the file IS the parent (no child segment), keep it as parent.md.
			if component == rest || rest == component+".md" {
				return g.From + "/" + g.Label + "/" + component + ".md", ""
			}
			child := strings.TrimSuffix(filepath.Base(rest), ".md")
			return g.From + "/" + g.Label + "/" + component + "-" + child + ".md", component
		}

		// Remap: insert group label between prefix and rest
		return g.From + "/" + g.Label + "/" + rest, ""
	}

	return relPath, ""
}

// sourceHasPage answers applyGroups' cross-reference check from disk: whether
// any of the source dirs holds the page.
func sourceHasPage(sourceDirs ...string) func(string) bool {
	return func(relPath string) bool {
		for _, dir := range sourceDirs {
			if _, err := os.Stat(filepath.Join(dir, relPath)); err == nil {
				return true
			}
		}
		return false
	}
}

// combineFrontmatterName rewrites the "name" field in frontmatter so that
// the value becomes "ParentTitle (OriginalName)". Used by the flatten group
// mode where parent/child pages collapse into one page. The parent slug
// (e.g. "arcane-archer") is title-cased to "Arcane Archer".
func combineFrontmatterName(data []byte, parentSlug string) []byte {
	content := string(data)
	if !strings.HasPrefix(content, "---\n") {
		return data
	}

	fm, body := splitFrontmatter(content)
	original := displayName(fm)
	if original == "" {
		return data
	}

	parentTitle := titleCase(strings.ReplaceAll(parentSlug, "-", " "))
	combined := parentTitle + " (" + original + ")"

	newFM := replaceFrontmatterField(fm, "name", combined)

	var sb strings.Builder
	sb.WriteString("---\n")
	sb.WriteString(newFM)
	sb.WriteString("\n---")
	sb.WriteString(body)
	return []byte(sb.String())
}

// replaceFrontmatterField replaces the value of a simple top-level scalar
// field in YAML frontmatter. Indented (nested) keys are not matched.
func replaceFrontmatterField(fm, key, value string) string {
	lines := strings.Split(fm, "\n")
	prefix := key + ":"
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed != line {
			continue // skip indented (nested) keys
		}
		if strings.HasPrefix(trimmed, prefix) {
			lines[i] = key + ": " + value
			return strings.Join(lines, "\n")
		}
	}
	return fm
}

// groupLandingIndexDest maps a unified group-landing source path to the group's
// index page:
//
//	<root>/group/<member>.md   ->   <root>/<member>/index.md
//
// So a skill.group/crafting page (file skill/group/crafting.md) renders AS the
// /Browse/skill/crafting/ index — carrying its scc to the permalink stub — and no
// phantom <root>/group/ subtree is ever created. ok=false for anything else.
func groupLandingIndexDest(relPath string) (string, bool) {
	parts := strings.Split(filepath.ToSlash(relPath), "/")
	if len(parts) == 3 && parts[1] == "group" && strings.HasSuffix(parts[2], ".md") {
		member := strings.TrimSuffix(parts[2], ".md")
		return parts[0] + "/" + member + "/index.md", true
	}
	return "", false
}

// hoistStatblockPath drops a non-leaf "statblock" (or fixture "featureblock")
// segment under the monster/ or retainer/ trees, so a Browse page sits directly
// under its group (monster/<group>/<item>, monster/<group>/<echelon>/<item>,
// monster/retainer/<item>, retainer/summoner/<item>, monster/fixture/<element>/<item>)
// instead of behind a redundant statblock/ or featureblock/ folder. The SCC CODE keeps its
// `.statblock`/`.featureblock` segment — this is a deliberate code≠path
// divergence affecting only the site URL/sidebar. Only the four summoner
// fixtures carry a `.featureblock` path segment (malice/terrain blocks classify
// as monster.<category>/<id> with no such segment), so dropping it is
// fixture-scoped. Non-bestiary paths are returned unchanged.
func hoistStatblockPath(relPath string) string {
	rel := filepath.ToSlash(relPath)
	parts := strings.Split(rel, "/")
	if len(parts) < 2 || !bestiaryGroupParents[parts[0]] {
		return relPath
	}
	// The featureblock/ hoist is scoped to the fixture sub-tree: only the four
	// summoner fixtures classify as monster.fixture.<element>.featureblock/<id>.
	// Restricting it here keeps a future `featureblock` segment in any other
	// bestiary tree from being silently dropped.
	fixture := strings.HasPrefix(rel, "monster/fixture/")
	out := make([]string, 0, len(parts))
	for i, p := range parts {
		// keep a leaf literally named statblock.md / featureblock.md
		if i < len(parts)-1 && (p == "statblock" || (fixture && p == "featureblock")) {
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, "/")
}

// flattenAdvancementFeaturesPath collapses a non-leaf "advancement-features"
// folder in the bestiary tree, folding its name into the leaf filename
// (<id>.md → <id>-advancement-features.md) so the page sits beside its base
// entity instead of in an advancement-features/ sub-folder. Used by beastheart
// companions, summoner fixtures, and Monsters-book retainers (Plan 6). Like
// hoistStatblockPath this is a deliberate
// code≠path divergence: the SCC CODE keeps its `.advancement-features` segment;
// only the Browse URL/sidebar changes. The slug deliberately echoes the SCC
// segment so the URL keeps a breadcrumb back to the code. Non-matching paths
// (no advancement-features segment, or outside a bestiary type root) are
// returned unchanged.
func flattenAdvancementFeaturesPath(relPath string) string {
	rel := filepath.ToSlash(relPath)
	parts := strings.Split(rel, "/")
	if len(parts) < 3 || !bestiaryGroupParents[parts[0]] {
		return relPath
	}
	for i, p := range parts {
		if i < len(parts)-1 && p == "advancement-features" {
			leaf := parts[len(parts)-1] // always <id>.md (the segment's only child)
			id := strings.TrimSuffix(leaf, ".md")
			out := append(parts[:i:i], id+"-advancement-features.md")
			return strings.Join(out, "/")
		}
	}
	return relPath
}

// embedSiblingAdvancement appends a {data-scc} embed marker for a base entity's
// sibling advancement-features card so the embed_cards post-pass transcludes it
// inline on the base page (companion-style on-page embedding, requested 2026-06-19).
// Covers the two summoner families whose advancement block is a parse-SIBLING of
// the base, so RenderSubtree never carries its marker (unlike beastheart
// companions, where it nests):
//
//	monster.fixture.<circle>.featureblock/<id>            (Plan 5c)
//	monster.champion.summoner.<circle>.statblock/<id>     (SC-138)
//
// Without this the champion's Level-10 advancement would vanish from the
// champion's own page when it was hoisted out of the stat block. The advancement
// code is the base code with its `.featureblock/`/`.statblock/` segment swapped
// for `.advancement-features/`. Other pages are returned unchanged.
func embedSiblingAdvancement(data []byte) []byte {
	fm, _ := splitFrontmatter(string(data))
	if fm == "" {
		return data
	}
	scc := strings.TrimSpace(parseFrontmatterField(fm, "scc"))
	var advCode string
	switch {
	case strings.Contains(scc, "monster.fixture.") && strings.Contains(scc, ".featureblock/"):
		advCode = strings.Replace(scc, ".featureblock/", ".advancement-features/", 1)
	case strings.Contains(scc, "monster.champion.summoner.") && strings.Contains(scc, ".statblock/"):
		advCode = strings.Replace(scc, ".statblock/", ".advancement-features/", 1)
	default:
		return data
	}
	name := strings.TrimSpace(displayName(fm))
	marker := fmt.Sprintf("\n\n## %s Advancement Features {data-scc=\"%s\"}\n", name, advCode)
	return append(data, []byte(marker)...)
}

// mergeGroupLanding folds a relocated group-landing page (placed at dir/index.md
// by buildSection, carrying scc frontmatter + lore) into the generated index
// `generated` (card grid for skills, browse list for monsters). It preserves the
// landing's frontmatter — so the scc permalink stub targets THIS dir — and its
// lore, drops the generated listing's duplicate leading "# Title\n\n---\n\n", and
// strips any trailing table in the lore that the listing below supersedes. Lore
// under an echelon heading moves down into the listing's matching echelon
// section. If dir/index.md is absent or has no scc, `generated` is returned
// unchanged.
func mergeGroupLanding(dir, generated string) string {
	data, err := os.ReadFile(filepath.Join(dir, "index.md"))
	if err != nil {
		return generated
	}
	fm, body := splitFrontmatter(string(data))
	if parseFrontmatterField(fm, "scc") == "" {
		return generated
	}
	lore, echelons := splitEchelonLore(loreIntro(body))
	listing := placeEchelonLore(stripLeadingHeading(generated), echelons)

	var sb strings.Builder
	sb.WriteString("---\n")
	sb.WriteString(fm)
	sb.WriteString("\n---\n")
	sb.WriteString(strings.TrimLeft(lore, "\n"))
	sb.WriteString("\n\n---\n\n")
	sb.WriteString(listing)
	return sb.String()
}

// stripLeadingHeading drops the "# Title\n\n---\n\n" head that generated index
// content begins with, so a merged landing keeps only ITS own H1.
func stripLeadingHeading(s string) string {
	const sep = "\n---\n\n"
	if strings.HasPrefix(s, "# ") {
		if i := strings.Index(s, sep); i >= 0 {
			return s[i+len(sep):]
		}
	}
	return s
}

// loreIntro returns just the landing's intro — its H1 + lead prose up to the
// first H2 (## ) — dropping any book-faithful subtree the page body carries. A
// skill-group page's RenderSubtree body inlines a "## <Group> Skills Table" plus
// every child skill (## Alchemy …); the card grid below already enumerates them,
// so that inline dump would be redundant. Monster lore has no H2, so it is kept
// whole.
func loreIntro(body string) string {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "## ") {
			return strings.TrimRight(strings.Join(lines[:i], "\n"), "\n")
		}
	}
	return strings.TrimRight(body, "\n")
}

// injectH1 adds a "# Name" header after frontmatter if the body doesn't already
// have one. Reads the name from the frontmatter "name" field.
func injectH1(data []byte) []byte {
	content := string(data)
	if !strings.HasPrefix(content, "---\n") {
		return data
	}

	fm, body := splitFrontmatter(content)
	name := displayName(fm)
	if name == "" {
		return data
	}

	// If body already starts with an h1, inject hr after it if missing
	trimmed := strings.TrimLeft(body, "\n")
	if strings.HasPrefix(trimmed, "# ") {
		return injectHRAfterH1(data)
	}

	// Rebuild: frontmatter + h1 + hr + body
	var sb strings.Builder
	sb.WriteString("---\n")
	sb.WriteString(fm)
	sb.WriteString("\n---\n\n# ")
	sb.WriteString(name)
	sb.WriteString("\n\n---\n\n")
	sb.WriteString(strings.TrimLeft(body, "\n"))
	return []byte(sb.String())
}

// injectHRAfterH1 finds the first "# ..." line in the content and inserts
// a markdown hr (---) on the line after it, unless one is already there.
func injectHRAfterH1(data []byte) []byte {
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "# ") {
			continue
		}
		// Check if an hr already follows (skip blank lines)
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "" {
				continue
			}
			if strings.TrimSpace(lines[j]) == "---" {
				return data
			}
			break
		}
		result := make([]string, 0, len(lines)+2)
		result = append(result, lines[:i+1]...)
		result = append(result, "", "---")
		result = append(result, lines[i+1:]...)
		return []byte(strings.Join(result, "\n"))
	}
	return data
}

// matchesSection checks if a file's relative path matches the section's include/exclude rules.
func matchesSection(relPath string, section SectionConfig) bool {
	// Normalize path separators
	normalized := filepath.ToSlash(relPath)

	// Check excludes first
	for _, excl := range section.Exclude {
		if strings.HasPrefix(normalized, excl) {
			return false
		}
	}

	// If no includes, match everything
	if len(section.Include) == 0 {
		return true
	}

	// Check includes
	for _, incl := range section.Include {
		if strings.HasPrefix(normalized, incl) {
			return true
		}
	}

	return false
}

// writeNavYaml creates a .nav.yml file for the section.
func writeNavYaml(docsDir string, section SectionConfig) error {
	sectionDir := filepath.Join(docsDir, section.Name)
	if _, err := os.Stat(sectionDir); os.IsNotExist(err) {
		return nil // section dir doesn't exist, skip
	}

	nav := map[string]any{}
	if section.Title != "" {
		nav["title"] = section.Title
	}
	if section.Sort != "" {
		nav["sort"] = map[string]string{
			"type": section.Sort,
			"by":   "title",
		}
	}

	// If the only content is title or sort, use simpler YAML format
	data, err := yaml.Marshal(nav)
	if err != nil {
		return fmt.Errorf("marshal nav: %w", err)
	}

	return os.WriteFile(filepath.Join(sectionDir, ".nav.yml"), data, 0644)
}

// applySearchExclusion adds search: exclude: true frontmatter to all .md files in a section.
func applySearchExclusion(docsDir, sectionName string) (int, []string) {
	sectionDir := filepath.Join(docsDir, sectionName)
	if _, err := os.Stat(sectionDir); os.IsNotExist(err) {
		return 0, nil
	}

	count := 0
	var errs []string

	filepath.Walk(sectionDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("read %s: %v", path, err))
			return nil
		}

		content := string(data)
		if strings.HasPrefix(content, "---\n") {
			// Has frontmatter — inject search exclude after opening ---
			rest := content[4:]
			content = "---\nsearch:\n  exclude: true\n" + rest
		} else {
			// No frontmatter — prepend it
			content = "---\nsearch:\n  exclude: true\n---\n\n" + content
		}

		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			errs = append(errs, fmt.Sprintf("write %s: %v", path, err))
			return nil
		}
		count++
		return nil
	})

	return count, errs
}

// sccFrontmatterRe extracts the scc code from a page's frontmatter block.
var sccFrontmatterRe = regexp.MustCompile(`(?m)^scc: (\S+)$`)

// applyPrintingStamps injects printing provenance frontmatter (printing,
// printing_book) into every built page whose scc book prefix has a recorded
// source-document printing in the classification registry. Non-identity:
// purely presentational metadata, no SCC/URL impact. No-op when the config
// has no registry path or the registry records no printings.
func applyPrintingStamps(cfg *Config) (int, []string) {
	if cfg.Registry == "" {
		return 0, nil
	}
	reg, err := scc.LoadRegistry(cfg.ResolvePath(cfg.Registry))
	if err != nil {
		return 0, []string{fmt.Sprintf("printing stamps: load registry: %v", err)}
	}
	printings := reg.BookPrintings()
	if len(printings) == 0 {
		return 0, nil
	}

	labels := make(map[string]string, len(cfg.Books))
	for _, b := range cfg.Books {
		labels[b.Key] = b.Label
	}

	count := 0
	var errs []string
	filepath.Walk(cfg.DocsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("printing stamp read %s: %v", path, err))
			return nil
		}
		body := string(data)
		if !strings.HasPrefix(body, "---\n") {
			return nil
		}
		end := strings.Index(body[4:], "\n---")
		if end < 0 {
			return nil
		}
		m := sccFrontmatterRe.FindStringSubmatch(body[4 : 4+end])
		if m == nil {
			return nil
		}
		book, _, found := strings.Cut(m[1], "/")
		if !found {
			return nil
		}
		printing, ok := printings[book]
		if !ok {
			return nil
		}
		inject := fmt.Sprintf("printing: %q\n", printing)
		if label := labels[book]; label != "" {
			inject += fmt.Sprintf("printing_book: %q\n", label)
		}
		if err := os.WriteFile(path, []byte("---\n"+inject+body[4:]), 0644); err != nil {
			errs = append(errs, fmt.Sprintf("printing stamp write %s: %v", path, err))
			return nil
		}
		count++
		return nil
	})
	return count, errs
}

// validateDocsDir guards cleanDocsDir against a misconfigured `docs_dir`
// (SC-308 footgun): an empty docs_dir resolves (via Config.ResolvePath) to
// the config file's own directory, and cleanDocsDir then deletes every entry
// in it except its protected MkDocs names — including, if the resolved dir
// happens to be a git checkout, the repo's own `.git`. This has already
// happened once (`steel-etl site --config pipeline.yaml`, a config with no
// docs_dir, run from inside the steel-etl checkout: it wiped the checkout).
// Refuse to build rather than repeat that.
func validateDocsDir(cfg *Config) error {
	docsDir := cfg.DocsDir
	if strings.TrimSpace(docsDir) == "" {
		return fmt.Errorf("site: docs_dir is empty (check the site config's docs_dir setting)")
	}
	abs, err := filepath.Abs(docsDir)
	if err != nil {
		return fmt.Errorf("site: resolve docs_dir %q: %w", docsDir, err)
	}
	if cwd, err := os.Getwd(); err == nil {
		if cwdAbs, err := filepath.Abs(cwd); err == nil && abs == cwdAbs {
			return fmt.Errorf("site: docs_dir %q resolves to the current working directory; refusing to build (check the site config's docs_dir setting)", abs)
		}
	}
	if cfg.ConfigDir != "" {
		if cfgDirAbs, err := filepath.Abs(cfg.ConfigDir); err == nil && abs == cfgDirAbs {
			return fmt.Errorf("site: docs_dir %q resolves to the site config file's own directory; refusing to build (docs_dir is likely unset — check the site config's docs_dir setting)", abs)
		}
	}
	if _, err := os.Stat(filepath.Join(abs, ".git")); err == nil {
		return fmt.Errorf("site: docs_dir %q contains a .git entry; refusing to build into what looks like a repository checkout (check the site config's docs_dir setting)", abs)
	}
	return nil
}

// handWrittenDocs are the top-level names in docs_dir that the builder keeps when
// it cleans the directory. Other hand-written pages are not listed here: the
// builder copies them in from static_content.
var handWrittenDocs = map[string]bool{
	"javascripts":    true,
	"stylesheets":    true,
	"Media":          true,
	"index.md":       true,
	"preferences.md": true,
	".nav.yml":       true,
}

// IsHandWritten reports whether the docs_dir-relative, slash-separated path rel
// is, or lies under, one of the names Build keeps when it cleans docs_dir. It is
// false for the hand-written pages that come from static_content.
func IsHandWritten(rel string) bool {
	top, _, _ := strings.Cut(rel, "/")
	return handWrittenDocs[top]
}

// cleanDocsDir removes generated content from the docs directory,
// preserving protected paths (stylesheets, javascripts, Media, index.md, etc.)
func cleanDocsDir(docsDir string) error {
	entries, err := os.ReadDir(docsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(docsDir, 0755)
		}
		return err
	}

	for _, entry := range entries {
		if handWrittenDocs[entry.Name()] {
			continue
		}
		path := filepath.Join(docsDir, entry.Name())
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("remove %s: %w", path, err)
		}
	}

	return nil
}

// copyStaticContent copies static content overrides into the docs directory.
func copyStaticContent(srcDir, docsDir string) (int, error) {
	count := 0
	err := filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}

		rel, _ := filepath.Rel(srcDir, path)
		dest := filepath.Join(docsDir, rel)

		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		if err := os.WriteFile(dest, data, 0644); err != nil {
			return err
		}
		count++
		return nil
	})
	return count, err
}

// mdRelLinkRe matches markdown links with relative paths (not http(s), not anchors, not absolute).
var mdRelLinkRe = regexp.MustCompile(`(\[[^\]]*\])\(([^):#][^):]*\.md)\)`)

// rewriteSectionLinks adjusts relative markdown links so they resolve correctly
// after files are placed under section directories (e.g., Browse/, Read/).
// Links in the source files were computed relative to the flat ETL output;
// cross-section links need new relative paths that traverse section boundaries.
func rewriteSectionLinks(content, srcRelPath, destRelPath, sectionName, srcBookFolder string, allSections []SectionConfig, sourceDirs []string, books ...BookConfig) string {
	srcDir := filepath.ToSlash(filepath.Dir(srcRelPath))
	destDir := filepath.ToSlash(filepath.Dir(filepath.Join(sectionName, destRelPath)))

	return mdRelLinkRe.ReplaceAllStringFunc(content, func(match string) string {
		sub := mdRelLinkRe.FindStringSubmatch(match)
		if len(sub) < 3 {
			return match
		}
		linkText := sub[1]
		linkPath := sub[2]

		rootRel := filepath.ToSlash(filepath.Clean(filepath.Join(srcDir, linkPath)))

		var target *SectionConfig
		for i := range allSections {
			if matchesSection(rootRel, allSections[i]) {
				target = &allSections[i]
				break
			}
		}

		if target == nil || target.Name == "" {
			return match
		}

		// Mirror buildSection's placement so inbound links resolve to the
		// relocated file.
		bookFolder := srcBookFolder
		if target.GroupByBook {
			bookFolder = linkedBookFolder(rootRel, srcBookFolder, sourceDirs, books)
		}
		relTarget, _, _ := pageDest(rootRel, *target, bookFolder, sourceHasPage(sourceDirs...))
		targetFull := filepath.ToSlash(filepath.Join(target.Name, relTarget))
		newRel, err := filepath.Rel(destDir, targetFull)
		if err != nil {
			return match
		}

		return linkText + "(" + filepath.ToSlash(newRel) + ")"
	})
}

// linkedBookFolder is the book folder a link to a GroupByBook page (a chapter)
// resolves into: the linking page's own book when that book has the page,
// otherwise the first source tree (source_dirs order) that does, such as a
// Monsters page naming the Heroes combat chapter. md-linked paths carry no book,
// so a name the linking book also uses always means its own page.
func linkedBookFolder(rootRel, srcBookFolder string, sourceDirs []string, books []BookConfig) string {
	first := ""
	for _, dir := range sourceDirs {
		data, err := os.ReadFile(filepath.Join(dir, rootRel))
		if err != nil {
			continue
		}
		fm, _ := splitFrontmatter(string(data))
		key := bookKeyFromSCC(parseFrontmatterField(fm, "scc"))
		for _, book := range books {
			if book.Key != key {
				continue
			}
			if book.Folder == srcBookFolder {
				return srcBookFolder
			}
			if first == "" {
				first = book.Folder
			}
		}
	}
	if first == "" {
		return srcBookFolder
	}
	return first
}

// splitFrontmatter separates YAML frontmatter from body content.
func splitFrontmatter(content string) (frontmatter, body string) {
	if !strings.HasPrefix(content, "---\n") {
		return "", content
	}
	end := strings.Index(content[4:], "\n---")
	if end < 0 {
		return "", content
	}
	return content[4 : 4+end], content[4+end+4:]
}

// parseFrontmatterField returns the value of a top-level scalar frontmatter
// field (see scalarValue), or "" when the key is absent. For the page's `name`
// as the site shows it, use displayName.
func parseFrontmatterField(fm, key string) string {
	return scalarValue(rawFrontmatterField(fm, key))
}

// scalarValue turns a raw frontmatter scalar (the text after "key:" or "- ")
// into its value. A quoted value is decoded as YAML; anything else is returned
// as written, so `10`, `null` and `[a, b]` stay text. So is text that only
// starts like a quoted value (`"Fire" and "Ice"`) or does not decode.
func scalarValue(raw string) string {
	v := strings.TrimSpace(raw)
	if len(v) < 2 || (v[0] != '"' && v[0] != '\'') {
		return v
	}
	// Decoded as a mapping value: on its own, YAML reads the first quoted
	// string and silently ignores what follows it.
	var m map[string]string
	if err := yaml.Unmarshal([]byte("k: "+v), &m); err != nil {
		return v
	}
	return m["k"]
}

// displayName returns the page's `name` as the site shows it. The book prints a
// few ability names wholly in quote marks ("Strike Now!"); the data keeps them
// and the site shows the name without.
func displayName(fm string) string {
	name := parseFrontmatterField(fm, "name")
	if inner, ok := strings.CutPrefix(name, `"`); ok {
		if inner, ok = strings.CutSuffix(inner, `"`); ok && !strings.Contains(inner, `"`) {
			return inner
		}
	}
	return name
}

// rawFrontmatterField returns the undecoded text of a top-level field. Only
// document-level (column-0, unindented) keys match: nested keys inside list
// items or mappings (e.g. a feature's `name:` under `features:`) are skipped, so
// an alphabetically-earlier `features[].name` never shadows the top-level `name`
// (which would mistitle featureblock/terrain pages — see TestInjectH1).
func rawFrontmatterField(fm, key string) string {
	prefix := key + ":"
	for _, line := range strings.Split(fm, "\n") {
		// Skip indented lines: top-level YAML keys start at column 0.
		if line != strings.TrimLeft(line, " \t") {
			continue
		}
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(line[len(prefix):])
		}
	}
	return ""
}

// bookKeyFromSCC returns the book prefix of an SCC code (substring before the
// first '/'); returns the input unchanged when there is no '/'.
func bookKeyFromSCC(scc string) string {
	if i := strings.Index(scc, "/"); i >= 0 {
		return scc[:i]
	}
	return scc
}

// parseFrontmatterInt extracts an integer scalar from frontmatter, or def if
// absent/unparseable.
func parseFrontmatterInt(fm, key string, def int) int {
	v := parseFrontmatterField(fm, key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

// naturalLess compares two strings with numeric-aware ordering,
// so "level-2" sorts before "level-10".
func naturalLess(a, b string) bool {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := a[ia], b[ib]
		aDigit := ca >= '0' && ca <= '9'
		bDigit := cb >= '0' && cb <= '9'

		if aDigit && bDigit {
			// Compare numeric spans as integers
			na, nb := 0, 0
			for ia < len(a) && a[ia] >= '0' && a[ia] <= '9' {
				na = na*10 + int(a[ia]-'0')
				ia++
			}
			for ib < len(b) && b[ib] >= '0' && b[ib] <= '9' {
				nb = nb*10 + int(b[ib]-'0')
				ib++
			}
			if na != nb {
				return na < nb
			}
		} else {
			// Compare single characters (case-insensitive)
			la, lb := ca, cb
			if la >= 'A' && la <= 'Z' {
				la += 'a' - 'A'
			}
			if lb >= 'A' && lb <= 'Z' {
				lb += 'a' - 'A'
			}
			if la != lb {
				return la < lb
			}
			ia++
			ib++
		}
	}
	return len(a) < len(b)
}

// typeTitles maps lowercase type directory names to display titles.
var typeTitles = map[string]string{
	"ancestry":     "Ancestries",
	"career":       "Careers",
	"chapter":      "Chapters",
	"class":        "Classes",
	"complication": "Complications",
	"condition":    "Conditions",
	"culture":      "Cultures",
	"feature":      "Features",
	"kit":          "Kits",
	"perk":         "Perks",
	"skill":        "Skills",
	"title":        "Titles",
	"treasure":     "Treasures",
	"ability":      "Abilities",
	"trait":        "Traits",
	"rule":         "Rules",
	"monster":      "Monsters",
	"negotiation":  "Negotiations",
	"religion":     "Gods & Religion",
	"god":          "Gods",
	"saint":        "Saints",
	"project":      "Downtime Projects",
}

// generateIndexPages creates index.md files for type directories within sections.
func generateIndexPages(docsDir string, sections []SectionConfig) (int, []string) {
	count := 0
	var errs []string

	for _, section := range sections {
		sectionDir := filepath.Join(docsDir, section.Name)
		if _, err := os.Stat(sectionDir); os.IsNotExist(err) {
			continue
		}
		n, e := generateIndexesRecursive(sectionDir, sectionDir)
		count += n
		errs = append(errs, e...)
	}

	return count, errs
}

// generateIndexesRecursive creates index.md files for directories that contain
// .md files or subdirectories with content.
func generateIndexesRecursive(dir, sectionRoot string) (int, []string) {
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return 0, []string{fmt.Sprintf("read dir %s: %v", dir, err)}
	}

	var files []string
	var subdirs []string

	for _, e := range dirEntries {
		name := e.Name()
		if e.IsDir() {
			subdirs = append(subdirs, name)
		} else if strings.HasSuffix(name, ".md") && name != "index.md" && name != "_Index.md" {
			files = append(files, name)
		}
	}

	count := 0
	var errs []string

	// Recurse into subdirectories
	for _, d := range subdirs {
		n, e := generateIndexesRecursive(filepath.Join(dir, d), sectionRoot)
		count += n
		errs = append(errs, e...)
	}

	// Don't generate index for the section root — that's provided by static content
	if dir == sectionRoot {
		return count, errs
	}

	// Skip if nothing to list
	if len(files) == 0 && len(subdirs) == 0 {
		return count, errs
	}

	content := buildIndexContent(dir, filepath.Base(dir), files, subdirs)
	content = mergeGroupLanding(dir, content)
	indexPath := filepath.Join(dir, "index.md")
	if err := os.WriteFile(indexPath, []byte(content), 0644); err != nil {
		errs = append(errs, fmt.Sprintf("write index %s: %v", indexPath, err))
	} else {
		count++
	}

	// Emit a .nav.yml so awesome-nav labels this directory with the same
	// display title as the index H1 (dirToTitle) instead of title-casing the
	// raw SCC type slug — e.g. "Ancestries"/"Careers"/"Classes" in the nav,
	// not the singular "Ancestry"/"Career"/"Class". Only `title:` is set; sort
	// and other options inherit from the section-root .nav.yml.
	navPath := filepath.Join(dir, ".nav.yml")
	navContent := "title: " + yamlScalar(dirToTitle(filepath.Base(dir))) + "\n"
	// Flattened companion/fixture pair dirs: pin an explicit base-first order so
	// the sidebar reads "<Species>" then "<Species> Advancement Features" instead
	// of filename-sorting the advancement page (…-advancement-features.md) ahead
	// of its base. Mirrors the index page's pairing (buildAdvancementPairContent).
	if order, ok := advancementPairNavOrder(files, subdirs); ok {
		var nb strings.Builder
		nb.WriteString(navContent)
		nb.WriteString("nav:\n")
		for _, f := range order {
			nb.WriteString("  - " + f + "\n")
		}
		navContent = nb.String()
	}
	if err := os.WriteFile(navPath, []byte(navContent), 0644); err != nil {
		errs = append(errs, fmt.Sprintf("write nav %s: %v", navPath, err))
	}

	return count, errs
}

// buildIndexContent generates the markdown content for a directory index page.
// dir is the absolute directory; used to read frontmatter "name" fields from
// the listed files so the index labels match the pages' actual titles.
func buildIndexContent(dir, dirName string, files, subdirs []string) string {
	// Flattened companion/fixture group dirs: base + advancement-features pairs.
	if pairs, ok := buildAdvancementPairContent(dir, dirName, files, subdirs); ok {
		return pairs
	}
	// Rich stat-cards for supported index types (kit, …); falls back below.
	if cards, ok := buildCardsContent(dir, dirName, files, subdirs); ok {
		return cards
	}
	// Folder cards (index-of-indexes) + trait/ability preview cards
	// (parent-of-leaves) for the nested feature & treasure trees.
	if idx, ok := buildFeatureIndexContent(dir, dirName, files, subdirs); ok {
		return idx
	}
	// Monster group landings (monster/<group>/) — featureblock + statblock cards;
	// the lore is folded on top by mergeGroupLanding.
	if grp, ok := buildMonsterGroupContent(dir, dirName, files, subdirs); ok {
		return grp
	}
	title := dirToTitle(dirName)

	sort.Slice(files, func(i, j int) bool { return naturalLess(files[i], files[j]) })
	sort.Slice(subdirs, func(i, j int) bool { return naturalLess(subdirs[i], subdirs[j]) })

	var sb strings.Builder
	sb.WriteString("# ")
	sb.WriteString(title)
	sb.WriteString("\n\n---\n\n")

	var plainSubdirs []string
	for _, d := range subdirs {
		name := dirToTitle(d)
		childFiles, childSubdirs := listDirChildren(filepath.Join(dir, d))
		if len(childFiles) == 0 && len(childSubdirs) == 0 {
			plainSubdirs = append(plainSubdirs, d)
			continue
		}
		sb.WriteString("<details class=\"browse-expand\" markdown>\n")
		sb.WriteString("<summary><a href=\"")
		sb.WriteString(d)
		sb.WriteString("/\">")
		sb.WriteString(name)
		sb.WriteString("</a></summary>\n\n")
		sb.WriteString("<div class=\"browse-index\" markdown>\n\n")
		for _, sd := range childSubdirs {
			sdName := dirToTitle(sd)
			sb.WriteString("- [")
			sb.WriteString(sdName)
			sb.WriteString("](")
			sb.WriteString(d)
			sb.WriteString("/")
			sb.WriteString(sd)
			sb.WriteString("/)\n")
		}
		for _, cf := range childFiles {
			cfName := readFrontmatterName(filepath.Join(dir, d, cf))
			if cfName == "" {
				cfName = fileToTitle(cf)
			}
			sb.WriteString("- [")
			sb.WriteString(cfName)
			sb.WriteString("](")
			sb.WriteString(d)
			sb.WriteString("/")
			sb.WriteString(cf)
			sb.WriteString(")\n")
		}
		sb.WriteString("\n</div>\n\n")
		sb.WriteString("</details>\n\n")
	}

	if len(plainSubdirs) > 0 || len(files) > 0 {
		sb.WriteString("<div class=\"browse-index\" markdown>\n\n")
		for _, d := range plainSubdirs {
			name := dirToTitle(d)
			sb.WriteString("- [")
			sb.WriteString(name)
			sb.WriteString("](")
			sb.WriteString(d)
			sb.WriteString("/)\n")
		}
		for _, f := range files {
			name := readFrontmatterName(filepath.Join(dir, f))
			if name == "" {
				name = fileToTitle(f)
			}
			sb.WriteString("- [")
			sb.WriteString(name)
			sb.WriteString("](")
			sb.WriteString(f)
			sb.WriteString(")\n")
		}
		sb.WriteString("\n</div>\n")
	}

	return sb.String()
}

// readFrontmatterName returns the "name" field from a markdown file's
// frontmatter, or "" if the file lacks frontmatter or a name field.
func readFrontmatterName(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	fm, _ := splitFrontmatter(string(data))
	if fm == "" {
		return ""
	}
	return displayName(fm)
}

// listDirChildren returns the sorted .md files and subdirectories
// immediately inside dir (one level only, excluding index.md).
func listDirChildren(dir string) (files, subdirs []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			subdirs = append(subdirs, name)
		} else if strings.HasSuffix(name, ".md") && name != "index.md" && name != "_Index.md" {
			files = append(files, name)
		}
	}
	sort.Slice(files, func(i, j int) bool { return naturalLess(files[i], files[j]) })
	sort.Slice(subdirs, func(i, j int) bool { return naturalLess(subdirs[i], subdirs[j]) })
	return files, subdirs
}

// dirToTitle converts a directory name to a display title.
func dirToTitle(name string) string {
	if t, ok := typeTitles[name]; ok {
		return t
	}
	return titleCase(strings.ReplaceAll(name, "-", " "))
}

// fileToTitle converts a filename (without path) to a display title.
func fileToTitle(name string) string {
	name = strings.TrimSuffix(name, ".md")
	return titleCase(strings.ReplaceAll(name, "-", " "))
}

// titleCase capitalizes the first letter of each word.
func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// LoadSCCMap reads scc-to-path.json and returns the entries sorted by SCC code.
func LoadSCCMap(path string) ([]SCCMapEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read scc map %s: %w", path, err)
	}

	var entries []SCCMapEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("parse scc map: %w", err)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].SCC < entries[j].SCC
	})

	return entries, nil
}
