package site

// High-Fantasy Steel COMPANION statblock adapter. Beastheart companion pages are
// type: statblock (SCC monster.companion.beastheart.statblock/<species>) with the
// stats in frontmatter (SC-390), but the page body is still the book-order render:
// a stat table, then the abilities as ## sections. The gate is therefore the SCC
// code, not the type, and this adapter runs BEFORE the generic statblock page
// (build.go) so that path never claims a companion. The island starts from the
// same frontmatter-driven builder as monster statblocks (statblock_page.go); this
// file overrides only what differs for a companion: abilities come from the ##
// sections, the meta block's 4th cell is Skills, and the links the link-free
// frontmatter lacks come back from the body text above the first ##. The card
// renders on the companion's own page (replacing the raw table) and as the
// .sb-prev preview on the index. The advancement-features section (## …
// {data-scc=…advancement-features…}) is left verbatim — its card quality is a
// separate task. SITE-ONLY: shared data repos untouched. Link targets stay raw in
// the island and resolve at render (richSb), like monster statblocks.

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// strip an attr_list suffix from a heading: "Pounce {data-scc=…}" → "Pounce".
var companionAttrRe = regexp.MustCompile(`\s*\{[^}]*\}\s*$`)

// buildCompanionStatblockIsland maps a companion page (frontmatter +
// base-region body) onto the shared sbIsland. Overrides on buildStatblockIsland:
// no kind-noun eyebrow, abilities from the ## sections, and the meta block's
// Captain slot carries Skills. Skills and Immunity are the two values the book
// links, so they are relinked from the body above the first ## section.
func buildCompanionStatblockIsland(fm, baseBody string) sbIsland {
	preamble, _, _ := strings.Cut("\n"+baseBody, "\n## ")
	d := buildStatblockIsland(fm, baseBody)
	d.KindNoun = ""
	d.Meta.Immunity = relinkFromPreamble(d.Meta.Immunity, preamble)
	d.Meta.Captain = sbCaptain{
		Label: "Skills",
		Value: relinkFromPreamble(joinOrDash(parseFrontmatterList(fm, "skills")), preamble),
	}
	d.Features = companionFeatures(baseBody)
	return d
}

// relinkFromPreamble puts markdown links back into a link-free value: for each
// link in preamble, the first whole-word, not-yet-linked occurrence of the
// link's text in value is wrapped in that link.
func relinkFromPreamble(value, preamble string) string {
	done := map[string]bool{}
	for _, m := range mdLinkRe.FindAllStringSubmatch(preamble, -1) {
		link, text := m[0], m[1]
		if text == "" || done[text] {
			continue
		}
		done[text] = true
		linked := mdLinkRe.FindAllStringIndex(value, -1)
		for from := 0; ; {
			i := strings.Index(value[from:], text)
			if i < 0 {
				break
			}
			start := from + i
			end := start + len(text)
			if isWholeWord(value, start, end) && !overlapsAny(linked, start, end) {
				value = value[:start] + link + value[end:]
				break
			}
			from = start + 1
		}
	}
	return value
}

// isWholeWord reports whether s[start:end] has no letter or digit on either side.
func isWholeWord(s string, start, end int) bool {
	before, _ := utf8.DecodeLastRuneInString(s[:start])
	after, _ := utf8.DecodeRuneInString(s[end:])
	isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	return !isWord(before) && !isWord(after)
}

// overlapsAny reports whether [start,end) intersects any of the index spans.
func overlapsAny(spans [][]int, start, end int) bool {
	for _, sp := range spans {
		if start < sp[1] && end > sp[0] {
			return true
		}
	}
	return false
}

// companionFeatures splits the base region into its ability ## sections (the caller
// passes a body already trimmed at the advancement-features boundary) and parses
// each into an sbFeature. It reuses parseStatblockIslandFeature by synthesizing the
// title line it expects ("• **Name**"), so all the spec-table / Effect / Spend /
// passive logic is shared with monster statblocks — no duplicate feature parsing.
func companionFeatures(baseBody string) []sbFeature {
	var out []sbFeature
	for _, sec := range companionAbilitySections(baseBody) {
		block := "• **" + sec.name + "**\n\n" + sec.body
		if f, ok := parseStatblockIslandFeature(block); ok {
			out = append(out, f)
		}
	}
	return out
}

type companionSection struct {
	name string
	body string
}

// companionAbilitySections returns each "## Heading … body" section in document
// order, heading text stripped of any {attr_list} suffix. Content before the first
// ## (the stat table) is ignored.
func companionAbilitySections(body string) []companionSection {
	var secs []companionSection
	var cur *companionSection
	var buf []string
	flush := func() {
		if cur != nil {
			cur.body = strings.TrimSpace(strings.Join(buf, "\n"))
			secs = append(secs, *cur)
		}
		buf = nil
	}
	for _, line := range strings.Split(body, "\n") {
		if h, ok := strings.CutPrefix(strings.TrimSpace(line), "## "); ok {
			flush()
			name := strings.TrimSpace(companionAttrRe.ReplaceAllString(h, ""))
			cur = &companionSection{name: name}
			continue
		}
		if cur != nil {
			buf = append(buf, line)
		}
	}
	flush()
	return secs
}

// companionStatblockCache maps a companion's scc → its parsed sbIsland, populated
// at leaf-transform time (buildCompanionStatblockPage). The index pass
// (buildAdvancementPairContent) reads the leaf AFTER buildSection has rewritten its
// body to .sb-wrap HTML — both the stat table (where the links come from) and the
// ## ability sections are gone by then — so unlike monster previews (stats live in
// frontmatter; only features are cached) companions must cache the WHOLE island.
// Build-scoped: reset in Build().
var companionStatblockCache = map[string]sbIsland{}

// companionMarker identifies a companion BASE statblock page by its scc segment.
const companionMarker = "monster.companion.beastheart.statblock"

// splitCompanionAdvancement splits a companion body into (baseRegion, advancement).
// The advancement region starts at the first "## …" heading whose attr_list carries
// an "advancement-features" scc; advancement is "" when there is none.
func splitCompanionAdvancement(body string) (base, advancement string) {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "## ") && strings.Contains(t, "advancement-features") {
			return strings.Join(lines[:i], "\n"), strings.Join(lines[i:], "\n")
		}
	}
	return body, ""
}

// buildCompanionStatblockPage rewrites a companion page body into the
// build-time .sb-wrap card (replacing the raw stat table + ability sections),
// keeping the advancement-features section verbatim below it. Returns (data, false)
// for any non-companion page so the caller writes it unchanged. Caches the island
// by scc for the index pass. injectH1 (next in buildSection) prepends "# Name".
func buildCompanionStatblockPage(data []byte) ([]byte, bool) {
	fm, body := splitFrontmatter(string(data))
	scc := strings.TrimSpace(parseFrontmatterField(fm, "scc"))
	if !strings.Contains(scc, companionMarker) {
		return data, false
	}
	base, advancement := splitCompanionAdvancement(body)
	island := buildCompanionStatblockIsland(fm, base)
	if scc != "" {
		companionStatblockCache[scc] = island
	}
	card := renderStatblockCard(island)
	out := "---\n" + fm + "\n---\n\n" + card
	if strings.TrimSpace(advancement) != "" {
		out += "\n\n" + strings.TrimSpace(advancement) + "\n"
	}
	return []byte(out), true
}
