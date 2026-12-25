package site

// Export-source island: carded leaf pages (ability/statblock/featureblock/
// kit/companion/project) get the markdown body they were built from, minus the
// attribute blocks on its headings, stashed in a hidden
// <template class="sc-src"> so the v2 "Copy as Markdown" control
// (sc-export.js) can read it client-side, and so the rule and project index
// cards (cards.go) can read it at build time. <template> content is inert —
// browsers don't render it and the search indexer doesn't see it. SITE-ONLY.
// See workspace docs/superpowers/plans/2026-07-01-p10-card-exports.md.

import (
	"html"
	"regexp"
	"strings"
)

// headingAttrsRe matches a heading line that ends in an attribute block as
// RenderSubtree writes them: data-* pairs and nothing else, so a book's own
// braces and parentheses never match. Any data-* name matches, so that a new
// attribute is dropped too. Group 1 is the heading, group 2 the attributes.
var headingAttrsRe = regexp.MustCompile(`(?m)^(#{1,6} .*?) \{(data-[\w-]+="[^"]*"(?: data-[\w-]+="[^"]*")*)\}$`)

// cleanExportHeadings drops those blocks from md: they are the site's own, and
// only its cards read them. A cost can be recorded nowhere else, so it stays,
// after the name, as the Heroes book prints it: "Name (5 Focus)". The action
// type, subclass and subtype are dropped.
func cleanExportHeadings(md string) string {
	return headingAttrsRe.ReplaceAllStringFunc(md, func(line string) string {
		m := headingAttrsRe.FindStringSubmatch(line)
		if cost := traitCostRe.FindStringSubmatch(m[2]); cost != nil {
			return m[1] + " (" + cost[1] + ")"
		}
		return m[1]
	})
}

// appendSourceTemplate appends the pre-card markdown body to a carded page, with
// its headings cleaned (cleanExportHeadings). The copy is carried in a data-src
// ATTRIBUTE (not element content — python-markdown re-enters raw HTML blocks at
// blank lines and would render the markdown).
// html.EscapeString escapes quotes, so the attribute is safe; newlines are
// legal inside attribute values.
func appendSourceTemplate(carded []byte, origBody string) []byte {
	// Newlines become &#10; so the whole tag stays on ONE line — python-
	// markdown's raw-HTML block detection is line-based and a multi-line
	// attribute lets markdown processing leak back in mid-tag.
	//
	// Even single-line, python-markdown's inline patterns with priority ABOVE
	// its raw-HTML pattern (escape, backtick, reference/link/image) still run
	// across the tag text and rewrite [text](url.md) INSIDE the attribute to
	// <a href="…"> — whose first quote terminates data-src and truncates the
	// copy (SOT-3843, seen live on every statblock). Entity-encode the trigger
	// characters those patterns key on; browsers decode entities in attribute
	// values, so getAttribute still yields the original markdown.
	src := strings.NewReplacer(
		"\n", "&#10;",
		"[", "&#91;",
		"`", "&#96;",
		"\\", "&#92;",
	).Replace(html.EscapeString(strings.TrimSpace(cleanExportHeadings(origBody))))
	out := string(carded)
	out += "\n\n<template class=\"sc-src\" data-fmt=\"md\" data-src=\"" + src + "\"></template>\n"
	return []byte(out)
}

// srcTemplateAttrRe captures the data-src value of a stashed source template.
// The value is escaped by appendSourceTemplate, so it never holds a quote.
var srcTemplateAttrRe = regexp.MustCompile(`<template class="sc-src" data-fmt="md" data-src="([^"]*)"></template>`)

// sourceMarkdown returns the markdown that appendSourceTemplate stashed on a
// carded page body: the pre-card markdown, trimmed, with its headings cleaned.
// ok=false when the body carries no template.
func sourceMarkdown(body string) (string, bool) {
	m := srcTemplateAttrRe.FindStringSubmatch(body)
	if m == nil {
		return "", false
	}
	return html.UnescapeString(m[1]), true
}

// srcTemplateRe matches a stashed source template (appendSourceTemplate) for
// removal when a leaf card is transcluded into a container page — containers
// must not accumulate one hidden source copy per embedded card.
var srcTemplateRe = regexp.MustCompile(`(?s)\n*<template class="sc-src"[^>]*>.*?</template>\n*`)

// dropSourceTemplate strips the sc-src island from card html.
func dropSourceTemplate(s string) string {
	return strings.TrimSpace(srcTemplateRe.ReplaceAllString(s, "\n"))
}
