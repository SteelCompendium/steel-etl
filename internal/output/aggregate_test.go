package output

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/content"
)

func TestAggregateGenerator(t *testing.T) {
	dir := t.TempDir()
	gen := &AggregateGenerator{BaseDir: dir}

	sections := []struct {
		scc    string
		parsed *content.ParsedContent
	}{
		{
			"mcdm.heroes.v1/class/fury",
			&content.ParsedContent{
				Frontmatter: map[string]any{"name": "Fury", "type": "class"},
				Body:        "Fury class description.",
				ItemID:      "fury",
			},
		},
		{
			"mcdm.heroes.v1/class/shadow",
			&content.ParsedContent{
				Frontmatter: map[string]any{"name": "Shadow", "type": "class"},
				Body:        "Shadow class description.",
				ItemID:      "shadow",
			},
		},
		{
			"mcdm.heroes.v1/condition/dazed",
			&content.ParsedContent{
				Frontmatter: map[string]any{"name": "Dazed", "type": "condition"},
				Body:        "A dazed creature...",
				ItemID:      "dazed",
			},
		},
	}

	for _, s := range sections {
		if err := gen.WriteSection(s.scc, s.parsed); err != nil {
			t.Fatalf("WriteSection failed: %v", err)
		}
	}

	// Verify section files were written
	furyPath := filepath.Join(dir, "class", "fury.md")
	if _, err := os.Stat(furyPath); os.IsNotExist(err) {
		t.Error("expected fury.md to be written")
	}

	// Finalize to write indexes
	if err := gen.Finalize(); err != nil {
		t.Fatalf("Finalize failed: %v", err)
	}

	// Check class index
	classIndex := filepath.Join(dir, "_index", "class.md")
	data, err := os.ReadFile(classIndex)
	if err != nil {
		t.Fatalf("failed to read class index: %v", err)
	}
	indexContent := string(data)
	if !strings.Contains(indexContent, "Fury") {
		t.Error("class index should mention Fury")
	}
	if !strings.Contains(indexContent, "Shadow") {
		t.Error("class index should mention Shadow")
	}
	if !strings.Contains(indexContent, "Total: 2") {
		t.Error("class index should show total: 2")
	}

	// Check master index
	masterIndex := filepath.Join(dir, "_index", "README.md")
	data, err = os.ReadFile(masterIndex)
	if err != nil {
		t.Fatalf("failed to read master index: %v", err)
	}
	masterContent := string(data)
	if !strings.Contains(masterContent, "Total items: 3") {
		t.Errorf("master index should show total items: 3, got:\n%s", masterContent)
	}
}

// featureIndexLines builds a feature index from (name, SCC code) pairs, written
// in the order given, and returns the index's entry lines.
func featureIndexLines(t *testing.T, entries [][2]string) []string {
	t.Helper()
	dir := t.TempDir()
	gen := &AggregateGenerator{BaseDir: dir}

	for _, e := range entries {
		parsed := &content.ParsedContent{Frontmatter: map[string]any{"name": e[0], "type": "feature"}}
		if err := gen.WriteSection(e[1], parsed); err != nil {
			t.Fatalf("WriteSection failed: %v", err)
		}
	}
	if err := gen.Finalize(); err != nil {
		t.Fatalf("Finalize failed: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "_index", "feature.md"))
	if err != nil {
		t.Fatalf("failed to read feature index: %v", err)
	}
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "- ") {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestAggregateIndexOrdersByNameThenSCC(t *testing.T) {
	got := featureIndexLines(t, [][2]string{
		{"Blessing of Life", "mcdm.heroes.v1/feature.conduit.level-1/blessing-of-life"},
		{"Zeal", "mcdm.heroes.v1/feature.censor.level-1/zeal"},
		{"Blessing of Life", "mcdm.heroes.v1/feature.censor.level-1/blessing-of-life"},
		{"Aura", "mcdm.heroes.v1/feature.talent.level-1/aura"},
	})

	want := []string{
		"- [Aura](../feature/talent/level-1/aura.md)",
		"- [Blessing of Life](../feature/censor/level-1/blessing-of-life.md)",
		"- [Blessing of Life](../feature/conduit/level-1/blessing-of-life.md)",
		"- [Zeal](../feature/censor/level-1/zeal.md)",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("index order:\ngot:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAggregateIndexOrderSurvivesAnExtraEntry(t *testing.T) {
	// Well over 12 entries: sort.Slice insertion-sorts (stably) up to that size.
	var entries [][2]string
	for i := 0; i < 60; i++ {
		entries = append(entries, [2]string{
			fmt.Sprintf("Shared Name %d", i%6),
			fmt.Sprintf("mcdm.heroes.v1/feature.fury.level-1/feature-%02d", i),
		})
	}
	before := featureIndexLines(t, entries)

	extra := [2]string{"Unrelated", "mcdm.heroes.v1/feature.fury.level-1/unrelated"}
	var after []string
	for _, line := range featureIndexLines(t, append(entries, extra)) {
		if !strings.Contains(line, "[Unrelated]") {
			after = append(after, line)
		}
	}

	if len(after) != len(before) {
		t.Fatalf("expected %d original lines, got %d", len(before), len(after))
	}
	moved := 0
	for i := range before {
		if before[i] != after[i] {
			moved++
		}
	}
	if moved != 0 {
		t.Errorf("adding one unrelated entry moved %d of %d original lines", moved, len(before))
	}
}
