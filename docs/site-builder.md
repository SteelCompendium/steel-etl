# Site builder internals (`steel-etl site`)

Deep reference for the v2 site builder (`internal/site/`). The command overview and
config pointers live in `CLAUDE.md` → "Site builder"; this file holds the per-file
detail and the relocation/link-rewriting mechanics.

## How frontmatter values are read

The site builder reads frontmatter line by line, not through a YAML document, with
three readers that all pass each value through `scalarValue` (`build.go`):
`parseFrontmatterField` (top-level scalar), `parseFrontmatterList` (`cards.go`,
block or inline list) and `terrainStat` (`bestiary_cards.go`, `stats[]`).

- A value in double or single quotes is decoded as YAML, so quote marks that belong
  to the text stay (`'… meaning "ice."'`), `''` is one apostrophe and `\U0001D160`
  is the character. An unquoted value is returned as written, and so is one that
  only starts with a quoted word (`"Halt!" She Cried`). Do not trim quote marks
  off a value after reading it; it is already the value.
- Read a page's `name` for display with `displayName`, not `parseFrontmatterField`:
  the book prints a few ability names in quote marks ("Strike Now!"), the data keeps
  them and the site shows the name without.

## Per-file map

### `internal/site/build.go`

Site builder entry point: maps ETL output to the MkDocs structure. Key mechanics:

- **Section mapping**: copies ETL md-linked output into MkDocs tab directories (Browse, Read).
- **One page-path mapping** (`pageDest`, `page_path.go`): the single source of where a
  source page lands inside a section (**code≠path**). The ladder is mutually exclusive
  (`groupLandingIndexDest` → else per-book folder → else `applyGroups` flatten/remap),
  followed by `hoistStatblockPath` and `flattenAdvancementFeaturesPath`. It has three
  callers, so a new relocation rule goes in `pageDest` and nowhere else:
  - `buildSection`, which writes the page;
  - `rewriteSectionLinks`, which re-points inbound links (below);
  - `Config.PageURLPath`, which the SCC API writer (`internal/output/scc_api.go`) uses
    for each entry's `url`.

  `applyGroups` needs to know whether `<match_type>/<x>.md` exists to confirm a flatten
  target; the caller supplies that check. `buildSection` asks the page's own source dir,
  `rewriteSectionLinks` every source root (`cfg.SourceDirList()`), and the API writer the
  SCC codes it is emitting for the same book, so its URLs do not depend on what is already
  on disk. A code no section builds a page for (or a chapter whose book is not in `books:`)
  gets a dead `url`, and `gen` prints one `WARN: scc_api:` line counting them.
  `TestSCCAPIURLs_ResolveToBuiltPages` and `TestRealCorpusSite/api_urls`
  (`internal/pipeline/scc_api_urls_test.go`) check that every API `url` opens the built page
  carrying that code (the real-corpus test is skipped under `-race`).
- **Cross-section link rewriting** (`rewriteSectionLinks`): relative `.md` links are
  re-pointed across section boundaries (Browse↔Read) **and** through `pageDest` —
  otherwise a link to a page that got relocated 404s. So links to a skill-group landing
  resolve to `skill/<member>/index.md`, kit-ability links to
  `feature/ability/Kits/<kit>-<ability>.md`, and statblock links drop the `statblock/`
  segment. Fixed the 2026-06-11 mkdocs-warning sweep (workspace
  `docs/followups-archive/2026-06-11-completed.md`, was FOLLOWUPS #4/#14).
  A link to a chapter stays in the linking page's book when that book has the chapter,
  and otherwise goes to the book that does (`linkedBookFolder`, SC-774). When several
  other books have it, the first in `source_dirs` order wins: Heroes is listed first in
  `v2/site.yaml`, so a Monsters link to "Rewards" opens the Heroes chapter, not the
  Beastheart or Summoner one. The `md-linked` path carries no book, so a chapter name the
  linking book also uses always opens its own page.
- **Same-folder links are written `./name.md`** (`applyDotSlashLinks`, `bare_links.go`;
  see its section below), never bare `name.md`.
- **Group remapping**: nests kit abilities under a "Kits" subdirectory by
  cross-referencing the `kit/` source directory.
- **Per-book Read grouping**: when a section sets `group_by_book: true`, pages are
  placed under `Read/<book-folder>/` (folder/label/order from the `books:` list in
  `v2/site.yaml`, keyed by SCC prefix — the substring before the first `/`). Each book
  gets a source-ordered `.nav.yml` + `index.md`, and the section gets a landing
  `index.md`. Both index types are rendered as `.sc-card` grids (`cards_book.go`): the
  landing shows one `bookCard` per book (per-book `icon` + `description` from
  `site.yaml`, falling back to the generic `book` glyph), and each book index shows one
  `chapterCard` per chapter (shared `chapter` glyph + a blurb auto-extracted from the
  chapter's first prose paragraph). A book index's grid is kept out of search
  (`bookLandingGrid`, `build.go`, SC-346), since a chapter card repeats the chapter's
  opening text; the page and its `#` title stay indexed, so the book's name still finds
  it. Each book index also carries `search: boost: 2` (`bookLandingFrontmatter`): with
  only the title indexed, a chapter sharing the book's name ("The summoner") would
  otherwise rank first. The section landing stays fully indexed and unboosted: its cards
  carry the book descriptions, which are on no other page. Chapter order comes from the
  `order:` frontmatter field the pipeline assigns in document order. Intra-book links are
  rewritten to the per-book folder.
- **Natural sort**: numeric-aware ordering in generated index pages (Level 1, 2, ... 10).
- **Nav titles**: each generated type-directory index (`generateIndexesRecursive`) also
  writes a sibling `.nav.yml` with `title: <dirToTitle(name)>`, so awesome-nav labels the
  Browse nav with the same display title as the index H1 (the pluralized `typeTitles`
  map — "Ancestries", "Careers", "Classes") instead of title-casing the singular SCC type
  slug. `title:` only; sort/other options inherit from the section-root `.nav.yml`.
- **H1 injection**: adds `# Name` headers from frontmatter when the body lacks one.
- **Uncovered-only search indexing** (`search_coverage.go`, SC-329): sections listed in
  `search_uncovered_only` (v2: Read) stay indexed, except each heading whose SCC code a
  fully-indexed section (Browse) already carries — those get `data-search-exclude=""` in
  their attr_list. `search_exclude` (whole-section `search: exclude: true` frontmatter)
  is still supported but unused by v2.
- **Static content overrides**: copies hand-authored pages last, overriding generated content.
- **Rival Summoner ⇄ summons cross-references** (`augmentRivalSummonerPages`, post-write
  pass after inline-card embedding): appends a `## Summons` card block to each Rival Summoner
  page and a back-link to each summon page — see "Rival Summoner ⇄ summons
  cross-references" below.
- **Summoner Retainer ⇄ summons + advancement** (`augmentSummonerRetainerPages`,
  `summoner_retainer.go`, post-write pass beside the rival one): appends a
  `## Advancement Features` preview card and a `## Summons` minion grid to the summoner
  retainer's page (Devil Detective) plus a back-link on each summon — see "Summoner
  Retainer ⇄ summons" below.
- **Printing provenance stamps** (`applyPrintingStamps`, final pass — after static
  overrides so every page is covered): when `site.yaml` sets `registry:` (the
  pipeline's `classification.json`), injects non-identity `printing` /
  `printing_book` frontmatter into every page whose `scc:` book prefix has a
  recorded printing in the registry's `books` map. Rendered as a muted "Source:
  Heroes · printing 1.01b" line by `v2/overrides/partials/content.html`
  (`.sc-provenance`, styled in `v2/docs/stylesheets/extra.css`). Books without a
  `printing:` frontmatter field are skipped. No SCC/URL impact. Design:
  `docs/superpowers/specs/2026-06-11-printing-provenance-and-code-lifecycle-design.md`.

### `internal/site/cards.go`

Rich `.sc-card` index cards for Browse-tab type indexes (kit, class, ancestry, career,
treasure, perk, title, complication, culture, condition, skill, movement, negotiation,
`god`, `project`, plus `rule` glossary-term leaves under `rule/<group>/`, labelled by
their topic group, title-cased from the directory name, not the plural `typeTitles`
heading) — the `richCardTypes` set, each with a dedicated `*Card` builder +
shared `card()`/`crestSVG`/`iconPaths`. `buildCardsContent`'s switch also routes the
bestiary leaves (`statblock`/`dynamic-terrain`/`retainer` — `cardFor` dispatches to
`bestiary_cards.go`).

The `title/` index groups its cards under `## 1st Echelon`…`## 4th Echelon` sub-headers
(`buildTitleEchelonSections`), keyed by each page's `echelon` frontmatter — sourced from
the `@echelon: N` annotation on the book's `N-echelon-titles` feature-groups (Heroes +
Summoner), inherited by child titles via `ctx.Lookup` in `TitleParser`. Titles without
an echelon (e.g. `title/stronghold`, a Followers-section concept) trail under
`## Other Titles`. Grouping is index-page-only — URLs and SCC codes stay flat; the
per-card type label also reads "Echelon N" when the field is present (`titleCard`).

### `internal/site/title_page.go`

Title **leaf** pages: `buildTitleEchelonPage` (run in `buildSection` before
`injectH1`, not counted as carded) inserts a book-styled `**Echelon:** <Nth>`
paragraph above the page's Prerequisite line (top-of-body fallback), from the same
`echelon` frontmatter. The book conveys a title's echelon via its group header,
which the flat `Browse/title/<id>` page loses. Site-only — the data-repo body stays
book-faithful; pages without `echelon` (or non-title pages) pass through untouched.

### `internal/site/bestiary_cards.go`

Bestiary entity cards + the monster group-landing assembler (added 2026-06-10 when the
monster/terrain/retainer trees moved into Browse). Leaf cards: `statblockPreviewCard`
(a compact `.sb-prev` mini-statblock rendered by `statblock_preview.go` — see below;
reused for monster/minion/fixture/champion/rival AND retainers) and `terrainCard`
(dynamic terrain keeps the generic `.sc-card`).
`buildMonsterGroupContent` (hooked in `buildIndexContent` after
`buildFeatureIndexContent`) renders a `monster/<group>/` landing's
Malice/Tactical-Stance featureblock cards + statblock preview cards, splitting
demons/undead/rivals/war-dogs under `## <Echelon>` sub-headers; the group lore is
folded on top by `mergeGroupLanding`, which places each echelon's prose under its
sub-header (see "Group-landing relocation"). Cards for what sits in the group's own folder
(featureblocks, statblocks, non-echelon subfolders, e.g. Rival Malice) come first, above
the first echelon sub-header. Each echelon section holds the same three kinds of card for
that echelon's folder, written by the same helper (`groupFolderContents`), so a subfolder
such as the Rival Summoner's `summoner/` gets a folder card there too.
`isBestiaryGroupDir` (generalized 2026-06-10 from
`monster`-only to all statblock roots, incl. the summoner
minion/fixture/champion/rival trees) also guards `feature_index.go`'s folder
branch so group dirs reach this assembler. The summoner retainer (Devil Detective) folded
into the Monsters-book `monster/retainer/` landing (2026-06-21); it renders as a statblock
preview + advancement-features card alongside the 21 Monsters-book retainers, while its
summons nest in the `summoner/minion/` subtree (off the index) and are surfaced on the
detective's page by `augmentSummonerRetainerPages`. `buildMonsterGroupContent` keeps its
generic mixed-type-root handling (statblock leaves + group subdirs) for any future top-level
statblock root. The per-echelon **sub-dir** index
pages (`monster/<group>/<echelon>/index.md`) also route here — `isBestiaryEchelonDir`
(echelon name + parent is a group dir) widens the guard so they render that echelon's
featureblock + statblock + subfolder cards flat (matching the inline cards on the parent
landing) instead of the old `browse-index` list. Site-only.

### `internal/site/statblock_preview.go`

Compact `.sb-prev` mini-statblock preview cards for index / group-landing pages
(`renderStatblockPreviewCard`): reuses the full card's `renderStatblockHead` /
`renderStatblockDefenses` / `renderStatblockMeta` / `renderStatblockChars` zones plus a
one-line-per-feature list (`renderStatblockFeatureLine`: action glyph · name · usage ·
cost). The whole card is a stretched-link to the full page, and that is its only link:
the feature lines and the meta values keep their text and lose their link, and the other
zones never render one. An inner link would sit under the stretched-link, and `richSb`
resolves its target for a leaf page, so on an index page it points at a page that does
not exist (SC-768). The grid is
opened by `sbCardsOpen()`, which bakes the default `data-sbprev-{stats,meta,chars,feats}`
zone-visibility attrs (`sbPreviewDefaults` — the single source of truth for the no-JS
default; mirror it in `v2` `settings-core.js` `SBPREV_DEFAULTS` + `overrides/main.html`).
The v2 settings drawer's "Index previews" group seeds those globally and the per-page
`statblock-preview.js` bar overrides them; CSS (`steel-statblock.css`) hides any `off`
zone. **Feature recovery:** group landings are assembled *after* leaf pages are
transformed to `.sb-wrap` HTML (so the on-disk body no longer has blockquote features),
so the preview reads each statblock's features from a build-scoped `statblockFeatureCache`
(keyed by scc, populated in `buildStatblockIslandPage`, reset at the top of `Build()`)
rather than re-parsing the rendered body.

### `internal/site/bestiary_search.go`

Bestiary **Search & Filter** landing (Plan B, 2026-06-10). `collectBestiaryItems` walks
the Browse `monster`/`dynamic-terrain`/`retainer` frontmatter → one `bestiaryItem`
record each (classified by `type` + tree, since `statblock/` is hoisted away);
`buildBestiarySearchPage` (hooked in `Build()` after `generateIndexPages`) emits
`docs/Bestiary/index.md` with a `.sc-bestiary-mount` JSON data island, consumed
client-side by `v2/docs/javascripts/steel-bestiary-browser.js` (`window.SCBestiary`).
No-op when the Monsters book is absent. Site-only — no SCC re-mint, no data-repo
change. The advanced "inflicts <condition>" data seam (spec §B5) is **reserved, not
built** (the browser does republish its parsed records as `window.SC_BESTIARY_ITEMS`
for the encounter builder — its mount destroys the island). `sizeFacet` (2026-07-02)
keeps the Size chip vocabulary closed: canonical sizes (`1S`, `1S-2`, `2 or 3`, …)
pass through; dynamic-terrain/fixture free-text area descriptions bucket as `"Area"`,
anything else non-canonical as `"Special"`.

### `internal/site/card_head.go`

The **shared 6-slot card header** every card renderer below composes — `renderCardHead(cardHeadSlots) → <header class="sc-head">`. The grid is 3 lanes × 2 columns: `LeftEyebrow/LeftPrimary/LeftDeck` (the stack) and `RightEyebrow/RightPrimary/RightDeck` (the rail). Each slot is a `cardHeadSlot{HTML, Style}` where `Style` ∈ `line`/`chip`/`mini` (helpers `hLine`/`hChip`/`hMini`); empty-HTML slots are omitted, `NameTag` defaults to `h3`, and `RoleKey` (when set) emits `data-role` on `right-primary` for accent colouring. **Fill convention** (so the same field always lands in the same place): `left-eyebrow` = kind-noun (specialized per family), `left-primary` = name, `left-deck` = `class · subclass` provenance, `right-eyebrow` = Level, `right-primary` = the headline attr (stat cards → colored category mini-title; resource cards → cost), `right-deck` = secondary (usage/EV). Consumed by `ability_cards.go`, `statblock_card.go` (head + sub-features), `trait_cards.go` (`wrapTraitSection`), `featureblock_page.go` (card head + `renderFbFeat`), `statblock_preview.go`, and `feature_index.go` (previews). Styled by `v2/docs/stylesheets/steel-cardhead.css`; the flat-list Feature Style (`data-sb-featstyle`/`data-fb-featstyle=flat`) reflows the sub-feature `.sc-head` inline. **Do not hand-roll a new eyebrow/chip on a card — add to `cardHeadSlots`.** Design: workspace `DESIGN.md` "Card header system" + `docs/superpowers/specs/2026-06-23-unified-card-header-design.md`. Nested feature cards (statblock and featureblock features) carry `id="sc-feat-<slug>"` (`featID`, deduped per block) so Material's indexer sections them; top-level heads stay id-less. A monster family's malice-band features (`monster_malice.go`) are minted with a `"malice "` name prefix (`sc-feat-malice-<slug>`) so a band feature sharing a name with a plain statblock feature on the same page (e.g. "Bull Rush") doesn't collide with it. Embedded copies on container pages are wrapped in `<address class="sc-embed" data-search-exclude="">` and have those ids stripped (`spliceCards`). SC-306.

**Links in a new card renderer.** A card is raw HTML, so MkDocs neither rewrites nor checks
its links. For a card on a page `x.md`, served at `x/`, resolve each target with `cardHref`
(`ability_cards.go`), which gives the served folder URL with the extra `../` that page needs.
An `index.md` page is served at its own folder, so cards there use `dirURL`, with no extra
`../`. The real-corpus check `TestRealCorpusSite/raw_html_links`
(`internal/pipeline/scc_api_urls_test.go`) fails on any relative link that opens no page, in
the built docs' raw HTML or in the feature and bestiary browsers' JSON (`sc-browse-data`). It
cannot see a link that opens the wrong page, so a new renderer also needs a unit test with
exact hrefs.

### `internal/site/ability_cards.go`

`buildAbilityCardPage` dispatch + `renderAbilityCard`: rewrites each standalone
`type: ability` *page body* into the raised high-fantasy steel `.sc-ability` card
(crest keyed to action type, power-roll panel, Effect/Trigger panels). Hooked in
`buildSection` before `injectH1`; site-only — built from the page body since
frontmatter is lossy for power rolls. Styled by v2
`docs/stylesheets/steel-ability-cards.css`. Shared tier helpers live here:
`tierPanelHTML` (emits the `.sc-ability__pr` panel; head only when a characteristic is
present) and `isTierListBlock` (the airtight ≤11/12-16/17+ bullet-triple signature — a
list block parsing into ≥2 tiers). A **header-less tier triple** (a "test" reusing the
tiers with no `**Power Roll +**` header) is detected too and rendered as a bare tier
panel (no synthesized header).

### `internal/site/statblock_page.go`

`buildStatblockIslandPage`: rewrites each `type: statblock` *page body* into the
finished High-Fantasy Steel `.sb-wrap` HTML at **build time** (stats from frontmatter;
features parsed from the body blockquotes — richer than the SDK statblock JSON: keeps
Effect/Trigger sections, Malice enhancements, trailing notes). The parse stage builds an
`sbIsland` and hands it to `renderStatblockCard` (`statblock_card.go`); hooked in
`buildSection` next to `buildAbilityCardPage` (before `injectH1`). No client JS is
involved (the former JSON island + `steel-statblock.js` were retired — build-time HTML
2026-06-14, then the wire script itself 2026-06-18: native `<details>` bands + CSS
scroll-driven sticky header). The `.sb-wrap` DOM is styled by
`v2/docs/stylesheets/steel-statblock.css` — per the approved 2026-06-11 design handoff,
archived at workspace `reference/design-system/handoff/redesign/statblocks/README.md`
(DOM + `data-sb-*` preference contract). Reuses ability-card body helpers
(`parseAbilityTable`/`parseTiers`/`prHeadRe`/`labelRe`/`paraSplitRe`) + `cardHref`
(link-target resolution). Handles labeled tiers (Monsters) and dice-in-title/bare
tiers (Summoner). Family Malice bands are spliced in separately by `augmentMonsterMaliceBands`
(see below), not by this renderer. Site-only.

**Flavor line.** In a feature with a keyword table, a wholly italic paragraph above the table,
with nothing before it, is `sbFeature.Flavor`; the renderer prints it as
`<p class="sc-ability__flavor">` under the feature's head, as the ability cards do (in the
current books: the Beastheart companion abilities). Anywhere else the paragraph stays body
prose, and `richSb` does not render single-asterisk italics there (SC-779). The compact
preview rows do not show the flavor line.

### `internal/site/trait_cards.go`

`renderTraitCard`: rewrites each `type: trait` *page body* into the recessed
`.sc-trait` "codex niche" (colored left spine, embossed heading, level pill). Rebuilds
the book-faithful subtree render's H2–H6 heading tree by level (typed by `{data-scc}`:
`feature.ability.*` → nested ability plate via `renderAbilityCard`; else → recursive
nested sub-trait niche). A body block matching `isTierListBlock` renders via the shared
`tierPanelHTML` (the `tiers` `classifyTraitBlock` kind) instead of a plain `<ul>`, so a
plain feature's embedded test (e.g. the Summoner's Fairy Whispers) shows the
glyph-badged power-roll panel. Plain bullet blocks render via `renderTraitList`,
which follows markdown list semantics: blank-line-separated items stay one `<ul>`
(a loose list, not a second list), and a 4-space-indented follow-on block is a
continuation paragraph of the item above it, rendered as `<p>`s inside the same
`<li>` (coalesced in `renderTraitBody` via `isIndentedBlock`; SC-81, the Companion
Rules "Companion Actions" entry). Routed from `buildAbilityCardPage`; styled by v2
`docs/stylesheets/steel-traits.css`.

### `internal/site/feature_index.go`

Index pages for the nested **feature, treasure & rule** trees (the levels between the
Browse landing and the leaf cards). `buildFeatureIndexContent` (hooked in
`buildIndexContent` after `buildCardsContent`): emits **folder cards** (`.sc-folder`)
for index-of-indexes nodes whose children are directories (`usesFolderIndex` scopes
this to feature/treasure/skill/rule + the bestiary roots
monster/dynamic-terrain/retainer — bestiary GROUP dirs are excluded via
`!isBestiaryGroupDir` so they reach the group-landing assembler; e.g. the `rule/`
glossary landing's 12 topic groups), and **feature/trait/ability preview cards**
(`.sc-prev`, mirroring `SCBrowse.card()` in `steel-feature-browser.js`) for
parent-of-leaves nodes. Ability data is read from preserved frontmatter; trait/feature
flavor + the "Grants …" marker are parsed back out of the already-rendered `.sc-trait`
HTML body. A trait/feature card's text is the first paragraph of the feature's **own**
text, above its nested features (callouts, tables and lists skipped); a feature with no
such paragraph shows the first paragraph found anywhere in its card, and a page left
uncarded (it holds statblocks or featureblocks) shows the first prose line above its
first heading (SC-757). The recessed `.sc-trait` niche is **shared** by plain features (`type:
feature`) and the narrowed ancestry/monster traits (`type: trait`), but the eyebrow
*noun* reflects the real type — `featureNoun` (`trait_cards.go`) renders "<Source>
Feature" vs "<Source> Trait" (regression once mislabelled every feature "Trait"). The
`feature/` landing also gets the **Search & Filter** `.sc-browse-mount` JSON data island
(one object per leaf, dir-URL hrefs; `kind` ∈ feature/ability/trait drives the Type
facet's three buckets). Site-only; styled by v2 `docs/stylesheets/steel-indexes.css`.

### `internal/site/conditions.go`

The **Condition facet** (SC-90) on the feature Search & Filter island, plus the
`sc-prev__chip--cond` chips that show *why* a card matched. Nothing in the data
contract records which ability touches which condition, so it is derived here.

- **Vocabulary** — `conditionSlugs`, the nine `@type: condition` entities in the
  Heroes book. `TestConditionVocabularyMatchesBookSources` re-derives that set from
  all four book sources and fails if the two drift, so a tenth condition can't
  silently vanish from the facet. (The DSE plugin's `ConditionManager` is *not*
  usable as the source: it files `taunted` under `pseudoConditions`.)
- **Match rule** — `extractConditions(fm, body)` takes the union of a resolved-link
  signal (`condition/<slug>`) and a word-boundary signal, over the ability's
  **mechanical** text only: `conditionMechanicalText` drops the frontmatter
  `flavor:`/`name:` blocks and every wholly-italic body paragraph (the same
  paragraphs `renderAbilityCard` treats as flavor, so card and facet agree by
  construction). Without that exclusion, Assassinate's "an already **weakened**
  foe" and Accelerate's "the world has **slowed** down" would pollute the facet.
- **v1 matches ANY mention** — inflicting, requiring and removing a condition are
  not distinguished. Removal phrasings are 3 of 621 abilities; splitting them out
  would need fragile NLP for a handful of rows.
- **Reads the BODY, not just frontmatter** — `effects:`/`tier1..3` capture only
  labelled paragraphs. Censor's Judgment names `taunted` solely in an unlabelled
  bullet list; 12 abilities have that shape and a frontmatter-only scan misses all
  of them.
- **Carrier** — `renderAbilityCard` stamps `data-conditions="dazed prone"` on the
  `.sc-ability` article (same read-back trick as `data-grant`/`data-sub` on trait
  cards); `conditionsForPreview` reads it back in `extractPreviewItem` into
  `browseItem.Conditions` → the island's `conditions` key → the client facet.
  An *empty* attribute on a rendered card means "derived, none" and is honoured —
  re-deriving from rendered HTML would re-admit the flavor `<p>` and the `sc-src`
  markdown template. Abilities only; traits/features carry no attribute.

Site-only: the shared data repos and both schema copies are untouched. Promoting
`conditions:` to real ability frontmatter is a separate contract-level change.

### `internal/site/ability_table.go`

The **all-abilities table** appended below the folder cards on per-class ability
indexes (`feature/ability/<class>/` — `isAbilityClassDir` matches exactly one segment
after `ability`). `abilityTable(dir, subdirs)` reads each leaf's frontmatter
(`name`/`level`/`cost`/`subtype`/`action_type`/`distance`/`target`, md-link-stripped)
into one `<div class="sc-abtable">` row each: Name (dir-URL link) · Lv (`data-sort`
key; unleveled rows — e.g. stormwight-kit abilities — sort last with `data-sort="0"`)
· Cost (`subtype: signature` shows "Signature") · Action · Distance · Target. Sorting
is client-side via the site-wide tablesort.js; hooked from `buildFolderIndex`
(`feature_index.go`). Responsive column-dropping in v2 `steel-indexes.css`.

### `internal/site/class_page.go`

**Class landing header + jump bar** (P3, 2026-07-02). `buildClassLandingPage` rewrites
every `type: class` page (11 Browse class pages; Read chapters are `type: chapter` and
unaffected) to open with a `.sc-classhead` card — shared 6-slot head (`renderCardHead`,
name as `h2`, "Class" eyebrow; the left-deck book line stays empty because printing
stamps run *after* buildSection) plus a Weak/Average/Strong potency strip (omitted when
the class has no potency frontmatter — beastheart) — and a `.sc-classnav` pill bar over
the body's `##` headings. Anchor hrefs use `pySlugify` (replicates python-markdown's
toc slugify) so they match the heading ids MkDocs generates; heading text passes
through `headingText` (strips `{data-scc}` attr-lists and unwraps md links). The
injected `# Name` + `---` is hidden by the same h1+hr+card **adjacency** rule family
as the other leaf cards (`v2/docs/stylesheets/steel-class.css`). NOT flagged
`wasCarded` for the export island — the full body stays on the page.

### `internal/site/search_boost.go`

Per-type **search ranking boosts** (P2). `applySearchBoost` injects Material's
`search:\n  boost: <n>` at the top of the frontmatter, keyed on `type:`
(`searchBoostByType`: class 4, ancestry/condition/rule/movement/negotiation 3, most
entity types 2; feature/ability/… unmapped = default 1). Called in `buildSection` for
every section **not in `search_exclude`** — `applySearchExclusion` later prepends its
own `search:` key there and YAML forbids duplicates. This is why "fury" finds the Fury
class before the statblocks. Statblocks, featureblocks and dynamic terrain use the
default boost since SC-306 (the demotion buried monsters under their own names). v2's
Read tab is `search_uncovered_only` (SC-329), not `search_exclude`, so its chapter
pages DO get boosted — unmapped `chapter` type keeps the default 1, so Browse pages
still win ties. The Read book indexes get `boost: 2` from `build.go`
(`bookLandingFrontmatter`, SC-346), not from this table; the section landing has none.

`searchBoostFor` adds one **SCC-derived** rule on top of the type table (SC-179),
checked first for `type: feature` / `type: ability` pages: a page whose SCC type-path
is `feature.ability.common` or starts with `feature.common.`
(`main-actions` / `maneuvers` / `move-actions`) gets `commonActionBoost` = 3, the same
tier as the rules glossary. These 23 pages are the book's **universal** actions —
Free Strike, Charge, Grab, Hide, and the common ability cards every creature has —
and at the default 1× they tied with the ~3,000 class-specific features and lost to
every statblock whose text merely mentions the term. (The bucket is frontmatter-flat:
`claw-dirt` is a burrow-movement ability any groupless creature can use, with no
owning-entity field, so it rides along. `dragons-fire` — Dragon Soul II's granted
ability — moved OUT of this bucket to `feature.ability.treasure` (SC-323): it's
treasure-granted, not a universal action, so losing the boost is correct.)

### `internal/site/export_src.go`

**Export-source island** (P10). Carded leaf pages (`wasCarded` set by the
ability/statblock/featureblock/kit/companion/project transforms in `buildSection`) get their
pre-card markdown body appended as `<template class="sc-src" data-fmt="md"
data-src="…">` — a **single line**, newlines encoded `&#10;`, because python-markdown's
raw-HTML block detection is line-based and mangles both element content and multi-line
attributes (two failed attempts before this shape). Consumed by v2 `sc-export.js`
("Copy as Markdown" via `getAttribute("data-src")`), and at build time by
`sourceMarkdown`, which reads it back, for the rule and project index cards. `dropSourceTemplate` strips the
island from transcluded cards in `embed_cards.go` `leafCard` — otherwise a class page
would accumulate ~70 hidden source copies.

The copy is not the pre-card body byte for byte. `cleanExportHeadings` first removes the
`{data-…}` attr_list block that `RenderSubtree` puts on headings, which only the nested cards
read, and keeps a `data-cost` after the name, as the Heroes book prints it
(`## Trinity of Trickery (9 Wrath)`). The action type, subclass and subtype are dropped. Only
a heading line that ends in `data-*` pairs is changed, so a book's own braces stay. The cards
are still built from the attributes, and the data files keep them.

### `internal/site/bare_links.go`

**Same-folder links are written `./name.md`** (anchor kept: `./name.md#part`). The v2
`mkdocs.yml` runs the `roamlinks` plugin (0.3.2), which takes any link whose target is a
bare `.md`, `.png` or `.jpg` filename to mean "a file of that name anywhere in `docs/`",
and points it at the last one in its directory walk. Names like `index.md` repeat, and the
walk order depends on the machine, so `[demons](index.md)` on the demons page opened
`Read/heroes/` in a local build and `Read/bestiary/` on the live site. The plugin skips a
target containing a slash, and MkDocs reads `./x.md` as `x.md`.

`applyDotSlashLinks` is one pass over every `.md` under `docs_dir`, after the last pass
that writes page bodies (static overrides included), so no generator has to remember the
rule. It runs last so that it covers every page; running it earlier would only leave a
stray `./` in card URLs. It leaves alone frontmatter, raw HTML `href`s, and the `data-src`
copy text (its `[` is entity-encoded). The data repos are untouched. The pass covers
everything under `docs_dir`, so a bare link added to a hand-written page in `v2/docs`
(such as `index.md`) is rewritten in that tracked file by the next site build.

### `internal/site/cards_book.go`

`.sc-card` index cards for the Books tab (`bookCard`, `chapterCard`).

### `internal/site/permalinks.go`

SCC permalink redirect-stub generator: emits `scc/{code}/index.html` redirect stubs for
every page with an `scc` frontmatter field. The SCC URL is a stable, shareable redirect
entry point; the friendly Browse page is the canonical, indexable location. (The
client-side address-bar rewrite and its `scc-manifest.js` map were retired 2026-05-31 —
see `v2/.repo-docs/decisions/2026-05-23-scc-permalink-system.md`.)

## Group-landing relocation (rule / skill / monster groups)

The unified `<type>.group/<member>` landing shape (`skill.group/<group>`,
`monster.group/<category>`) replaced the old self-named-leaf form on **2026-06-09** —
see `docs/superpowers/specs/2026-06-09-group-landing-scc-migration-design.md`.
Site-side, the landing is **relocated to the group index** by `buildSection`
(`<root>/group/<member>.md` → `<root>/<member>/index.md` via `groupLandingIndexDest`),
and `mergeGroupLanding` folds its intro lore above the listing (`loreIntro` keeps only
the H1 + lead prose up to the first `## `, since a skill-group page body is a full
RenderSubtree dump of every child skill — that inline dump would double-list against
the card grid). There is **no phantom `group/` folder card** (the relocation means
`<root>/group/` never exists in Browse). The `skill/` Browse root still renders
`.sc-folder` group cards (`usesFolderIndex`) and each group dir a `.sc-card` skill grid
(`buildCardsContent`).

**Echelon prose** (SC-345). The demon, rival, undead and war-dog groups' echelon sections
are `@type: monster-group` containers with no page of their own, so `MonsterParser` puts
their headings and prose in the group page body (`monsterGroupBody`, not their
statblocks or featureblocks). `mergeGroupLanding` cuts that lore at the book's
`<Group>-Nth Echelon` headings and moves each part under the listing's `## Nth Echelon`
heading, above the cards, dropping the book heading. A part runs to the next echelon
heading, not the next heading of equal level (Undead's `### Bonecage` and `### Lithgekh`
belong to the 4th echelon). The echelon sub-pages stay cards only, so the prose is in
search once.

## Advancement-features flatten (companions / fixtures)

`flattenAdvancementFeaturesPath` (`build.go`) collapses a non-leaf
`advancement-features/` folder in the bestiary tree, folding its name into the leaf
(`…/advancement-features/<id>.md` → `…/<id>-advancement-features.md`) so a
beastheart-companion or summoner-fixture advancement page sits beside its base entity
instead of in a sub-folder. Like `hoistStatblockPath` it is a deliberate **code≠path**
divergence — the SCC code keeps its `.advancement-features` segment; only the Browse
URL/sidebar changes (the `/scc/…advancement-features/<id>/` permalink stub still exists,
now redirecting to the flattened page) — and it is applied in `pageDest` (right after
`hoistStatblockPath`), so the page, its inbound links and its SCC API `url` move
together. The flattened group dir is then rendered
by `buildAdvancementPairContent` (`advancement_pairs.go`) as a 2-up
`.sc-cards.sc-cards--pairs` grid pairing each base card (eyebrow "Companion"/`paw` or
"Fixture"/`skull`) with its advancement card (eyebrow "Advancement Features", sharing the
base's name), base-first; it is the **first** check in `buildIndexContent` so it
intercepts these dirs before the bestiary group-landing / plain-list builders. Styled by
`v2/docs/stylesheets/steel-redesign.css` (`.sc-cards--pairs`). The left-sidebar order is
pinned base-first to match: `advancementPairNavOrder` makes `generateIndexesRecursive`
write an explicit `nav:` list (`index.md`, base, advancement, …) into the dir's `.nav.yml`,
otherwise the advancement page (`<id>-advancement-features.md`) filename-sorts ahead of its
base (`<id>.md`).

## Rival Summoner ⇄ summons cross-references

`augmentRivalSummonerPages` (`rival_summons.go`) is a **post-write pass** that adds a
two-way link between a Rival Summoner NPC and the minions it conjures. It runs in `Build`
after `embedItemCards` (scoped to the generic, non-`GroupByBook` sections) and reads the
already-written sibling summon pages off disk.

- **Timing — runs AFTER `embedItemCards`** (SC-777), and so does the retainer pass below.
  The Read "Other Summoners" chapter embeds the summoner and minion cards, with every
  minion's full stat block right below its summoner, so it shows the stat blocks only. A
  `## Summons` heading added before embedding would be copied into the card's raw HTML
  wrapper and show there as plain text. The sections and back-links are on each entry's
  own Browse page.

For each `monster/rival/<echelon>/` dir (echelon matched by `echelonDirRe`) that has a
`summoner/minion/` subdir, it:

- **Detects the conjurer page** via `findRivalSummonerPage`: the statblock `.md` (not
  `index.md`) whose `scc:` book prefix is `mcdm.summoner.` **and** whose `organization` is
  not `Minion`. The summoner-book prefix + non-Minion org skips both the co-located
  **Monsters-book** rivals (e.g. `rival-fury`, scc `mcdm.monsters.`) and the minion
  summons themselves, so only the Summoner-book Rival Summoner is augmented.
- **Forward** — appends a `## Summons` card grid to the Rival Summoner page, built by
  `rivalSummonsCards` over the `summoner/minion/*` siblings. Unlike `statblockCards`,
  `rivalSummonsCards` takes the file-read dir (`summoner/minion`) **separate** from the
  href base (`../summoner/minion`, relative to the rival page one level above the echelon
  index) so the cards can live on a page that is not the summons' parent index.
- **Back** — prepends a `<p class="sb-backlink">Summoned by <a href="../../../<rival>/">…</a></p>`
  link (name HTML-escaped) as the first child of the `.sb-wrap` card on each summon page.

It is **idempotent** (guards on an existing `## Summons` heading / `sb-backlink`), a no-op
when there is no `monster/rival` tree (e.g. the Monsters/Summoner books are absent), and
makes **no SCC/schema/data change** — the relationship is derived purely from the on-disk
tree. The `.sb-backlink` style lives in `v2/docs/stylesheets/steel-statblock.css`.

## Summoner Retainer ⇄ summons

`augmentSummonerRetainerPages` (`summoner_retainer.go`) is the retainer analogue of the
rival pass, run in `Build` right beside it (so also after `embedItemCards`). For the
summoner-book conjurer page under
`monster/retainer/` (scc prefix `mcdm.summoner.`, `organization != Minion` — i.e. Devil
Detective), it:

- **Advancement card** — appends a `## Advancement Features` section embedding the same
  `card(...)` + `advancementCardInner(...)` preview built from the flattened
  `<id>-advancement-features.md` sibling (href prefixed `../` since the detective page is
  served as a directory).
- **Summons** — appends a `## Summons` grid via `rivalSummonsCards` over the
  `monster/retainer/summoner/minion/*` minions (href base `../summoner/minion`), and
- **Back** — prepends a `Summoned by` `.sb-backlink` (href `../../../<detective>/`) before
  the `.sb-wrap` on each minion page.

Like the rival pass it is **idempotent**, a no-op without a `monster/retainer` tree, and
makes **no SCC/schema/data change**. There is exactly one summoner retainer today, so every
minion under `summoner/minion/` belongs to it; a second summoner retainer would need
per-retainer association (noted, not built).

## Class-owned back-links (`class_backlinks.go`)

`augmentClassOwnedBackLinks` adds a "Companion/fixture of `<Class>`" back-link to
every bestiary page that belongs to a hero **class** rather than a book — beastheart
companions (`monster/companion/beastheart/<species>(.md|-advancement-features.md)`)
and summoner fixtures (`monster/fixture/<element>/<id>(.md|-advancement-features.md)`)
— pointing at the class landing page (`class/beastheart`, `class/summoner`).
The class-owned analog of the Rival Summoner back-link.

- **Derivation** — `owningClass(scc)` reads the page's `scc` frontmatter and matches
  its type-path: `monster.companion.beastheart.*` (source `mcdm.beastheart.`) →
  Beastheart, `monster.fixture.*` (source `mcdm.summoner.`) → Summoner. No tree-walk,
  no per-entity data edit. `monster.retainer.*` (the Devil Detective summoner
  retainer) doesn't match either shape and is deliberately **not** covered — it's a
  different type-path family, out of scope per the original follow-up's adjudication.
- **Placement** — prepends `<p class="sb-backlink">A <a href="...">…</a>
  companion|fixture</p>` as the first child of the page's first `.sb-wrap`/`.fb-wrap`
  card (`firstCardOpenEnd`), reusing the Rival Summoner back-link's `.sb-backlink`
  style verbatim. The href is computed from the page's own path depth
  (`classBackLinkHref`), not hard-coded.
- **Timing — runs AFTER `embedItemCards`**, like the two summoner passes above.
  Beastheart companions and summoner fixtures are also *embedded* inline
  into other pages (the class landing page shows every companion/fixture as a card;
  `feature/summoner/level-2/summoners-dominion.md` embeds the fixtures too; a
  companion's own advancement-features gets embedded into its base page). Adding
  the back-link before embedding propagates it into every page that embeds the
  card — including a redundant self-link on the class page that already houses it,
  and a duplicate on the leaf page itself (base card + its nested
  advancement-features embed). Running after it means the back-link only ever lands
  on the two real class-owned pages.
- Idempotent (guards on an existing `sb-backlink`) and a no-op without a
  `monster/companion` or `monster/fixture` tree.

## Common-action ⇄ ability cross-references (`action_abilities.go`)

`augmentActionAbilityPages` appends a `## <Heading>` + `.sc-prevs` preview grid of the
abilities that *implement* a common action to that action's rule page. SC-179: the
Browse **Free Strike** page (`feature.common.main-actions/free-strike`) explained the
rule but never showed or linked **Melee/Ranged Weapon Free Strike**.

- **Why they were orphaned** — where the book nests an ability inside its rule section
  (Grab, Knockback), `RenderSubtree` already inlines the card and the reader sees both.
  The free strikes are the exception: *Draw Steel: Heroes* prints the two ability blocks
  in Chapter 2 (character creation, step 7) and the rule in Chapter 10, under a
  `### Free Strikes` **`feature-group`** — and `feature-group` sections get **no SCC and
  no Browse page** (`FeatureGroupParser`, grouping context only). So the abilities
  classified as `feature.ability.common/*` with nothing pointing at them, and the rule
  page's own "(see Free Strikes below)" pointed at a "below" that doesn't exist on a
  leaf page.
- **Derivation** — `abilitySubtypeRelations` maps an ability's **`subtype`** frontmatter
  value to the SCC code of its host rule page. The two free-strike leaves already carry
  `subtype: free-strike` (from `@subtype: free-strike` in the book source), so the
  relation is data the corpus already holds — no data edit, no SCC re-mint. Add a row to
  surface another split rule/ability pair.
- **Rendering** — reuses `extractPreviewItem` + `renderPrevCard` from
  `feature_index.go`, so a card looks identical whether the reader drilled to it through
  the index or found it here. Hrefs are directory URLs computed with `relHref` from the
  host page's own URL directory, never hard-coded hop counts.
- **Timing — runs AFTER `embedItemCards`**, for the same reason as
  `augmentClassOwnedBackLinks`: the Free Strike leaf card is transcluded into container
  pages (the Read tab's Combat chapter, the Main Actions landing), so appending the grid
  earlier would copy it into every one of them.
- Idempotent (guards on the heading) and a no-op when either side of the relation is
  absent from the build.

## Family Malice bands (`monster_malice.go`)

`augmentMonsterMaliceBands` splices each Monsters-book statblock's own Browse leaf
page with its family's shared Malice featureblock, rendered as a collapsible
`.sb__band--malice` `<details>` — the Villain Actions band's
existing DOM/CSS, previously unused for Malice.

- **Cache** — `buildMaliceBandCache(cfg, entries)` runs in `Build`, right after
  `standaloneCodeSet`, over the RAW (pre-transform) source entries: it finds every
  `type: featureblock` + `kind: malice` page, runs it through `rewriteSectionLinks`
  against its own (unchanged — Malice files never match a Browse group/hoist/flatten
  rule) destRel so its links resolve correctly wherever a sibling statblock later
  splices it in, parses its blockquote features via `parseStatblockIslandFeatures`
  (forcing `Action`/`Kind` to `"malice"` for the CSS accent), and renders the finished
  band HTML — keyed by `maliceKey(scc)` (source + type-path, `.statblock` suffix
  stripped). Must run before any entry's body is replaced by a card transform, and
  before `buildSection`'s per-entry loop (which has no cross-directory ordering
  guarantee — a family's Malice file and its statblock siblings can land on either
  side of each other).
- **Disambiguation** — one family (Dragons) codes five species' Malice files under the
  identical type-path (`monster.dragon`, no subcategory distinguishes species); the
  cache keeps every candidate per key and `lookupMaliceBand` picks the one whose
  filename slug matches the statblock's own (`crucible-dragon.md` ↔
  `crucible-dragon-malice.md`). Every other family has exactly one candidate per key.
- **Splice** — `spliceMaliceBand` inserts the band HTML right before the first
  `</div></article></div>` in the page (the exact, unique tail `renderStatblockCard`
  emits: `.sb__features` close → `.sb` close → `.sb-wrap` close), landing it as the
  last child of `.sb__features` — the same slot the design's DOM order calls for
  (features, then Villain Actions, then Malice). Idempotent (guards on an existing
  `sb__band--malice`).
- **Timing — runs AFTER `embedItemCards`, for a sharper reason than
  `augmentClassOwnedBackLinks` above.** `embed_card_sections: [Browse, Read]` means
  the Read tab's book-faithful chapter pages ALSO separately embed a family's Malice
  featureblock as its own `{data-scc}` section (the sourcebook lists Malice once per
  family, after that family's statblocks) — alongside every one of that family's
  statblocks. Baking the band into `renderStatblockCard` itself (the shared render
  output `embedItemCards` transcludes verbatim) would duplicate the family's Malice
  text once per embedded statblock PLUS once standalone per Read chapter. Running
  last, and only ever writing a statblock's own canonical Browse leaf file (never a
  transcluded copy), means the band appears exactly once — confirmed against the
  built output (`Read/bestiary/monsters.md` carries one "Devil Malice" section and
  zero `sb__band--malice` occurrences, even though 8 Devil statblocks are embedded on
  the same page).
- No-op when the build has no Monsters-book Malice featureblocks (`maliceBands` empty
  — e.g. a Summoner-book-only build; 0 Malice featureblocks exist there).

## Inline item cards (`embed_cards.go`)

A site-only `Build()` post-pass (after index generation, before the passes that add
to an entry's own page) that makes a container page — a `RenderSubtree` body
such as a class page — show its embedded items as the same High-Fantasy Steel
cards their own leaf pages show, instead of plain inlined markdown. It builds a
`scc → card-HTML` map from every card-able leaf (`type` ∈
ability/feature/trait/statblock/featureblock/dynamic-terrain/feature-group) in
the configured sections (`embed_card_sections`, default `["Browse"]`), then for
each `{data-scc="X"}` heading in a container page keeps the heading (so the TOC
entry + per-heading `/scc/` permalink survive) and replaces its inlined sub-tree
with the mapped card.

**One index, taken once.** `buildLeafCardIndex` runs before index generation, because the
Browse kit index tile splices from it too, and `embedItemCards` uses the same map. It is a
snapshot: what belongs on an entry's own page only (added sections, back-links, Malice
bands) is added after `embedItemCards`, and what every embedded copy must carry has to be
on the leaf before the index is taken.

**Swallow vs. descend.** Replacing a heading swallows its inlined sub-tree, which
is correct because feature/trait/ability leaf cards are *recursive* — they
already nest their feature/ability descendants. But those cards can **not**
reproduce a `statblock`/`featureblock`/`feature-group` descendant (those are
frontmatter-driven). So a "standalone" card (those four types) is never
swallowed, two ways: (a) when a *recursive* feature's sub-tree contains one, the
pass **descends** into the feature instead of carding it monolithically (e.g.
summoner minion statblocks nested under a Portfolio feature); and (b) the swallow
of *any* card **stops before a nested standalone** descendant so it gets its own
card (e.g. a beastheart companion's advancement-features `featureblock`, nested
under its statblock heading — without the stop the statblock card would eat it).

**Link rebasing.** A leaf card's relative links were computed against the leaf's
location, so transcluding it verbatim into a container at a different depth would
404. `rebaseLinks` rewrites each link to the container's location, choosing the
base by form: a `.md` link is resolved by MkDocs relative to the source *file*
directory, while every other relative link is a final URL relative to the page's
*URL* directory. Both `href`/`src` attributes and Markdown `](target)` tails are
handled. A clean `mkdocs build` (0 broken-link warnings) is the regression guard.

The card renderers are untouched — finished HTML is relocated. The shared
`PageBody` that feeds the `data/` repos is never modified. Design:
`docs/superpowers/specs/2026-06-16-inline-item-cards-design.md`.

**Search exclusion (SC-306).** Every spliced copy is wrapped in
`<address class="sc-embed" data-search-exclude="">` (`markSearchExcluded`) —
Material's search parser (`plugins/search/plugin.py`) keys excluded elements by
TAG NAME, so the wrapper must be a tag that never otherwise occurs inside a
card — and loses its nested `sc-feat-` ids (`stripFeatIDs`), so the container
page's search entry only ever indexes the leaf's own canonical page. The Browse
kit index tile's signature-ability splice (`kitSignatureCardHTML`, `cards.go`)
gets the same treatment even though it bypasses `embedItemCards` entirely.

The wrapper is not enough for a heading with an `id` (SC-346): the parser opens a new
index section at every such heading, even inside a skipped element, and the section came
out empty under the page's title. `markSearchExcluded` therefore also puts
`data-search-exclude=""` on each `<h1>`-`<h6>` with an `id` inside the card. The ids
stay, so section links still work. The chapter card grid on each Read book landing uses
the same function (`bookLandingGrid`, `build.go`).

## Downtime project cards

`project_cards.go` renders project leaves as `.pj` Steel Plate cards: the shared
six-slot header carries the project goal, followed by a three-field ledger.
Delegating projects introduce their child cards without wrapping the whole collection.
The nine leveled armor/implement/weapon enhancement blocks become cards with 85
named enhancement panels. A bold Power Roll label remains inside its enhancement.
Granted abilities render as existing `.sc-ability` cards inside a “Grants ability”
well. Quoted untyped grants stay inline; the typed Dragon's Fire sibling is consumed
by its preceding Dragon Soul II panel and retains its anchor and SCC marker.

Project prose is markdown that `projectProse` turns into raw HTML, so it resolves each link
with `cardHref`, like the names and ledger fields on the same cards: `fishing.md` is written
`../fishing/` and `../rule/x.md` is written `../../rule/x/`. External and `#anchor`-only
links stay as they are. A card copied into another page is then re-pointed by `rebaseLinks`.

`embed_cards.go` includes projects in transclusion: Read/chapter pages, and rule pages
such as Crafting Projects and Research Projects. The Imbue Armor, Imbue Implement and
Imbue Weapon rule leaves use the same renderer because they contain enhancement
projects. Only a page's own enhancement projects count: `hasEnhancementProjects` does
not look inside a section with its own SCC code. So Crafting Projects, which holds
them inside Imbue Treasure, stays markdown and embeds one card per project. Links,
lists, tables, and non-project headings remain available. The site stylesheet is
`v2/docs/stylesheets/steel-project.css`.

The index cards (`cards.go`) read markdown, and these pages' bodies are HTML. For
`rule` and `project` cards, `buildCardsContent` reads the page's `sc-src` template
back with `sourceMarkdown` (`export_src.go`) when there is one, else the body.
`projectCard` takes Goal, Roll, Prerequisite and Source only from above the first
sub-heading, so Imbue Treasure does not show a nested enhancement's values.

The parser only promotes a quoted H6+ heading to a section when it has an explicit
`@type`. Unannotated quoted headings remain in the owning body, preventing an H6
ability from taking ownership of following enhancement paragraphs. This applies
across books, including non-ability quoted headings; it does not create SCC codes.
`internal/parser/project_scope_test.go` covers both typed and untyped cases.

## Footgun: `site` needs the real site config, and `cleanDocsDir` trusts `docs_dir`

`site.Build` (`build.go`) starts by calling `cleanDocsDir(cfg.DocsDir)`, which deletes
every entry in `docs_dir` except a short protected-names list (`javascripts`,
`stylesheets`, `Media`, `index.md`, `preferences.md`, `.nav.yml`) — it does not check
that the directory looks anything like a docs tree first. `Config.DocsDir` comes from
the site config's `docs_dir` key, resolved relative to the config file's own directory
(`ResolvePath`); an **empty or missing `docs_dir` resolves to the config file's
directory itself**.

This bit for real (SC-308): `./steel-etl site --config pipeline.yaml`, run from inside
the `steel-etl` checkout. `pipeline.yaml` is the ETL pipeline config, not a site
config — it has no `docs_dir` — so `cfg.DocsDir` resolved to the `steel-etl` checkout
directory, and `cleanDocsDir` deleted everything in it, including the submodule's
`.git` file, wiping the whole checkout's working tree (the git object database
survived elsewhere and the checkout was recoverable, but the day's uncommitted work
was not).

**The only site config in this workspace is `../v2/site.yaml`** (run as
`./steel-etl site --config ../v2/site.yaml` with cwd `steel-etl`) — never pass
`pipeline.yaml` (or any ETL pipeline config) to `site`.

`Build` now calls `validateDocsDir(cfg)` before `cleanDocsDir` and refuses to build
when `docs_dir` is empty, resolves to the current working directory, resolves to the
site config file's own directory, or contains a `.git` entry — see
`internal/site/build_test.go`'s `TestValidateDocsDir_*` cases. This catches the
pipeline.yaml mixup and similar misconfigurations before anything is deleted, but it
is not a substitute for passing the right config file.
