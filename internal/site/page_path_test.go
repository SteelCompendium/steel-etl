package site

import "testing"

// The mapping the site builder and the SCC API writer share: an md-linked source
// page (plus its SCC code) to the URL path the built site serves it at.
func TestPageURLPath(t *testing.T) {
	cfg := &Config{
		Books: []BookConfig{
			{Key: "mcdm.heroes.v1", Folder: "heroes"},
			{Key: "mcdm.monsters.v1", Folder: "bestiary"},
		},
		Sections: []SectionConfig{
			{
				Name:    "Browse",
				Include: []string{"class/", "kit/", "feature/", "skill/", "monster/"},
				Exclude: []string{"feature/internal/"},
				Groups:  []GroupConfig{{MatchType: "kit", From: "feature/ability", Label: "Kits", Flatten: true}},
			},
			{Name: "Read", Include: []string{"chapter/"}, GroupByBook: true},
		},
	}
	exists := func(rel string) bool { return rel == "kit/sniper.md" }

	tests := []struct {
		name, relPath, scc, want string
	}{
		{"statblock hoist", "monster/goblin/statblock/goblin-runner.md",
			"mcdm.monsters.v1/monster.goblin.statblock/goblin-runner", "Browse/monster/goblin/goblin-runner/"},
		{"retainer", "monster/retainer/statblock/angulotl-hopper.md",
			"mcdm.monsters.v1/monster.retainer.statblock/angulotl-hopper", "Browse/monster/retainer/angulotl-hopper/"},
		{"fixture featureblock hoist", "monster/fixture/demon/featureblock/the-boil.md",
			"mcdm.summoner.v1/monster.fixture.demon.featureblock/the-boil", "Browse/monster/fixture/demon/the-boil/"},
		{"advancement-features flatten", "monster/fixture/demon/advancement-features/the-boil.md",
			"mcdm.summoner.v1/monster.fixture.demon.advancement-features/the-boil", "Browse/monster/fixture/demon/the-boil-advancement-features/"},
		{"monster group landing", "monster/group/goblin.md",
			"mcdm.monsters.v1/monster.group/goblin", "Browse/monster/goblin/"},
		{"skill group landing", "skill/group/crafting.md",
			"mcdm.heroes.v1/skill.group/crafting", "Browse/skill/crafting/"},
		{"kit ability flatten", "feature/ability/sniper/patient-shot.md",
			"mcdm.heroes.v1/feature.ability.sniper/patient-shot", "Browse/feature/ability/Kits/sniper-patient-shot/"},
		{"non-kit ability", "feature/ability/fury/level-1/gouge.md",
			"mcdm.heroes.v1/feature.ability.fury.level-1/gouge", "Browse/feature/ability/fury/level-1/gouge/"},
		{"chapter, first book", "chapter/introduction.md",
			"mcdm.heroes.v1/chapter/introduction", "Read/heroes/introduction/"},
		{"chapter, second book", "chapter/introduction.md",
			"mcdm.monsters.v1/chapter/introduction", "Read/bestiary/introduction/"},
		{"plain page", "class/fury.md", "mcdm.heroes.v1/class/fury", "Browse/class/fury/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := cfg.PageURLPath(tt.relPath, tt.scc, exists)
			if !ok || got != tt.want {
				t.Errorf("PageURLPath(%q) = %q, %v; want %q", tt.relPath, got, ok, tt.want)
			}
		})
	}

	// The site builds no page for these, so there is no URL to give.
	unbuilt := []struct{ name, relPath, scc string }{
		{"no section includes it", "god/saint.md", "mcdm.heroes.v1/god/saint"},
		{"excluded", "feature/internal/debug.md", "mcdm.heroes.v1/feature.internal/debug"},
		{"chapter of an unconfigured book", "chapter/introduction.md", "mcdm.other.v1/chapter/introduction"},
	}
	for _, tt := range unbuilt {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := cfg.PageURLPath(tt.relPath, tt.scc, exists); ok {
				t.Errorf("PageURLPath(%q) = %q, want no page", tt.relPath, got)
			}
		})
	}
}
