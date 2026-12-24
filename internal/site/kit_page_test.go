package site

import (
	"strings"
	"testing"
)

// A representative kit body as the md-linked page carries it (pre-embed): a
// flavor paragraph, ## Equipment / ## Kit Bonuses sections, and a Signature
// Ability section whose ability heading carries the {data-scc} marker stamped by
// RenderSubtree. signatureFromBody reads the keyword table row for kind detection.
const kitTestBody = `The Ranger kit outfits you with medium armor and weapons.

## Equipment

You wear medium armor and wield a bow and a medium weapon.

## Kit Bonuses

**Stamina Bonus:** +6 per echelon

**Speed Bonus:** +1

## Signature Ability

### Hamstring Shot {data-scc="mcdm.heroes.v1/feature.ability.ranger/hamstring-shot"}

| **Ranged, Strike, Weapon** | **Main action** |
|----------------------------|-----------------|
`

const kitTestFM = "equipment_text: You wear medium armor and wield a bow and a medium weapon.\n" +
	"flavor: The Ranger kit outfits you with medium armor and weapons.\n" +
	"melee_damage_bonus: +1/+1/+1\n" +
	"name: Ranger\n" +
	"ranged_distance_bonus: \"+5\"\n" +
	"speed_bonus: \"+1\"\n" +
	"stamina_bonus: +6 per echelon\n" +
	"type: kit"

func TestRenderKitPlate(t *testing.T) {
	got := renderKitPlate(kitTestFM, kitTestBody)
	wants := []string{
		`<section class="sc-kit sc-fil">`,
		`<header class="sc-head sc-kit__head">`, // shared 6-slot card header
		`Martial Kit`,                          // eyebrow: ranged/strike/weapon → not psionic/magic
		`sc-head__left-primary`,                // name lands in the primary slot
		`>Ranger</h2>`,                         // name as the h2 primary
		`sc-kit__crest`,                        // backpack crest
		`The Ranger kit outfits you with medium armor`, // flavor, untruncated
		`<div class="sc-kit__band-head">Equipment</div>`,
		`You wear medium armor and wield a bow and a medium weapon.`,
		`<div class="sc-kit__band-head">Kit Bonuses</div>`,
		`<div class="l">Stamina per Echelon</div>`,
		`<div class="l">Stability</div>`, // absent bonus still gets a fixed slot
		`<div class="l">Ranged Dist</div>`,
		`<div class="sc-kit__band-head">Signature Ability</div>`, // sig band head present (body has a marker)
		`</section>`,
	}
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("plate missing %q\n--- got ---\n%s", w, got)
		}
	}
	// The +6-per-echelon stamina bonus is shortened to its value (per kitCard).
	if !strings.Contains(got, `+6`) || strings.Contains(got, `+6 per echelon`) {
		t.Errorf("stamina bonus should be shortened to its value\n%s", got)
	}
	// Every absent bonus renders as an em dash in its fixed slot (the approved
	// all-8 grid). Here stability and melee-distance are absent.
	if !strings.Contains(got, `<div class="v">—</div><div class="l">Stability</div>`) {
		t.Errorf("absent Stability bonus should render as an em dash\n%s", got)
	}
	if !strings.Contains(got, `<div class="v">—</div><div class="l">Melee Dist</div>`) {
		t.Errorf("absent Melee Dist bonus should render as an em dash\n%s", got)
	}
	// Contiguity: md_in_html requires no blank lines in the raw-HTML plate.
	if strings.Contains(got, "\n\n") {
		t.Errorf("plate must be a contiguous block (no blank lines) for md_in_html\n%s", got)
	}
}

func TestBuildKitPage_NonKitUnchanged(t *testing.T) {
	in := []byte("---\ntype: ability\nname: Dragon Breath\n---\n\nbody\n")
	out, ok := buildKitPage(in)
	if ok {
		t.Fatalf("expected ok=false for type: ability")
	}
	if string(out) != string(in) {
		t.Fatalf("non-kit data should pass through unchanged")
	}
}

func TestBuildKitPage_PreservesMarkerAfterPlate(t *testing.T) {
	in := []byte("---\n" + kitTestFM + "\n---\n\n" + kitTestBody + "\n")
	out, ok := buildKitPage(in)
	if !ok {
		t.Fatalf("expected ok=true for type: kit")
	}
	s := string(out)
	marker := `### Hamstring Shot {data-scc="mcdm.heroes.v1/feature.ability.ranger/hamstring-shot"}`
	if !strings.Contains(s, marker) {
		t.Fatalf("output must preserve the signature-ability {data-scc} marker for embed\n%s", s)
	}
	// The marker MUST come AFTER the closed plate, else embedItemCards' swallow
	// (to the next heading / EOF) would eat the </section> close.
	if strings.Index(s, "</section>") > strings.Index(s, marker) {
		t.Fatalf("marker must follow </section> so embed cannot swallow the plate close\n%s", s)
	}
	// Frontmatter is preserved verbatim.
	if !strings.HasPrefix(s, "---\n"+kitTestFM+"\n---\n\n") {
		t.Fatalf("frontmatter must be preserved verbatim\n%s", s)
	}
	// The original ability table markdown is dropped (embed supplies the card).
	if strings.Contains(s, "Ranged, Strike, Weapon") {
		t.Errorf("original ability markdown should be dropped; embed supplies the card\n%s", s)
	}
}

func TestBuildKitPage_NoSignatureAbility(t *testing.T) {
	body := "A simple kit.\n\n## Equipment\n\nA dagger.\n"
	fm := "equipment_text: A dagger.\nname: Simple\ntype: kit"
	out, ok := buildKitPage([]byte("---\n" + fm + "\n---\n\n" + body))
	if !ok {
		t.Fatalf("expected ok=true")
	}
	s := string(out)
	if strings.Contains(s, "Signature Ability") {
		t.Errorf("kit without a signature ability must omit the Signature Ability band\n%s", s)
	}
	if !strings.Contains(s, `<div class="sc-kit__band-head">Equipment</div>`) {
		t.Errorf("plate should still render without a signature ability\n%s", s)
	}
}

// TestKitKind covers the SC-116 frontmatter-first path: kitKind reads the
// `kit_type` field the pipeline now emits (KitParser.deriveKitType) and never
// touches body at all when it's present.
func TestKitKind(t *testing.T) {
	cases := []struct {
		name, fm, want string
	}{
		{"Martial from frontmatter", "kit_type: Martial", "Martial"},
		{"Magic from frontmatter", "kit_type: Magic", "Magic"},
		{"Psionic from frontmatter", "kit_type: Psionic", "Psionic"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := kitKind(tc.fm, ""); got != tc.want {
				t.Errorf("kitKind(%q, \"\") = %q, want %q", tc.fm, got, tc.want)
			}
		})
	}
}

// TestKitKind_FallbackSniff covers the defensive body-sniff fallback for
// content that predates SC-116 (no `kit_type` frontmatter at all) — the OLD
// sole mechanism, kept only as a safety net now that frontmatter is primary.
func TestKitKind_FallbackSniff(t *testing.T) {
	sig := func(kw string) string {
		return "## Signature Ability\n\n### A\n\n| **" + kw + "** | x |\n"
	}
	cases := map[string]string{
		sig("Psionic, Strike"): "Psionic",
		sig("Magic, Ranged"):   "Magic",
		sig("Weapon, Melee"):   "Martial",
		"":                     "Martial", // no signature ability → default Martial
	}
	for body, want := range cases {
		if got := kitKind("", body); got != want {
			t.Errorf("kitKind(\"\", %q) = %q, want %q", body, got, want)
		}
	}
}

// TestKitKind_MisBucketRegression is the regression the fallback sniff itself
// used to fall victim to before SC-116: kitCard (the Browse index tile) reads
// the kit page's body AFTER buildKitPage's plate transform, which replaces the
// "## Signature Ability" heading with the rendered plate — so the OLD
// body-only sniff always fell through to "Martial", mis-bucketing every
// Psionic/Magic kit on the index (verified: 25/25 real kit tiles showed
// "Martial Kit" pre-fix). A post-transform body (plate HTML + a bare
// {data-scc} marker heading, no "## Signature Ability" text) proves the
// fallback alone would still get this wrong — kitKind only gets it right
// because frontmatter now wins.
func TestKitKind_MisBucketRegression(t *testing.T) {
	postTransformBody := `<section class="sc-kit sc-fil">
<div class="sc-kit__band sc-kit__band--sig"><div class="sc-kit__band-head">Signature Ability</div></div>
</section>

### Fade {data-scc="mcdm.heroes.v1/feature.ability.battlemind/fade"}
`
	// The fallback alone (no frontmatter) mis-buckets a real Psionic kit as
	// Martial — proving the bug the old sole mechanism had.
	if got := kitKind("", postTransformBody); got != "Martial" {
		t.Fatalf("fallback sniff over post-transform body = %q, want the (wrong) %q — this test's premise changed, re-check the regression", got, "Martial")
	}
	// With SC-116's frontmatter present, the SAME post-transform body now
	// correctly reads Psionic.
	if got := kitKind("kit_type: Psionic", postTransformBody); got != "Psionic" {
		t.Errorf("kitKind with kit_type frontmatter = %q, want %q (SC-116 regression)", got, "Psionic")
	}
}

// stormwightTestBody is a stormwight kit page as the md-linked page carries it:
// the kit's feature headings surround the signature ability (SC-761).
const stormwightTestBody = `A wolf kit.

## Aspect Benefits {data-scc="mcdm.heroes.v1/feature.fury.vuken/aspect-benefits"}

Aspect prose.

## Animal Form: Wolf {data-scc="mcdm.heroes.v1/feature.fury.vuken/animal-form-wolf"}

Wolf prose.

## Kit Bonuses {data-scc="mcdm.heroes.v1/feature.fury.vuken/kit-bonuses"}

- **Speed Bonus:** +2

## Signature Ability

### Unbalancing Attack {data-scc="mcdm.heroes.v1/feature.ability.vuken/unbalancing-attack"}

| **Melee, Strike, Weapon** | **Main action** |

## Growing Ferocity {data-scc="mcdm.heroes.v1/feature.fury.vuken/growing-ferocity"}

### Vuken Growing Ferocity Table
`

const stormwightTestFM = "equipment_text: You wield only your unarmed [strikes](../rule/combat/strike.md).\n" +
	"name: Vuken\n" +
	"type: kit"

func TestBuildKitPage_SignatureFirstThenOtherFeatures(t *testing.T) {
	out, ok := buildKitPage([]byte("---\n" + stormwightTestFM + "\n---\n\n" + stormwightTestBody))
	if !ok {
		t.Fatalf("expected ok=true")
	}
	_, after, found := strings.Cut(string(out), "</section>\n")
	if !found {
		t.Fatalf("no plate in output\n%s", out)
	}
	var headings []string
	for _, line := range strings.Split(after, "\n") {
		if line != "" {
			headings = append(headings, line)
		}
	}
	want := []string{
		`### Unbalancing Attack {data-scc="mcdm.heroes.v1/feature.ability.vuken/unbalancing-attack"}`,
		`## Aspect Benefits {data-scc="mcdm.heroes.v1/feature.fury.vuken/aspect-benefits"}`,
		`## Animal Form: Wolf {data-scc="mcdm.heroes.v1/feature.fury.vuken/animal-form-wolf"}`,
		`## Growing Ferocity {data-scc="mcdm.heroes.v1/feature.fury.vuken/growing-ferocity"}`,
	}
	if strings.Join(headings, "\n") != strings.Join(want, "\n") {
		t.Errorf("headings after the plate:\n%s\nwant:\n%s", strings.Join(headings, "\n"), strings.Join(want, "\n"))
	}
}

// The plate is raw HTML, so its hrefs resolve against the page URL
// (kit/vuken/), one level below the file the markdown link was written in.
func TestBuildKitPage_StormwightEquipmentLinkResolves(t *testing.T) {
	out, _ := buildKitPage([]byte("---\n" + stormwightTestFM + "\n---\n\n" + stormwightTestBody))
	if !strings.Contains(string(out), `<a href="../../rule/combat/strike/">strikes</a>`) {
		t.Errorf("equipment link must resolve from kit/vuken/\n%s", out)
	}
}

// linkedEquipmentFM is an ordinary kit (no feature headings) whose equipment
// sentence carries a link, as Martial Artist's and Pugilist's do.
const linkedEquipmentFM = "equipment_text: You wield only your unarmed [strikes](../rule/combat/strike.md).\n" +
	"name: Pugilist\n" +
	"type: kit"

func TestBuildKitPage_EquipmentLinkResolvesFromPageURL(t *testing.T) {
	out, _ := buildKitPage([]byte("---\n" + linkedEquipmentFM + "\n---\n\n" + kitTestBody))
	if !strings.Contains(string(out), `<a href="../../rule/combat/strike/">strikes</a>`) {
		t.Errorf("equipment link must resolve from kit/pugilist/\n%s", out)
	}
}
