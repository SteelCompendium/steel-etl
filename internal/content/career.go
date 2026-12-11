package content

import (
	"strings"

	"github.com/SteelCompendium/steel-etl/internal/context"
	"github.com/SteelCompendium/steel-etl/internal/parser"
)

// CareerParser handles @type: career sections.
type CareerParser struct{}

func (p *CareerParser) Type() string { return "career" }

func (p *CareerParser) Parse(ctx *context.ContextStack, section *parser.Section) (*ParsedContent, error) {
	id := section.ID()
	if id == "" {
		id = Slugify(section.Heading)
	}

	fm := map[string]any{
		"name": section.Heading,
		"type": "career",
	}

	body := section.FullBodySource()

	if f := firstFlavorParagraph(body); f != "" {
		if i := strings.Index(f, "In defining your career"); i >= 0 {
			f = strings.TrimSpace(f[:i])
		}
		if f != "" {
			fm["flavor"] = f
		}
	}

	// Extract structured fields from body
	// Skills: wrap as single-element array (source text is natural language, not a clean list)
	if v := extractField(body, "Skill"); v != "" {
		fm["skills"] = []string{v}
	} else if v := extractField(body, "Skills"); v != "" {
		fm["skills"] = []string{v}
	}
	if v := extractField(body, "Language"); v != "" {
		fm["language"] = v
	} else if v := extractField(body, "Languages"); v != "" {
		fm["language"] = v
	}
	if v := extractField(body, "Renown"); v != "" {
		fm["renown"] = v
	}
	if v := extractField(body, "Wealth"); v != "" {
		fm["wealth"] = v
	}
	if v := extractField(body, "Project Points"); v != "" {
		fm["project_points"] = v
	}
	if v := extractField(body, "Perk"); v != "" {
		fm["perk"] = v
	}

	// Check annotations for explicit overrides
	if ann := section.Annotation; ann != nil {
		for _, key := range []string{"language", "renown", "wealth", "perk"} {
			if v, ok := ann[key]; ok {
				fm[key] = v
			}
		}
		// skills annotation override (singular "skill" annotation → skills array)
		if v, ok := ann["skill"]; ok {
			fm["skills"] = []string{v}
		}
		if v, ok := ann["skills"]; ok {
			// An explicit "none" (a lone dash) leaves the key out rather than
			// storing splitCommaList's nil, which serializes as null.
			if sk := splitCommaList(v); len(sk) > 0 {
				fm["skills"] = sk
			} else {
				delete(fm, "skills")
			}
		}
		if v, ok := ann["skill_group"]; ok {
			fm["skill_group"] = v
		}
	}

	return &ParsedContent{
		Frontmatter: fm,
		Body:        body,
		TypePath:    []string{"career"},
		ItemID:      id,
	}, nil
}

// splitCommaList splits a comma-separated string into a trimmed string slice,
// dropping lone-dash "none" placeholders (see isDashPlaceholder).
func splitCommaList(s string) []string {
	parts := strings.Split(s, ",")
	var result []string
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" && !isDashPlaceholder(trimmed) {
			result = append(result, trimmed)
		}
	}
	return result
}

// isDashPlaceholder reports whether a list cell is a lone dash — the book
// convention for "none" (e.g. an ability with no keywords, a monster with no
// immunities). Such a value must never survive as a list item; it otherwise
// renders as a stray "-" chip. Only a dash-only token counts; an internal
// hyphen like "Fire-2" is left intact.
func isDashPlaceholder(s string) bool {
	switch strings.TrimSpace(s) {
	case "-", "–", "—":
		return true
	}
	return false
}

// extractListField looks for lines starting with "- " after a field header.
func extractListField(body, fieldName string) []string {
	lines := strings.Split(body, "\n")
	var result []string
	inField := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		clean := strings.ReplaceAll(trimmed, "**", "")

		if strings.HasPrefix(clean, fieldName+":") {
			inField = true
			// Check for inline value
			val := strings.TrimSpace(strings.TrimPrefix(clean, fieldName+":"))
			if val != "" {
				result = append(result, val)
				inField = false
			}
			continue
		}

		if inField {
			if strings.HasPrefix(trimmed, "- ") {
				result = append(result, strings.TrimPrefix(trimmed, "- "))
			} else if trimmed == "" {
				continue
			} else {
				break
			}
		}
	}
	return result
}
