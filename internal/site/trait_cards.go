package site

// High-fantasy steel TRAIT / FEATURE cards — the illuminated "codex niche".
//
// Where ability_cards.go renders an ability/trait page as the raised `.sc-ability`
// plate, this renders a `type: trait` page as the flat, recessed `.sc-trait`
// niche: a colored left spine + embossed feature heading wrapping prose, lists,
// lead-ins, and — recursively — NESTED abilities and NESTED sub-traits.
//
// The page body is a book-faithful subtree render (RenderSubtree), so the trait's
// children arrive as a flat run of markdown headings (H2..H6) carrying
// `{data-scc="…"}` attrs (plus data-cost / data-subclass / data-action-type /
// data-subtype where the child has them): a `feature.ability.*` scc marks a
// nested ability, any other (or none) marks a nested sub-trait. We rebuild that
// heading tree by level and render each node — abilities via renderAbilityCard
// (reused, `ops`-free), sub-traits via renderTraitNode (recursive). Styled by
// docs/stylesheets/steel-traits.css. SITE-ONLY, like ability_cards.go.

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/SteelCompendium/steel-etl/internal/content"
)

var (
	// a markdown heading line, with optional trailing {…attr_list…}
	traitHeadRe     = regexp.MustCompile(`(?m)^(#{1,6})[ \t]+(.+?)[ \t]*(?:\{([^}]*)\})?[ \t]*$`)
	traitSCCRe      = regexp.MustCompile(`data-scc="([^"]+)"`)
	traitCostRe     = regexp.MustCompile(`data-cost="([^"]+)"`)
	traitSubclassRe = regexp.MustCompile(`data-subclass="([^"]+)"`)
	traitActionRe   = regexp.MustCompile(`data-action-type="([^"]+)"`)
	traitSubtypeRe  = regexp.MustCompile(`data-subtype="([^"]+)"`)
	// a **Benefit:** / **Drawback:** lead-labeled paragraph → titled segment
	segLabelRe = regexp.MustCompile(`(?is)^\*\*\s*(benefit|drawback)s?\s*:?\s*\*\*\s*(.+)$`)
	// a markdown table's header-separator row: only | : - and spaces
	tableSepRe = regexp.MustCompile(`^[|:\- ]+$`)
	// a <br> escaped by html.EscapeString — the one inline HTML tag body prose
	// legitimately carries (value-over-label statblock grid cells)
	escapedBrRe = regexp.MustCompile(`(?i)&lt;br\s*/?&gt;`)
)

// traitInline renders the inline markdown trait prose carries — **bold**,
// *italic*, and [text](url) links — mirroring the JS rich() contract. It is the
// ability card's richInline plus one thing: an escaped <br> becomes a real one.
func traitInline(s string) string {
	s = html.EscapeString(s)
	s = escapedBrRe.ReplaceAllString(s, "<br>")
	s = mdBoldRe.ReplaceAllString(s, "<b>$1</b>")
	s = mdItalicRe.ReplaceAllString(s, "<em>$1</em>")
	s = mdLinkRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := mdLinkRe.FindStringSubmatch(m)
		return fmt.Sprintf(`<a href="%s">%s</a>`, cardHref(sub[2]), sub[1])
	})
	return s
}

// traitNode is one heading in the rebuilt subtree: an ability leaf or a
// (recursive) sub-trait. content is the raw markdown between this heading and its
// first child (the node's own prose/lists); children are deeper headings.
type traitNode struct {
	level      int
	name       string
	cost       string // trailing parenthetical point cost, e.g. "1 Point" (else "")
	scc        string
	subclass   string
	actionType string // the @action annotation (else "": read the spec table)
	subtype    string // the @subtype annotation, e.g. "signature" (else "")
	isAbility  bool
	content    string
	children   []*traitNode
}

// traitGlyph is the DrawSteelGlyphs codepoint for the trait crest — a
// PLACEHOLDER (mirrors ACTIONS.trait.glyph in steel-feature-browser.js), swapped
// here in one place when the official trait glyph lands.
const traitGlyph = "*"

// traitCrest renders the steel-shield crest shared by full + preview trait cards
// (the glyph is tinted with the trait accent via CSS).
func traitCrest() string {
	return `<span class="sc-crest sc-trait__crest"><span class="sc-trait__glyph">` + traitGlyph + "</span></span>\n"
}

// renderTraitCard builds the contiguous (no blank-line) `.sc-trait` HTML for a
// `type: trait` page so md_in_html passes it through verbatim.
func renderTraitCard(fm, body string) string {
	name := strings.TrimSpace(displayName(fm))
	if name == "" {
		name = "Trait"
	}
	noun := featureNoun(parseFrontmatterField(fm, "type"))
	origin := traitOrigin(fm)
	level := strings.TrimSpace(parseFrontmatterField(fm, "level"))
	if level == "" {
		if m := sccLevelRe.FindStringSubmatch(parseFrontmatterField(fm, "scc")); m != nil {
			level = m[1]
		}
	}
	cost := strings.TrimSpace(parseFrontmatterField(fm, "cost"))

	intro, children := parseTraitTree(body)

	prefix := traitSource(fm)
	bodyHTML, leadProse := renderTraitBody(intro, children, prefix)

	cls := "sc-trait sc-trait--crest"
	if leadProse {
		cls += " sc-trait--lead" // engraved drop-cap on the opening paragraph
	}
	// A root whose child is itself a COLLECTION (≥2 children) is a section-scale
	// wrapper (an ancestry's "X Traits" subtree, a class's "X Abilities" list),
	// not a card: the panel spans thousands of pixels, invisible except its 3px
	// act spine — which reads as a stray purple line down the page gutter
	// (SC-84). sc-trait--section lets the CSS drop the panel chrome; the crested
	// header stays. Leaves and "choose one" cards whose options carry a single
	// grant each (children but no collection child) keep the panel.
	for _, c := range children {
		if len(c.children) >= 2 {
			cls += " sc-trait--section"
			break
		}
	}

	// Stash the sub-feature count (and single-grant phrase) on the root so the
	// index preview can show "N options" / "Grants the X maneuver" without
	// re-parsing the rendered tree.
	return wrapTraitSection(cls, traitFeatureAttrs(children), traitCrest(), noun, origin, name, level, cost, bodyHTML)
}

// renderTraitNode renders a nested sub-trait (no crest, no drop cap; its level pill
// is derived from the scc). It carries the full eyebrow (inherited prefix + its own
// subclass) when it has a subclass, else stays eyebrow-less. Recurses through children.
func renderTraitNode(n *traitNode, prefix string) string {
	intro, _ := parseTraitTree(n.content) // sub-headings already split into n.children
	bodyHTML, _ := renderTraitBody(intro, n.children, prefix)
	level := ""
	if m := sccLevelRe.FindStringSubmatch(n.scc); m != nil {
		level = m[1]
	}
	// Nested sub-traits carry no kind-noun (the parent card already declares it);
	// they show only their own provenance refinement (origin) when they have a subclass.
	origin := subclassOrigin(prefix, n.subclass)
	return wrapTraitSection("sc-trait", "", "", "", origin, strings.TrimSpace(n.name), level, n.cost, bodyHTML)
}

// subclassOrigin builds a nested node's left-deck "<prefix> · <Subclass>" from the
// parent's source prefix (class/ancestry/kit, via traitSource) and the node's own
// subclass slug. Returns "" when the node has no subclass: a nested node only shows
// a deck to refine the parent's provenance with its own subclass, never to repeat
// it. Crucially the parent's subclass is never assumed — a "choose one ability
// according to your subclass" container carries no subclass of its own, yet each
// child ability/sub-trait belongs to a specific one (stamped as data-subclass).
func subclassOrigin(prefix, subclass string) string {
	if subclass == "" {
		return ""
	}
	sub := titleCase(strings.ReplaceAll(subclass, "-", " "))
	if prefix != "" {
		return prefix + " · " + sub
	}
	return sub
}

// traitFeatureAttrs returns the data-* attributes describing a trait's direct
// sub-features (its choice/option headings): data-sub="N" always, plus
// data-grant="the <Name> <action>" when it grants exactly one ability.
func traitFeatureAttrs(children []*traitNode) string {
	if len(children) == 0 {
		return ""
	}
	attrs := fmt.Sprintf(" data-sub=\"%d\"", len(children))
	if len(children) == 1 && children[0].isAbility {
		attrs += fmt.Sprintf(" data-grant=\"%s\"", html.EscapeString(singleGrantPhrase(children[0])))
	}
	return attrs
}

// singleGrantPhrase builds "the <Name> <action-type>" for a trait that grants a
// single ability. The action is the ability's data-action-type stamp, else the one
// in its 2×2 spec table.
func singleGrantPhrase(child *traitNode) string {
	act := child.actionType
	if act == "" {
		for _, p := range paraSplitRe.Split(child.content, -1) {
			if strings.HasPrefix(strings.TrimSpace(p), "|") {
				_, act, _, _ = parseAbilityTable(p)
				break
			}
		}
	}
	label := "ability"
	if act != "" {
		label = strings.ToLower(actionInfo(act, "ability").label)
	}
	return "the " + strings.TrimSpace(child.name) + " " + label
}

// wrapTraitSection assembles one <section class="sc-trait …"> with header +
// body, as a single contiguous block (no blank lines). attrs are extra section
// attributes (e.g. data-sub); crest is the optional crest HTML.
func wrapTraitSection(cls, attrs, crest, noun, origin, name, level, cost, bodyHTML string) string {
	levelChip := ""
	if strings.TrimSpace(level) != "" {
		levelChip = "Level " + html.EscapeString(level)
	}
	head := renderCardHead(cardHeadSlots{
		Crest:        crest,
		LeftEyebrow:  hLine(html.EscapeString(noun)),
		LeftPrimary:  hLine(html.EscapeString(name)),
		LeftDeck:     hLine(html.EscapeString(origin)),
		RightEyebrow: hChip(levelChip),
		RightPrimary: hMini(html.EscapeString(strings.TrimSpace(cost))),
	})
	var b strings.Builder
	fmt.Fprintf(&b, "<section class=\"%s\" data-action=\"trait\"%s>\n", cls, attrs)
	b.WriteString(head)
	b.WriteString("\n<div class=\"sc-trait__body\">\n")
	b.WriteString(bodyHTML)
	b.WriteString("</div>\n")
	b.WriteString("</section>\n")
	return b.String()
}

// renderTraitBody renders a node's own intro blocks, then (if any) its children
// wrapped in a single .sc-trait__nest rail. Returns leadProse=true when the first
// intro block is plain prose (eligible for the drop cap).
func renderTraitBody(intro string, children []*traitNode, prefix string) (body string, leadProse bool) {
	var b strings.Builder
	first := true

	blocks := paraSplitRe.Split(intro, -1)
	for i := 0; i < len(blocks); i++ {
		tp := strings.TrimSpace(blocks[i])
		if tp == "" {
			continue
		}
		kind := classifyTraitBlock(tp)
		if kind == "list" {
			// Coalesce the blocks a markdown list was blank-line-split into: a
			// blank line between items makes the list loose (it does not start a
			// second list), and a 4-space-indented block is a continuation
			// paragraph of the item above it.
			parts := []string{tp}
			for j := i + 1; j < len(blocks); j++ {
				nt := strings.TrimSpace(blocks[j])
				if nt == "" {
					continue
				}
				if isIndentedBlock(blocks[j]) {
					parts = append(parts, blocks[j])
				} else if classifyTraitBlock(nt) == "list" {
					parts = append(parts, nt)
				} else {
					break
				}
				i = j
			}
			b.WriteString(renderTraitList(strings.Join(parts, "\n\n")))
			first = false
			continue
		}
		switch kind {
		case "flavor":
			fmt.Fprintf(&b, "<p class=\"sc-trait__flavor\">%s</p>\n", traitInline(strings.Trim(tp, "*")))
		case "tiers":
			var t [3]string
			parseTiers(tp, &t)
			b.WriteString(tierPanelHTML("", "", t, traitInline))
		case "table":
			b.WriteString(renderTraitTable(tp))
		case "callout":
			b.WriteString(renderTraitCallout(tp))
		case "leadin":
			fmt.Fprintf(&b, "<p class=\"sc-trait__leadin\"><span class=\"sc-trait__dia\"></span>%s</p>\n", traitInline(collapseLines(tp)))
		case "benefit", "drawback":
			b.WriteString(renderTraitSegment(tp))
		default: // text
			if first {
				leadProse = true
			}
			fmt.Fprintf(&b, "<p>%s</p>\n", traitInline(collapseLines(tp)))
		}
		first = false
	}

	if len(children) > 0 {
		b.WriteString("<div class=\"sc-trait__nest\">\n")
		for _, c := range children {
			if c.isAbility {
				// A nested ability is rendered from synthesized frontmatter (it has no
				// class/subclass of its own), so pass the provenance explicitly: the
				// parent's source prefix + the ability's own subclass (data-subclass).
				b.WriteString(renderAbilityCard(synthAbilityFM(c), c.content, subclassOrigin(prefix, c.subclass)))
			} else {
				b.WriteString(renderTraitNode(c, prefix))
			}
		}
		b.WriteString("</div>\n")
	}
	return b.String(), leadProse
}

// classifyTraitBlock buckets one intro paragraph block.
func classifyTraitBlock(tp string) string {
	switch {
	case isCalloutBlock(tp):
		return "callout"
	case isItalicPara(tp):
		return "flavor"
	case isTableBlock(tp):
		return "table"
	case isTierListBlock(tp):
		return "tiers"
	case isListBlock(tp):
		return "list"
	case segLabelRe.MatchString(tp):
		if strings.HasPrefix(strings.ToLower(strings.TrimLeft(tp, "* ")), "drawback") {
			return "drawback"
		}
		return "benefit"
	case isTraitLeadin(tp):
		return "leadin"
	default:
		return "text"
	}
}

// calloutTitleRe pulls the bold title from a callout's first de-quoted line.
var calloutTitleRe = regexp.MustCompile(`^\*\*(.+?)\*\*$`)

// isCalloutBlock reports whether a body block is a sidebar: a `@type: callout`
// annotation comment followed by its blockquote (the comment is the first
// non-blank line), or an untagged blockquote (every non-blank line starts with
// `>`). An untagged one is never stripped, so it shows like `@owner: self`.
func isCalloutBlock(tp string) bool {
	quoted := false
	for _, ln := range strings.Split(tp, "\n") {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		if !quoted && content.IsCalloutComment(t) {
			return true
		}
		if !strings.HasPrefix(t, ">") {
			return false
		}
		quoted = true
	}
	return quoted
}

// renderTraitCallout renders a sidebar block (tagged callout or untagged
// blockquote) as a recessed `.sc-callout` aside. It drops the annotation comment
// if there is one, strips the leading `>` blockquote markers, takes an opening
// **bold** paragraph as the title, and renders the remaining blocks (paragraphs +
// bullet lists) as the aside body — so the content reads as a proper sidebar
// instead of leaking comment/quote markers as escaped text.
func renderTraitCallout(block string) string {
	// Drop the annotation comment line(s); de-blockquote the remainder.
	var md []string
	for _, ln := range strings.Split(block, "\n") {
		t := strings.TrimSpace(ln)
		if content.IsCalloutComment(t) {
			continue
		}
		t = strings.TrimPrefix(t, ">")
		t = strings.TrimPrefix(t, " ")
		md = append(md, t)
	}
	body := strings.TrimSpace(strings.Join(md, "\n"))

	var title string
	var rest []string
	titleTaken := false
	for _, blk := range paraSplitRe.Split(body, -1) {
		tb := strings.TrimSpace(blk)
		if tb == "" {
			continue
		}
		if !titleTaken {
			titleTaken = true
			if m := calloutTitleRe.FindStringSubmatch(tb); m != nil {
				title = m[1]
				continue
			}
		}
		rest = append(rest, tb)
	}

	var b strings.Builder
	b.WriteString("<aside class=\"sc-callout\" data-action=\"callout\">\n")
	if title != "" {
		// The title is a flex row: the inner span keeps a linked title one item, so
		// the row's gap falls only after the diamond.
		b.WriteString("<div class=\"sc-callout__title\"><span class=\"sc-callout__dia\"></span><span>" + traitInline(title) + "</span></div>\n")
	}
	b.WriteString("<div class=\"sc-callout__body\">\n")
	for _, blk := range rest {
		if isListBlock(blk) {
			b.WriteString(renderTraitList(blk))
		} else {
			b.WriteString("<p>" + traitInline(collapseLines(blk)) + "</p>\n")
		}
	}
	b.WriteString("</div>\n</aside>\n")
	return b.String()
}

// isTraitLeadin reports whether a prose paragraph is the "You gain the following
// ability:" run-in that introduces a nested block.
func isTraitLeadin(tp string) bool {
	t := strings.TrimRight(tp, " \t")
	if strings.HasSuffix(t, ":") {
		return true
	}
	low := strings.ToLower(t)
	return strings.Contains(low, "following") &&
		(strings.Contains(low, "abilit") || strings.Contains(low, "trait") || strings.Contains(low, "benefit"))
}

// isTableBlock reports whether a block is a pipe table: a leading "|" row
// followed by a "|---|---|" header-separator row.
func isTableBlock(tp string) bool {
	lines := strings.Split(tp, "\n")
	if len(lines) < 2 || !strings.HasPrefix(strings.TrimSpace(lines[0]), "|") {
		return false
	}
	return isTableSepLine(strings.TrimSpace(lines[1]))
}

func isTableSepLine(t string) bool {
	return strings.Contains(t, "-") && tableSepRe.MatchString(t)
}

// renderTraitTable renders a markdown pipe table as a real HTML <table> (the
// first row is the header; the |---| separator is dropped). Cells carry rich
// inline markdown — links resolve through traitInline like the rest of the body.
func renderTraitTable(block string) string {
	var rows [][]string
	for _, ln := range strings.Split(block, "\n") {
		t := strings.TrimSpace(ln)
		if !strings.HasPrefix(t, "|") || isTableSepLine(t) {
			continue
		}
		rows = append(rows, splitRow(t))
	}
	if len(rows) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("<table><thead><tr>")
	for _, c := range rows[0] {
		sb.WriteString("<th>" + traitInline(c) + "</th>")
	}
	sb.WriteString("</tr></thead><tbody>")
	for _, r := range rows[1:] {
		sb.WriteString("<tr>")
		for _, c := range r {
			sb.WriteString("<td>" + traitInline(c) + "</td>")
		}
		sb.WriteString("</tr>")
	}
	sb.WriteString("</tbody></table>\n")
	return sb.String()
}

// renderTraitList renders a "- …" / "* …" bullet block as a <ul>. Blank lines
// between items are allowed (a loose list stays one <ul>); an indented
// continuation paragraph renders as a <p> inside the item above it.
func renderTraitList(block string) string {
	var items [][]string // one entry per <li>, holding its paragraph(s)
	var para []string    // lines of the paragraph being accumulated
	flush := func() {
		if len(para) > 0 && len(items) > 0 {
			last := len(items) - 1
			items[last] = append(items[last], strings.Join(para, " "))
		}
		para = nil
	}
	for _, ln := range strings.Split(block, "\n") {
		t := strings.TrimSpace(ln)
		switch {
		case t == "":
			flush()
		case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* "):
			flush()
			items = append(items, nil)
			para = []string{strings.TrimSpace(t[1:])}
		default:
			para = append(para, t)
		}
	}
	flush()

	var sb strings.Builder
	sb.WriteString("<ul>")
	for _, paras := range items {
		if len(paras) == 1 {
			sb.WriteString("<li>" + traitInline(paras[0]) + "</li>")
			continue
		}
		sb.WriteString("<li>")
		for _, p := range paras {
			sb.WriteString("<p>" + traitInline(p) + "</p>")
		}
		sb.WriteString("</li>")
	}
	sb.WriteString("</ul>\n")
	return sb.String()
}

// isIndentedBlock reports whether every non-empty line of a block is indented
// by 4+ spaces or a tab — a continuation paragraph of a preceding list item.
func isIndentedBlock(block string) bool {
	any := false
	for _, ln := range strings.Split(block, "\n") {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		if !strings.HasPrefix(ln, "    ") && !strings.HasPrefix(ln, "\t") {
			return false
		}
		any = true
	}
	return any
}

// renderTraitSegment renders a **Benefit:**/**Drawback:** paragraph as a titled
// mini-panel with the matching tone tag.
func renderTraitSegment(tp string) string {
	m := segLabelRe.FindStringSubmatch(tp)
	label, tone := "Benefit", "benefit"
	if strings.EqualFold(strings.TrimSpace(m[1]), "drawback") {
		label, tone = "Drawback", "drawback"
	}
	return fmt.Sprintf(
		"<div class=\"sc-trait__seg\" data-tone=\"%s\"><div class=\"sc-trait__seg-head\"><span class=\"sc-trait__dia\"></span><span class=\"tag\">%s</span></div><div class=\"sc-trait__seg-body\"><p>%s</p></div></div>\n",
		tone, label, traitInline(collapseLines(m[2])))
}

// synthAbilityFM builds minimal frontmatter for a nested ability parsed from a
// heading (renderAbilityCard reads name/type/cost/level/action type/subtype here;
// power roll comes from the body, as does the action type of a node with no
// data-action-type stamp). The node's cost (RenderSubtree stamps it as data-cost,
// e.g. "5 Focus"), subtype (data-subtype; "signature" is the cost badge of a node
// with no cost) and level (the level-N segment of its scc, mirroring
// renderTraitNode) are carried through so the nested card surfaces the same
// right-rail slots its standalone page does.
func synthAbilityFM(n *traitNode) string {
	fm := "name: " + n.name + "\ntype: ability"
	if cost := strings.TrimSpace(n.cost); cost != "" {
		fm += "\ncost: " + cost
	}
	if n.actionType != "" {
		fm += "\naction_type: " + n.actionType
	}
	if m := sccLevelRe.FindStringSubmatch(n.scc); m != nil {
		fm += "\nlevel: " + m[1]
	}
	if n.subtype != "" {
		fm += "\nsubtype: " + n.subtype
	}
	return fm
}

// featureNoun is the eyebrow noun for a card that renders in the recessed
// .sc-trait niche. That visual is shared by real ancestry/monster traits and by
// plain class features, but the LABEL must reflect the actual frontmatter type:
// "Trait" only for type: trait (the narrowed taxonomy — ancestry + monster
// passives), "Feature" for everything else (the plain feature umbrella).
func featureNoun(featureType string) string {
	if strings.TrimSpace(featureType) == "trait" {
		return "Trait"
	}
	return "Feature"
}

// traitSource is the bare provenance source (class/ancestry/kit + a feature_source
// qualifier like "circle"), Title-cased, with NO feature-noun and NO subclass. It
// is the prefix nested sub-traits inherit and append their own subclass to.
func traitSource(fm string) string {
	source := ""
	for _, key := range []string{"class", "ancestry", "kit"} {
		if v := strings.TrimSpace(parseFrontmatterField(fm, key)); v != "" {
			source = titleCase(strings.ReplaceAll(v, "-", " "))
			break
		}
	}
	// feature_source qualifier: "circle" → "<Class> Circle". The "summoner" base
	// track (and absence) keeps the bare "<Class>". Forward-compatible with Phase-2
	// "circle-of-<name>" slugs (title-cased the same way).
	if fs := strings.TrimSpace(parseFrontmatterField(fm, "feature_source")); fs != "" && fs != "summoner" && source != "" {
		source = strings.TrimSpace(source + " " + titleCase(strings.ReplaceAll(fs, "-", " ")))
	}
	return source
}

// traitOrigin is the left-deck provenance "<Source> · <subclass>" (subclass
// appended only when present). The kind-noun lives in the left-eyebrow and the
// level in the right-eyebrow, so neither is duplicated here.
func traitOrigin(fm string) string {
	src := traitSource(fm)
	if sub := strings.TrimSpace(parseFrontmatterField(fm, "subclass")); sub != "" {
		if src != "" {
			return src + " · " + titleCase(strings.ReplaceAll(sub, "-", " "))
		}
		return titleCase(strings.ReplaceAll(sub, "-", " "))
	}
	return src
}

var sccLevelRe = regexp.MustCompile(`level-(\d+)`)

// parseTraitTree splits a trait page body into the leading intro markdown (before
// the first heading) and the heading subtree rebuilt by level.
func parseTraitTree(body string) (intro string, roots []*traitNode) {
	locs := traitHeadRe.FindAllStringSubmatchIndex(body, -1)
	if len(locs) == 0 {
		return strings.TrimSpace(body), nil
	}
	intro = strings.TrimSpace(body[:locs[0][0]])

	// flat list of headings with their content spans (heading end → next heading)
	var flat []*traitNode
	for i, loc := range locs {
		level := loc[3] - loc[2] // length of the leading '#' run
		name, cost := content.SplitCostSuffix(strings.TrimSpace(body[loc[4]:loc[5]]))
		scc := ""
		sub := ""
		act := ""
		subtype := ""
		if loc[6] >= 0 {
			attrs := body[loc[6]:loc[7]]
			if m := traitSCCRe.FindStringSubmatch(attrs); m != nil {
				scc = m[1]
			}
			// RenderSubtree strips "(N Point)" from the heading text and re-stamps
			// it as data-cost (the name span above has none on embedded renders).
			if m := traitCostRe.FindStringSubmatch(attrs); m != nil {
				cost = m[1]
			}
			if m := traitSubclassRe.FindStringSubmatch(attrs); m != nil {
				sub = m[1]
			}
			if m := traitActionRe.FindStringSubmatch(attrs); m != nil {
				act = m[1]
			}
			if m := traitSubtypeRe.FindStringSubmatch(attrs); m != nil {
				subtype = m[1]
			}
		}
		contentStart := loc[1]
		contentEnd := len(body)
		if i+1 < len(locs) {
			contentEnd = locs[i+1][0]
		}
		flat = append(flat, &traitNode{
			level:      level,
			name:       name,
			cost:       cost,
			scc:        scc,
			subclass:   sub,
			actionType: act,
			subtype:    subtype,
			isAbility:  strings.Contains(scc, "feature.ability."),
			content:    strings.TrimSpace(body[contentStart:contentEnd]),
		})
	}

	// rebuild the tree by level using a stack of open ancestors
	var stack []*traitNode
	for _, n := range flat {
		for len(stack) > 0 && stack[len(stack)-1].level >= n.level {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, n)
		} else {
			top := stack[len(stack)-1]
			top.children = append(top.children, n)
		}
		stack = append(stack, n)
	}
	return intro, roots
}
