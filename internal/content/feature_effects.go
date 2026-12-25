package content

import (
	"regexp"
	"strings"
)

var (
	headingLineRe = regexp.MustCompile(`^#+\s`)
	// The only key spellings a tier field can stand for. A key with more text than
	// this stays in its list, because tier1..3 would drop the extra words.
	exactTierKeyRe = regexp.MustCompile(`^(?:≤11|11 or lower|12[-–]16|17\+|17 or higher)$`)
)

// featureEffects builds the effects[] list of a plain feature or trait body: one
// entry per block, in book order (SC-313).
//
//   - A paragraph is {effect}; a labeled one ("**Label:** text") is {name, effect},
//     or {cost, effect} for a cost label. The name is link-stripped.
//   - A heading stays as markdown on top of the next block's text. It is an entry
//     of its own before a labeled paragraph or a tier list, or at the end.
//   - A table, a blockquote and a bullet list are each one entry, kept line for
//     line. A list directly under a paragraph stays in that paragraph's entry.
//   - A tier list attaches to the entry just before it (effectsBuilder), unless
//     that entry has a tier list already.
//   - Annotation comment lines are left out. Nothing else is dropped.
func featureEffects(body string) []map[string]any {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if isCommentLine(strings.TrimSpace(line)) {
			lines[i] = ""
		}
	}

	b := newEffectsBuilder()
	var headings []string // waiting for the block they head
	inParagraph := false  // the current entry's paragraph is still open

	// headed puts the waiting headings on top of a block's text.
	headed := func(text string) string {
		text = strings.Join(append(headings, text), "\n\n")
		headings = nil
		return text
	}
	// flush gives the waiting headings an entry of their own.
	flush := func() {
		if len(headings) > 0 {
			b.add("", "", strings.Join(headings, "\n\n"))
			headings = nil
		}
	}
	// attachTiers applies a tier list to the entry before it. An entry takes one
	// list: a second one stands alone, so its roll never replaces the first. A
	// list that would have to stand alone without the full {roll, tier1..3} the
	// schema asks of an entry with no text is declined and stays an ordinary list.
	attachTiers := func(roll string, tiers [][2]string) bool {
		if len(tiers) == 0 {
			return false
		}
		// Waiting headings get an entry of their own below, which holds no tier.
		if len(headings) == 0 && (b.cur < 0 || len(b.held) > 0) {
			if roll == "" || len(tiers) != 3 {
				return false
			}
			b.detach()
		}
		flush()
		for _, t := range tiers {
			b.attach(roll, t[0], t[1])
		}
		return true
	}

	for i := 0; i < len(lines); {
		t := strings.TrimSpace(lines[i])

		if roll, ok := rollHeaderLine(t); ok {
			next := nextNonBlank(lines, i+1)
			if tiers, n := tierList(lines[next:]); attachTiers(roll, tiers) {
				i = next + n
				inParagraph = false
				continue
			}
			// No tier list to carry it: the header is ordinary text below.
		}

		switch {
		case t == "":
			inParagraph = false
			i++
		case headingLineRe.MatchString(t):
			headings = append(headings, t)
			inParagraph = false
			i++
		case strings.HasPrefix(t, "|"), strings.HasPrefix(t, ">"):
			var block []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), t[:1]); i++ {
				block = append(block, strings.TrimRight(lines[i], " \t"))
			}
			b.add("", "", headed(strings.Join(block, "\n")))
			inParagraph = false
		case IsListItemLine(t):
			if tiers, n := tierList(lines[i:]); attachTiers("", tiers) {
				i += n
				inParagraph = false
				continue
			}
			text, n := listBlock(lines[i:])
			if !inParagraph || !b.extend(text) {
				b.add("", "", headed(text))
			}
			i += n
			inParagraph = false
		default:
			if m := namedEffectRe.FindStringSubmatch(t); m != nil {
				flush()
				label := linkDisplay(strings.TrimSpace(m[1]))
				text := strings.TrimSpace(m[2])
				if IsCostLabel(label) {
					b.add("", label, text)
				} else {
					b.add(label, "", text)
				}
			} else if !inParagraph || !b.extend(t) {
				b.add("", "", headed(t))
			}
			inParagraph = true
			i++
		}
	}
	flush()
	return b.list
}

// isCommentLine reports whether a trimmed line is one whole HTML comment.
func isCommentLine(t string) bool {
	return strings.HasPrefix(t, "<!--") && strings.Index(t, "-->") == len(t)-len("-->")
}

// rollHeaderLine returns the roll of a "**Power Roll + X:**" line that holds
// nothing else.
func rollHeaderLine(t string) (string, bool) {
	m := fbPRHeadRe.FindStringSubmatch(t)
	if m == nil || strings.Contains(m[1], "**") {
		return "", false
	}
	return "Power Roll + " + strings.TrimSpace(m[1]), true
}

func nextNonBlank(lines []string, i int) int {
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	return i
}

func isIndented(line string) bool {
	return strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
}

// endsList reports whether an unindented trimmed line directly under a list opens
// a block of its own rather than continuing the last item.
func endsList(t string) bool {
	_, header := rollHeaderLine(t)
	return header || headingLineRe.MatchString(t) || strings.HasPrefix(t, "|") ||
		strings.HasPrefix(t, ">") || namedEffectRe.MatchString(t)
}

// tierItem reads a "- **≤11:** text" line as its effects[] field and text.
func tierItem(t string) (key, val string, ok bool) {
	m := orderedTierLineRe.FindStringSubmatch(t)
	if m == nil || !exactTierKeyRe.MatchString(strings.TrimSpace(m[1])) {
		return "", "", false
	}
	key, ok = classifyOrderedTier(m[1])
	return key, strings.TrimSpace(m[2]), ok
}

// tierList reads the lines opening a tier list: list items that are all tier
// outcomes, each tier once. It returns the {field, text} pairs and the number of
// lines taken, or nothing when the list holds anything else.
func tierList(lines []string) (tiers [][2]string, n int) {
	seen := map[string]bool{}
	for n < len(lines) {
		t := strings.TrimSpace(lines[n])
		if t == "" {
			next := nextNonBlank(lines, n)
			if next == len(lines) {
				break
			}
			if isIndented(lines[next]) {
				return nil, 0 // the last item has a paragraph of its own
			}
			key, _, ok := tierItem(strings.TrimSpace(lines[next]))
			if !ok || seen[key] {
				break
			}
			n = next
			continue
		}
		switch {
		case IsListItemLine(t):
			key, val, ok := tierItem(t)
			if !ok || seen[key] || isIndented(lines[n]) {
				return nil, 0
			}
			seen[key] = true
			tiers = append(tiers, [2]string{key, val})
		case len(tiers) == 0:
			return nil, 0
		case !isIndented(lines[n]) && endsList(t):
			return tiers, n
		default: // a wrapped line of the last item
			tiers[len(tiers)-1][1] = JoinProseLine(tiers[len(tiers)-1][1], t)
		}
		n++
	}
	return tiers, n
}

// listBlock reads the bullet list that opens at lines[0]: one item per line, a
// wrapped line joined with a space. Indented paragraphs after an item, and the
// items after them, stay in the list with their indentation and blank lines.
func listBlock(lines []string) (text string, n int) {
	text = strings.TrimSpace(lines[0])
	for n = 1; n < len(lines); n++ {
		t := strings.TrimSpace(lines[n])
		raw := strings.TrimRight(lines[n], " \t")
		if t == "" {
			next := nextNonBlank(lines, n)
			if next == len(lines) || !(isIndented(lines[next]) || IsListItemLine(lines[next])) {
				break
			}
			text += strings.Repeat("\n", next-n+1) + strings.TrimRight(lines[next], " \t")
			n = next
			continue
		}
		switch {
		case isIndented(raw) && (IsListItemLine(t) || endsList(t)):
			text += "\n" + raw
		case endsList(t):
			return text, n
		default:
			text = JoinProseLine(text, t)
		}
	}
	return text, n
}
