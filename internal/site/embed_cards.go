package site

// Site-only post-pass: replace embeddable items inlined in a container page's
// RenderSubtree body (ability/feature/trait/statblock/featureblock sections,
// each carrying a {data-scc="<code>"} heading marker) with that item's finished
// leaf card, transcluded by code. The card renderers (ability_cards.go,
// statblock_card.go, featureblock_page.go, trait_cards.go) are unchanged — this
// only relocates the HTML they already produced into the pages that contain the
// item. The data/ output repos are produced by the pipeline and never see this.
// Design: docs/superpowers/specs/2026-06-16-inline-item-cards-design.md.

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/SteelCompendium/steel-etl/internal/content"
	"gopkg.in/yaml.v3"
)

// embedCardSections returns the configured section names, defaulting to Browse.
func embedCardSections(cfg *Config) []string {
	if len(cfg.EmbedCardSections) == 0 {
		return []string{"Browse"}
	}
	return cfg.EmbedCardSections
}

// cardableType is the set of frontmatter `type` values whose leaf page body is
// a finished card eligible for inline transclusion. Mirrors the leaf transforms
// in buildSection (ability_cards.go: ability/feature/trait; statblock_card.go:
// statblock; featureblock_page.go: featureblock/dynamic-terrain;
// companion_statblock.go: statblock pages whose scc is a beastheart companion (SC-390)).
var cardableType = map[string]bool{
	"project":         true,
	"ability":         true,
	"feature":         true,
	"trait":           true,
	"statblock":       true,
	"featureblock":    true,
	"dynamic-terrain": true,
}

// standaloneType is the subset of card-able types whose card is NOT reproduced
// by a recursive feature/trait card (those are frontmatter-driven: statblock,
// featureblock, companion). A recursive feature card embeds its feature/ability
// descendants but never these, so a standalone item must get its own card and
// must never be swallowed by an ancestor feature — see spliceCards. Summoner
// minions (type statblock nested under a feature) are the motivating case.
var standaloneType = map[string]bool{
	"project":         true,
	"statblock":       true,
	"featureblock":    true,
	"dynamic-terrain": true,
}

// cardEntry is a leaf's finished card HTML plus whether it is a standalone card
// (statblock/featureblock) that an ancestor feature card cannot
// contain, plus the leaf's URL directory (docs-relative path, ".md" stripped)
// that its relative links were computed against — needed to rebase those links
// when the card is transcluded into a container page at a different depth.
type cardEntry struct {
	html       string
	standalone bool
	dir        string
}

// leafCard extracts a card-able leaf page's scc code and its card entry (the
// file body with the injected "# Name\n\n---\n\n" head stripped). ok=false for
// pages whose type is not card-able or that lack an scc.
func leafCard(content string) (scc string, entry cardEntry, ok bool) {
	fm, body := splitFrontmatter(content)
	if fm == "" {
		return "", cardEntry{}, false
	}
	t := strings.TrimSpace(parseFrontmatterField(fm, "type"))
	if !cardableType[t] {
		return "", cardEntry{}, false
	}
	scc = strings.TrimSpace(parseFrontmatterField(fm, "scc"))
	if scc == "" {
		return "", cardEntry{}, false
	}
	html := strings.TrimSpace(stripLeadingHeading(strings.TrimLeft(body, "\n")))
	// A container leaf (the beastheart companion statblock) keeps a nested
	// standalone coded sub-entity inline below its own card: the companion's
	// advancement-features featureblock, under a {data-scc} heading. That
	// sub-entity is embedded on its own under its sibling heading in any container
	// page, so it must NOT ride along inside this leaf's card — keeping it would
	// duplicate the section and, at the leaf's native ## depth, break TOC nesting
	// on the container page. Drop everything from the first foreign {data-scc}
	// heading onward (a no-op for pure-HTML leaf cards, which carry no such heading).
	html = dropForeignSCCTail(html, scc)
	// The leaf's stashed export source (sc-src template) must not ride along
	// into container pages — one hidden source copy per embedded card.
	html = dropSourceTemplate(html)
	return scc, cardEntry{html: html, standalone: standaloneType[t]}, true
}

// dropForeignSCCTail truncates card html at the first ATX heading carrying a
// {data-scc="<code>"} marker whose code differs from ownSCC — the boundary of a
// nested standalone coded entity the leaf renders below its own card.
func dropForeignSCCTail(html, ownSCC string) string {
	lines := strings.Split(html, "\n")
	for i, line := range lines {
		if m := dataSCCHeadingRe.FindStringSubmatch(line); m != nil && m[2] != ownSCC {
			return strings.TrimRight(strings.Join(lines[:i], "\n"), "\n")
		}
	}
	return html
}

// dataSCCHeadingRe matches an ATX heading carrying a {data-scc="<code>"}
// attr_list marker (the per-item markers RenderSubtree stamps on descendants).
//
// SC-174: the attr list may carry FURTHER attributes after the code
// (`{data-scc="…" data-subclass="earth"}` — RenderSubtree stamps data-subclass /
// data-cost / data-action-type / data-subtype on annotated headings), so the
// pattern tolerates anything up to the closing brace. The original required `}`
// IMMEDIATELY after the code, which silently skipped every such heading: the item was never carded
// and its inlined markdown rendered as raw prose (60 headings across
// Beastheart/Summoner/Fury, plus the Elementalist 8th-level subtree once SC-180
// put it on the descend path).
var dataSCCHeadingRe = regexp.MustCompile(`^(#{1,6})\s+.*\{data-scc="([^"]+)"[^}]*\}\s*$`)

// dataSBInlineHeadingRe matches the heading of an unclassified inline statblock
// (`@type: statblock | @classify: false`): RenderSubtree stamps it with
// {data-sb-inline="true"} instead of a {data-scc} code. Group 1 is the level,
// group 2 the (already-cleaned) statblock name.
var dataSBInlineHeadingRe = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*\{data-sb-inline="true"\}\s*$`)

// atxHeadingRe matches any ATX heading line; len(submatch 1) is the level.
// Headings deeper than H6 were already demoted to bold by RenderSubtree
// (demoteOverflowHeadings), so 1-6 covers every heading reaching this pass.
var atxHeadingRe = regexp.MustCompile(`^(#{1,6})\s`)

// headingLevel returns a line's ATX heading level (1-6), or 0 if not a heading.
func headingLevel(line string) int {
	if m := atxHeadingRe.FindStringSubmatch(line); m != nil {
		return len(m[1])
	}
	return 0
}

// featIDRe matches the nested feature-card head ids minted by featID.
var featIDRe = regexp.MustCompile(` id="sc-feat-[^"]*"`)

// markSearchExcluded wraps a card, or a grid of cards, so Material's search
// indexer skips it: a spliced leaf card (SC-306) or the chapter card grid on a
// Read book landing (SC-346). Material's parser (plugins/search/plugin.py) keeps
// excluded elements in a set keyed by TAG NAME, so putting the attribute on
// the card's own <div>/<section>/<article> root stops working at the first
// nested close of the same tag and the rest of the card leaks into the
// container page's index entry. <address> never occurs inside a card, is
// block-level for Python-Markdown, has no Material CSS and an implicit
// "generic" ARIA role; v2's `.sc-embed{display:contents;font-style:inherit}`
// keeps the rendered box tree and typography unchanged.
//
// The wrapper alone is not enough for a heading with an id (SC-346): the parser
// opens a new index section there even inside a skipped element, and the
// section comes out empty under the page's title. So each such heading is also
// marked itself, which drops its section and keeps the id as a link target.
func markSearchExcluded(html string) string {
	html = cardHeadingTagRe.ReplaceAllStringFunc(html, excludeIDHeading)
	return `<address class="sc-embed" data-search-exclude="">` + "\n" + html + "\n</address>"
}

var (
	// cardHeadingTagRe matches a raw <h1>-<h6> opening tag. Quoted attribute
	// values are consumed whole, so a ">" inside one does not end the tag.
	// Escaped code ("&lt;h3") never matches.
	cardHeadingTagRe = regexp.MustCompile(`(?i)<h[1-6](?:\s(?:"[^"]*"|'[^']*'|[^"'<>])*)?>`)
	// quotedValueRe matches a quoted attribute value, blanked before looking
	// for attribute names so that text inside a value is not taken for one.
	quotedValueRe = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	idAttrRe      = regexp.MustCompile(`(?i)\sid\s*=`)
)

// excludeIDHeading adds data-search-exclude="" to a heading opening tag that
// has an id and is not already marked.
func excludeIDHeading(tag string) string {
	names := quotedValueRe.ReplaceAllString(tag, `""`)
	if !idAttrRe.MatchString(names) || strings.Contains(names, "data-search-exclude") {
		return tag
	}
	return strings.TrimSuffix(tag, ">") + " " + searchExcludeAttr + ">"
}

// stripFeatIDs removes nested feature-card ids from an embedded copy: a
// container that embeds several statblocks would otherwise repeat
// id="sc-feat-free-strike" and the like. The leaf keeps its ids.
func stripFeatIDs(html string) string {
	return featIDRe.ReplaceAllString(html, "")
}

// hrefSrcRe matches a relative-or-absolute href/src attribute value.
var hrefSrcRe = regexp.MustCompile(`(href|src)="([^"]*)"`)

// embedMdLinkRe matches a Markdown link target: the "](target)" tail of [text](target).
var embedMdLinkRe = regexp.MustCompile(`\]\(([^)\s]+)\)`)

// rebaseURL re-expresses a relative link authored against fromDir so it resolves
// the same from toDir (both docs-relative directories). Absolute, protocol,
// anchor-only, and special-scheme values pass through unchanged.
func rebaseURL(val, fromDir, toDir string) string {
	if val == "" || strings.HasPrefix(val, "/") || strings.HasPrefix(val, "#") ||
		strings.Contains(val, "://") || strings.HasPrefix(val, "mailto:") ||
		strings.HasPrefix(val, "tel:") || strings.HasPrefix(val, "data:") {
		return val
	}
	pathPart, suffix := val, ""
	if k := strings.IndexAny(val, "#?"); k >= 0 {
		pathPart, suffix = val[:k], val[k:]
	}
	if pathPart == "" {
		return val
	}
	trailing := strings.HasSuffix(pathPart, "/")
	target := path.Clean(path.Join(fromDir, pathPart))
	rel, err := filepath.Rel(toDir, target)
	if err != nil {
		return val
	}
	rel = filepath.ToSlash(rel)
	if trailing && !strings.HasSuffix(rel, "/") {
		rel += "/"
	}
	return rel + suffix
}

// rebaseLinks rewrites every relative link in a transcluded card from the leaf's
// location (fromURLDir) to the container's (toURLDir), in both href/src
// attributes and Markdown "](target)" tails. A link is rebased against one of
// two bases by form: a `.md` target is resolved by MkDocs relative to the source
// FILE directory (path.Dir of the URL dir), while every other relative target is
// a final URL relative to the page's URL directory (which, with directory URLs,
// includes the page name as a segment). A no-op when the directories match.
func rebaseLinks(html, fromURLDir, toURLDir string) string {
	if fromURLDir == toURLDir {
		return html
	}
	fromFileDir, toFileDir := path.Dir(fromURLDir), path.Dir(toURLDir)
	rebase := func(val string) string {
		p := val
		if k := strings.IndexAny(val, "#?"); k >= 0 {
			p = val[:k]
		}
		if strings.HasSuffix(p, ".md") {
			return rebaseURL(val, fromFileDir, toFileDir)
		}
		return rebaseURL(val, fromURLDir, toURLDir)
	}
	html = hrefSrcRe.ReplaceAllStringFunc(html, func(m string) string {
		sub := hrefSrcRe.FindStringSubmatch(m)
		if nv := rebase(sub[2]); nv != sub[2] {
			return sub[1] + `="` + nv + `"`
		}
		return m
	})
	html = embedMdLinkRe.ReplaceAllStringFunc(html, func(m string) string {
		sub := embedMdLinkRe.FindStringSubmatch(m)
		if nv := rebase(sub[1]); nv != sub[1] {
			return "](" + nv + ")"
		}
		return m
	})
	return html
}

// subtreeHasStandalone reports whether any {data-scc} heading in lines maps to a
// standalone card (statblock/featureblock) in cards.
func subtreeHasStandalone(lines []string, cards map[string]cardEntry) bool {
	for _, line := range lines {
		if m := dataSCCHeadingRe.FindStringSubmatch(line); m != nil {
			if e, ok := cards[m[2]]; ok && e.standalone {
				return true
			}
		}
	}
	return false
}

// inlineStatblockCard renders an unclassified inline statblock straight from the
// book markdown that sits under its heading — no leaf page, no SCC. It parses the
// stat grid into the same field set a real leaf carries (content.ParseStatblockFields),
// serializes it as frontmatter, and runs the standard buildStatblockIslandPage so
// the card is byte-identical to a classified statblock's. Returns "" if the region
// doesn't parse as a statblock (caller then leaves the raw markdown in place). The
// body's links are already resolved relative to the container page, so no rebase is
// needed. Note: with no scc, buildStatblockIslandPage skips the feature cache and the
// summoner eyebrow falls back to the keyword line.
func inlineStatblockCard(name, body string) string {
	fields := content.ParseStatblockFields(name, body)
	fmBytes, err := yaml.Marshal(fields)
	if err != nil {
		return ""
	}
	doc := "---\n" + string(fmBytes) + "---\n\n" + body
	rendered, ok := buildStatblockIslandPage([]byte(doc))
	if !ok {
		return ""
	}
	_, cardBody := splitFrontmatter(string(rendered))
	return strings.TrimSpace(cardBody)
}

// spliceCards rewrites a container page body: for every {data-scc} heading whose
// code is a card-able leaf in cards (and is not the page's own code), the
// heading is kept and its inlined sub-tree (down to the next heading of level <=
// its own) is replaced by the leaf card. Two cases are left intact and descended
// into instead: a heading whose code is absent/own, and a recursive container
// (feature/ability/trait) whose sub-tree contains a standalone card its leaf
// card cannot reproduce — descending lets that inner statblock/featureblock get
// its own card. Each spliced card's relative links are rebased from the leaf's
// URL directory to containerDir. Returns the new body and the number of cards
// spliced.
func spliceCards(body, ownSCC, containerDir string, cards map[string]cardEntry) (string, int) {
	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines))
	spliced := 0
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		// Unclassified inline statblock: render the region under the heading into a
		// card from its own markdown (no leaf/SCC to look up). Keep a clean heading
		// (marker stripped) for the TOC entry, then replace the region with the card.
		if sm := dataSBInlineHeadingRe.FindStringSubmatch(line); sm != nil {
			level, name := len(sm[1]), strings.TrimSpace(sm[2])
			end := i + 1
			for end < len(lines) {
				if lv := headingLevel(lines[end]); lv > 0 && lv <= level {
					break
				}
				end++
			}
			card := inlineStatblockCard(name, strings.Join(lines[i+1:end], "\n"))
			if card == "" {
				out = append(out, line) // not a parseable statblock; leave raw region
				continue
			}
			out = append(out, sm[1]+" "+name, "", card, "")
			spliced++
			i = end - 1
			continue
		}
		m := dataSCCHeadingRe.FindStringSubmatch(line)
		if m == nil {
			out = append(out, line)
			continue
		}
		level, code := len(m[1]), m[2]
		entry, ok := cards[code]
		if !ok || code == ownSCC {
			out = append(out, line) // keep + descend; children may be card-able
			continue
		}
		// Full sub-tree extent: from the next line up to (not incl.) the next
		// heading whose level <= this heading's level. Used for the descend test.
		full := i + 1
		for full < len(lines) {
			if lv := headingLevel(lines[full]); lv > 0 && lv <= level {
				break
			}
			full++
		}
		// A recursive container whose sub-tree holds a standalone item cannot be
		// monolithically carded (its leaf card omits that item) — descend so the
		// inner item gets its own card.
		if !entry.standalone && subtreeHasStandalone(lines[i+1:full], cards) {
			out = append(out, line)
			continue
		}
		// Swallow extent: like full, but also stop before a nested standalone item
		// (a statblock/featureblock the card can't contain — it gets its own card
		// next). A companion's advancement-features featureblock is nested under
		// its statblock heading, so without this the statblock card would eat it.
		sw := i + 1
		for sw < full {
			if hm := dataSCCHeadingRe.FindStringSubmatch(lines[sw]); hm != nil {
				if e, ok := cards[hm[2]]; ok && e.standalone {
					break
				}
			}
			sw++
		}
		// Keep the heading, drop the inlined sub-tree, insert the card (with its
		// relative links rebased to the container's depth).
		card := markSearchExcluded(stripFeatIDs(rebaseLinks(entry.html, entry.dir, containerDir)))
		out = append(out, line, "", card, "")
		spliced++
		i = sw - 1
	}
	return strings.Join(out, "\n"), spliced
}

// buildLeafCardIndex walks the configured embed-card sections (default Browse)
// collecting every card-able leaf's finished card HTML keyed by its SCC code,
// alongside its docs-relative directory (needed to rebase the card's relative
// links when it's transcluded somewhere else). This was embedItemCards' "Pass
// A" until SC-115 split it out: kitCard (cards.go) also needs this exact
// leaf → card map, to splice a kit's signature-ability leaf card inline on the
// Browse kit index tile — the same finished `.sc-ability` card the kit DETAIL
// page gets via embedItemCards below, just spliced one build step earlier
// (generateIndexPages runs before embedItemCards). Build() (build.go) takes the
// index once and hands the same one to both.
func buildLeafCardIndex(cfg *Config) (map[string]cardEntry, []string) {
	var dirs []string
	for _, s := range embedCardSections(cfg) {
		dir := filepath.Join(cfg.DocsDir, s)
		if _, err := os.Stat(dir); err == nil {
			dirs = append(dirs, dir)
		}
	}

	var errs []string
	cards := map[string]cardEntry{}
	for _, dir := range dirs {
		filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".md") {
				return nil
			}
			data, rErr := os.ReadFile(path)
			if rErr != nil {
				errs = append(errs, fmt.Sprintf("embed read %s: %v", path, rErr))
				return nil
			}
			if scc, entry, ok := leafCard(string(data)); ok {
				if rel, rErr := filepath.Rel(cfg.DocsDir, path); rErr == nil {
					entry.dir = strings.TrimSuffix(filepath.ToSlash(rel), ".md")
				}
				cards[scc] = entry
			}
			return nil
		})
	}
	return cards, errs
}

// embedItemCards is the Build() post-pass. Over the configured sections it
// splices each card-able leaf's finished card (from the precomputed cards
// index — buildLeafCardIndex) into every container page in place, under that
// leaf's {data-scc} heading. Returns the number of container pages rewritten
// plus any errors.
func embedItemCards(cfg *Config, cards map[string]cardEntry) (int, []string) {
	var dirs []string
	for _, s := range embedCardSections(cfg) {
		dir := filepath.Join(cfg.DocsDir, s)
		if _, err := os.Stat(dir); err == nil {
			dirs = append(dirs, dir)
		}
	}

	var errs []string

	// Splice into container pages (those still holding markdown {data-scc}
	// heading markers; leaf cards are HTML and never match).
	count := 0
	for _, dir := range dirs {
		filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".md") {
				return nil
			}
			data, rErr := os.ReadFile(path)
			if rErr != nil {
				errs = append(errs, fmt.Sprintf("embed read %s: %v", path, rErr))
				return nil
			}
			fm, body := splitFrontmatter(string(data))
			if fm == "" || (!strings.Contains(body, `{data-scc="`) && !strings.Contains(body, `{data-sb-inline="`)) {
				return nil
			}
			ownSCC := strings.TrimSpace(parseFrontmatterField(fm, "scc"))
			containerDir := ""
			if rel, rErr := filepath.Rel(cfg.DocsDir, path); rErr == nil {
				containerDir = strings.TrimSuffix(filepath.ToSlash(rel), ".md")
			}
			newBody, n := spliceCards(body, ownSCC, containerDir, cards)
			if n == 0 {
				return nil
			}
			out := "---\n" + fm + "\n---" + newBody
			if wErr := os.WriteFile(path, []byte(out), 0644); wErr != nil {
				errs = append(errs, fmt.Sprintf("embed write %s: %v", path, wErr))
				return nil
			}
			count++
			return nil
		})
	}

	return count, errs
}
