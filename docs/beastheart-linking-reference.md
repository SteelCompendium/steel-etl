# Beastheart Linking Reference

Linkable terms for the **Beastheart book** (`mcdm.beastheart.v1`,
`input/beastheart/Draw Steel Beastheart.md`). For terms from the Heroes book use
`docs/linking-reference.md`. See `linking-guide.md` for the general rules.

## Rules

**Scope.** Every rules sentence and table from `# The Beastheart Class` to the end of
the file. The story in Part One stays plain.

**Heroes decides for Heroes terms.** Link a term when the Heroes book links it in the
same use, to the same target. When Heroes mostly leaves a term plain, it stays plain
here: "damage" and "save ends" (the Summoner book differs on both), "main action",
"maneuver" and "move action" in prose, "creature", "target", "ally", "enemy",
"ability", "level", "space", "square", "area", "immunity" and "weakness" on their own.
Write the link as Heroes does: `free [triggered action](…)`, `double [edge](…)`,
`vertical [push](…)`.

**The size of an area stays plain** ("the size of the burst", "the size of the cube"):
the size page is about creatures. "burst" and "cube" still link.

**Ability blocks** follow the Heroes class abilities: Melee, Ranged and Strike in the
keyword cell, Melee, Ranged and the area shape in the distance cell, the action type
cell, the `Power Roll + <characteristic>` header, and the terms in tiers and effects.
The one exception is below.

**Companion stat blocks** keep their stat grids and their ability tables plain (the
skill and feature names already linked in the grids stay). The stat block page draws
the keyword chips from the data without reading Markdown, so a linked keyword shows as
raw `[Melee](…)` text there. Their effects, features and advancement features link as
usual.

**Never linked:** headings, column headings (except "Triggered Action"), annotation
comments, stat grids, labels that a parser reads (`**Effect:**`, `**Trigger:**`,
`**Spend N Ferocity:**`, `**Keywords:**`, `**Project Goal:**`), tier letters, flavor
lines, the "Quick Build" label, and keyword tags ("the Companion keyword").

### The book's own terms

| Term | When to link | SCC Code |
|------|--------------|----------|
| beastheart, beasthearts, beastheart's | Every time it names the class in rules text. Not the keyword. | `mcdm.beastheart.v1/class/beastheart` |
| companion, companion's | Only the first mention in each treasure, each perk, the Rewards chapter text, the Perks chapter text and the class introduction. "partner" stays plain. | `mcdm.beastheart.v1/feature.beastheart.level-1/companion` |
| ferocity | Only a real cross-reference outside its own section, such as the first mention under Rampage or in a treasure. Not "costs 5 ferocity", not ability effects, not the class features that change how it is gained. | `mcdm.beastheart.v1/feature.beastheart.level-1/ferocity` |
| rampage, rampaging | Every time in the game sense, outside the Rampage section. | `mcdm.beastheart.v1/feature.beastheart.level-1/rampage` |
| wild nature | Outside the Wild Nature section. Not in a table's name ("the Wild Nature Maneuvers table"). | `mcdm.beastheart.v1/feature.beastheart.level-1/wild-nature` |
| stoned | Outside the Stoned feature. | `mcdm.beastheart.v1/feature.companion.beastheart.basilisk.level-1/stoned` |

A named feature, ability, companion or perk of this book links to its own page
wherever it is named outside that page. A companion's name inside its own section
(stat block and advancement features) stays plain. A creature named as an ordinary
animal or monster ("a white wolf", "Lightbender fur") is not the companion.

## Companions (14 terms)

`mcdm.beastheart.v1/monster.companion.beastheart.statblock/<id>`, where `<id>` is
`basilisk`, `bear`, `boar`, `condor`, `deinonychus`, `drake`, `elemental-spark`,
`gummy-ball`, `hellhound`, `lightbender`, `panther`, `spider`, `sporeling` or `wolf`.

## Other names

| What | SCC Code |
|------|----------|
| Class feature | `mcdm.beastheart.v1/feature.beastheart.level-N/<id>` |
| Class ability | `mcdm.beastheart.v1/feature.ability.beastheart.level-N/<id>` |
| Companion ability | `mcdm.beastheart.v1/feature.ability.companion.beastheart.<companion>.level-1/<id>` |
| Companion feature | `mcdm.beastheart.v1/feature.companion.beastheart.<companion>.level-N/<id>` |
| Advancement features | `mcdm.beastheart.v1/monster.companion.beastheart.advancement-features/<companion>` |
| Treasure | `mcdm.beastheart.v1/treasure.<group>/<id>` |
| Perk | `mcdm.beastheart.v1/perk/<id>` |

An ability printed inside a treasure or a perk (Scorpion Tail, Ride Along) has no code
of its own.
