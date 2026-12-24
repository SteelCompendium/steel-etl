package output

import (
	"encoding/json"
	"fmt"

	"github.com/SteelCompendium/steel-etl/internal/content"
	"github.com/SteelCompendium/steel-etl/internal/scc"
)

// JSONGenerator writes per-section .json files.
type JSONGenerator struct {
	BaseDir string     // e.g., "data-rules/en/json"
	Layout  scc.Layout // zero for a per-book tree
}

func (g *JSONGenerator) Format() string  { return "json" }
func (g *JSONGenerator) CleanDir() string { return g.BaseDir }

func (g *JSONGenerator) WriteSection(sccCode string, parsed *content.ParsedContent) error {
	if sccCode == "" || parsed == nil {
		return nil
	}

	out := TransformToSDKFormat(sccCode, parsed)

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal json for %s: %w", sccCode, err)
	}
	data = append(data, '\n')

	return writeFile(g.BaseDir, g.Layout.Path(sccCode, ".json"), data)
}
