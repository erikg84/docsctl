package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/dallaslabs/docsctl/pkg"
	"github.com/spf13/cobra"
)

// ----- envelope types -------------------------------------------------------

const schemaVersion = "1"

type envelope struct {
	SchemaVersion string      `json:"schema_version"`
	Verdict       string      `json:"verdict"`
	Result        interface{} `json:"result,omitempty"`
	Error         *apiError   `json:"error,omitempty"`
}

type apiError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
}

func pass(result interface{}) envelope {
	return envelope{SchemaVersion: schemaVersion, Verdict: "pass", Result: result}
}

func fail(code, message, suggestion string) envelope {
	return envelope{
		SchemaVersion: schemaVersion,
		Verdict:       "fail",
		Error:         &apiError{Code: code, Message: message, Suggestion: suggestion},
	}
}

func printJSON(v interface{}) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func exitCode(verdict string) int {
	if verdict == "pass" {
		return 0
	}
	return 1
}

// ----- root -----------------------------------------------------------------

func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "docsctl",
		Short: "Documentation generation from git history",
		Long: `docsctl generates release notes, changelogs, and AGENTS.md
files from your git history. No LLM calls, no network requests.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.AddCommand(
		newReleaseNotesCmd(),
		newChangelogCmd(),
		newAgentsCmd(),
		newDiagCmd(),
		newCheatsheetCmd(),
	)

	return root
}

// ----- release-notes --------------------------------------------------------

func newReleaseNotesCmd() *cobra.Command {
	var (
		jsonOut  bool
		path     string
		fromRef  string
		toRef    string
		tag      string
	)

	cmd := &cobra.Command{
		Use:   "release-notes",
		Short: "Generate release notes from git history",
		Long: `Generate structured release notes between two git refs.

By default, uses the previous tag as the base and HEAD as the tip.
Commits are categorised by Conventional Commits type (feat, fix, perf, docs…).`,
		Example: `  docsctl release-notes
  docsctl release-notes --from v1.0.0 --to v1.1.0
  docsctl release-notes --tag v1.1.0 --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := docsctl.ReleaseNotesOptions{
				RepoPath: path,
				FromRef:  fromRef,
				ToRef:    toRef,
				Tag:      tag,
			}
			res, err := docsctl.GenerateReleaseNotes(opts)
			if err != nil {
				env := fail("RELEASE_NOTES_FAILED", err.Error(), "Ensure the path is inside a git repository with at least one commit.")
				if jsonOut {
					printJSON(env)
					os.Exit(1)
				}
				fmt.Fprintln(os.Stderr, "Error:", err)
				os.Exit(1)
			}

			if jsonOut {
				printJSON(pass(res))
				os.Exit(0)
			}
			fmt.Print(res.Markdown)
			return nil
		},
	}

	cmd.Flags().BoolVar(&jsonOut, "json", false, "Output structured JSON envelope")
	cmd.Flags().StringVar(&path, "path", ".", "Path to the git repository")
	cmd.Flags().StringVar(&fromRef, "from", "", "Base ref (tag or commit SHA); defaults to previous tag")
	cmd.Flags().StringVar(&toRef, "to", "HEAD", "Tip ref (tag or commit SHA); defaults to HEAD")
	cmd.Flags().StringVar(&tag, "tag", "", "Release tag label for the heading")

	return cmd
}

// ----- changelog ------------------------------------------------------------

func newChangelogCmd() *cobra.Command {
	var (
		jsonOut     bool
		path        string
		maxReleases int
		write       bool
	)

	cmd := &cobra.Command{
		Use:   "changelog",
		Short: "Generate a CHANGELOG from all git tags",
		Long: `Walk every git tag in descending version order and produce a
full CHANGELOG.md-style document. Each section covers commits between
successive tags, categorised by Conventional Commits type.`,
		Example: `  docsctl changelog
  docsctl changelog --max-releases 5
  docsctl changelog --write       # writes CHANGELOG.md
  docsctl changelog --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := docsctl.ChangelogOptions{
				RepoPath:    path,
				MaxReleases: maxReleases,
			}
			res, err := docsctl.GenerateChangelog(opts)
			if err != nil {
				env := fail("CHANGELOG_FAILED", err.Error(), "Ensure the path is inside a git repository.")
				if jsonOut {
					printJSON(env)
					os.Exit(1)
				}
				fmt.Fprintln(os.Stderr, "Error:", err)
				os.Exit(1)
			}

			if jsonOut {
				printJSON(pass(res))
				os.Exit(0)
			}

			if write {
				outPath := "CHANGELOG.md"
				if path != "." && path != "" {
					outPath = path + "/CHANGELOG.md"
				}
				if err := os.WriteFile(outPath, []byte(res.Markdown), 0644); err != nil {
					fmt.Fprintln(os.Stderr, "Error writing CHANGELOG.md:", err)
					os.Exit(1)
				}
				fmt.Println("Wrote", outPath)
				return nil
			}

			fmt.Print(res.Markdown)
			return nil
		},
	}

	cmd.Flags().BoolVar(&jsonOut, "json", false, "Output structured JSON envelope")
	cmd.Flags().StringVar(&path, "path", ".", "Path to the git repository")
	cmd.Flags().IntVar(&maxReleases, "max-releases", 0, "Limit the number of releases (0 = all)")
	cmd.Flags().BoolVar(&write, "write", false, "Write output to CHANGELOG.md instead of stdout")

	return cmd
}

// ----- agents ---------------------------------------------------------------

func newAgentsCmd() *cobra.Command {
	var (
		jsonOut bool
		path    string
		write   bool
	)

	cmd := &cobra.Command{
		Use:   "agents",
		Short: "Generate AGENTS.md from git metadata",
		Long: `Scan the git history and repository structure to produce an
AGENTS.md file describing contributors, recent work, and detected automation
tasks. Suitable for use in the release_notes_automation pipeline.`,
		Example: `  docsctl agents
  docsctl agents --path /path/to/repo
  docsctl agents --write          # writes AGENTS.md
  docsctl agents --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := docsctl.AgentsOptions{
				RepoPath: path,
			}
			res, err := docsctl.GenerateAgents(opts)
			if err != nil {
				env := fail("AGENTS_FAILED", err.Error(), "Ensure the path is inside a git repository.")
				if jsonOut {
					printJSON(env)
					os.Exit(1)
				}
				fmt.Fprintln(os.Stderr, "Error:", err)
				os.Exit(1)
			}

			if jsonOut {
				printJSON(pass(res))
				os.Exit(0)
			}

			if write {
				outPath := "AGENTS.md"
				if path != "." && path != "" {
					outPath = path + "/AGENTS.md"
				}
				if err := os.WriteFile(outPath, []byte(res.Markdown), 0644); err != nil {
					fmt.Fprintln(os.Stderr, "Error writing AGENTS.md:", err)
					os.Exit(1)
				}
				fmt.Println("Wrote", outPath)
				return nil
			}

			fmt.Print(res.Markdown)
			return nil
		},
	}

	cmd.Flags().BoolVar(&jsonOut, "json", false, "Output structured JSON envelope")
	cmd.Flags().StringVar(&path, "path", ".", "Path to the git repository")
	cmd.Flags().BoolVar(&write, "write", false, "Write output to AGENTS.md instead of stdout")

	return cmd
}

// ----- diag -----------------------------------------------------------------

type diagResult struct {
	Checks  []docsctl.DiagResult `json:"checks"`
	AllPass bool                 `json:"all_pass"`
	Summary string               `json:"summary"`
}

func newDiagCmd() *cobra.Command {
	var jsonOut bool

	cmd := &cobra.Command{
		Use:   "diag",
		Short: "Check availability of required tools and credentials",
		Long: `Run a preflight check for all tools that docsctl depends on.
Reports git availability and version. Returns exit code 1 if any check fails.`,
		Example: `  docsctl diag
  docsctl diag --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			checks := docsctl.DiagCheck()

			allPass := true
			for _, c := range checks {
				if !c.OK {
					allPass = false
					break
				}
			}

			summary := "All checks passed."
			if !allPass {
				summary = "One or more checks failed. See details above."
			}

			res := diagResult{
				Checks:  checks,
				AllPass: allPass,
				Summary: summary,
			}

			if jsonOut {
				verdict := "pass"
				if !allPass {
					verdict = "fail"
				}
				env := envelope{
					SchemaVersion: schemaVersion,
					Verdict:       verdict,
					Result:        res,
				}
				printJSON(env)
				if !allPass {
					os.Exit(1)
				}
				os.Exit(0)
			}

			// Human-readable output.
			for _, c := range checks {
				status := "OK"
				if !c.OK {
					status = "FAIL"
				}
				if c.Version != "" {
					fmt.Printf("[%s] %s — %s\n", status, c.Name, c.Version)
				} else if c.Error != "" {
					fmt.Printf("[%s] %s — %s\n", status, c.Name, c.Error)
				} else {
					fmt.Printf("[%s] %s\n", status, c.Name)
				}
			}
			fmt.Println()
			fmt.Println(summary)

			if !allPass {
				os.Exit(1)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&jsonOut, "json", false, "Output structured JSON envelope")
	return cmd
}

// ----- cheatsheet -----------------------------------------------------------

func newCheatsheetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cheatsheet",
		Short: "Print a compact quick-reference for docsctl",
		Long:  `Print a quick-reference card covering every docsctl command and its key flags.`,
		Run: func(cmd *cobra.Command, args []string) {
			lines := []string{
				"docsctl — Documentation generation from git history",
				strings.Repeat("─", 60),
				"",
				"COMMANDS",
				"  release-notes   Generate release notes (latest tag → HEAD)",
				"  changelog       Generate full CHANGELOG from all tags",
				"  agents          Generate AGENTS.md from git metadata",
				"  diag            Preflight check for required tools",
				"  cheatsheet      This quick-reference",
				"",
				"COMMON FLAGS (all commands accept --json)",
				"  --json          Structured JSON output (schema_version, verdict, result)",
				"  --path <dir>    Git repo directory (default: .)",
				"",
				"release-notes FLAGS",
				"  --from <ref>    Base ref (default: previous tag)",
				"  --to   <ref>    Tip  ref (default: HEAD)",
				"  --tag  <label>  Release tag label for the heading",
				"",
				"changelog FLAGS",
				"  --max-releases <n>  Limit release sections (default: all)",
				"  --write             Write CHANGELOG.md to repo root",
				"",
				"agents FLAGS",
				"  --write         Write AGENTS.md to repo root",
				"",
				"EXIT CODES",
				"  0  success",
				"  1  failure",
				"  2  usage error",
				"  3  not found",
				"",
				"JSON ENVELOPE",
				`  {"schema_version":"1","verdict":"pass","result":{...}}`,
				`  {"schema_version":"1","verdict":"fail","error":{"code":"...","message":"...","suggestion":"..."}}`,
				"",
				"EXAMPLES",
				"  docsctl release-notes --json",
				"  docsctl release-notes --from v1.0.0 --to v1.1.0",
				"  docsctl changelog --max-releases 5 --write",
				"  docsctl agents --path /path/to/repo --write",
				"  docsctl diag --json",
			}
			fmt.Println(strings.Join(lines, "\n"))
		},
	}
	return cmd
}

// ----- main -----------------------------------------------------------------

func main() {
	root := newRoot()
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
