package content

import (
	"strings"

	"github.com/SteelCompendium/steel-etl/internal/context"
	"github.com/SteelCompendium/steel-etl/internal/parser"
)

// KitParser handles @type: kit sections.
type KitParser struct{}

func (p *KitParser) Type() string { return "kit" }

func (p *KitParser) Parse(ctx *context.ContextStack, section *parser.Section) (*ParsedContent, error) {
	id := section.ID()
	if id == "" {
		id = Slugify(section.Heading)
	}

	fm := map[string]any{
		"name": section.Heading,
		"type": "kit",
	}

	body := section.FullBodySource()

	// Extract individual stat bonus fields from **Field Bonus:** value lines
	// and also from list items (- **Field Bonus:** value or - Field Bonus: value)
	// The stormwight kits publish "Kit Bonuses" as a feature of its own, which
	// FullBodySource leaves out (SC-761). No other child is read: the animal and
	// hybrid form bonuses are not kit bonuses.
	bonusSource := body
	if bonuses := annotatedChild(section, "Kit Bonuses"); bonuses != nil {
		bonusSource += "\n\n" + bonuses.FullBodySource()
	}
	extractKitBonusFields(bonusSource, fm)

	// Equipment: the kit's own first, else its group's shared feature.
	extractKitEquipmentText(body, fm)
	if _, ok := fm["equipment_text"]; !ok {
		extractAnnotatedEquipmentText(section, fm)
	}

	if f := firstFlavorParagraph(body); f != "" {
		fm["flavor"] = f
	}

	// Extract kit type from annotation. Only honor a non-empty value — an
	// annotation that parses to an empty string (e.g. `@kit-type:` with no
	// value) must fall through to derivation below, not stamp kit_type: ""
	// and silently suppress it (SC-116 review round 1, LOW-2).
	if ann := section.Annotation; ann != nil {
		if v, ok := ann["kit-type"]; ok && strings.TrimSpace(v) != "" {
			fm["kit_type"] = v
		}
	}

	result := &ParsedContent{
		Frontmatter: fm,
		Body:        body,
		TypePath:    []string{"kit"},
		ItemID:      id,
	}

	// Find the signature ability from the section tree children.
	// The ability is annotated with @type: ability | @subtype: signature and
	// may be nested under an unannotated "Signature Ability" heading.
	var sigKeywords []string
	if sigAbility := findSignatureAbilityChild(section); sigAbility != nil {
		abilityParser := &AbilityParser{}
		parsed, err := abilityParser.Parse(context.NewContextStack(nil), sigAbility)
		if err == nil {
			result.Children = map[string]*ParsedContent{
				"signature_ability": parsed,
			}
			// Append the ability's heading and body to the kit body so the
			// markdown output includes the full signature ability content.
			// FullBodySource() skips annotated children, so without this the
			// markdown ends at the "##### Signature Ability" heading.
			sigHeading := strings.Repeat("#", sigAbility.HeadingLevel) + " " + sigAbility.Heading
			sigBody := sigAbility.FullBodySource()
			if sigBody != "" {
				result.Body = result.Body + "\n\n" + sigHeading + "\n\n" + sigBody
			}
			if kws, ok := parsed.Frontmatter["keywords"].([]string); ok {
				sigKeywords = kws
			}
		}
	}

	// SC-116: derive the kit's family label (Martial / Magic / Psionic) from the
	// signature ability's keywords ONCE here, at parse time, and stamp it into
	// frontmatter — replacing the site renderers' former per-render keyword
	// sniff (kitKind in internal/site), which duplicated this logic in two
	// places and, worse, ran against the site's already-carded page body (which
	// no longer carries the keyword line), silently mis-bucketing every kit as
	// "Martial" on the Browse index tile. An explicit `@kit-type:` annotation
	// (rare; not used in the real corpus today) always wins.
	if _, ok := fm["kit_type"]; !ok {
		fm["kit_type"] = deriveKitType(sigKeywords)
	}

	return result, nil
}

// deriveKitType returns the kit's family label from its signature ability's
// keyword list: "Psionic" or "Magic" when present among the keywords, else the
// "Martial" default (also the default for a kit with no signature ability).
// Mirrors the site's former kitKind sniff (internal/site/kit_page.go), now run
// once here instead of at render time (SC-116).
//
// Keywords are unstripped markdown (e.g. "[Melee](scc.v1:...)"), so link
// targets are stripped to their display text before matching — otherwise a
// keyword linked to a target containing "Magic"/"Psionic" would false-positive
// (SC-116 review round 1, LOW-1). Matching stays substring, not exact-equality,
// deliberately: the real corpus has a "Magic; Light Weapon" keyword, which
// exact-equality would regress.
func deriveKitType(keywords []string) string {
	joined := contentMdLinkRe.ReplaceAllString(strings.Join(keywords, " "), "$1")
	switch {
	case strings.Contains(joined, "Psionic"):
		return "Psionic"
	case strings.Contains(joined, "Magic"):
		return "Magic"
	}
	return "Martial"
}

// findSignatureAbilityChild searches the section's children (recursively through
// unannotated intermediate sections like "##### Signature Ability") for a child
// with @type: ability and @subtype: signature.
func findSignatureAbilityChild(section *parser.Section) *parser.Section {
	for _, child := range section.Children {
		if child.Type() == "ability" {
			if sub, ok := child.Annotation["subtype"]; ok && sub == "signature" {
				return child
			}
		}
		// Recurse through unannotated children (e.g., "##### Signature Ability" heading)
		if child.Type() == "" {
			if found := findSignatureAbilityChild(child); found != nil {
				return found
			}
		}
	}
	return nil
}

// kitBonusFields maps the field label (as it appears in markdown after stripping
// bold markers and list prefixes) to the schema field name.
var kitBonusFields = map[string]string{
	"Stamina Bonus":         "stamina_bonus",
	"Speed Bonus":           "speed_bonus",
	"Stability Bonus":       "stability_bonus",
	"Melee Damage Bonus":    "melee_damage_bonus",
	"Ranged Damage Bonus":   "ranged_damage_bonus",
	"Melee Distance Bonus":  "melee_distance_bonus",
	"Ranged Distance Bonus": "ranged_distance_bonus",
	"Disengage Bonus":       "disengage_bonus",
}

// extractKitBonusFields parses kit bonus lines in all supported formats:
//   - **Stamina Bonus:** +3 per echelon
//   - **Stamina Bonus:** +3 per echelon  (list item)
//   - Stamina Bonus: +3 per echelon      (list item, no bold)
func extractKitBonusFields(body string, fm map[string]any) {
	for label, field := range kitBonusFields {
		if v := extractField(body, label); v != "" {
			fm[field] = v
		}
	}
}

// annotatedChild returns the section's direct annotated child with the given
// heading, or nil. Unannotated children are already part of FullBodySource.
func annotatedChild(section *parser.Section, heading string) *parser.Section {
	for _, child := range section.Children {
		if child.Type() != "" && child.Heading == heading {
			return child
		}
	}
	return nil
}

// extractAnnotatedEquipmentText reads an "Equipment" feature section: the kit's
// own, else the one under a shared (non-kit) member of the kit's feature-group
// — the four stormwight kits state their equipment once, under "Kit Features"
// (SC-761).
func extractAnnotatedEquipmentText(section *parser.Section, fm map[string]any) {
	equipment := annotatedChild(section, "Equipment")
	if group := section.Parent; equipment == nil && group != nil && group.Type() == "feature-group" {
		for _, shared := range group.Children {
			if shared.Type() == "kit" {
				continue
			}
			if equipment = annotatedChild(shared, "Equipment"); equipment != nil {
				break
			}
		}
	}
	if equipment == nil {
		return
	}
	if text, _, _ := strings.Cut(equipment.FullBodySource(), "\n"); text != "" {
		fm["equipment_text"] = strings.TrimSpace(text)
	}
}

// extractKitEquipmentText finds the paragraph after a "##### Equipment" heading.
func extractKitEquipmentText(body string, fm map[string]any) {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		// Match "##### Equipment" or "###### Equipment" headings
		if strings.HasSuffix(trimmed, "Equipment") && strings.HasPrefix(trimmed, "#") {
			// Find the next non-empty line as the equipment text
			for j := i + 1; j < len(lines); j++ {
				text := strings.TrimSpace(lines[j])
				if text != "" {
					// Stop if we hit another heading or bonus field
					if strings.HasPrefix(text, "#") {
						return
					}
					fm["equipment_text"] = text
					return
				}
			}
			return
		}
	}
	// Fallback: try extractField for "Equipment:" pattern
	if v := extractField(body, "Equipment"); v != "" {
		fm["equipment_text"] = v
	}
}
