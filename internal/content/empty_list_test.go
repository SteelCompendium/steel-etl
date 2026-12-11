package content

import (
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/context"
	"github.com/SteelCompendium/steel-etl/internal/parser"
)

// These tests pin data-gen#48. splitCommaList and parseKeywords return nil when a
// list is only a "none" (a lone dash). Stored, that nil serializes as JSON `null`
// and fails the SDK schema (an array type), so the parsers leave the key out.

// TestAbilityParserOmitsDashKeywords checks a dash keywords cell in the ability table.
func TestAbilityParserOmitsDashKeywords(t *testing.T) {
	section := &parser.Section{
		Heading:      "Escape Grab",
		HeadingLevel: 4,
		Annotation:   map[string]string{"type": "ability"},
		BodySource:   "| **-** | **Maneuver** |\n| --- | ---: |\n| **Self** | **Self** |\n\n**Effect:** You escape.",
	}
	ctx := context.NewContextStack(context.Metadata{"book": "mcdm.heroes.v1"})
	result, err := (&AbilityParser{}).Parse(ctx, section)
	if err != nil {
		t.Fatalf("AbilityParser.Parse failed: %v", err)
	}
	if v, ok := result.Frontmatter["keywords"]; ok {
		t.Errorf("keywords should be absent for a dash cell, got %#v", v)
	}
	if result.Frontmatter["action_type"] != "Maneuver" {
		t.Errorf("action_type: got %v, want Maneuver", result.Frontmatter["action_type"])
	}
}

// TestAbilityParserDashKeywordsAnnotationWins checks an explicit `@keywords: -`
// still overrides the table's keywords, as any @keywords annotation does.
func TestAbilityParserDashKeywordsAnnotationWins(t *testing.T) {
	section := &parser.Section{
		Heading:      "Brutal Slam",
		HeadingLevel: 4,
		Annotation:   map[string]string{"type": "ability", "keywords": "-"},
		BodySource:   "| **Melee, Strike, Weapon** | **Main action** |\n| --- | ---: |\n| **Melee 1** | **One creature** |\n\n**Effect:** You slam.",
	}
	ctx := context.NewContextStack(context.Metadata{"book": "mcdm.heroes.v1"})
	result, err := (&AbilityParser{}).Parse(ctx, section)
	if err != nil {
		t.Fatalf("AbilityParser.Parse failed: %v", err)
	}
	if v, ok := result.Frontmatter["keywords"]; ok {
		t.Errorf("keywords should stay absent under `@keywords: -`, got %#v", v)
	}
}

// TestParseStatblockFieldsOmitsDashImmunityWeakness checks dash Immunity and
// Weakness cells, ASCII and em-dash, in a statblock's stat grid.
func TestParseStatblockFieldsOmitsDashImmunityWeakness(t *testing.T) {
	for _, dash := range []string{"-", "—"} {
		grid := "" +
			"| Fey | - | Level 3 | Minion Support | EV 5 for Four minions |\n" +
			"|:-:|:---:|:----------------------:|:-:|:---------------------:|\n" +
			"| **1T**<br>Size | **5**<br>Speed | **7**<br>Stamina | **0**<br>Stability | **2**<br>Free Strike |\n" +
			"| **" + dash + "**<br>Immunity | **Fly**<br>Movement | - | **" + dash + "**<br>Weakness | **Poison**<br>Free Strike Damage Type |\n" +
			"| **-3**<br>Might | **+1**<br>Agility | **0**<br>Reason | **0**<br>Intuition | **+2**<br>Presence |\n"
		fm := ParseStatblockFields("Pixie", grid)
		for _, key := range []string{"immunities", "weaknesses"} {
			if v, ok := fm[key]; ok {
				t.Errorf("%q cell: %s should be absent, got %#v", dash, key, v)
			}
		}
	}
}

// TestParseStatblockFeaturesOmitsDashKeywords checks a dash keywords cell in a
// statblock ability's table.
func TestParseStatblockFeaturesOmitsDashKeywords(t *testing.T) {
	const features = "" +
		"> 🗡 **Swipe (Signature Ability)**\n" +
		">\n" +
		"> | **—** | **Main action** |\n" +
		"> |---|---:|\n" +
		"> | **📏 Melee 1** | **🎯 One creature** |\n" +
		">\n" +
		"> **Effect:** The target is pushed 1.\n"
	got := ParseStatblockFeatures(features)
	if len(got) != 1 {
		t.Fatalf("got %d features, want 1", len(got))
	}
	if v, ok := got[0]["keywords"]; ok {
		t.Errorf("keywords should be absent for a dash cell, got %#v", v)
	}
	if got[0]["usage"] != "Main action" {
		t.Errorf("usage: got %v, want Main action", got[0]["usage"])
	}
}

// TestListAnnotationsAndFieldsOmitDash checks the career, culture and class list
// fields: a lone-dash "none" leaves the key out, and an explicit override of
// "none" removes a list the annotation would otherwise have set. A class whose
// Primary Characteristics says "none" does not fall back to its Starting
// Characteristics sentence.
func TestListAnnotationsAndFieldsOmitDash(t *testing.T) {
	cases := []struct {
		name   string
		parser ContentParser
		sec    *parser.Section
		key    string
	}{
		{"career @skills", &CareerParser{}, &parser.Section{Heading: "Artisan", HeadingLevel: 3,
			Annotation: map[string]string{"type": "career", "skill": "Alchemy", "skills": "-"}, BodySource: "A career."}, "skills"},
		{"culture @skill_options", &CultureParser{}, &parser.Section{Heading: "Nomadic", HeadingLevel: 3,
			Annotation: map[string]string{"type": "culture", "skill": "Navigate", "skill_options": "—"}, BodySource: "A culture."}, "skill_options"},
		{"class Primary Characteristics", &ClassParser{}, &parser.Section{Heading: "Fury", HeadingLevel: 2,
			Annotation: map[string]string{"type": "class"}, BodySource: "**Primary Characteristics:** -\n\n**Starting Characteristics:** You start with a Might of 2 and an Agility of 2.\n\nA class."}, "primary_characteristics"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			result, err := c.parser.Parse(context.NewContextStack(context.Metadata{"book": "mcdm.heroes.v1"}), c.sec)
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			if v, ok := result.Frontmatter[c.key]; ok {
				t.Errorf("%s should be absent, got %#v", c.key, v)
			}
		})
	}
}
