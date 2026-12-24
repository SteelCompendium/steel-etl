package site

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// bareLinkRe matches a Markdown link or image whose target is a bare filename,
// with or without a #anchor: the links the v2 site's mkdocs `roamlinks` plugin
// rewrites (its AUTOLINK_RE). Group 1 is "[text](", group 2 the filename, group
// 3 what ends it. External targets and ".."/"dir/" paths contain a slash, and
// "#anchor" targets start with "#", so none of them match.
var bareLinkRe = regexp.MustCompile(`(\[[^\]]+\]\()([^)/#:][^)/:]*?\.(?:md|png|jpg))([#)])`)

// dotSlashBareLinks writes every bare-filename link in a page body as
// "./name.md". The roamlinks plugin takes a bare target to mean "any file of
// that name anywhere in docs/" and points the link at the last one it walks,
// so `[demons](index.md)` opened a Read page instead of the demons index. A
// target with a slash is left alone, and "./" means the same file to MkDocs.
// Frontmatter is returned as it was; so is the data-src "copy as markdown"
// text, whose "[" is entity-encoded (appendSourceTemplate).
func dotSlashBareLinks(page string) string {
	_, body := splitFrontmatter(page)
	head := page[:len(page)-len(body)]
	return head + bareLinkRe.ReplaceAllString(body, "${1}./${2}${3}")
}

// applyDotSlashLinks runs dotSlashBareLinks over every page in docsDir. It must
// run after the last pass that writes page bodies: the card renderers turn
// ".md" targets into URLs and expect the bare form (cardHref would turn
// "./x.md" into ".././x/").
func applyDotSlashLinks(docsDir string) []string {
	var errs []string
	filepath.Walk(docsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("bare links read %s: %v", path, err))
			return nil
		}
		out := dotSlashBareLinks(string(data))
		if out == string(data) {
			return nil
		}
		if err := os.WriteFile(path, []byte(out), 0644); err != nil {
			errs = append(errs, fmt.Sprintf("bare links write %s: %v", path, err))
		}
		return nil
	})
	return errs
}
