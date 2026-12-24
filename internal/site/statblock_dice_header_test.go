package site

import (
	"strings"
	"testing"
)

// diceHeaderIslandBlock is a statblock ability headed like Laser Lancet (SC-751),
// with the given paragraph between the spec table and the tier list.
func diceHeaderIslandBlock(header string) string {
	return "> 🏹 **Laser Lancet (Signature Ability)**\n" +
		">\n" +
		"> | **Ranged, Strike, Weapon** | **Main action** |\n" +
		"> |----------------------------|----------------:|\n" +
		"> | **📏 Ranged 3** | **🎯 One creature or object** |\n" +
		">\n" +
		"> " + header + "\n" +
		">\n" +
		"> - **≤11:** 5 fire damage\n" +
		"> - **12-16:** 8 fire damage\n" +
		"> - **17+:** 11 fire damage\n" +
		">\n" +
		"> **Effect:** The target takes 2d10 + 5 damage.\n"
}

// A bold dice header heads the card panel the same way dice in the title do
// (Diabolic Probe): "Power Roll" + "2d10 + highest characteristic".
func TestBuildStatblockIsland_DiceHeader(t *testing.T) {
	const wantHead = `<span class="pre">Power Roll</span><span class="chars">2d10 + highest characteristic</span>`
	cases := map[string]string{
		"plain":       "**2d10 + highest characteristic:**",
		"linked text": "**2d10 + [highest characteristic](../../rule/characteristic.md):**",
	}
	for name, header := range cases {
		t.Run(name, func(t *testing.T) {
			feats := parseStatblockIslandFeatures(diceHeaderIslandBlock(header))
			if len(feats) != 1 {
				t.Fatalf("got %d features, want 1", len(feats))
			}
			effects := feats[0].Effects
			if len(effects) != 2 || effects[0].Roll == nil || effects[0].Effect != "" || effects[1].Name != "Effect" {
				t.Fatalf("effects = %+v, want a roll entry then the Effect entry", effects)
			}
			if len(effects[0].Roll.Tiers) != 3 {
				t.Errorf("tiers = %v", effects[0].Roll.Tiers)
			}
			if html := renderStatblockFeature(feats[0]); !strings.Contains(html, wantHead) {
				t.Errorf("card head missing %q:\n%s", wantHead, html)
			}
		})
	}
}
