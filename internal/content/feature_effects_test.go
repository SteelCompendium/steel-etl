package content

import (
	"reflect"
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/context"
	"github.com/SteelCompendium/steel-etl/internal/parser"
)

// SC-313: a plain feature's effects[] holds one entry per block of its body.

func parseFeatureEffects(t *testing.T, body string) []map[string]any {
	t.Helper()
	section := &parser.Section{
		Heading:      "Test Feature",
		HeadingLevel: 4,
		Annotation:   map[string]string{"type": "feature"},
		BodySource:   body,
	}
	ctx := context.NewContextStack(context.Metadata{"book": "mcdm.heroes.v1"})
	ctx.Push(2, context.Metadata{"type": "class", "id": "tactician"})
	result, err := (&FeatureParser{}).Parse(ctx, section)
	if err != nil {
		t.Fatalf("FeatureParser.Parse failed: %v", err)
	}
	if _, set := result.Frontmatter["effects"]; !set {
		return nil
	}
	return effectsList(t, result.Frontmatter)
}

type fx = map[string]any

const studiedTiers = "- **≤11:** You learn the number.\n" +
	"- **12-16:** You learn the levels.\n" +
	"- **17+:** You learn everything."

func TestFeatureParser_Effects(t *testing.T) {
	tiered := func(e fx) fx {
		e["tier1"], e["tier2"], e["tier3"] = "You learn the number.", "You learn the levels.", "You learn everything."
		return e
	}
	table := "| Doctrine  | Feature |\n|-----------|---------|\n| Insurgent | Covert  |"

	cases := []struct {
		name string
		body string
		want []fx
	}{
		{"one paragraph", "You command any room.", []fx{{"effect": "You command any room."}}},
		{"empty body", "", nil},
		{
			"two header-less tier lists each on its own paragraph (Studied Commander)",
			"Knowledge.\n\nOutcomes for combat:\n\n" + studiedTiers + "\n\nOutcomes for negotiation:\n\n" + studiedTiers + "\n\nOnly once.",
			[]fx{
				{"effect": "Knowledge."},
				tiered(fx{"effect": "Outcomes for combat:"}),
				tiered(fx{"effect": "Outcomes for negotiation:"}),
				{"effect": "Only once."},
			},
		},
		{
			"power roll header",
			"Make a roll:\n\n**Power Roll + Reason:**\n\n" + studiedTiers,
			[]fx{tiered(fx{"effect": "Make a roll:", "roll": "Power Roll + Reason"})},
		},
		{
			"labeled, cost and linked labels; Trigger and italics are ordinary text",
			"*An italic lead.*\n\n**Mark Benefit:** One.\n\n**2 Focus:** Two.\n\n" +
				"**Start of [Turn](scc.v1:mcdm.heroes.v1/rule.combat/turn):** Three.\n\n**Trigger:** Four.",
			[]fx{
				{"effect": "*An italic lead.*"},
				{"name": "Mark Benefit", "effect": "One."},
				{"cost": "2 Focus", "effect": "Two."},
				{"name": "Start of Turn", "effect": "Three."},
				{"name": "Trigger", "effect": "Four."},
			},
		},
		{
			"heading tops the next block",
			"#### In Combat\n\nYou gain essence.\n\nYou lose it.",
			[]fx{{"effect": "#### In Combat\n\nYou gain essence."}, {"effect": "You lose it."}},
		},
		{
			"heading before a label stands alone",
			"#### Kits\n\n**Guardian:** One.",
			[]fx{{"effect": "#### Kits"}, {"name": "Guardian", "effect": "One."}},
		},
		{
			"headings stack, over a table too",
			"#### A\n\n##### B\n\n" + table + "\n\n#### C",
			[]fx{{"effect": "#### A\n\n##### B\n\n" + table}, {"effect": "#### C"}},
		},
		{
			"table after prose",
			"Your doctrine:\n" + table + "\n\nPick one.",
			[]fx{{"effect": "Your doctrine:"}, {"effect": table}, {"effect": "Pick one."}},
		},
		{
			"list set off by a blank line",
			"You gain:\n\n- A kit.\n- A skill, wrapped\n  onto two lines.\n\nThen rest.",
			[]fx{{"effect": "You gain:"}, {"effect": "- A kit.\n- A skill, wrapped onto two lines."}, {"effect": "Then rest."}},
		},
		{
			"list directly under its lead-in",
			"You gain:\n- A kit.\n- A skill.",
			[]fx{{"effect": "You gain:\n- A kit.\n- A skill."}},
		},
		{
			"indented paragraphs keep a list together (companion rules)",
			"- **Actions.** One.\n\n    You each move.\n\n    You share a turn.\n\n- **Strikes.** Two.\n- **Space.** Three.\n\nAfter.",
			[]fx{
				{"effect": "- **Actions.** One.\n\n    You each move.\n\n    You share a turn.\n\n- **Strikes.** Two.\n- **Space.** Three."},
				{"effect": "After."},
			},
		},
		{
			"blockquote, its annotation comment left out",
			"Text.\n\n<!-- @type: callout | @owner: loose -->\n> **More Essence**\n>\n> Essence is stuff.",
			[]fx{{"effect": "Text."}, {"effect": "> **More Essence**\n>\n> Essence is stuff."}},
		},

		{
			"wrapped prose and label lines join their paragraph",
			"First line\nsecond line.\n\n**Effect:** Labeled\nwrapped.",
			[]fx{{"effect": "First line second line."}, {"name": "Effect", "effect": "Labeled wrapped."}},
		},
		{
			"nested bullets keep their indentation",
			"- A.\n  - Under A.\n- B.",
			[]fx{{"effect": "- A.\n  - Under A.\n- B."}},
		},
		{
			"a label, table or heading directly under a list is not part of it",
			"- A.\n**Effect:** B.\n\n- C.\n| t |\n\n- D.\n#### H\n\nAfter.",
			[]fx{
				{"effect": "- A."},
				{"name": "Effect", "effect": "B."},
				{"effect": "- C."},
				{"effect": "| t |"},
				{"effect": "- D."},
				{"effect": "#### H\n\nAfter."},
			},
		},
		{
			"a wrapped tier line stays with its tier, a label under the list does not",
			"Roll:\n\n- **≤11:** You learn\n  the number.\n- **12-16:** You learn the levels.\n" +
				"- **17+:** You learn everything.\n**Effect:** After.",
			[]fx{tiered(fx{"effect": "Roll:"}), {"name": "Effect", "effect": "After."}},
		},
		{
			"a heading stays ahead of the tier list it heads",
			"Lead.\n\n#### Outcomes\n\n" + studiedTiers,
			[]fx{{"effect": "Lead."}, tiered(fx{"effect": "#### Outcomes"})},
		},
		{
			"a headed tier list may stand alone",
			"**Power Roll + Reason:**\n\n" + studiedTiers,
			[]fx{tiered(fx{"roll": "Power Roll + Reason"})},
		},

		// An entry takes one tier list: a second roll never overwrites the first.
		{
			"a second roll header keeps the first",
			"Lead.\n\n**Power Roll + Might:**\n\n- **≤11:** low.\n\n**Power Roll + Agility:**\n\n" +
				"- **12-16:** mid.\n- **17+:** high.",
			[]fx{
				{"effect": "Lead.", "roll": "Power Roll + Might", "tier1": "low."},
				{"effect": "**Power Roll + Agility:**", "tier2": "mid.", "tier3": "high."},
			},
		},
		{
			"a roll header after a header-less list does not head it",
			"Lead.\n\n- **≤11:** low.\n\n**Power Roll + Agility:**\n\n- **12-16:** mid.\n- **17+:** high.",
			[]fx{
				{"effect": "Lead.", "tier1": "low."},
				{"effect": "**Power Roll + Agility:**", "tier2": "mid.", "tier3": "high."},
			},
		},
		{
			"a full headed list after a partial one stands alone, whole",
			"Lead.\n\n- **12-16:** mid.\n\n**Power Roll + Reason:**\n\n" + studiedTiers,
			[]fx{
				{"effect": "Lead.", "tier2": "mid."},
				tiered(fx{"roll": "Power Roll + Reason"}),
			},
		},

		// Shapes a tier field cannot hold stay as text.
		{
			"tier list with nothing before it and no header",
			studiedTiers,
			[]fx{{"effect": studiedTiers}},
		},
		{
			"power roll header with no tier list",
			"**Power Roll + Reason:**\n\nNo list here.",
			[]fx{{"effect": "**Power Roll + Reason:**"}, {"effect": "No list here."}},
		},
		{
			"list mixing tier and other items",
			"Roll:\n\n- **≤11:** Low.\n- Also this.",
			[]fx{{"effect": "Roll:"}, {"effect": "- **≤11:** Low.\n- Also this."}},
		},
		{
			"tier item with a paragraph of its own",
			"Roll:\n\n- **≤11:** low.\n\n    More on low.",
			[]fx{{"effect": "Roll:"}, {"effect": "- **≤11:** low.\n\n    More on low."}},
		},
		{
			"tier key with more words than the field stands for",
			"Roll:\n\n- **17+ or a natural 19:** High.",
			[]fx{{"effect": "Roll:"}, {"effect": "- **17+ or a natural 19:** High."}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseFeatureEffects(t, tc.body)
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("effects:\n got %#v\nwant %#v", got, tc.want)
			}
		})
	}
}

// Nothing but the annotation comment may be lost: the entries of a body holding
// every block kind, written back out, give that body.
func TestFeatureParser_EffectsLoseNoText(t *testing.T) {
	body := strings.Join([]string{
		"*Lead.*",
		"#### Heading",
		"Prose under it.",
		"**Effect:** Labeled.",
		"**1 Essence:** Costed.",
		"| a | b |\n|---|---|\n| 1 | 2 |",
		"- one\n- two",
		"    Indented.",
		"- three",
		"Make a roll:",
		"**Power Roll + Might:**",
		studiedTiers,
		"> Quoted\n> twice.",
		"#### Last",
	}, "\n\n")

	var blocks []string
	for _, e := range parseFeatureEffects(t, strings.Replace(body, "> Quoted", "<!-- note -->\n> Quoted", 1)) {
		text, _ := e["effect"].(string)
		if label, ok := e["name"].(string); ok {
			text = "**" + label + ":** " + text
		}
		if label, ok := e["cost"].(string); ok {
			text = "**" + label + ":** " + text
		}
		blocks = append(blocks, text)
		if roll, ok := e["roll"].(string); ok {
			blocks = append(blocks, "**"+roll+":**")
		}
		if t1, ok := e["tier1"].(string); ok {
			blocks = append(blocks, "- **≤11:** "+t1+"\n- **12-16:** "+e["tier2"].(string)+"\n- **17+:** "+e["tier3"].(string))
		}
	}
	if got := strings.Join(blocks, "\n\n"); got != body {
		t.Errorf("entries put back together:\n%s\nwant:\n%s", got, body)
	}
}
