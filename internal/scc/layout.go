package scc

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// Layout is where each SCC code's file sits under one output tree. It maps the
// codes that cannot sit at their code-derived path to the book folder that holds
// each instead. The zero value moves nothing: it is the rule for the per-book
// trees and the SCC API.
type Layout map[string]string

// NewLayout returns the layout for one tree that holds every one of codes (the
// cross-book unified tree). The path leaves the book out, so when two or more
// codes derive the same one, every one of them moves into a folder named for its
// book, right before the file name. bookDirs maps a code's source segment to
// that folder name. It is an error if a code that has to move has no folder, or
// if two codes still share a path afterwards. The result does not depend on the
// order of codes, and a repeated code is one code.
func NewLayout(codes []string, bookDirs map[string]string) (Layout, error) {
	codes = slices.Clone(codes)
	slices.Sort(codes)
	codes = slices.Compact(codes)

	var none Layout
	sharing := make(map[string][]string)
	for _, code := range codes {
		p := none.Path(code, "")
		sharing[p] = append(sharing[p], code)
	}

	layout := Layout{}
	for _, p := range slices.Sorted(maps.Keys(sharing)) {
		group := sharing[p]
		if len(group) < 2 {
			continue
		}
		for _, code := range group {
			source, _, _ := strings.Cut(code, "/")
			if bookDirs[source] == "" {
				return nil, fmt.Errorf("SCC codes %s share the path %q, and %q has no book folder: the config names no output.dir for book %q",
					strings.Join(group, ", "), p, code, source)
			}
			layout[code] = bookDirs[source]
		}
	}

	taken := make(map[string]string, len(codes))
	for _, code := range codes {
		p := layout.Path(code, "")
		if other, ok := taken[p]; ok {
			return nil, fmt.Errorf("SCC codes %q and %q both map to the path %q", other, code, p)
		}
		taken[p] = code
	}
	return layout, nil
}

// Path returns the slash-separated path of a code's file relative to the root of
// an output tree. The source segment is left out and dots become folders:
//
//	mcdm.heroes.v1/feature.ability.fury.level-1/gouge → feature/ability/fury/level-1/gouge.md
//
// A code in the layout gets its book folder before the file name:
//
//	mcdm.heroes.v1/chapter/perks → chapter/heroes/perks.md
//
// A string with no "/" is not a code and yields "unknown" plus ext.
func (l Layout) Path(sccCode, ext string) string {
	_, rest, ok := strings.Cut(sccCode, "/")
	if !ok {
		return "unknown" + ext
	}
	parts := strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '.' })
	if len(parts) == 0 {
		return "unknown" + ext
	}
	if dir := l[sccCode]; dir != "" {
		parts = slices.Insert(parts, len(parts)-1, dir)
	}
	return path.Join(parts...) + ext
}
