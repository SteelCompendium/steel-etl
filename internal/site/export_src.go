package site

// Export-source island: carded leaf pages (ability/statblock/featureblock/
// kit/companion/project) get their ORIGINAL markdown body stashed in a hidden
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

// appendSourceTemplate appends the pre-card markdown body to a carded page,
// carried in a data-src ATTRIBUTE (not element content — python-markdown
// re-enters raw HTML blocks at blank lines and would render the markdown).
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
	).Replace(html.EscapeString(strings.TrimSpace(origBody)))
	out := string(carded)
	out += "\n\n<template class=\"sc-src\" data-fmt=\"md\" data-src=\"" + src + "\"></template>\n"
	return []byte(out)
}

// srcTemplateAttrRe captures the data-src value of a stashed source template.
// The value is escaped by appendSourceTemplate, so it never holds a quote.
var srcTemplateAttrRe = regexp.MustCompile(`<template class="sc-src" data-fmt="md" data-src="([^"]*)"></template>`)

// sourceMarkdown is the inverse of appendSourceTemplate: it returns the
// pre-card markdown (trimmed) stashed on a carded page body. ok=false when the
// body carries no template.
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
