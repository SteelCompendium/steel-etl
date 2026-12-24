package cli

import (
	"fmt"
	"os"
	"regexp"

	"github.com/spf13/cobra"

	"github.com/SteelCompendium/steel-etl/internal/content"
	"github.com/SteelCompendium/steel-etl/internal/parser"
	"github.com/SteelCompendium/steel-etl/internal/pipeline"
	"github.com/SteelCompendium/steel-etl/internal/scc"
)

// levelGroupingFeatureIDRe matches the "Nth-Level Features" grouping-header id
// shape (plural "features"). A section annotated @type: feature with such an id is
// almost certainly a structural grouping that should be @type: feature-group (no
// page/SCC code) — the Heroes convention. The singular / circle lookup ids
// (5th-level-circle-feature, 1st-level-circle-features) deliberately do not match.
var levelGroupingFeatureIDRe = regexp.MustCompile(`^\d+(?:st|nd|rd|th)-level-features$`)

// isLevelGroupingFeatureID reports whether a feature @id is grouping-shaped.
func isLevelGroupingFeatureID(id string) bool {
	return levelGroupingFeatureIDRe.MatchString(id)
}

var validateCmd = &cobra.Command{
	Use:   "validate [file]",
	Short: "Validate annotations and content structure",
	Long: `Check annotation syntax, coverage, and content structure without generating output.

Reports:
  - Annotation syntax errors (malformed comments, unknown fields)
  - Sections missing annotations (coverage gaps)
  - Unknown @type values (no registered parser)
  - SCC stability violations (when --scc-stable is set)
  - Duplicate SCC codes`,
	Args: cobra.MaximumNArgs(1),
	RunE: runValidate,
}

func init() {
	validateCmd.Flags().Bool("scc-stable", false, "verify no existing SCC codes have changed or been removed")
	validateCmd.Flags().StringP("config", "c", "pipeline.yaml", "path to pipeline config file")
}

func runValidate(cmd *cobra.Command, args []string) error {
	configPath, _ := cmd.Flags().GetString("config")
	sccStable, _ := cmd.Flags().GetBool("scc-stable")

	cfg, err := pipeline.LoadConfig(configPath)
	if err != nil {
		return err
	}

	// Determine input path
	inputPath := cfg.ResolveInputPath()
	if len(args) > 0 {
		inputPath = args[0]
	}

	source, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("read input: %w", err)
	}

	fmt.Printf("Validating: %s\n\n", inputPath)

	// --- 1. Parse document ---
	doc, err := parser.ParseDocument(source)
	if err != nil {
		return fmt.Errorf("parse document: %w", err)
	}

	// --- 2. Validate annotations ---
	registry := content.NewRegistry()
	var issues []validationIssue

	totalSections := 0
	annotatedSections := 0
	unannotatedSections := 0
	unknownTypes := 0
	parsedOK := 0

	var walkSections func(sections []*parser.Section, depth int)
	walkSections = func(sections []*parser.Section, depth int) {
		for _, sec := range sections {
			totalSections++

			if sec.Annotation == nil {
				unannotatedSections++
				// Only warn for H1-H4 sections (lower headings are typically sub-content)
				if sec.HeadingLevel <= 4 {
					issues = append(issues, validationIssue{
						level:   "info",
						heading: sec.Heading,
						hlevel:  sec.HeadingLevel,
						msg:     "section has no annotation",
					})
				}
			} else {
				annotatedSections++
				typeName := sec.Type()

				if typeName == "" {
					issues = append(issues, validationIssue{
						level:   "warn",
						heading: sec.Heading,
						hlevel:  sec.HeadingLevel,
						msg:     "annotation present but no @type field",
					})
				} else if !registry.Has(typeName) {
					unknownTypes++
					issues = append(issues, validationIssue{
						level:   "error",
						heading: sec.Heading,
						hlevel:  sec.HeadingLevel,
						msg:     fmt.Sprintf("unknown @type: %q (no registered parser)", typeName),
					})
				} else {
					parsedOK++
					if typeName == "feature" {
						if id, ok := sec.Annotation["id"]; ok && isLevelGroupingFeatureID(id) {
							issues = append(issues, validationIssue{
								level:   "warn",
								heading: sec.Heading,
								hlevel:  sec.HeadingLevel,
								msg:     fmt.Sprintf("feature @id %q is a level grouping; use @type: feature-group (no page/SCC code)", id),
							})
						}
					}
				}
			}

			for _, ca := range content.ScanCallouts(sec.BodySource) {
				if !ca.HasOwner {
					issues = append(issues, validationIssue{
						level:   "warn",
						heading: sec.Heading,
						hlevel:  sec.HeadingLevel,
						msg:     "callout missing @owner (expected self|loose)",
					})
				} else if !ca.OwnerKnown {
					issues = append(issues, validationIssue{
						level:   "warn",
						heading: sec.Heading,
						hlevel:  sec.HeadingLevel,
						msg:     fmt.Sprintf("callout has unknown @owner: %q (expected self|loose)", ca.Owner),
					})
				}
			}

			walkSections(sec.Children, depth+1)
		}
	}
	walkSections(doc.Sections, 0)

	// Summoner-only: cross-check feature_source against the advancement table.
	// No-op for books without a "Summoner Advancement" table.
	issues = append(issues, checkSummonerFeatureSource(source, doc)...)

	// SC-199: a named ability blockquote whose `> ` prefix runs past the end of the
	// ability body swallows every sibling paragraph that follows it, into every output
	// format and onto the site. Scanned on the raw source, not per-section BodySource:
	// collectDeepHeadings promotes `> ###### Name` into its own section, so by the time
	// the tree exists the quote's heading and its body already live in different
	// sections and the shape is no longer visible.
	for _, aq := range content.ScanOverExtendedAbilityQuotes(string(source)) {
		issues = append(issues, validationIssue{
			level: "warn",
			msg: fmt.Sprintf("line %d: ability %q has swallowed the following sibling **%s:** — "+
				"end the blockquote after the ability body", aq.Line, aq.Ability, aq.Label),
		})
	}

	// SC-748: a pipe-table row that is missing an outer `|` publishes as a split or
	// flattened ability.
	for _, pt := range content.ScanBrokenPipeTables(string(source)) {
		issues = append(issues, validationIssue{
			level: "warn",
			msg:   fmt.Sprintf("line %d: %s", pt.Line, pt.Problem),
		})
	}

	// SC-705: a link that starts or ends mid-word publishes as a broken word.
	for _, lb := range content.ScanLinkBoundaries(string(source)) {
		issues = append(issues, validationIssue{
			level: "warn",
			msg:   fmt.Sprintf("line %d: %s", lb.Line, lb.Problem),
		})
	}

	// --- 3. Run the pipeline to check SCC stability ---
	if sccStable {
		registryPath := ""
		if cfg.Classification.Registry != "" {
			registryPath = cfg.ResolvePath(cfg.Classification.Registry)
		}

		if registryPath == "" {
			issues = append(issues, validationIssue{
				level: "error",
				msg:   "--scc-stable: no classification registry configured",
			})
		} else {
			frozenRegistry, err := scc.LoadRegistry(registryPath)
			if err != nil {
				issues = append(issues, validationIssue{
					level: "error",
					msg:   fmt.Sprintf("--scc-stable: cannot load registry: %v", err),
				})
			} else {
				// Collect SCC codes via parse+classify only. We deliberately do
				// NOT run the full pipeline here: a full run writes output files
				// (validation should be side-effect-free) and resolves scc: links
				// against an unseeded registry, emitting thousands of spurious
				// "unresolved scc link" warnings that bury the real findings.
				// CollectSCCCodes provides everything --scc-stable needs.
				newRegistry := scc.NewRegistry()
				collectResult, err := pipeline.CollectSCCCodes(cfg, inputPath)
				if err != nil {
					issues = append(issues, validationIssue{
						level: "error",
						msg:   fmt.Sprintf("--scc-stable: SCC collection failed: %v", err),
					})
				} else {
					for _, code := range collectResult.Codes {
						newRegistry.Add(code)
					}

					// When validating the whole configured project (no explicit
					// file arg), also collect every secondary book's codes so the
					// stability check compares the full multi-book registry rather
					// than just the primary book — otherwise secondary-book codes
					// look "missing" and produce false positives.
					if len(args) == 0 {
						for _, b := range cfg.Books {
							bookCfg := cfg.EffectiveBookConfig(b)
							bookResult, err := pipeline.CollectSCCCodes(bookCfg, bookCfg.ResolveInputPath())
							if err != nil {
								issues = append(issues, validationIssue{
									level: "error",
									msg:   fmt.Sprintf("--scc-stable: SCC collection failed for %s: %v", b.Book, err),
								})
								continue
							}
							for _, code := range bookResult.Codes {
								newRegistry.Add(code)
							}
						}
					}

					// Check: every code in the frozen registry must still exist
					if err := newRegistry.ValidateAgainstFrozen(frozenRegistry); err != nil {
						issues = append(issues, validationIssue{
							level: "error",
							msg:   fmt.Sprintf("--scc-stable: %v", err),
						})
					}

					// Check for duplicates
					for _, dup := range collectResult.Duplicates {
						issues = append(issues, validationIssue{
							level: "error",
							msg:   fmt.Sprintf("duplicate SCC: %s", dup),
						})
					}
				}
			}
		}
	}

	// --- 4. Report results ---
	fmt.Println("=== Coverage ===")
	fmt.Printf("  Total sections:     %d\n", totalSections)
	fmt.Printf("  Annotated:          %d\n", annotatedSections)
	fmt.Printf("  Unannotated:        %d\n", unannotatedSections)
	fmt.Printf("  Valid @type:        %d\n", parsedOK)
	fmt.Printf("  Unknown @type:      %d\n", unknownTypes)
	if totalSections > 0 {
		coverage := float64(annotatedSections) / float64(totalSections) * 100
		fmt.Printf("  Coverage:           %.1f%%\n", coverage)
	}
	fmt.Println()

	// Group and display issues
	errors := filterIssues(issues, "error")
	warns := filterIssues(issues, "warn")
	infos := filterIssues(issues, "info")

	if len(errors) > 0 {
		fmt.Printf("=== Errors (%d) ===\n", len(errors))
		for _, issue := range errors {
			fmt.Printf("  ERROR: %s\n", issue.String())
		}
		fmt.Println()
	}

	if len(warns) > 0 {
		fmt.Printf("=== Warnings (%d) ===\n", len(warns))
		for _, issue := range warns {
			fmt.Printf("  WARN:  %s\n", issue.String())
		}
		fmt.Println()
	}

	if len(infos) > 0 {
		fmt.Printf("=== Info (%d unannotated sections) ===\n", len(infos))
		// Summarize by heading level instead of listing all
		levelCounts := make(map[int]int)
		for _, issue := range infos {
			levelCounts[issue.hlevel]++
		}
		for level := 1; level <= 6; level++ {
			if count, ok := levelCounts[level]; ok {
				fmt.Printf("  H%d: %d unannotated\n", level, count)
			}
		}
		fmt.Println()
	}

	// Exit with error if there are any errors
	if len(errors) > 0 {
		return fmt.Errorf("validation failed with %d error(s)", len(errors))
	}

	fmt.Println("Validation passed.")
	return nil
}

type validationIssue struct {
	level   string // "error", "warn", "info"
	heading string
	hlevel  int
	msg     string
}

func (v validationIssue) String() string {
	if v.heading != "" {
		return fmt.Sprintf("[H%d %q] %s", v.hlevel, v.heading, v.msg)
	}
	return v.msg
}

func filterIssues(issues []validationIssue, level string) []validationIssue {
	var filtered []validationIssue
	for _, issue := range issues {
		if issue.level == level {
			filtered = append(filtered, issue)
		}
	}
	return filtered
}
