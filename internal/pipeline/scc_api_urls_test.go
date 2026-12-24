package pipeline

import (
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/SteelCompendium/steel-etl/internal/content"
	"github.com/SteelCompendium/steel-etl/internal/output"
	"github.com/SteelCompendium/steel-etl/internal/scc"
	"github.com/SteelCompendium/steel-etl/internal/site"
)

// Every SCC API url must open the page the site builder wrote for that code
// (SC-413). The fixture covers each way the builder moves a page away from its
// SCC-derived path.
func TestSCCAPIURLs_ResolveToBuiltPages(t *testing.T) {
	dir := t.TempDir()
	books := map[string]string{
		"mcdm.heroes.v1":   filepath.Join(dir, "heroes"),
		"mcdm.monsters.v1": filepath.Join(dir, "monsters"),
		"mcdm.summoner.v1": filepath.Join(dir, "summoner"),
	}
	pages := []struct{ code, typ string }{
		{"mcdm.heroes.v1/class/fury", "class"},
		{"mcdm.heroes.v1/kit/sniper", "kit"},
		{"mcdm.heroes.v1/feature.ability.sniper/patient-shot", "ability"},
		{"mcdm.heroes.v1/feature.ability.fury.level-1/gouge", "ability"},
		{"mcdm.heroes.v1/skill.group/crafting", "skill-group"},
		{"mcdm.heroes.v1/skill.crafting/alchemy", "skill"},
		{"mcdm.heroes.v1/chapter/introduction", "chapter"},
		{"mcdm.monsters.v1/chapter/introduction", "chapter"},
		// heroes has kit/sniper, this book does not: not a kit ability here.
		{"mcdm.monsters.v1/feature.ability.sniper/wild-shot", "ability"},
		{"mcdm.monsters.v1/monster.group/goblin", "monster-group"},
		{"mcdm.monsters.v1/monster.goblin.statblock/goblin-runner", "statblock"},
		{"mcdm.monsters.v1/monster.retainer.statblock/angulotl-hopper", "statblock"},
		{"mcdm.summoner.v1/monster.fixture.demon.featureblock/the-boil", "featureblock"},
		{"mcdm.summoner.v1/monster.fixture.demon.advancement-features/the-boil", "featureblock"},
	}

	cfgPath := filepath.Join(dir, "site.yaml")
	writeTestFile(t, cfgPath, `source_dirs: [heroes, monsters, summoner]
docs_dir: docs
books:
  - {key: mcdm.heroes.v1, folder: heroes, label: Heroes, order: 1}
  - {key: mcdm.monsters.v1, folder: bestiary, label: Monsters, order: 2}
  - {key: mcdm.summoner.v1, folder: summoner, label: Summoner, order: 3}
sections:
  - name: Browse
    include: [class/, kit/, feature/, skill/, monster/]
    groups:
      - {match_type: kit, from: feature/ability, label: Kits, flatten: true}
  - name: Read
    include: [chapter/]
    group_by_book: true
`)
	siteCfg, err := site.LoadSiteConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	apiDir := filepath.Join(dir, "api")
	api := &output.SCCAPIGenerator{
		OutputDir: apiDir,
		BaseURL:   "https://example.com/v2",
		Site:      siteCfg,
		Aliases:   map[string]string{"mcdm.monsters.v1/monster.goblin/runner": "mcdm.monsters.v1/monster.goblin.statblock/goblin-runner"},
	}
	resolver := scc.NewResolver(scc.NewRegistry(), ".md")
	for _, p := range pages {
		source, _, _ := strings.Cut(p.code, "/")
		parsed := &content.ParsedContent{
			Frontmatter: map[string]any{"name": p.code, "type": p.typ, "scc": p.code},
			Body:        "Body of " + p.code + ".",
		}
		linked := &output.LinkedGenerator{BaseDir: books[source], Resolver: resolver}
		for _, g := range []output.Generator{linked, api} {
			if err := g.WriteSection(p.code, parsed); err != nil {
				t.Fatalf("%s %s: %v", g.Format(), p.code, err)
			}
		}
	}
	if err := api.Finalize(); err != nil {
		t.Fatal(err)
	}

	result, err := site.Build(siteCfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) > 0 {
		t.Fatalf("site build errors: %v", result.Errors)
	}

	if got := assertAPIURLsResolve(t, apiDir, api.BaseURL, siteCfg.DocsDir); got != len(pages) {
		t.Errorf("entries checked = %d, want %d", got, len(pages))
	}
}

// The same assertion over the real books and the real v2 site config, with every
// output in a temp dir. Skipped under -short, under -race and outside a full
// workspace.
func TestSCCAPIURLs_RealCorpus(t *testing.T) {
	if testing.Short() {
		t.Skip("real-corpus build is slow; skipped under -short")
	}
	if raceEnabled {
		t.Skip("real-corpus build is slow under -race; a plain go test covers it")
	}
	const pipelineYAML = "../../pipeline.yaml"
	const siteYAML = "../../../v2/site.yaml"
	for _, p := range []string{pipelineYAML, siteYAML} {
		if _, err := os.Stat(p); err != nil {
			t.Skipf("real corpus not available: %v", err)
		}
	}
	cfg, err := LoadConfig(pipelineYAML)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()

	// The `gen --all` outputs this test needs (md-linked + SCC API), redirected.
	configs := []*Config{cfg}
	for _, b := range cfg.Books {
		configs = append(configs, cfg.EffectiveBookConfig(b))
	}
	for _, c := range configs {
		if _, err := os.Stat(c.ResolveInputPath()); err != nil {
			t.Skipf("real corpus not available: %v", err)
		}
		c.Classification.Registry = filepath.Join(dir, "classification.json")
		c.Output.BaseDir = filepath.Join(dir, "data")
		c.Output.Formats = nil
		c.Output.Variants = VariantsConfig{Linked: true}
		c.Output.Stripped.Enabled = false
		c.Output.Aggregate.Enabled = false
		c.Output.SCCMap.Enabled = false
	}
	cfg.Output.SCCAPI.OutputDir = filepath.Join(dir, "api")

	var items []ClassifiedItem
	for _, c := range configs {
		result, err := RunWithConfig(c, c.ResolveInputPath(), filepath.Join(c.BookOutputDir(c.Locale), "md"), c.Classification.Registry)
		if err != nil {
			t.Fatalf("gen %s: %v", c.Book, err)
		}
		items = append(items, result.Classified...)
	}
	if err := RunSharedOutputs(cfg, items); err != nil {
		t.Fatal(err)
	}

	siteCfg, err := site.LoadSiteConfig(siteYAML)
	if err != nil {
		t.Fatal(err)
	}
	// site.Build wipes DocsDir: it and every generated input must be temp paths.
	siteCfg.DocsDir = filepath.Join(dir, "docs")
	siteCfg.Registry = filepath.Join(dir, "classification.json")
	siteCfg.SourceDir = ""
	for i, src := range siteCfg.SourceDirs {
		book := filepath.Base(filepath.Dir(src)) // .../books/<book>/md-linked
		siteCfg.SourceDirs[i] = filepath.Join(dir, "data", cfg.Locale, "books", book, "md-linked")
		if _, err := os.Stat(siteCfg.SourceDirs[i]); err != nil {
			t.Fatalf("site.yaml source %s was not generated: %v", src, err)
		}
	}
	result, err := site.Build(siteCfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) > 0 {
		t.Fatalf("site build errors: %v", result.Errors)
	}

	got := assertAPIURLsResolve(t, cfg.Output.SCCAPI.OutputDir, cfg.Output.SCCAPI.BaseURL, siteCfg.DocsDir)
	t.Logf("checked %d entries", got)
	if got < 2500 {
		t.Errorf("entries checked = %d, want the whole corpus (> 2500)", got)
	}
}

// assertAPIURLsResolve checks that every url the API emitted (scc.json,
// types.json and each resolve/ file, aliases included) names a page in docsDir
// whose frontmatter scc is that entry's code. Returns the scc.json entry count.
func assertAPIURLsResolve(t *testing.T, apiDir, baseURL, docsDir string) int {
	t.Helper()
	type entry struct {
		SCC string `json:"scc"`
		URL string `json:"url"`
	}
	read := func(path string, v any) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, v); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	pageSCC := func(path string) (string, bool) {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", false
		}
		var fm struct {
			SCC string `yaml:"scc"`
		}
		if rest, ok := strings.CutPrefix(string(data), "---\n"); ok {
			head, _, _ := strings.Cut(rest, "\n---")
			if err := yaml.Unmarshal([]byte(head), &fm); err != nil {
				t.Fatalf("frontmatter of %s: %v", path, err)
			}
		}
		return fm.SCC, true
	}

	problems := map[string]bool{} // url problems, once each across the API files
	check := func(e entry) {
		rel, ok := strings.CutPrefix(e.URL, baseURL+"/")
		// MkDocs serves x/index.md at x/, so an x/index/ url is a 404 even
		// though index.md is on disk.
		if !ok || !strings.HasSuffix(rel, "/") || strings.HasSuffix(rel, "/index/") {
			problems[e.SCC+": malformed url "+e.URL] = true
			return
		}
		base := filepath.Join(docsDir, filepath.FromSlash(strings.TrimSuffix(rel, "/")))
		got, found := pageSCC(base + ".md")
		if !found {
			got, found = pageSCC(filepath.Join(base, "index.md"))
		}
		switch {
		case !found:
			problems[e.SCC+": no page at "+rel] = true
		case got != e.SCC:
			problems[e.SCC+": page at "+rel+" has scc "+got] = true
		}
	}

	var registry struct {
		Entries []entry           `json:"entries"`
		Aliases map[string]string `json:"aliases"`
	}
	read(filepath.Join(apiDir, "v1", "scc.json"), &registry)
	codes := map[string]bool{}
	for _, e := range registry.Entries {
		codes[e.SCC] = true
		check(e)
	}

	var types struct {
		Types map[string][]entry `json:"types"`
	}
	read(filepath.Join(apiDir, "v1", "types.json"), &types)
	typed := 0
	for _, list := range types.Types {
		for _, e := range list {
			typed++
			check(e)
		}
	}

	resolveFiles := 0
	err := filepath.WalkDir(filepath.Join(apiDir, "v1", "resolve"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		var e entry
		read(path, &e)
		resolveFiles++
		check(e)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	aliased := 0
	for _, canonical := range registry.Aliases {
		if codes[canonical] {
			aliased++
		}
	}
	if typed != len(registry.Entries) || resolveFiles != len(registry.Entries)+aliased {
		t.Errorf("API files disagree: %d entries, %d in types.json, %d resolve files (%d aliases)",
			len(registry.Entries), typed, resolveFiles, aliased)
	}

	if len(problems) > 0 {
		list := make([]string, 0, len(problems))
		for p := range problems {
			list = append(list, p)
		}
		sort.Strings(list)
		if len(list) > 20 {
			list = list[:20]
		}
		t.Errorf("%d of %d API urls do not open their page; first %d:\n%s",
			len(problems), len(registry.Entries), len(list), strings.Join(list, "\n"))
	}
	return len(registry.Entries)
}

// A site config that cannot be loaded leaves every API url wrong, so it must not
// pass silently.
func TestBuildGenerators_WarnsOnUnloadableSiteConfig(t *testing.T) {
	cfg := &Config{
		Locale:    "en",
		ConfigDir: t.TempDir(),
		Output: OutputConfig{
			SCCAPI: SCCAPIConfig{Enabled: true, OutputDir: "./api", SiteConfig: "./no-such-site.yaml"},
		},
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = w
	buildGenerators(cfg, "", "", scc.NewRegistry(), nil)
	os.Stderr = stderr
	w.Close()
	logged, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(logged), "WARN:") || !strings.Contains(string(logged), "no-such-site.yaml") {
		t.Errorf("stderr = %q, want a WARN naming the site config", logged)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
