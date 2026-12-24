package pipeline

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SC-705: gen (what a deploy runs) warns about a mid-word link without failing.
func TestRunWithConfig_WarnsOnMidWordLink(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.md")
	writeTestFile(t, input, "# Book\n\nYou fall and l[and prone](scc.v1:mcdm.heroes.v1/condition/prone).\n")

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = w
	_, runErr := Run(input, filepath.Join(dir, "en", "md"), "")
	os.Stderr = stderr
	w.Close()
	logged, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	if runErr != nil {
		t.Fatalf("the warning must not fail the run: %v", runErr)
	}
	if want := "WARN: book.md:3: link starts mid-word: \"l[and prone]\"\n"; !strings.Contains(string(logged), want) {
		t.Errorf("stderr = %q, want %q", logged, want)
	}
}
