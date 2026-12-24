package site

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// roamlinksAutolinkRe is AUTOLINK_RE from mkdocs-roamlinks-plugin 0.3.2: the
// links it redirects to any file of the same name.
var roamlinksAutolinkRe = regexp.MustCompile(`\[([^\]]+)\]\((([^)/]+\.(md|png|jpg))(#.*)*)\)`)

func TestDotSlashBareLinks(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"same folder", "see [ogre](ogre.md).", "see [ogre](./ogre.md)."},
		{"with anchor", "[ogre](ogre.md#traits)", "[ogre](./ogre.md#traits)"},
		{"index", "[demons](index.md)", "[demons](./index.md)"},
		{"image", "![map](map.png) ![art](art.jpg)", "![map](./map.png) ![art](./art.jpg)"},
		{"two on a line", "[a](a.md), [b](b.md)", "[a](./a.md), [b](./b.md)"},
		{"already has a slash", "[a](./a.md) [b](../b.md) [c](d/c.md) [e](e/)", "[a](./a.md) [b](../b.md) [c](d/c.md) [e](e/)"},
		{"external", "[a](https://example.com/a.md) [b](mailto:a@b.md)", "[a](https://example.com/a.md) [b](mailto:a@b.md)"},
		{"anchor only", "[a](#traits) [b](#notes.md)", "[a](#traits) [b](#notes.md)"},
		{"raw html href", `<a href="ogre.md">ogre</a>`, `<a href="ogre.md">ogre</a>`},
		{"data-src", `<template data-src="&#91;ogre](ogre.md)"></template>`, `<template data-src="&#91;ogre](ogre.md)"></template>`},
		{"frontmatter", "---\nflavor: \"[a](a.md)\"\n---\n\n[a](a.md)", "---\nflavor: \"[a](a.md)\"\n---\n\n[a](./a.md)"},
	}
	for _, c := range cases {
		if got := dotSlashBareLinks(c.in); got != c.want {
			t.Errorf("%s: dotSlashBareLinks(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

// No page body Build writes may hold a link the roamlinks plugin would rewrite,
// whichever step wrote it: the source copy, the generated listings and static
// content all count. Card hrefs and the data-src copy text keep their form.
func TestBuild_NoLinksForRoamlinksToRewrite(t *testing.T) {
	srcDir, staticDir := t.TempDir(), t.TempDir()
	docsDir := filepath.Join(t.TempDir(), "docs")

	writeFile(t, filepath.Join(srcDir, "monster/group/demon.md"),
		"---\nname: Demons\ntype: monster-group\nscc: mcdm.monsters.v1/monster.group/demon\n---\n\nThese [demons](demon.md) are [hungry](demon.md#hunger).")
	writeFile(t, filepath.Join(srcDir, "monster/demon/statblock/ruinant.md"),
		"---\nname: Ruinant\ntype: monster\n---\n\nRuinant text.")
	writeFile(t, filepath.Join(srcDir, "feature/ability/fury/level-1/gouge.md"),
		"---\nname: Gouge\ntype: ability\n---\n\n**Effect:** As [Slam](slam.md).")
	writeFile(t, filepath.Join(srcDir, "feature/ability/fury/level-1/slam.md"),
		"---\nname: Slam\ntype: ability\n---\n\nSlam text.")
	// A type with no card renderer gets the plain "- [Name](file.md)" listing.
	writeFile(t, filepath.Join(srcDir, "widget/fly.md"), "---\nname: Fly\ntype: widget\n---\n\nFly text.")
	writeFile(t, filepath.Join(staticDir, "Browse/extra.md"), "[fly](fly.md)\n")

	cfg := &Config{
		SourceDir:     srcDir,
		DocsDir:       docsDir,
		StaticContent: staticDir,
		Sections:      []SectionConfig{{Name: "Browse", Include: []string{"monster/", "feature/", "widget/"}}},
	}
	result, err := Build(cfg)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	for _, e := range result.Errors {
		t.Errorf("Error: %s", e)
	}

	filepath.Walk(docsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		for _, m := range roamlinksAutolinkRe.FindAllString(readFile(path), -1) {
			t.Errorf("%s: roamlinks would rewrite %s", path, m)
		}
		return nil
	})

	wants := map[string][]string{
		"Browse/monster/demon/index.md": {"[demons](./index.md)", "[hungry](./demon.md#hunger)"},
		"Browse/widget/index.md":        {"[Fly](./fly.md)"},
		"Browse/extra.md":               {"[fly](./fly.md)"},
		"Browse/feature/ability/fury/level-1/gouge.md": {
			`<a href="../slam/">Slam</a>`, "&#91;Slam](slam.md)",
		},
	}
	for rel, subs := range wants {
		page := readFile(filepath.Join(docsDir, rel))
		for _, sub := range subs {
			if !strings.Contains(page, sub) {
				t.Errorf("%s: missing %q in:\n%s", rel, sub, page)
			}
		}
	}
}
