package pipeline

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SC-748: gen (what a deploy runs) warns about a broken table row without failing.
func TestRunWithConfig_WarnsOnBrokenPipeTableRow(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.md")
	writeTestFile(t, input, "# Book\n\n| a | b |\n|---|---|\n| c | d\n")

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
	if want := "WARN: book.md:5: table row is missing its closing `|`\n"; !strings.Contains(string(logged), want) {
		t.Errorf("stderr = %q, want %q", logged, want)
	}
}
