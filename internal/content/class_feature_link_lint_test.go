package content_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/pipeline"
)

// Links to another class's feature of the same name (SC-418).
//
// Several classes have a feature with the same name but different rules: the
// Conduit's Blessing of Life keys off Intuition and Healing Grace, the Censor's
// off Presence and My Life for Yours. Inside a class's section, a link to such a
// name must go to that class's own code. See docs/linking-guide.md.

var (
	// classFeatureRe captures the class and item of a feature code. The level or
	// sub-group is ignored, and feature.X, feature.ability.X and feature.trait.X
	// all count as class X.
	classFeatureRe = regexp.MustCompile(`/feature(?:\.ability|\.trait)?\.([a-z0-9-]+)(?:\.[a-z0-9.-]+)?/([a-z0-9-]+)`)
	classStartRe   = regexp.MustCompile(`^<!-- @type: class \| @id: ([a-z0-9-]+) -->`)
)

// foreignFeatureLinks reports, as "line: class links code", every feature link in
// a class section that points at another class although the section's class has
// a feature with the same item id. own maps a class id to its item ids. A class
// section runs from its H2 heading to the next H1 or H2.
func foreignFeatureLinks(body string, own map[string]map[string]bool) (issues []string, sections []string) {
	class, next := "", ""
	for i, line := range strings.Split(body, "\n") {
		if m := classStartRe.FindStringSubmatch(line); m != nil {
			next = m[1]
			continue
		}
		if strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") {
			class, next = next, ""
			if class != "" {
				sections = append(sections, class)
			}
		}
		if class == "" {
			continue
		}
		for _, m := range classFeatureRe.FindAllStringSubmatch(line, -1) {
			other, item := m[1], m[2]
			if other != class && own[other] != nil && own[class][item] {
				issues = append(issues, fmt.Sprintf("%d: %s links %s", i+1, class, strings.TrimPrefix(m[0], "/")))
			}
		}
	}
	return issues, sections
}

func TestForeignFeatureLinks(t *testing.T) {
	own := map[string]map[string]bool{
		"censor":  {"wode-road": true, "grave-speech": true, "psi-boost": true},
		"conduit": {"wode-road": true, "grave-speech": true, "psi-boost": true},
	}
	body := strings.Join([]string{
		"<!-- @type: class | @id: conduit -->",
		"## Conduit",
		"[a](scc.v1:mcdm.heroes.v1/feature.conduit.level-4/wode-road)",
		"[b](scc.v1:mcdm.heroes.v1/feature.censor.level-4/wode-road)",
		"[c](scc.v1:mcdm.heroes.v1/feature.ability.censor.level-1/grave-speech)",
		"[d](scc:mcdm.heroes.v1/feature.censor.level-7/psi-boost)",
		"[e](scc.v1:mcdm.heroes.v1/feature.censor.level-1/judgment) [f](scc.v1:mcdm.heroes.v1/feature.ability.panther/wode-road)",
		"## Elsewhere",
		"[g](scc.v1:mcdm.heroes.v1/feature.censor.level-4/wode-road)",
	}, "\n")
	want := []string{
		"4: conduit links feature.censor.level-4/wode-road",
		"5: conduit links feature.ability.censor.level-1/grave-speech",
		"6: conduit links feature.censor.level-7/psi-boost",
	}
	if got, _ := foreignFeatureLinks(body, own); !reflect.DeepEqual(got, want) {
		t.Errorf("findings = %q, want %q", got, want)
	}
}

// The regression gate over the real book sources.
func TestForeignFeatureLinks_RealCorpusIsClean(t *testing.T) {
	books, err := filepath.Glob(filepath.Join("..", "..", "input", "*", "*.md"))
	if err != nil {
		t.Fatalf("glob input: %v", err)
	}
	if len(books) == 0 {
		t.Skip("skipping: no book sources available")
	}

	// Each class's feature ids, from the codes every book classifies.
	own := map[string]map[string]bool{}
	var codes []string
	for _, path := range books {
		result, err := pipeline.CollectSCCCodes(&pipeline.Config{}, path)
		if err != nil {
			t.Fatalf("collect %s: %v", path, err)
		}
		codes = append(codes, result.Codes...)
	}
	for _, code := range codes {
		if _, class, found := strings.Cut(code, "/class/"); found {
			own[class] = map[string]bool{}
		}
	}
	for _, code := range codes {
		if m := classFeatureRe.FindStringSubmatch(code); m != nil && own[m[1]] != nil {
			own[m[1]][m[2]] = true
		}
	}

	scanned := map[string]bool{}
	for _, path := range books {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		issues, sections := foreignFeatureLinks(string(data), own)
		for _, is := range issues {
			t.Errorf("%s:%s", filepath.Base(path), is)
		}
		for _, class := range sections {
			scanned[class] = true
		}
	}
	// A class whose section was not found would pass without being checked.
	for class, items := range own {
		if !scanned[class] || len(items) == 0 {
			t.Errorf("class %s: section scanned = %v, feature ids = %d", class, scanned[class], len(items))
		}
	}
}
