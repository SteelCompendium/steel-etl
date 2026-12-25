# Linking Guide

Instructions for adding scc.v1: cross-reference links to the input document
(`input/heroes/Draw Steel Heroes.md`). Designed to be picked up by any AI
session and followed step by step. The same rules apply to the other books'
sources; the **Summoner**, **Monsters** and **Beastheart** books each have their own
term table (`docs/summoner-linking-reference.md`, `docs/monsters-linking-reference.md`,
`docs/beastheart-linking-reference.md`);
cross-book links to Heroes always use the table in `docs/linking-reference.md`.

> **2026-06-12 — Monsters book linked (done).** Full sweep of
> `input/monsters/Draw Steel Monsters.md` (~29,100 lines): **5,948 inline `scc:`
> links** (4,759 cross-book to Heroes, 1,189 internal `mcdm.monsters.v1`). Covers
> the Monster Basics chapter, all ~50 creature groups (lore + malice featureblocks
> + ~480 statblocks across echelons), Dynamic Terrain, and Retainers.
> Done in 13 section batches (direction 1 of SC-219, was FOLLOWUPS #5; the plan is
> `docs/superpowers/plans/2026-06-12-monsters-content-linking.md`).
>
> **New monster rule-glossary (minted first, Phase 0).** The Monster Basics chapter
> had no rule codes of its own, so its pervasive vocabulary was minted as
> `rule.<group>/<term>` codes (591 → 632 monster codes, +41): **`rule.monster/*`**
> (malice, encounter-value, creature-free-strike, monster-trait, end-effect,
> villain-action, keyword, squad, captain), **`rule.organization/*`** (minion, horde,
> platoon, elite, leader, solo), **`rule.role/*`** (the 9 creature roles), and
> **`rule.keyword/*`** (17 general creature keywords). Decision record:
> `docs/monster-rule-mapping.md`. Terms that already had a Heroes target
> (Signature Ability, conditions, movement, characteristics, etc.) link cross-book
> rather than minting a duplicate.
>
> **Statblock parser fully hardened against link-wrapping.** Beyond `sbPowerRollRe`
> (the labeled `**Power Roll + N:**` header), the title path now strips links from
> the structured **name / cost / ability_type** fields (a markdown link's own `)`
> otherwise breaks the cost-paren split) and `stripBold` strips links from the
> **ability-table cells** (keywords / usage / distance / target). So effect/tier
> VALUES keep their links verbatim while every structured field stays link-free.
> **Statblock linking rules:** link trait/ability effect + tier PROSE (conditions,
> movement, forced movement, combat terms, glossary); never link the
> `**Power Roll + N:**` header line or the 4-row creature stat-grid label cells;
> `condition/<x>` (NOT `rule.combat/<x>`) is the correct condition code form.
> **Validation:** build with `gen --all`; the WARN baseline is now **0** (the old
> beastheart stale-skill baseline is gone), so the gate is simply 0 WARN.

> **2026-06-11 — Summoner book linked (done).** Full sweep of
> `input/summoner/Draw Steel Summoner.md`: **1,464 inline `scc:` links** (1,292
> cross-book to Heroes, 172 internal `mcdm.summoner.v1`). Covers the class +
> features + abilities, all 80 statblocks (minions/fixtures/champions/retainers/
> rivals), rewards, and advice. First book whose statblocks were link-swept — the
> shared statblock parser (`internal/content/statblock_parse.go`) was hardened
> first so link-wrapping can't break extraction (dice-in-title `roll` is
> link-stripped via `linkDisplay`; tier/effect values keep links verbatim; stat
> cells link-stripped). See `docs/superpowers/plans/2026-06-10-summoner-content-linking.md`.
> **Validation note:** build + validate with `gen --all` via
> `devbox run -- bash -c 'cd steel-etl && go run ./cmd/steel-etl gen … --all'`
> (a bare `devbox run -- go …` runs from the workspace root with no `go.mod` and
> fails silently). The WARN baseline is **104 (12 distinct), all pre-existing
> stale flat `mcdm.heroes.v1/skill/<x>` links from the beastheart source** (not yet
> repointed after skill-group nesting at the time; repointed 2026-06-11 — see workspace
> `docs/followups-archive/2026-06-11-completed.md` (was FOLLOWUPS #7) — so the baseline
> is **0** today, per the Monsters note above); the gate was "no NEW
> unresolved code vs. that baseline", not "0 WARN".
>
> **Relational-noun rule (clarified here, applies to all books).** The high-frequency
> relational nouns **`enemy` / `ally` / `creature`** are linked only at a defining
> anchor, NOT on every occurrence — the Heroes book links them just 2–3 times in the
> *entire* book. (An initial summoner pass blanket-linked them — enemy 43×, ally 23×,
> creature 35× — and they were stripped back to match.) By contrast **`adjacent`
> (Heroes 163×) and `strike` (Heroes 412×) ARE linked** wherever mechanical. Also:
> never link ability **keyword tags** ("has the Charge keyword") — only the named
> action; and `rule.combat/triggered-action` + `rule.combat/signature-ability` ARE
> linkable rule-glossary codes (the "deliberately NOT linkable" note below is stale
> for those two — it still applies to the per-class `feature.*` forms).
>
> ⚠️ The **Skill Groups** section of `docs/linking-reference.md` still lists the
> retired `skill.<group>/<group>` form; the live codes are `skill.group/<group>`
> (migrated 2026-06-09). Use `skill.group/<group>`.

> **2026-06-09 — Skill-group landing-page in-prose sweep (done).** Linked every prose
> reference to a skill group's self-named landing page (`skill.<group>/<group>`): the
> multi-group phrases (e.g. "crafting or exploration skill groups" → each named group
> linked, the shared trailing "skill group(s)" left plain) and the sibling "the <group>
> group" shorthand forms (which an earlier pass had left plain). Skipped only the five
> `##### <Group> Skills` definition paragraphs (self-ref) and generic "any/other skill
> groups". +70 links (~17,457 → ~17,527); `gen` 0 WARN.

> **2026-05-29 — Truncated-link fix pass.** Iterative linking order (broad terms
> linked before narrow) left some links pointing at a truncated/wrong code. Fixed:
> (1) annotated missing feature headers so their codes generate — 9 class "X Abilities"
> traits, 56 per-level/cost ability-groups, 14 ancestry signature traits, 68 purchased
> traits; (2) added new `project` (16) and `god` (9) SCC types + parsers; (3) re-linked
> ~150 truncated references to the correct (often different-type) code — e.g.
> `class/shadow`→`complication/shadow-born`, `career/criminal`→`skill/criminal-underworld`,
> `class/null`→`feature.trait.../null-field` (×32); (4) unlinked false positives where the
> leading word was part of a named benefit/item (Devil's Bargain, Noble Splendor, etc.).
> Registry 1,582→1,754. See `docs/superpowers/plans/2026-05-29-truncated-link-fix.md`.
> **Rule reinforced:** when a short term is the prefix of a longer game entity, link the
> *whole* entity to its own code, not just the prefix.

> **2026-06-07 — New `rule.<group>/<term>` type (rules-glossary linking).** Added a
> grouped `rule` SCC type so every Draw Steel rules/glossary term is linkable. 108 codes
> across 12 groups: `dice`, `character`, `health`, `resource`, `combat`, `damage`, `test`,
> `downtime`, `negotiation`, `treasure`, `world`, `general`. Each code is anchored to the
> existing rules section that defines the term (e.g. `rule.combat/flanking` → `### Flanking`,
> `rule.health/winded` → `#### Winded`); terms with no own heading either map to the nearest
> headed parent (e.g. `square` → `rule.combat/distance`) or already-typed code. The
> Introduction glossary headwords now link to these. Terms already covered by another type
> (conditions, movement, skills, classes, …) keep linking to that type — see
> `docs/rule-term-mapping.md` for every term's decision. **Disambiguation:** most rule terms
> are common English words (edge, bane, cover, size, distance, surge, strike, line, wall,
> creature, hero, level) — link ONLY the game-mechanic use, never ordinary prose. Full term
> list in `docs/linking-reference.md` (`## Rules`); design record in
> `docs/superpowers/plans/2026-06-07-rule-glossary-scc-linking.md`.

> **2026-06-06 — Audit pass (kits, combat mechanics, gods).** A whole-document audit
> (`scripts/link_audit.py`) surfaced gaps the earlier passes missed:
> (1) **Hyphen/spacing variants** — the reference lists "Rapid Fire" (space) but the doc
> writes "Rapid-Fire" (hyphen), so it was skipped in the kit table while every other kit
> was linked. **Always check hyphen↔space and plural/possessive variants of a term.**
> (2) **Combat mechanics were never linkable** — the `feature.{trait,ability}.common.*`
> move actions / maneuvers / free strikes are absent from `linking-reference.md` and were
> never linked. Linked the unambiguous ones (Advance/Disengage/Ride move actions; Catch
> Breath, Escape Grab, Aid Attack, Search for Hidden Creatures, Use Consumable, Stand Up
> maneuvers); the common-verb ones (Hide, Charge, Grab, Knockback, Heal, Defend) and
> Free Strike remain — see the combat-mechanic linking follow-up, archived: workspace `docs/followups-archive/2026-06-08-completed.md` (was FOLLOWUPS #6). (3) Linked distinctive gods (Cavall, etc.,
> own-section excluded) and the Templar `Domain Piety and Effects` truncation.
> **Tooling:** `scripts/link_audit.py`, `link_audit_category.py`, `link_apply.py`.
> (`link_audit_category.py` is now part of `link_audit.py`: see [Tooling](#tooling).)

> **2026-06-07 — Audit tail closed** (archived: workspace
> `docs/followups-archive/2026-06-08-completed.md`, was FOLLOWUPS #6 A+B+C). Cleared the deferred tail (+27
> links, ~4,595 → ~4,622; `gen` 0 WARN). (B) Read every remaining unlinked common-verb
> maneuver/action occurrence (Hide/Charge/Grab/Defend/Heal/Knockback/…); only **7** were
> genuine mechanic refs — the rest are mundane, the Hide/Ride *skills*, the "Disengage Bonus"
> stat label, ability *names*, or own-section definitions. (C) Linked each **Heroic Resource**
> (wrath/piety/essence/ferocity/discipline/insight/focus/clarity/drama) only at its genuine
> cross-references — the Introduction glossary defn line + the "Heroic Resources" overview list
> + 2 other-chapter mechanic refs (**20** links) — having confirmed (via the new section-aware
> `scripts/link_audit_sectioned.py`) that each resource sits ≈80–95% **inside its own class
> section** and was already linked once in its class progression table. **Rule clarified:** a
> term that exists only as **per-class codes** (`Triggered Action`, `Signature Ability`,
> `Skill`, `Perk` — every class has its own) has **no single canonical target**, so generic
> prose uses are left unlinked rather than pointed at one arbitrary class. Heroic resources are
> linked **sparingly** (cross-references only, never within-class/flavor). See
> `docs/linking-reference.md` (Heroic Resources + "deliberately NOT linkable" sections).
> (`link_audit_sectioned.py` is now part of `link_audit.py`: see [Tooling](#tooling).)

## Reference

- **Reference table:** `docs/linking-reference.md` — all linkable terms with display names, variants, and SCC codes
- **Link format:** `[Display Text](scc.v1:mcdm.heroes.v1/type/id)`
- **Input document:** `input/heroes/Draw Steel Heroes.md`

## Tooling

Two scripts in `scripts/` (Python 3 only, run from any directory):

- `link_audit.py` finds what to link, in any book. It reads the names and codes
  from the generated markdown in `data/data-unified`, so run `gen --all` first, or
  pass `--data`. It only reports.
- `link_apply.py` adds the links for one regex rule to the **Heroes** source. It
  is a dry run until you pass `--apply`.

From the workspace root, inside `devbox shell`:

```bash
(cd steel-etl && go run ./cmd/steel-etl gen --config pipeline.yaml --all)

# Heroes: truncated links and unlinked proper nouns
python3 steel-etl/scripts/link_audit.py
# every unlinked condition in Monsters, using the Heroes codes
python3 steel-etl/scripts/link_audit.py --book monsters --terms-from heroes --type condition
# one word, by class or chapter, leaving out the Fury section
python3 steel-etl/scripts/link_audit.py --term ferocity --by-section --skip-section fury

# group 1 is the link text; add line ranges such as 100-200 to leave them alone
python3 steel-etl/scripts/link_apply.py '\b(Cavall)\b' mcdm.heroes.v1/religion.god/cavall
```

`link_audit.py --help` lists the options and the types the default report covers.
Its output is a list of candidates: judge each one by the rules below.

## Linking Rules

### Link when

- The term refers to a game mechanic (a class, career, ancestry, kit, condition, skill, etc.) and the Heroes book links it in that use. Heroes usage decides: where it mostly leaves a use plain ("damage", "save ends", "maneuver" in prose), leave it plain. This and the next rule are about Heroes terms; a book's own terms follow that book's term table.
- Link EVERY instance of a use that links — density filtering is handled by the pipeline at build time
- Bolded terms that reference game mechanics (e.g., glossary: `**Criminal:** a career choice...` should become `**[Criminal](scc.v1:mcdm.heroes.v1/career/criminal):** a career choice...`)
- Terms inside nested child sections of their own parent definition (e.g., "Fury" mentioned in a Fury ability description — when extracted, the ability page needs a link back to its class)

### Don't link when

- The term is used as ordinary English, not referencing the game mechanic ("fighting criminals" ≠ the Criminal career)
- The term appears in its own section heading (`## Fury` does not link to itself)
- The text is inside an annotation comment (`<!-- @type: ... -->`)

### Features that several classes share by name

When several classes have a feature of the same name, link the one that belongs to
the class whose section you are in (in the Conduit section, "Blessing of Life" is
`feature.conduit.level-4/blessing-of-life`, not the Censor's, whose rules differ).
A corpus test (`internal/content/class_feature_link_lint_test.go`) fails on a link
to another class's copy (SC-418).

### Companion stat blocks: ability tables stay plain

In a Beastheart companion's stat block, never link a term in an ability table
(keywords, action type, distance, target). The stat block page prints the keyword
chips as they are in the data, so `[Melee](…)` shows as raw text. Effects, features
and advancement features link as usual.

### ⚠️ Footgun: linking a keyword can break body-text parsers

Wrapping a keyword as `[term](scc.v1:…)` changes the raw markdown a body-text parser
sees. **Any parser/regex that matches the body by a literal keyword prefix breaks
when its anchor word gets linked** — silently, because parsers fail "closed" (the
field just goes empty).

Concrete failure (2026-06-08): linking the power-roll header turned
`**Power Roll + Might or Agility:**` into
`**[Power Roll](scc:…) + [Might](scc:…) or [Agility](scc:…):**`, which no longer
matched two regexes anchored on the literal `**Power Roll +`:

- `internal/site/ability_cards.go` `prHeadRe` — the standalone ability card lost its
  power-roll panel and tier glyph badges (header fell into a generic section; tiers
  rendered as a plain `<ul>`).
- `internal/content/ability.go` `powerRollHeaderRe` — `extractPowerRoll` never fired,
  so `power_roll_characteristic` + `tier1/2/3` were absent and `buildAbilityEffects`
  dropped the **entire power-roll effect** from JSON/YAML/DSE output.

The runtime JS (`docs/javascripts/ability-cards.js`) was immune — it matches the
DOM's `textContent`, which flattens links away; only the Go raw-markdown regexes broke.

Second incident (2026-06-20): the **label words themselves** were link-swept. Source
`**Speed Bonus:**` became `**[Speed](scc.v1:…) [Bonus](scc.v1:…):**`, so the shared
`extractField` helper (`internal/content/perk.go`; used by the kit, perk, treasure,
class, and career parsers) no longer matched the literal `Speed Bonus:` prefix — every
Browse/kit card showed `0`/`—`, and class potency / career renown-wealth silently
vanished from the data. `extractField` is now hardened: it splits label from value at
the first colon **outside** a markdown link target and matches the *link-stripped*
label, while returning the value with its links intact. **If you add a new
body-extracted field, route it through `extractField` (or make its matcher equally
link-tolerant)** — don't hand-roll a `strings.HasPrefix(line, "Label:")` that a future
link sweep will break.

**Before linking a keyword that anchors a structured block** (power-roll headers,
`**Effect:**`, `**Trigger:**`, `**Spend …:**`, stat-table cells, statblock fields),
check whether a parser keys off that literal text. If so, make the regex tolerate
link-wrapping — e.g. `(?:\[Power Roll\]\([^)]*\)|Power Roll)` — and capture the
link-wrapped value verbatim (data fields keep the raw `[x](scc.v1:…)`, matching the
effect/distance convention; cards render it via `richInline`). Run `go test ./...`
and spot-check a regenerated JSON + card after any such link. The Monsters statblock
parser (`sbPowerRollRe`) already tolerates a link-wrapped header, but never link the
header line or the creature stat-grid label cells (see `AGENTS.md` → "Statblocks").

### Mundane vs. game-mechanic disambiguation

Many new linkable terms (conditions, skills, negotiation motivations, movement types, cultures) are common English words. **Each instance must be evaluated individually** — scripted regex replacement is not appropriate for these types.

#### Conditions

Conditions (bleeding, dazed, frightened, grabbed, prone, restrained, slowed, taunted, weakened) refer to specific game status effects. Link when the text describes a creature having or gaining the condition as a game mechanic:

- **Link:** "the target is dazed", "deals bleeding damage", "the creature is grabbed", "a prone creature"
- **Don't link:** "she grabbed the sword" (mundane verb), "prone to errors" (adjective), "the frightened villagers fled" (emotion, not the game condition)

Key test: if you could replace the word with "has the [X] condition" and it still makes sense, it's a game reference.

#### Skills

Skills (climb, hide, intimidate, ride, etc.) refer to specific game skills that grant +2 on tests. Link when the text names the skill as a game mechanic:

- **Link:** "a Might test using the Climb skill", "the Hide skill", "using Intimidate"
- **Don't link:** "climb the wall" (mundane verb), "hide behind a barrel" (mundane verb), "ride a horse" (mundane verb, unless specifically referencing the Ride skill)

Key test: is the text talking about the named skill mechanic, or just using the word as a verb/noun?

Skills classify under their group: `skill.<group>/<item>` (e.g. `skill.crafting/alchemy`),
one of crafting / exploration / interpersonal / intrigue / lore. Each group also has a
landing page `skill.group/<group>` (e.g. `skill.group/crafting`) — link the
phrase "<group> skill group" to it. Skip the phrase inside the Skill Groups definition region
(the five `##### <Group> Skills` sections), which is self-reference.

#### Negotiation motivations/pitfalls

Motivations (benevolence, discovery, freedom, greed, higher authority, justice, legacy, peace, power, protection, revelry, vengeance) are negotiation system terms. Link when the text references them as NPC traits in the negotiation system:

- **Link:** "an NPC with the benevolence motivation", "the discovery pitfall", "motivations and pitfalls"
- **Don't link:** "the power of the gods" (general noun), "in the interest of peace" (general concept), "a legacy of war" (general noun)

#### Movement types

Movement terms (forced movement, shifting, teleport, fly, burrow, etc.) are game mechanics. Link when used as mechanical game terms:

- **Link:** "a creature who is force moved", "the creature can shift 1 square", "teleport 5 squares"
- **Don't link:** "shift your weight" (mundane), "fly into a rage" (metaphorical)

#### Culture types

Culture terms (nomadic, rural, urban, bureaucratic, etc.) refer to the culture benefit system. Link when referencing the specific culture type in the character creation system:

- **Link:** "a nomadic culture", "the bureaucratic organization", "the martial upbringing"
- **Don't link:** "the nomadic tribes" (flavor text), "urban sprawl" (mundane adjective)

#### Projects and gods

Downtime projects (`project/*`) and deities (`religion.god/*`) became linkable 2026-05-29. Link when a project or god is named in prose outside its own section:

- **Link:** "complete the Build Airship project", "a temple to Cavall", "blessed by Val"
- **Don't link:** the project's/god's own section heading; short god names (Val, Ord, Kul) used as ordinary words

#### Treasures and enhancements

A treasure named in another book links to its own Heroes page
(`treasure.<group>/<item>`; take the code from the generated page's `scc:`
frontmatter). A single enhancement has no page of its own, so its name links to
the page that shows it: armor `rule.treasure/enhancement` (Imbue Armor),
implement `rule.treasure/implement`, weapon `rule.treasure/imbue-weapon`. The
word "enhancement" after it links to `project/imbue-treasure`, and "armor",
"implement" or "weapon" between the two stays plain.

A term with several equal pages and no single target stays unlinked: "Color
Cloak (any color)" has a blue, a red and a yellow page.

A treasure's project labels link in every book as they do in Heroes: "Item
Prerequisite", "Project Source", and "Project Roll" and "Characteristic"
separately, plus the characteristics named after them. "Project Goal" stays
plain.

#### Chapters and sections of another book

In "See Perks in Draw Steel: Heroes" or "the Minions section of Draw Steel:
Monsters", link the name only, to the chapter or rule page that explains it.
"chapter", "section" and the book title stay plain.

#### Feature and ability names

Many class features and abilities are named with plain English words. Link when the words name the feature:

- **Link:** "your Judgment ability", "in your null field"
- **Don't link:** "tooth and claw", "you parry", "a vessel for divine power" (plain English, also in the feature's own flavor line)

Key test: could you add "feature" or "ability" after the words? A link also stays when the words name the thing the feature creates, such as "guest star" or "protective circle".

The Fury's Growing Ferocity is `feature.fury.level-1/growing-ferocity`; a stormwight kit's own table is `feature.fury.<kit>/growing-ferocity`.

#### Rules, classes, complications, titles, careers, kits and perks

Rules, classes, complications, titles, careers, kits and perks are often named with everyday words. Link when the words are used in that sense:

- **Link:** "at the start of your turn", "your familiar", "the Monarch title"
- **Don't link:** "turn invisible", "vines burst forth", "lightning speed", "no interest in", "followers of Cavall", "a bounty hunter"

Key test: would the page the link opens explain the word as it is used in this sentence?

"animal form" is `feature.elementalist.level-2/disciple-of-the-green` in the Elementalist's rules, `feature.fury.stormwight-kits/aspect-benefits-and-animal-form` in the Fury's, and the complication only in its own section.

### Case and variants

- Match case-insensitively: "fury", "Fury", and "FURY" all match
- Handle plurals: "criminals" should link with display text "criminals" to the Criminal career SCC code
- Handle possessives: "Fury's" should link "Fury's" to the Fury class SCC code (include the possessive in the display text)
- A link covers whole words: the other endings go inside too (`[teleported](…)`, never `[teleport](…)ed`), and a link never starts inside a word or on the punctuation before it (`land [prone](…)`, `WEAK, [prone](…)`, never `l[and prone](…)` or `WEAK[, prone](…)`). `gen` and `validate` warn about such links with their line (`ScanLinkBoundaries`, SC-705), and a corpus test fails on one in any book source. A link also covers only the term, not a connecting word beside it (`[prone](…) and can't stand`, never `[prone and](…)`); the lint does not check this.
- Use the reference table for known plural forms; use judgment for unlisted variants

### Pre-existing links

- **First pass (complete):** All chapters have been stripped of stale links and re-linked for classes, ancestries, and chapters.
- **Second pass (complete, 2026-05-28):** Added new type links (conditions, skills, negotiations, movements, cultures) to all 18 chapters. 1,229 new links added; 2,818 total SCC references at that point. Each instance was AI-evaluated for mundane vs. game-mechanic disambiguation.
- **Truncated-link fix (complete, 2026-05-29):** Re-pointed ~150 truncated references to the correct (often different-type) code, annotated missing feature headers (+147 trait codes), and added `project`/`god` types. Current total: ~4,055 SCC references. See the note at the top of this file.

### Uncertainty marker

When unsure whether a term is a game reference or flavor text:

```
<!-- REVIEW: is this a game reference? -->[Criminal](scc.v1:mcdm.heroes.v1/career/criminal)<!-- /REVIEW -->
```

Find flagged cases: `grep -n "<!-- REVIEW:" input/heroes/Draw\ Steel\ Heroes.md`

## Workflow

### For each chapter

1. Find the chapter in the progress matrix below
2. Read the chapter text (between its `<!-- @type: chapter -->` marker and the next chapter marker)
3. Read the full reference table (`docs/linking-reference.md`)
4. Add scc.v1: links for game mechanic references, evaluating each instance individually
5. Use `<!-- REVIEW: -->` markers for uncertain cases
6. Update the progress matrix
7. Commit: `git commit -m "link: add {type} cross-reference links to {chapter} chapter"`

### Validation

After completing all chapters, run the pipeline and check for warnings:

```bash
devbox run -- bash -c 'cd steel-etl && go run ./cmd/steel-etl gen --config pipeline.yaml --all' 2>&1 | grep WARN
```

Warnings indicate unresolved SCC codes (typos or missing registry entries).

## Progress Matrix

| Chapter | Lines | Conditions | Skills | Negotiations | Movements | Cultures | Classes | Ancestries | Careers | Kits | Perks | Complications | Titles | Treasures | Chapters |
|---------|-------|-----------|--------|-------------|-----------|----------|---------|-----------|---------|------|-------|--------------|--------|-----------|----------|
| Introduction | 7-589 | done (18) | done (0) | done (0) | done (17) | done (0) | done (28) | done (22) | - | done (1) | - | - | - | - | done (3) |
| The Basics | 590-1055 | done (5) | done (0) | done (0) | done (1) | done (0) | done (17) | done (36) | - | - | - | - | - | - | done (11) |
| Making a Hero | 1056-1263 | done (0) | done (0) | done (0) | done (0) | done (0) | done (12) | done (18) | - | - | - | - | - | - | done (15) |
| Ancestries | 1264-3199 | done (16) | done (1) | done (0) | done (7) | done (0) | done (22) | done (324) | - | - | - | - | - | - | done (11) |
| Background | 3200-3206 | done (0) | done (0) | done (0) | done (0) | done (0) | - | - | - | - | - | - | - | - | - |
| Cultures | 3207-3493 | done (0) | done (13) | done (0) | done (0) | done (21) | - | done (47) | - | - | - | - | - | - | done (2) |
| Careers | 3494-4065 | done (0) | done (17) | done (0) | done (0) | done (0) | done (4) | - | done (25) | - | done (13) | - | - | - | done (5) |
| Classes | 4066-17606 | done (434) | done (34) | done (0) | done (257) | done (0) | done (316) | done (4) | done (2) | done (18) | done (1) | done (14) | - | - | done (67) |
| Kits | 17607-18580 | done (8) | done (0) | done (0) | done (7) | done (0) | done (5) | - | - | done (32) | - | - | - | - | done (4) |
| Perks | 18581-18946 | done (0) | done (1) | done (0) | done (1) | done (0) | - | - | - | done (19) | done (11) | - | - | - | done (2) |
| Complications | 18947-20167 | done (14) | done (2) | done (0) | done (2) | done (0) | done (12) | done (8) | - | - | - | done (233) | done (1) | - | done (18) |
| Tests | 20168-20408 | done (1) | done (0) | done (0) | done (1) | done (0) | - | done (1) | - | - | - | - | - | - | done (2) |
| Skills | 20409-20856 | done (0) | done (14) | done (0) | done (0) | done (0) | done (12) | done (3) | - | - | - | - | - | - | done (3) |
| Combat | 20857-21636 | done (28) | done (0) | done (0) | done (62) | done (0) | done (11) | done (9) | - | done (1) | - | - | - | - | done (13) |
| Negotiation | 21637-22187 | done (1) | done (4) | done (32) | done (1) | done (0) | done (4) | done (7) | - | - | - | - | - | - | done (2) |
| Downtime Projects | 22188-23215 | done (16) | done (1) | done (0) | done (15) | done (0) | done (12) | done (14) | - | done (3) | - | - | done (1) | - | done (5) |
| Rewards | 23216-23220 | done (0) | done (0) | done (0) | done (0) | done (0) | - | - | - | - | - | - | - | - | - |
| Treasures | 23221-25258 | done (42) | done (1) | done (0) | done (28) | done (0) | done (5) | done (8) | - | done (1) | - | - | - | done (4) | done (9) |
| Titles | 25259-26339 | done (22) | done (3) | done (0) | done (7) | done (0) | done (12) | done (21) | - | done (1) | - | - | done (22) | done (1) | done (16) |
| Gods and Religion | 26340-27294 | done (4) | done (0) | done (0) | done (1) | done (0) | done (48) | done (123) | - | - | - | - | done (20) | - | - |
| For the Director | 27295-28721 | done (0) | done (0) | done (0) | done (4) | done (0) | done (11) | done (8) | - | - | - | done (1) | done (1) | - | done (14) |
