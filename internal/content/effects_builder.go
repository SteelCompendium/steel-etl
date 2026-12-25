package content

// effectsBuilder collects an effects[] list in document order and holds the tier
// attachment rule that the ability, statblock and feature parsers share (see
// docs/statblocks.md, "The effects[] list is the authoritative body order"): a
// tier list attaches to the entry just before it, and becomes an entry of its own
// when there is none, or that entry already holds the tier.
//
// The entry is tracked by index, not by pointer, because the list grows by append
// (SC-308 review round 2, finding L-4).
type effectsBuilder struct {
	list []map[string]any
	cur  int             // the entry the next tier list attaches to; -1 for none
	held map[string]bool // the tier keys that entry has received
}

func newEffectsBuilder() *effectsBuilder {
	return &effectsBuilder{cur: -1, held: map[string]bool{}}
}

func (b *effectsBuilder) push(e map[string]any) {
	b.list = append(b.list, e)
	b.cur = len(b.list) - 1
	b.held = map[string]bool{}
}

// add appends an entry; empty values are left out of it.
func (b *effectsBuilder) add(name, cost, text string) {
	e := map[string]any{}
	if name != "" {
		e["name"] = name
	}
	if cost != "" {
		e["cost"] = cost
	}
	if text != "" {
		e["effect"] = text
	}
	b.push(e)
}

// attach puts one tier (and the roll, when there is a header) on the current entry.
func (b *effectsBuilder) attach(roll, key, val string) {
	if b.cur < 0 || b.held[key] {
		b.push(map[string]any{})
	}
	if roll != "" {
		b.list[b.cur]["roll"] = roll
	}
	b.list[b.cur][key] = val
	b.held[key] = true
}

// extend joins a further source line onto the current entry's effect text
// (JoinProseLine). It reports false when there is no such text to join.
func (b *effectsBuilder) extend(line string) bool {
	if b.cur < 0 {
		return false
	}
	s, ok := b.list[b.cur]["effect"].(string)
	if ok {
		b.list[b.cur]["effect"] = JoinProseLine(s, line)
	}
	return ok
}

// detach leaves no entry for a following tier list to attach to.
func (b *effectsBuilder) detach() { b.cur = -1 }
