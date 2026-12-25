package site

import (
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/content"
	"github.com/SteelCompendium/steel-etl/internal/parser"
)

func TestAppendSourceTemplate(t *testing.T) {
	carded := []byte("---\nname: X\n---\n\n<article class=\"sc-ability\">card</article>")
	out := string(appendSourceTemplate(carded, "# X\n\n**Melee \"quoted\"** & <b>bold</b>\n"))
	if !strings.Contains(out, `<template class="sc-src" data-fmt="md" data-src="`) {
		t.Fatal("template missing")
	}
	if !strings.Contains(out, "&lt;b&gt;bold&lt;/b&gt;") {
		t.Error("body must be HTML-escaped")
	}
	if !strings.Contains(out, "&amp;") {
		t.Error("ampersand must be escaped")
	}
	if !strings.Contains(out, "&#34;quoted&#34;") {
		t.Error("quotes must be escaped (attribute safety)")
	}
	if strings.Contains(out, "# X\n") {
		t.Error("newlines must be encoded (&#10;) so the tag stays single-line")
	}
	if !strings.Contains(out, "&#10;") {
		t.Error("expected &#10; newline encoding")
	}
	out2 := string(appendSourceTemplate(carded, "see [rules](../rule/x.md) and `code` plus a \\* literal\n"))
	for _, bad := range []string{"[", "`", "\\"} {
		if strings.Contains(strings.SplitN(out2, "<template", 2)[1], bad) {
			t.Errorf("%q must be entity-encoded in data-src (python-markdown link/backtick/escape patterns outrank raw-HTML and mangle the attribute)", bad)
		}
	}
	if !strings.Contains(out2, "&#91;rules&#93;") && !strings.Contains(out2, "&#91;rules]") {
		t.Error("link brackets not encoded")
	}
	if !strings.HasSuffix(strings.TrimRight(out, "\n"), "</template>") {
		t.Error("template must be appended at the end")
	}
	if strings.Index(out, "sc-ability") > strings.Index(out, "sc-src") {
		t.Error("template must come after the card")
	}
}

func TestDropSourceTemplate(t *testing.T) {
	in := "<article class=\"sc-ability\">card</article>\n\n<template class=\"sc-src\" data-fmt=\"md\" data-src=\"# X&#10;body\"></template>\n"
	out := dropSourceTemplate(in)
	if strings.Contains(out, "sc-src") {
		t.Errorf("template not stripped: %q", out)
	}
	if !strings.Contains(out, "sc-ability") {
		t.Errorf("card lost: %q", out)
	}
}

func TestSourceMarkdownRoundTrip(t *testing.T) {
	body := "**Label:** [link](../x.md#a) with \"quotes\", 'apostrophes' and `code`.\n\n" +
		"A back\\slash, \\* escape, <b>tags</b>, & and a literal &#10; entity.\n| a | b |"
	carded := appendSourceTemplate([]byte("---\nname: X\n---\n\n<article>card</article>"), "\n"+body+"\n")
	_, page := splitFrontmatter(string(carded))
	if got, ok := sourceMarkdown(page); !ok || got != body {
		t.Errorf("sourceMarkdown = %q, %v; want %q", got, ok, body)
	}
	if _, ok := sourceMarkdown("Plain markdown."); ok {
		t.Error("found a template in a body without one")
	}
}

// storedCopy returns the markdown that a carded page built from body offers to
// "Copy as Markdown".
func storedCopy(t *testing.T, body string) string {
	t.Helper()
	carded := appendSourceTemplate([]byte("---\nname: X\n---\n\n<article>card</article>"), body)
	_, page := splitFrontmatter(string(carded))
	got, ok := sourceMarkdown(page)
	if !ok {
		t.Fatal("no stored copy")
	}
	return got
}

func TestSourceTemplateCleansHeadings(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{
			"only a code",
			`## This One's Yours {data-scc="mcdm.beastheart.v1/feature.ability.beastheart.level-2/this-ones-yours"}`,
			"## This One's Yours",
		},
		{
			"cost among other attributes",
			`## Trinity of Trickery {data-scc="mcdm.heroes.v1/x" data-cost="9 Wrath" data-subclass="trickery"}`,
			"## Trinity of Trickery (9 Wrath)",
		},
		{
			"action type and subtype",
			`### For the Pack! {data-scc="mcdm.beastheart.v1/x" data-action-type="Free triggered action" data-subtype="signature"}`,
			"### For the Pack!",
		},
		{
			"attribute name with a digit and an underscore",
			`## Gouge {data-scc="a" data-tier_2="x"}`,
			"## Gouge",
		},
		{
			"several headings at different levels",
			"Intro.\n\n## Fury {data-scc=\"a\"}\n\nText.\n\n### Gouge {data-scc=\"b\" data-cost=\"N+ Essence\"}\n\n" +
				"###### Deep {data-cost=\"1 Point\"}\n\nEnd.",
			"Intro.\n\n## Fury\n\nText.\n\n### Gouge (N+ Essence)\n\n###### Deep (1 Point)\n\nEnd.",
		},
		{
			"plain heading, own parentheses and braces, braces in body text",
			"## Kit\n\n## Signature Trait (Polder) {sic}\n\nRoll {1d10} (5 Focus).\nWrite {data-cost=\"x\"}",
			"## Kit\n\n## Signature Trait (Polder) {sic}\n\nRoll {1d10} (5 Focus).\nWrite {data-cost=\"x\"}",
		},
	}
	for _, c := range cases {
		if got := storedCopy(t, c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// The headings come from RenderSubtree itself, so the copy is checked against
// the block as it is really written. This covers the attributes that these
// sections set, not ones added later for other annotations.
func TestSourceTemplateCleansRenderSubtreeHeadings(t *testing.T) {
	ability := &parser.Section{
		Heading:      "Trinity of Trickery",
		HeadingLevel: 3,
		Annotation: map[string]string{
			"type": "ability", "cost": "9 Wrath", "subclass": "trickery",
			"action": "Main action", "subtype": "signature",
		},
		BodySource: "> *flavor*",
	}
	trait := &parser.Section{
		Heading:      "Prismatic Scales (1 Point)",
		HeadingLevel: 4,
		Annotation:   map[string]string{"type": "feature"},
		BodySource:   "Scales.",
	}
	statblock := &parser.Section{
		Heading:      "Goblin",
		HeadingLevel: 3,
		Annotation:   map[string]string{"type": "statblock", "classify": "false"},
		BodySource:   "Stats.",
	}
	root := &parser.Section{
		Heading:      "Trickery",
		HeadingLevel: 2,
		BodySource:   "Intro.",
		Children:     []*parser.Section{ability, trait, statblock},
	}
	body := content.RenderSubtree(root, map[*parser.Section]string{ability: "mcdm.heroes.v1/x"})
	for _, attr := range []string{"data-scc", "data-cost", "data-subclass", "data-action-type", "data-subtype", "data-sb-inline"} {
		if !strings.Contains(body, attr) {
			t.Fatalf("RenderSubtree wrote no %s, so this test does not cover it:\n%s", attr, body)
		}
	}
	want := "Intro.\n\n## Trinity of Trickery (9 Wrath)\n\n*flavor*\n\n" +
		"### Prismatic Scales (1 Point)\n\nScales.\n\n## Goblin\n\nStats."
	if got := storedCopy(t, body); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
