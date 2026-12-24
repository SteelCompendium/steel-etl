package site

import "path/filepath"

// pageDest is the single mapping from an md-linked source page to its path
// inside a site section (code≠path). buildSection (where the page is written),
// rewriteSectionLinks (where links to it point) and PageURLPath (the SCC API
// url) all go through it, so a new relocation rule belongs here.
//
// bookFolder is the page's Config.Books folder, "" if its book is not
// configured. exists reports whether that book's source tree holds a page (see
// applyGroups). parentName is applyGroups'. missingBook reports a GroupByBook
// section that cannot place the page for lack of a folder; destRel is then the
// ungrouped path.
func pageDest(relPath string, section SectionConfig, bookFolder string, exists func(string) bool) (destRel, parentName string, missingBook bool) {
	if dest, ok := groupLandingIndexDest(relPath); ok {
		// Group landing (skill.group/*, monster.group/*) renders AS the
		// <root>/<member>/ index; mergeGroupLanding folds it above the listing.
		destRel = dest
	} else if section.GroupByBook && bookFolder != "" {
		destRel = filepath.ToSlash(filepath.Join(bookFolder, filepath.Base(relPath)))
	} else {
		missingBook = section.GroupByBook
		destRel, parentName = applyGroups(relPath, section.Groups, exists)
	}
	// Collapse the redundant statblock/ folder, then flatten
	// advancement-features/<id> beside its base entity.
	destRel = flattenAdvancementFeaturesPath(hoistStatblockPath(destRel))
	return destRel, parentName, missingBook
}

// PageURLPath returns the URL path (no leading slash) at which the built site
// serves a source page: relPath is its path in its book's md-linked tree,
// sccCode its code, and exists reports whether that tree holds another page.
// ok is false when no section builds the page.
func (c *Config) PageURLPath(relPath, sccCode string, exists func(string) bool) (urlPath string, ok bool) {
	book, _ := c.BookByKey(bookKeyFromSCC(sccCode))
	for _, section := range c.Sections {
		if !matchesSection(relPath, section) {
			continue
		}
		destRel, _, missingBook := pageDest(relPath, section, book.Folder, exists)
		if missingBook {
			continue
		}
		return mdPathToURLPath(filepath.ToSlash(filepath.Join(section.Name, destRel))), true
	}
	return "", false
}
