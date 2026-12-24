package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/content"
	"github.com/SteelCompendium/steel-etl/internal/parser"
)

func TestProjectCardsCorpusNesting(t *testing.T) {
	raw, err := os.ReadFile("../../input/heroes/Draw Steel Heroes.md")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := parser.ParseDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	var imbue *parser.Section
	codes := map[*parser.Section]string{}
	for _, root := range doc.Sections {
		for _, s := range root.AllSections() {
			if s.Heading == "Imbue Treasure" {
				imbue = s
			}
			if s.Heading == "Dragon's Fire" {
				codes[s] = "mcdm.heroes.v1/feature.ability.treasure/dragons-fire"
			}
		}
	}
	if imbue == nil {
		t.Fatal("missing corpus project")
	}
	body := content.RenderSubtree(imbue, codes)
	data, ok := buildProjectCardPage([]byte("---\nname: Imbue Treasure\ntype: project\n---\n\n" + body))
	if !ok {
		t.Fatal("not carded")
	}
	got := string(data)
	// 85 named enhancements; the earlier probe counted Dragon Soul's inline
	// Power Roll label as an 86th enhancement.
	if n := strings.Count(got, `class="pj__item"`); n != 85 {
		t.Errorf("enhancements=%d, want 85", n)
	}
	if n := strings.Count(got, `class="pj__grant"`); n != 3 {
		t.Errorf("grants=%d, want 3", n)
	}
	for _, pair := range [][2]string{{"Chargebreaker", "Stop Right There"}, {"Nova", "Nova"}, {"Dragon Soul II", "Dragon&#39;s Fire"}} {
		start := strings.Index(got, `class="pj__item-name">`+pair[0])
		if start < 0 {
			t.Errorf("missing %s", pair[0])
			continue
		}
		end := strings.Index(got[start:], "</section>")
		if end < 0 {
			t.Fatal("unterminated item")
		}
		item := got[start : start+end]
		if !strings.Contains(item, `class="pj__grant"`) || !strings.Contains(item, pair[1]) {
			t.Errorf("%s did not contain %s", pair[0], pair[1])
		}
	}
	if !strings.Contains(got, ">Chilling II</span>") {
		t.Fatal("following enhancement lost its own panel")
	}
	if !strings.Contains(got, "<table>") {
		t.Fatal("enhancement tables lost")
	}
	if !strings.Contains(got, "Free Triggered Action") {
		t.Fatal("grant lost its free action qualifier")
	}
	if strings.Contains(got, "&gt; ######") {
		t.Fatal("raw ability heading leaked")
	}
}

func TestProjectCardPlainAndDelegating(t *testing.T) {
	body := "**Item Prerequisite:** None\n\n**Project Source:** A manual\n\n**Project Roll Characteristic:** Reason\n\n**Project Goal:** 45 (per mile)\n\nKeep **all** the prose.\n\n## Results\n\n| Roll | Result |\n|---|---|\n| 1 | Done |"
	got, ok := buildProjectCardPage([]byte("---\nname: Road\ntype: project\n---\n\n" + body))
	if !ok {
		t.Fatal("not carded")
	}
	for _, want := range []string{`class="pj"`, `<dl class="pj__ledger">`, "45 (per mile)", "<strong>all</strong>", "<table>", "<h2"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Count(string(got), "A manual") != 1 {
		t.Fatal("duplicated ledger value")
	}
	input := []byte("---\nname: Ordinary\ntype: rule\n---\n\nUnrelated prose.")
	if _, ok := buildProjectCardPage(input); ok {
		t.Fatal("unrelated rule was carded")
	}
}

// wantLinks asserts each "text": "href" pair appears as an anchor in html.
func wantLinks(t *testing.T, html string, want map[string]string) {
	t.Helper()
	for text, href := range want {
		if a := `<a href="` + href + `">` + text + `</a>`; !strings.Contains(html, a) {
			t.Errorf("missing %s in:\n%s", a, html)
		}
	}
}

const projectLinkBody = "A [sibling](build-airship.md), a [roll](../rule/downtime/project-roll.md), " +
	"an [outcome](../rule/test/test.md#outcomes), the [projects](index.md), the [web](https://example.com/a.md) " +
	"and [below](#results).\n\n## Results\n\nThe [rules](../rule/index.md)."

// SC-769: a project page x.md is served at x/, so a relative link in its raw
// HTML needs one "../" more than the markdown has.
func TestProjectCardPageLinks(t *testing.T) {
	got, ok := buildProjectCardPage([]byte("---\nname: Fishing\ntype: project\n---\n\n" + projectLinkBody))
	if !ok {
		t.Fatal("not carded")
	}
	wantLinks(t, string(got), map[string]string{
		"sibling":  "../build-airship/",
		"roll":     "../../rule/downtime/project-roll/",
		"outcome":  "../../rule/test/test/#outcomes",
		"projects": "../",
		"web":      "https://example.com/a.md",
		"below":    "#results",
		"rules":    "../../rule/",
	})
}

func TestProjectCardRulePageLinks(t *testing.T) {
	body := "Imbuing takes a [project roll](../downtime/project-roll.md).\n\n## 1st-Level Armor Enhancement\n\n" +
		"**Item Prerequisite:** A tool\n\n**Project Source:** A text\n\n**Project Roll Characteristic:** Reason\n\n" +
		"**Project Goal:** 45\n\nPick an [enhancement](enhancement.md).\n\n**Swift:** More [speed](../../movement/speed.md#bonus)."
	got, ok := buildProjectCardPage([]byte("---\nname: Implement\ntype: rule\n---\n\n" + body))
	if !ok {
		t.Fatal("not carded")
	}
	wantLinks(t, string(got), map[string]string{
		"project roll": "../../downtime/project-roll/",
		"enhancement":  "../enhancement/",
		"speed":        "../../../movement/speed/#bonus",
	})
}

// A project card copied into a page at another depth must still point at the
// pages the project's markdown names.
func TestProjectCardCopiedLinks(t *testing.T) {
	const scc = "x/project/fishing"
	docs := t.TempDir()
	write := func(rel, data string) string {
		p := filepath.Join(docs, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	leaf, ok := buildProjectCardPage([]byte("---\nname: Fishing\nscc: " + scc + "\ntype: project\n---\n\n" + projectLinkBody))
	if !ok {
		t.Fatal("not carded")
	}
	write("Browse/project/fishing.md", string(leaf))
	container := "---\nname: C\n---\n\n# C\n\n## Fishing {data-scc=\"" + scc + "\"}\n\ninlined\n"
	chapter := write("Read/heroes/downtime-projects.md", container)
	rule := write("Browse/rule/downtime/crafting-project.md", container)

	cfg := &Config{DocsDir: docs, EmbedCardSections: []string{"Browse", "Read"}}
	cards, errs := buildLeafCardIndex(cfg)
	if len(errs) != 0 {
		t.Fatalf("index errs: %v", errs)
	}
	if _, errs := embedItemCards(cfg, cards); len(errs) != 0 {
		t.Fatalf("embed errs: %v", errs)
	}

	for page, want := range map[string]map[string]string{
		chapter: {
			"sibling":  "../../../Browse/project/build-airship/",
			"roll":     "../../../Browse/rule/downtime/project-roll/",
			"outcome":  "../../../Browse/rule/test/test/#outcomes",
			"projects": "../../../Browse/project/",
			"rules":    "../../../Browse/rule/",
			"web":      "https://example.com/a.md",
			"below":    "#results",
		},
		rule: {
			"sibling":  "../../../project/build-airship/",
			"roll":     "../project-roll/",
			"outcome":  "../../test/test/#outcomes",
			"projects": "../../../project/",
			"rules":    "../../",
			"web":      "https://example.com/a.md",
			"below":    "#results",
		},
	} {
		got, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		wantLinks(t, string(got), want)
	}
}
