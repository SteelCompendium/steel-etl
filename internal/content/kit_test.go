package content

import (
	"strings"
	"testing"

	"github.com/SteelCompendium/steel-etl/internal/context"
	"github.com/SteelCompendium/steel-etl/internal/parser"
)

func TestKitParser(t *testing.T) {
	p := &KitParser{}

	if p.Type() != "kit" {
		t.Errorf("Type() = %q, want %q", p.Type(), "kit")
	}

	section := &parser.Section{
		Heading:      "Shining Armor",
		HeadingLevel: 3,
		Annotation:   map[string]string{"type": "kit", "id": "shining-armor"},
		BodySource: `The shining armor kit is for heroes who stand at the front of battle.

##### Equipment

Heavy armor, a melee weapon

##### Kit Bonuses

**Stamina Bonus:** +9

**Speed Bonus:** -1

**Melee Damage Bonus:** +2/+2/+2`,
	}

	ctx := context.NewContextStack(nil)
	result, err := p.Parse(ctx, section)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if result.Frontmatter["name"] != "Shining Armor" {
		t.Errorf("name = %v, want Shining Armor", result.Frontmatter["name"])
	}
	if result.Frontmatter["type"] != "kit" {
		t.Errorf("type = %v, want kit", result.Frontmatter["type"])
	}
	if result.ItemID != "shining-armor" {
		t.Errorf("ItemID = %q, want %q", result.ItemID, "shining-armor")
	}

	// Individual bonus fields extracted from **Field Bonus:** value lines
	if result.Frontmatter["stamina_bonus"] != "+9" {
		t.Errorf("stamina_bonus = %q, want +9", result.Frontmatter["stamina_bonus"])
	}
	if result.Frontmatter["speed_bonus"] != "-1" {
		t.Errorf("speed_bonus = %q, want -1", result.Frontmatter["speed_bonus"])
	}
	if result.Frontmatter["melee_damage_bonus"] != "+2/+2/+2" {
		t.Errorf("melee_damage_bonus = %q, want +2/+2/+2", result.Frontmatter["melee_damage_bonus"])
	}
	// Ranged Damage is not present, so should be excluded
	if _, exists := result.Frontmatter["ranged_damage_bonus"]; exists {
		t.Error("expected ranged_damage_bonus to be excluded (not in body)")
	}

	// Equipment text extracted from paragraph after ##### Equipment heading
	if result.Frontmatter["equipment_text"] != "Heavy armor, a melee weapon" {
		t.Errorf("equipment_text = %v, want 'Heavy armor, a melee weapon'", result.Frontmatter["equipment_text"])
	}
}

// TestKitParser_LinkSweptBonuses guards the regression where SCC link-swept kit
// bonus labels (e.g. "**[Speed](…) [Bonus](…):** +1") stopped matching the plain
// "Speed Bonus" key, leaving every Browse/kit card showing 0/—.
func TestKitParser_LinkSweptBonuses(t *testing.T) {
	p := &KitParser{}

	section := &parser.Section{
		Heading:      "Arcane Archer",
		HeadingLevel: 4,
		Annotation:   map[string]string{"type": "kit", "id": "arcane-archer"},
		BodySource: `The Arcane Archer kit combines magic and ranged strikes.

##### Equipment

You wear no armor and wield a bow.

##### Kit Bonuses

**[Speed](scc.v1:mcdm.heroes.v1/rule.character/speed) [Bonus](scc.v1:mcdm.heroes.v1/rule.dice/bonuses-and-penalties):** +1

**[Ranged](scc.v1:mcdm.heroes.v1/rule.combat/ranged) Damage [Bonus](scc.v1:mcdm.heroes.v1/rule.dice/bonuses-and-penalties):** +2/+2/+2

**[Ranged](scc.v1:mcdm.heroes.v1/rule.combat/ranged) [Distance](scc.v1:mcdm.heroes.v1/rule.combat/distance) [Bonus](scc.v1:mcdm.heroes.v1/rule.dice/bonuses-and-penalties):** +10

**Disengage [Bonus](scc.v1:mcdm.heroes.v1/rule.dice/bonuses-and-penalties):** +1`,
	}

	ctx := context.NewContextStack(nil)
	result, err := p.Parse(ctx, section)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	checks := map[string]string{
		"speed_bonus":           "+1",
		"ranged_damage_bonus":   "+2/+2/+2",
		"ranged_distance_bonus": "+10",
		"disengage_bonus":       "+1",
	}
	for field, want := range checks {
		if got := result.Frontmatter[field]; got != want {
			t.Errorf("%s = %q, want %q", field, got, want)
		}
	}
}

// TestExtractField_PreservesValueLinks guards that a field's value keeps its SCC
// links — for both a plain label and a link-swept label (class potency, where the
// label *and* the value carry links). Only the label is stripped, to match it.
func TestExtractField_PreservesValueLinks(t *testing.T) {
	cases := []struct{ name, body, field, want string }{
		{
			name:  "plain label, linked value",
			body:  "**Effect:** The creature can [fly](scc.v1:mcdm.heroes.v1/movement/fly) freely.",
			field: "Effect",
			want:  "The creature can [fly](scc.v1:mcdm.heroes.v1/movement/fly) freely.",
		},
		{
			name:  "link-swept label, linked value",
			body:  "**Average [Potency](scc.v1:mcdm.heroes.v1/rule.character/potency):** [Presence](scc.v1:mcdm.heroes.v1/rule.character/presence) − 1",
			field: "Average Potency",
			want:  "[Presence](scc.v1:mcdm.heroes.v1/rule.character/presence) − 1",
		},
	}
	for _, c := range cases {
		if got := extractField(c.body, c.field); got != c.want {
			t.Errorf("%s: extractField = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestKitParser_SignatureAbility(t *testing.T) {
	p := &KitParser{}

	// Build a section tree that mirrors the real parsed structure:
	// H4 Kit (annotated) → H5 Signature Ability (unannotated) → H6 Fade (annotated)
	fadeSection := &parser.Section{
		Heading:      "Fade",
		HeadingLevel: 6,
		Annotation:   map[string]string{"type": "ability", "subtype": "signature"},
		BodySource: `*A stab, and a few quick, careful steps back.*

| **Melee, Ranged, Strike, Weapon** |     **Main action** |
|-----------------------------------|--------------------:|
| **📏 Melee 1 or ranged 10**       | **🎯 One creature** |

**Power Roll + Might or Agility:**

- **≤11:** 3 + M or A damage; you can shift 1 square
- **12-16:** 6 + M or A damage; you can shift up to 2 squares
- **17+:** 8 + M or A damage; you can shift up to 3 squares`,
	}

	sigAbilityHeading := &parser.Section{
		Heading:      "Signature Ability",
		HeadingLevel: 5,
		// Unannotated — folds into kit body via FullBodySource
		Children: []*parser.Section{fadeSection},
	}
	fadeSection.Parent = sigAbilityHeading

	kitSection := &parser.Section{
		Heading:      "Cloak and Dagger",
		HeadingLevel: 4,
		Annotation:   map[string]string{"type": "kit", "id": "cloak-and-dagger"},
		BodySource: `Providing throwable light weapons and light armor.

##### Equipment

You wear light armor and wield one or two light weapons.

##### Kit Bonuses

**Stamina Bonus:** +3 per echelon

**Speed Bonus:** +2

**Melee Damage Bonus:** +1/+1/+1

**Ranged Damage Bonus:** +1/+1/+1`,
		Children: []*parser.Section{sigAbilityHeading},
	}
	sigAbilityHeading.Parent = kitSection

	ctx := context.NewContextStack(nil)
	result, err := p.Parse(ctx, kitSection)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Kit fields
	if result.Frontmatter["name"] != "Cloak and Dagger" {
		t.Errorf("name = %v, want Cloak and Dagger", result.Frontmatter["name"])
	}
	if result.Frontmatter["stamina_bonus"] != "+3 per echelon" {
		t.Errorf("stamina_bonus = %q, want +3 per echelon", result.Frontmatter["stamina_bonus"])
	}

	// Signature ability should be in Children
	if result.Children == nil {
		t.Fatal("expected Children to be populated")
	}
	sig, ok := result.Children["signature_ability"]
	if !ok {
		t.Fatal("expected signature_ability in Children")
	}
	if sig.Frontmatter["name"] != "Fade" {
		t.Errorf("signature_ability name = %v, want Fade", sig.Frontmatter["name"])
	}
	if sig.Frontmatter["type"] != "ability" {
		t.Errorf("signature_ability type = %v, want ability", sig.Frontmatter["type"])
	}
	if sig.Frontmatter["subtype"] != "signature" {
		t.Errorf("signature_ability subtype = %v, want signature", sig.Frontmatter["subtype"])
	}
	if sig.Frontmatter["action_type"] != "Main action" {
		t.Errorf("signature_ability action_type = %v, want Main action", sig.Frontmatter["action_type"])
	}
}

// TestKitParser_KitTypeFromSignatureKeywords covers SC-116: KitParser derives
// `kit_type` (Martial/Magic/Psionic) once from the signature ability's
// keywords and stamps it into frontmatter — replacing the site's former
// per-render keyword sniff, which ran against the already-carded page body and
// so silently mis-bucketed every kit as Martial on the Browse index tile (see
// internal/site kit_page_test.go TestKitKind_MisBucketRegression).
func TestKitParser_KitTypeFromSignatureKeywords(t *testing.T) {
	p := &KitParser{}

	newKit := func(name, kw string) *parser.Section {
		sig := &parser.Section{
			Heading:      "Sig",
			HeadingLevel: 6,
			Annotation:   map[string]string{"type": "ability", "subtype": "signature"},
			BodySource: `*Flavor.*

| **` + kw + `** | **Main action** |
|---|---|
| **Melee 1** | **One creature** |`,
		}
		sigHeading := &parser.Section{Heading: "Signature Ability", HeadingLevel: 5, Children: []*parser.Section{sig}}
		sig.Parent = sigHeading
		kit := &parser.Section{
			Heading:      name,
			HeadingLevel: 4,
			Annotation:   map[string]string{"type": "kit", "id": Slugify(name)},
			BodySource:   "A kit.\n\n##### Equipment\n\nA weapon.",
			Children:     []*parser.Section{sigHeading},
		}
		sigHeading.Parent = kit
		return kit
	}

	cases := []struct {
		name, keywords, want string
	}{
		{"Battlemind", "Psionic, Melee, Strike", "Psionic"},
		{"Arcane Archer", "Magic, Ranged, Strike", "Magic"},
		{"Panther", "Melee, Strike, Weapon", "Martial"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := p.Parse(context.NewContextStack(nil), newKit(tc.name, tc.keywords))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			if got := result.Frontmatter["kit_type"]; got != tc.want {
				t.Errorf("kit_type = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestKitParser_KitTypeIgnoresLinkTargets covers LOW-1 (SC-116 review round
// 1): keywords are unstripped markdown, so a keyword linked to a target whose
// URL contains "Magic"/"Psionic" must not flip an otherwise-Martial kit's
// derived kit_type -- only the link's display text counts. The real corpus's
// "Magic; Light Weapon" keyword (no link) must still read Magic, proving the
// fix strips link targets rather than switching to exact-equality matching.
func TestKitParser_KitTypeIgnoresLinkTargets(t *testing.T) {
	p := &KitParser{}

	newKit := func(name, kw string) *parser.Section {
		sig := &parser.Section{
			Heading:      "Sig",
			HeadingLevel: 6,
			Annotation:   map[string]string{"type": "ability", "subtype": "signature"},
			BodySource: `*Flavor.*

| **` + kw + `** | **Main action** |
|---|---|
| **Melee 1** | **One creature** |`,
		}
		sigHeading := &parser.Section{Heading: "Signature Ability", HeadingLevel: 5, Children: []*parser.Section{sig}}
		sig.Parent = sigHeading
		kit := &parser.Section{
			Heading:      name,
			HeadingLevel: 4,
			Annotation:   map[string]string{"type": "kit", "id": Slugify(name)},
			BodySource:   "A kit.\n\n##### Equipment\n\nA weapon.",
			Children:     []*parser.Section{sigHeading},
		}
		sigHeading.Parent = kit
		return kit
	}

	cases := []struct {
		name, keywords, want string
	}{
		// The link target contains "Magic", but the display text ("Melee")
		// does not -- must NOT flip this Martial kit to Magic.
		{"Link Target Not Display Text", "[Melee](https://example.com/Magic), Strike", "Martial"},
		// Real corpus case: no link, a literal "Magic" substring inside a
		// combined keyword string -- must still read Magic.
		{"Magic Light Weapon", "Magic; Light Weapon", "Magic"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := p.Parse(context.NewContextStack(nil), newKit(tc.name, tc.keywords))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			if got := result.Frontmatter["kit_type"]; got != tc.want {
				t.Errorf("kit_type = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestKitParser_KitTypeDefaultsMartialWithoutSignature covers a kit with no
// signature ability at all — kit_type still defaults to "Martial" (matches the
// site's pre-existing default for a kind-less kit).
func TestKitParser_KitTypeDefaultsMartialWithoutSignature(t *testing.T) {
	p := &KitParser{}
	section := &parser.Section{
		Heading:      "Simple Kit",
		HeadingLevel: 4,
		Annotation:   map[string]string{"type": "kit", "id": "simple-kit"},
		BodySource:   "**Speed Bonus:** +1",
	}
	result, err := p.Parse(context.NewContextStack(nil), section)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if got := result.Frontmatter["kit_type"]; got != "Martial" {
		t.Errorf("kit_type = %v, want Martial", got)
	}
}

// TestKitParser_KitTypeAnnotationOverride covers the explicit `@kit-type:`
// annotation path — it must win over the derived sniff.
func TestKitParser_KitTypeAnnotationOverride(t *testing.T) {
	p := &KitParser{}
	section := &parser.Section{
		Heading:      "Odd Kit",
		HeadingLevel: 4,
		Annotation:   map[string]string{"type": "kit", "id": "odd-kit", "kit-type": "Stormwight"},
		BodySource:   "**Speed Bonus:** +1",
	}
	result, err := p.Parse(context.NewContextStack(nil), section)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if got := result.Frontmatter["kit_type"]; got != "Stormwight" {
		t.Errorf("kit_type = %v, want annotation override Stormwight", got)
	}
}

// TestKitParser_KitTypeAnnotationEmptyValueFallsThroughToDerivation covers
// LOW-2 (SC-116 review round 1): an `@kit-type:` annotation that parses to an
// empty (or whitespace-only) value must not suppress derivation and emit
// kit_type: "" -- it must fall through to the derived value instead.
func TestKitParser_KitTypeAnnotationEmptyValueFallsThroughToDerivation(t *testing.T) {
	p := &KitParser{}
	sig := &parser.Section{
		Heading:      "Sig",
		HeadingLevel: 6,
		Annotation:   map[string]string{"type": "ability", "subtype": "signature"},
		BodySource: `*Flavor.*

| **Magic, Ranged, Strike** | **Main action** |
|---|---|
| **Melee 1** | **One creature** |`,
	}
	sigHeading := &parser.Section{Heading: "Signature Ability", HeadingLevel: 5, Children: []*parser.Section{sig}}
	sig.Parent = sigHeading
	kit := &parser.Section{
		Heading:      "Blank Annotation Kit",
		HeadingLevel: 4,
		Annotation:   map[string]string{"type": "kit", "id": "blank-annotation-kit", "kit-type": "  "},
		BodySource:   "A kit.\n\n##### Equipment\n\nA weapon.",
		Children:     []*parser.Section{sigHeading},
	}
	sigHeading.Parent = kit

	result, err := p.Parse(context.NewContextStack(nil), kit)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if got := result.Frontmatter["kit_type"]; got != "Magic" {
		t.Errorf("kit_type = %q, want derived Magic (a blank annotation value must not suppress derivation)", got)
	}
}

func TestKitParser_NoSignatureAbility(t *testing.T) {
	p := &KitParser{}

	section := &parser.Section{
		Heading:      "Simple Kit",
		HeadingLevel: 4,
		Annotation:   map[string]string{"type": "kit", "id": "simple-kit"},
		BodySource:   "**Speed Bonus:** +1",
	}

	ctx := context.NewContextStack(nil)
	result, err := p.Parse(ctx, section)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if result.Children != nil {
		t.Error("expected Children to be nil when no signature ability")
	}
}

func TestAncestryParser(t *testing.T) {
	p := &AncestryParser{}

	if p.Type() != "ancestry" {
		t.Errorf("Type() = %q, want %q", p.Type(), "ancestry")
	}

	section := &parser.Section{
		Heading:      "Dwarf",
		HeadingLevel: 3,
		Annotation:   map[string]string{"type": "ancestry"},
		BodySource: `Dwarves are stout folk known for their craftsmanship.

**Signature Trait:** Sturdy`,
	}

	ctx := context.NewContextStack(nil)
	result, err := p.Parse(ctx, section)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if result.Frontmatter["name"] != "Dwarf" {
		t.Errorf("name = %v, want Dwarf", result.Frontmatter["name"])
	}
	if result.Frontmatter["signature_trait_name"] != "Sturdy" {
		t.Errorf("signature_trait_name = %v, want Sturdy", result.Frontmatter["signature_trait_name"])
	}
	if result.ItemID != "dwarf" {
		t.Errorf("ItemID = %q, want %q", result.ItemID, "dwarf")
	}
	if len(result.TypePath) != 1 || result.TypePath[0] != "ancestry" {
		t.Errorf("TypePath = %v, want [ancestry]", result.TypePath)
	}
}

func TestTitleParser(t *testing.T) {
	p := &TitleParser{}

	section := &parser.Section{
		Heading:      "Mentor",
		HeadingLevel: 4,
		Annotation:   map[string]string{"type": "title", "echelon": "1"},
		BodySource:   "You share your expertise with others.\n\n**Benefits:**\n- Gain a follower\n- +1 to Presence tests",
	}

	ctx := context.NewContextStack(nil)
	result, err := p.Parse(ctx, section)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if result.Frontmatter["echelon"] != "1" {
		t.Errorf("echelon = %v, want 1", result.Frontmatter["echelon"])
	}

	benefits, ok := result.Frontmatter["benefits"].([]string)
	if !ok {
		t.Fatal("expected benefits to be []string")
	}
	if len(benefits) != 2 {
		t.Errorf("expected 2 benefits, got %d", len(benefits))
	}
}

func TestTreasureParser(t *testing.T) {
	p := &TreasureParser{}

	section := &parser.Section{
		Heading:      "Healing Potion",
		HeadingLevel: 4,
		Annotation:   map[string]string{"type": "treasure", "treasure-type": "consumable"},
		BodySource:   "A vial of crimson liquid.\n\n**Level:** 1",
	}

	ctx := context.NewContextStack(nil)
	result, err := p.Parse(ctx, section)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if result.Frontmatter["treasure_type"] != "consumable" {
		t.Errorf("treasure_type = %v, want consumable", result.Frontmatter["treasure_type"])
	}
	if result.Frontmatter["level"] != "1" {
		t.Errorf("level = %v, want 1", result.Frontmatter["level"])
	}
}

// stormwightDoc mirrors the book's "Stormwight Kits" shape (SC-761): a
// feature-group whose shared "Kit Features" feature owns the one "Equipment"
// feature, and kits whose "Kit Bonuses" is an annotated feature of its own. The
// form sections carry bonus lines of their own, which are not kit bonuses.
const stormwightDoc = `<!-- @type: feature-group | @id: stormwight-kits -->
### Stormwight Kits

<!-- @type: feature -->
#### Kit Features

All stormwight kits have the following features in common.

<!-- @type: feature -->
##### Equipment

You wear no armor and wield only your unarmed [strikes](scc.v1:mcdm.heroes.v1/rule.combat/strike).

<!-- @type: kit | @id: vuken -->
#### Vuken

A wolf kit.

<!-- @type: feature -->
##### Animal Form: Wolf

- **Stability Bonus:** +5

<!-- @type: feature -->
##### Kit Bonuses

- **[Stamina](scc.v1:mcdm.heroes.v1/rule.health/stamina) [Bonus](scc.v1:mcdm.heroes.v1/rule.dice/bonuses-and-penalties):** +9 per echelon
- **Speed Bonus:** +2

<!-- @type: kit | @id: armed -->
#### Armed

A kit with its own equipment.

<!-- @type: feature -->
##### Equipment

You wear light armor.

<!-- @type: kit | @id: inline -->
#### Inline

##### Equipment

You wield a whip.

<!-- @type: feature-group | @id: plain-kits -->
### Plain Kits

<!-- @type: kit | @id: geared -->
#### Geared

<!-- @type: feature -->
##### Equipment

You wear heavy armor.

<!-- @type: kit | @id: bare -->
#### Bare

A kit without equipment.

### Loose Kits

<!-- @type: feature -->
#### Loose Rules

<!-- @type: feature -->
##### Equipment

Not a kit's equipment.

<!-- @type: kit | @id: loose -->
#### Loose

A kit outside any group.
`

func parseStormwightKit(t *testing.T, heading string) *ParsedContent {
	t.Helper()
	doc, err := parser.ParseDocument([]byte(stormwightDoc))
	if err != nil {
		t.Fatalf("ParseDocument failed: %v", err)
	}
	for _, root := range doc.Sections {
		for _, s := range root.AllSections() {
			if s.Heading == heading && s.Type() == "kit" {
				result, err := (&KitParser{}).Parse(context.NewContextStack(nil), s)
				if err != nil {
					t.Fatalf("Parse failed: %v", err)
				}
				return result
			}
		}
	}
	t.Fatalf("no kit section %q", heading)
	return nil
}

func TestKitParser_AnnotatedKitBonuses(t *testing.T) {
	result := parseStormwightKit(t, "Vuken")
	if got := result.Frontmatter["stamina_bonus"]; got != "+9 per echelon" {
		t.Errorf("stamina_bonus = %v, want +9 per echelon", got)
	}
	if got := result.Frontmatter["speed_bonus"]; got != "+2" {
		t.Errorf("speed_bonus = %v, want +2", got)
	}
	// The annotated section is published as its own entry, so the kit body
	// does not take it in.
	if strings.Contains(result.Body, "+9 per echelon") {
		t.Errorf("body must not include the annotated Kit Bonuses section:\n%s", result.Body)
	}
}

func TestKitParser_FormBonusesAreNotKitBonuses(t *testing.T) {
	result := parseStormwightKit(t, "Vuken")
	if got, ok := result.Frontmatter["stability_bonus"]; ok {
		t.Errorf("stability_bonus = %v, want absent (it belongs to the animal form)", got)
	}
}

func TestKitParser_GroupSharedEquipment(t *testing.T) {
	result := parseStormwightKit(t, "Vuken")
	want := "You wear no armor and wield only your unarmed [strikes](scc.v1:mcdm.heroes.v1/rule.combat/strike)."
	if got := result.Frontmatter["equipment_text"]; got != want {
		t.Errorf("equipment_text = %v, want %q", got, want)
	}
}

func TestKitParser_OwnEquipmentWins(t *testing.T) {
	for kit, want := range map[string]string{
		"Armed":  "You wear light armor.", // own annotated child
		"Inline": "You wield a whip.",     // own body
	} {
		if got := parseStormwightKit(t, kit).Frontmatter["equipment_text"]; got != want {
			t.Errorf("%s: equipment_text = %v, want %q", kit, got, want)
		}
	}
}

func TestKitParser_NoSharedEquipmentStaysEmpty(t *testing.T) {
	// Bare sits in a feature-group with no shared Equipment (Geared's is its
	// own). Loose sits in none, though a feature beside it has an Equipment.
	for _, kit := range []string{"Bare", "Loose"} {
		if got, ok := parseStormwightKit(t, kit).Frontmatter["equipment_text"]; ok {
			t.Errorf("%s: equipment_text = %v, want absent", kit, got)
		}
	}
}
