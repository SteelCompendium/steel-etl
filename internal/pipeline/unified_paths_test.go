package pipeline

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/content"
	"github.com/SteelCompendium/steel-etl/internal/output"
	"github.com/SteelCompendium/steel-etl/internal/scc"
)

// SC-759: codes from different books that derive the same unified path each move
// into a folder named for their book.

var unifiedFormats = map[string]string{
	"md": ".md", "json": ".json", "yaml": ".yaml",
	"md-linked": ".md", "md-dse": ".md", "md-dse-linked": ".md",
}

// sharedChapters maps each moved chapter's code to its expected path (no extension).
var sharedChapters = map[string]string{
	"mcdm.heroes.v1/chapter/perks":       "chapter/heroes/perks",
	"mcdm.beastheart.v1/chapter/perks":   "chapter/beastheart/perks",
	"mcdm.heroes.v1/chapter/rewards":     "chapter/heroes/rewards",
	"mcdm.beastheart.v1/chapter/rewards": "chapter/beastheart/rewards",
	"mcdm.summoner.v1/chapter/rewards":   "chapter/summoner/rewards",
}

const introCode = "mcdm.heroes.v1/chapter/introduction"

func chapterItem(code, body string) ClassifiedItem {
	id := code[strings.LastIndex(code, "/")+1:]
	return ClassifiedItem{SCCCode: code, Parsed: &content.ParsedContent{
		Frontmatter: map[string]any{"name": id, "type": "chapter", "scc": code},
		Body:        body,
		TypePath:    []string{"chapter"},
		ItemID:      id,
	}}
}

// sharedChapterItems is one unshared chapter linking to two shared ones, a shared
// chapter linking out, and the other four shared chapters.
func sharedChapterItems() []ClassifiedItem {
	return []ClassifiedItem{
		chapterItem(introCode, "[a](scc:mcdm.heroes.v1/chapter/perks) [b](scc:mcdm.summoner.v1/chapter/rewards)"),
		chapterItem("mcdm.heroes.v1/chapter/perks", "[c](scc:"+introCode+") [d](scc:mcdm.beastheart.v1/chapter/perks)"),
		chapterItem("mcdm.heroes.v1/chapter/rewards", "heroes rewards"),
		chapterItem("mcdm.beastheart.v1/chapter/perks", "beastheart perks"),
		chapterItem("mcdm.beastheart.v1/chapter/rewards", "beastheart rewards"),
		chapterItem("mcdm.summoner.v1/chapter/rewards", "summoner rewards"),
	}
}

func unifiedConfig(t *testing.T, items []ClassifiedItem) *Config {
	t.Helper()
	dir := t.TempDir()
	reg := scc.NewRegistry()
	for _, item := range items {
		reg.Add(item.SCCCode)
	}
	if err := reg.Save(filepath.Join(dir, "classification.json")); err != nil {
		t.Fatalf("save registry: %v", err)
	}
	return &Config{
		Book:           "mcdm.heroes.v1",
		Locale:         "en",
		ConfigDir:      dir,
		Classification: ClassificationConfig{Registry: "./classification.json"},
		Output: OutputConfig{
			Dir:       "heroes",
			Formats:   []string{"md", "json", "yaml"},
			Variants:  VariantsConfig{Linked: true, DSE: true, DSELinked: true},
			Aggregate: AggregateConfig{Enabled: true, OutputDir: "./data"},
			SCCMap:    SCCMapConfig{Enabled: true, OutputFile: "./data/scc-to-path.json"},
		},
		Books: []BookConfig{
			{Book: "mcdm.beastheart.v1", Output: OutputConfig{Dir: "beastheart"}},
			{Book: "mcdm.summoner.v1", Output: OutputConfig{Dir: "summoner"}},
		},
	}
}

// readTree returns every file under <config dir>/data, keyed by slash path.
func readTree(t *testing.T, cfg *Config) map[string]string {
	t.Helper()
	root := filepath.Join(cfg.ConfigDir, "data")
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		rel, _ := filepath.Rel(root, path)
		tree[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatalf("read tree: %v", err)
	}
	return tree
}

func runUnified(t *testing.T, cfg *Config, items []ClassifiedItem) map[string]string {
	t.Helper()
	if err := RunSharedOutputs(cfg, items); err != nil {
		t.Fatalf("RunSharedOutputs: %v", err)
	}
	return readTree(t, cfg)
}

func TestUnifiedSharedPaths_EveryFormatHasEveryChapter(t *testing.T) {
	items := sharedChapterItems()
	tree := runUnified(t, unifiedConfig(t, items), items)

	for format, ext := range unifiedFormats {
		root := "en/unified/" + format + "/"
		for code, rel := range sharedChapters {
			if !strings.Contains(tree[root+rel+ext], code) {
				t.Errorf("%s: %s%s missing or not %s", format, rel, ext, code)
			}
		}
		if !strings.Contains(tree[root+"chapter/introduction"+ext], introCode) {
			t.Errorf("%s: unshared chapter moved", format)
		}
		for _, gone := range []string{"chapter/perks", "chapter/rewards"} {
			if _, ok := tree[root+gone+ext]; ok {
				t.Errorf("%s: %s%s should not exist", format, gone, ext)
			}
		}
	}
}

func TestUnifiedSharedPaths_IndexAndSCCMapPointAtRealFiles(t *testing.T) {
	items := sharedChapterItems()
	tree := runUnified(t, unifiedConfig(t, items), items)

	index := tree["en/unified/md/_index/chapter.md"]
	links := regexp.MustCompile(`\]\(\.\./([^)]+)\)`).FindAllStringSubmatch(index, -1)
	targets := map[string]bool{}
	for _, m := range links {
		if _, ok := tree["en/unified/md/"+m[1]]; !ok {
			t.Errorf("_index links to missing file %s", m[1])
		}
		targets[m[1]] = true
	}
	if len(targets) != len(items) {
		t.Errorf("_index has %d distinct targets, want %d:\n%s", len(targets), len(items), index)
	}

	var entries []struct{ SCC, Path string }
	if err := json.Unmarshal([]byte(tree["scc-to-path.json"]), &entries); err != nil {
		t.Fatalf("scc map: %v", err)
	}
	if len(entries) != len(items) {
		t.Errorf("scc map has %d entries, want %d", len(entries), len(items))
	}
	for _, e := range entries {
		if !strings.Contains(tree["en/unified/md/"+e.Path], "scc: "+e.SCC+"\n") {
			t.Errorf("scc map sends %s to %s, which is not its file", e.SCC, e.Path)
		}
	}
}

func TestUnifiedSharedPaths_LinksToAndFromMovedChapters(t *testing.T) {
	items := sharedChapterItems()
	tree := runUnified(t, unifiedConfig(t, items), items)
	link := regexp.MustCompile(`\[([a-d])\]\(([^)]+)\)`)
	want := map[string]string{
		"a": "mcdm.heroes.v1/chapter/perks",
		"b": "mcdm.summoner.v1/chapter/rewards",
		"c": introCode,
		"d": "mcdm.beastheart.v1/chapter/perks",
	}

	for _, format := range []string{"md-linked", "md-dse-linked"} {
		root := "en/unified/" + format + "/"
		found := 0
		for file, body := range tree {
			if !strings.HasPrefix(file, root) {
				continue
			}
			for _, m := range link.FindAllStringSubmatch(body, -1) {
				found++
				target := path.Join(path.Dir(file), m[2])
				if !strings.Contains(tree[target], "scc: "+want[m[1]]+"\n") {
					t.Errorf("%s: link %s (%s) does not reach %s", file, m[1], m[2], want[m[1]])
				}
			}
		}
		if found != len(want) {
			t.Errorf("%s: found %d links, want %d", format, found, len(want))
		}
	}
}

// The DSE plugin reads file_dpath + file_basename as a note's own path.
func TestUnifiedSharedPaths_DSEFrontmatterSpellsOwnPath(t *testing.T) {
	items := sharedChapterItems()
	tree := runUnified(t, unifiedConfig(t, items), items)
	field := regexp.MustCompile(`(?m)^(file_dpath|file_basename): (.*)$`)
	spelled := func(body string) string {
		fm := map[string]string{}
		for _, m := range field.FindAllStringSubmatch(body, -1) {
			fm[m[1]] = m[2]
		}
		return fm["file_dpath"] + "/" + fm["file_basename"] + ".md"
	}

	for _, format := range []string{"md-dse", "md-dse-linked"} {
		root := "en/unified/" + format + "/"
		found := 0
		for file, body := range tree {
			rel, ok := strings.CutPrefix(file, root)
			if !ok {
				continue
			}
			found++
			if got := spelled(body); got != rel {
				t.Errorf("%s: %s says it is at %s", format, rel, got)
			}
		}
		if found != len(items) {
			t.Errorf("%s: checked %d files, want %d", format, found, len(items))
		}
	}

	// A per-book tree moves nothing.
	for _, gen := range []output.Generator{
		&output.DSEGenerator{BaseDir: t.TempDir()},
		&output.DSELinkedGenerator{BaseDir: t.TempDir(), Resolver: scc.NewResolver(scc.NewRegistry(), ".md")},
	} {
		item := chapterItem("mcdm.heroes.v1/chapter/perks", "body")
		if err := gen.WriteSection(item.SCCCode, item.Parsed); err != nil {
			t.Fatal(err)
		}
		dir := gen.(output.Cleanable).CleanDir()
		data, err := os.ReadFile(filepath.Join(dir, "chapter", "perks.md"))
		if err != nil {
			t.Fatal(err)
		}
		if got := spelled(string(data)); got != "chapter/perks.md" {
			t.Errorf("per-book %s says it is at %s", gen.Format(), got)
		}
	}
}

func TestUnifiedSharedPaths_BookOrderDoesNotMatter(t *testing.T) {
	items := sharedChapterItems()
	forward := runUnified(t, unifiedConfig(t, items), items)

	reversed := sharedChapterItems()
	slices.Reverse(reversed)
	cfg := unifiedConfig(t, reversed)
	slices.Reverse(cfg.Books)

	if backward := runUnified(t, cfg, reversed); !reflect.DeepEqual(forward, backward) {
		t.Error("unified tree depends on book order")
	}
}

func TestUnifiedSharedPaths_Errors(t *testing.T) {
	cases := []struct {
		name  string
		codes []string
		noDir string   // a secondary book whose config entry has no output.dir
		want  []string // substrings of the error
	}{
		{
			"clash left after the book folder",
			[]string{"mcdm.heroes.v1/chapter.extra/x", "mcdm.heroes.v1/chapter/extra.x"},
			"",
			[]string{"mcdm.heroes.v1/chapter.extra/x", "mcdm.heroes.v1/chapter/extra.x", "chapter/extra/heroes/x"},
		},
		{
			"shared path, book not in the config",
			[]string{"mcdm.heroes.v1/chapter/perks", "mcdm.other.v1/chapter/perks"},
			"",
			[]string{"mcdm.other.v1/chapter/perks", "chapter/perks", "output.dir"},
		},
		{
			// It must not borrow the primary book's folder name.
			"shared path, secondary book without output.dir",
			[]string{"mcdm.beastheart.v1/chapter/rewards", "mcdm.summoner.v1/chapter/rewards"},
			"mcdm.summoner.v1",
			[]string{"mcdm.beastheart.v1/chapter/rewards", "mcdm.summoner.v1/chapter/rewards", `output.dir for book "mcdm.summoner.v1"`},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var items []ClassifiedItem
			for _, code := range tc.codes {
				items = append(items, chapterItem(code, "body"))
			}
			cfg := unifiedConfig(t, items)
			for i := range cfg.Books {
				if cfg.Books[i].Book == tc.noDir {
					cfg.Books[i].Output.Dir = ""
				}
			}
			previous := filepath.Join(cfg.ConfigDir, "data", "en", "unified", "md", "previous.md")
			if err := os.MkdirAll(filepath.Dir(previous), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(previous, []byte("good"), 0644); err != nil {
				t.Fatal(err)
			}

			err := RunSharedOutputs(cfg, items)
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
			if _, err := os.Stat(previous); err != nil {
				t.Error("previous unified output was removed before the check")
			}
		})
	}

	// The same code twice is not a clash.
	twice := []ClassifiedItem{chapterItem(introCode, "one"), chapterItem(introCode, "two")}
	tree := runUnified(t, unifiedConfig(t, twice), twice)
	if !strings.Contains(tree["en/unified/md/chapter/introduction.md"], "two") {
		t.Error("same code twice should keep the last write at its usual path")
	}
}
