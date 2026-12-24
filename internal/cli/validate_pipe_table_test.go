package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// SC-748: validate reports a broken table row as a warning, not an error.
func TestRunValidate_WarnsOnBrokenPipeTableRow(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "pipeline.yaml")
	input := filepath.Join(dir, "book.md")
	for path, body := range map[string]string{
		config: "input: ./book.md\n",
		input:  "# Book\n\n| a | b |\n|---|---|\n| c | d\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := &cobra.Command{}
	cmd.Flags().String("config", config, "")
	cmd.Flags().Bool("scc-stable", false, "")

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	runErr := runValidate(cmd, nil)
	os.Stdout = stdout
	w.Close()
	printed, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	if runErr != nil {
		t.Fatalf("the warning must not fail validation: %v", runErr)
	}
	if want := "WARN:  line 5: table row is missing its closing `|`"; !strings.Contains(string(printed), want) {
		t.Errorf("stdout = %q, want %q", printed, want)
	}
}
