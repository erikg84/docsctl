// Package docsctl provides pure business-logic functions for documentation
// generation from git history. No LLM calls, no external network requests.
package docsctl

import (
	"bytes"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// ----- shared types ---------------------------------------------------------

// Commit is a parsed git commit.
type Commit struct {
	Hash    string `json:"hash"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
	Body    string `json:"body,omitempty"`
}

// DiagResult is the result of a single diagnostic check.
type DiagResult struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Version string `json:"version,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ----- git helpers ----------------------------------------------------------

// runGit executes a git command in dir and returns stdout.
func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w — %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// gitRoot returns the top-level of the git repo containing dir.
func gitRoot(dir string) (string, error) {
	return runGit(dir, "rev-parse", "--show-toplevel")
}

// logBetween returns commits between fromRef..toRef (or all commits if fromRef=="").
// We use --format=tformat: with a record separator that is unlikely to appear in
// commit messages: the ASCII unit-separator (US, \x1f) between fields and the
// ASCII record-separator (RS, \x1e) between commits.  Both are valid bytes that
// exec.Command passes straight through without shell interpretation.
func logBetween(repoDir, fromRef, toRef string) ([]Commit, error) {
	recSep := "\x1e"   // RS — between commits
	fldSep := "\x1f"   // US — between fields within a commit
	// %x1e and %x1f are git pretty-format escape sequences for those bytes.
	format := "--pretty=tformat:%x1e%H%x1f%an%x1f%ad%x1f%s%x1f%b"
	args := []string{"log", "--date=short", format}
	if fromRef != "" {
		args = append(args, fmt.Sprintf("%s..%s", fromRef, toRef))
	} else {
		args = append(args, toRef)
	}
	raw, err := runGit(repoDir, args...)
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, nil
	}
	var commits []Commit
	for _, block := range strings.Split(raw, recSep) {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		parts := strings.SplitN(block, fldSep, 5)
		if len(parts) < 4 {
			continue
		}
		c := Commit{
			Hash:    strings.TrimSpace(parts[0]),
			Author:  strings.TrimSpace(parts[1]),
			Date:    strings.TrimSpace(parts[2]),
			Subject: strings.TrimSpace(parts[3]),
		}
		if len(parts) == 5 {
			c.Body = strings.TrimSpace(parts[4])
		}
		if c.Hash != "" {
			commits = append(commits, c)
		}
	}
	return commits, nil
}

// latestTag returns the most recent git tag reachable from HEAD, or "" if none.
func latestTag(repoDir string) string {
	out, err := runGit(repoDir, "describe", "--tags", "--abbrev=0", "HEAD")
	if err != nil {
		return ""
	}
	return out
}

// previousTag returns the tag before the given tag, or "" if none.
func previousTag(repoDir, tag string) string {
	out, err := runGit(repoDir, "describe", "--tags", "--abbrev=0", fmt.Sprintf("%s^", tag))
	if err != nil {
		return ""
	}
	return out
}

// listTags returns all tags sorted by version (newest first via --sort=-version:refname).
func listTags(repoDir string) ([]string, error) {
	out, err := runGit(repoDir, "tag", "--sort=-version:refname")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	tags := strings.Split(out, "\n")
	result := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t != "" {
			result = append(result, t)
		}
	}
	return result, nil
}

// ----- conventional commit parsing ------------------------------------------

var ccRe = regexp.MustCompile(`^(\w+)(?:\(([^)]*)\))?(!)?:\s+(.+)$`)

type ccType struct {
	Type    string
	Scope   string
	Breaking bool
	Desc    string
}

func parseCC(subject string) (ccType, bool) {
	m := ccRe.FindStringSubmatch(subject)
	if m == nil {
		return ccType{}, false
	}
	return ccType{
		Type:     m[1],
		Scope:    m[2],
		Breaking: m[3] == "!",
		Desc:     m[4],
	}, true
}

// ----- categorize commits ---------------------------------------------------

type categorized struct {
	Breaking []Commit
	Features []Commit
	Fixes    []Commit
	Perf     []Commit
	Docs     []Commit
	Other    []Commit
}

func categorize(commits []Commit) categorized {
	var c categorized
	for _, commit := range commits {
		cc, ok := parseCC(commit.Subject)
		if !ok {
			c.Other = append(c.Other, commit)
			continue
		}
		if cc.Breaking || strings.Contains(commit.Body, "BREAKING CHANGE") {
			c.Breaking = append(c.Breaking, commit)
			continue
		}
		switch cc.Type {
		case "feat", "feature":
			c.Features = append(c.Features, commit)
		case "fix", "bugfix":
			c.Fixes = append(c.Fixes, commit)
		case "perf":
			c.Perf = append(c.Perf, commit)
		case "docs":
			c.Docs = append(c.Docs, commit)
		default:
			c.Other = append(c.Other, commit)
		}
	}
	return c
}

// ----- ReleaseNotes ---------------------------------------------------------

// ReleaseNotesOptions configures release-notes generation.
type ReleaseNotesOptions struct {
	// RepoPath is the directory of the git repo (default: cwd).
	RepoPath string
	// FromRef is the base tag/commit (default: previous tag).
	FromRef string
	// ToRef is the end tag/commit (default: HEAD).
	ToRef string
	// Tag is the release tag label used in the heading.
	Tag string
}

// ReleaseNotesResult is the structured result of release-notes.
type ReleaseNotesResult struct {
	Tag          string   `json:"tag"`
	From         string   `json:"from"`
	To           string   `json:"to"`
	Date         string   `json:"date"`
	CommitCount  int      `json:"commit_count"`
	Breaking     []string `json:"breaking,omitempty"`
	Features     []string `json:"features,omitempty"`
	Fixes        []string `json:"fixes,omitempty"`
	Performance  []string `json:"performance,omitempty"`
	Docs         []string `json:"docs,omitempty"`
	Other        []string `json:"other,omitempty"`
	Markdown     string   `json:"markdown"`
}

// GenerateReleaseNotes produces release notes from git history.
func GenerateReleaseNotes(opts ReleaseNotesOptions) (*ReleaseNotesResult, error) {
	root, err := gitRoot(opts.RepoPath)
	if err != nil {
		return nil, fmt.Errorf("not a git repo: %w", err)
	}

	toRef := opts.ToRef
	if toRef == "" {
		toRef = "HEAD"
	}

	tag := opts.Tag
	if tag == "" {
		tag = latestTag(root)
		if tag == "" {
			tag = "HEAD"
		}
	}

	fromRef := opts.FromRef
	if fromRef == "" {
		fromRef = previousTag(root, tag)
	}

	commits, err := logBetween(root, fromRef, toRef)
	if err != nil {
		return nil, fmt.Errorf("reading git log: %w", err)
	}

	cat := categorize(commits)

	toLine := func(c Commit) string {
		short := c.Hash
		if len(short) > 7 {
			short = short[:7]
		}
		return fmt.Sprintf("- %s (`%s`) — %s", c.Subject, short, c.Author)
	}

	toLines := func(cs []Commit) []string {
		out := make([]string, len(cs))
		for i, c := range cs {
			out[i] = toLine(c)
		}
		return out
	}

	res := &ReleaseNotesResult{
		Tag:         tag,
		From:        fromRef,
		To:          toRef,
		Date:        time.Now().Format("2006-01-02"),
		CommitCount: len(commits),
		Breaking:    toLines(cat.Breaking),
		Features:    toLines(cat.Features),
		Fixes:       toLines(cat.Fixes),
		Performance: toLines(cat.Perf),
		Docs:        toLines(cat.Docs),
		Other:       toLines(cat.Other),
	}
	res.Markdown = buildReleaseNotesMarkdown(res)
	return res, nil
}

func buildReleaseNotesMarkdown(r *ReleaseNotesResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Release Notes — %s\n\n", r.Tag)
	fmt.Fprintf(&b, "_Date: %s | Commits: %d | Range: %s..%s_\n\n", r.Date, r.CommitCount, r.From, r.To)

	section := func(heading string, lines []string) {
		if len(lines) == 0 {
			return
		}
		fmt.Fprintf(&b, "## %s\n\n", heading)
		for _, l := range lines {
			fmt.Fprintf(&b, "%s\n", l)
		}
		b.WriteString("\n")
	}

	section("Breaking Changes", r.Breaking)
	section("Features", r.Features)
	section("Bug Fixes", r.Fixes)
	section("Performance", r.Performance)
	section("Documentation", r.Docs)
	section("Other Changes", r.Other)

	return b.String()
}

// ----- Changelog ------------------------------------------------------------

// ChangelogOptions configures changelog generation.
type ChangelogOptions struct {
	RepoPath string
	// MaxReleases limits how many tagged releases to include (0 = all).
	MaxReleases int
}

// ChangelogEntry represents one release section in the changelog.
type ChangelogEntry struct {
	Tag         string   `json:"tag"`
	Date        string   `json:"date"`
	CommitCount int      `json:"commit_count"`
	Breaking    []string `json:"breaking,omitempty"`
	Features    []string `json:"features,omitempty"`
	Fixes       []string `json:"fixes,omitempty"`
	Other       []string `json:"other,omitempty"`
}

// ChangelogResult is the structured result of changelog.
type ChangelogResult struct {
	RepoPath string           `json:"repo_path"`
	Releases []ChangelogEntry `json:"releases"`
	Markdown string           `json:"markdown"`
}

// GenerateChangelog produces a full CHANGELOG from all git tags.
func GenerateChangelog(opts ChangelogOptions) (*ChangelogResult, error) {
	root, err := gitRoot(opts.RepoPath)
	if err != nil {
		return nil, fmt.Errorf("not a git repo: %w", err)
	}

	tags, err := listTags(root)
	if err != nil {
		return nil, fmt.Errorf("listing tags: %w", err)
	}

	// Always append a virtual "HEAD" as the unreleased range.
	allRefs := append([]string{"HEAD"}, tags...)

	max := opts.MaxReleases
	if max <= 0 || max > len(allRefs)-1 {
		max = len(allRefs) - 1
	}

	toLine := func(c Commit) string {
		short := c.Hash
		if len(short) > 7 {
			short = short[:7]
		}
		return fmt.Sprintf("- %s (`%s`)", c.Subject, short)
	}

	toLines := func(cs []Commit) []string {
		out := make([]string, len(cs))
		for i, c := range cs {
			out[i] = toLine(c)
		}
		return out
	}

	var entries []ChangelogEntry
	for i := 0; i < max; i++ {
		toRef := allRefs[i]
		fromRef := allRefs[i+1]

		commits, err := logBetween(root, fromRef, toRef)
		if err != nil {
			// Skip ranges that fail (e.g., shallow clone).
			continue
		}
		cat := categorize(commits)

		// Get tag date.
		date := ""
		if toRef != "HEAD" {
			d, err2 := runGit(root, "log", "-1", "--format=%ad", "--date=short", toRef)
			if err2 == nil {
				date = d
			}
		} else {
			date = time.Now().Format("2006-01-02")
		}

		label := toRef
		if toRef == "HEAD" {
			label = "Unreleased"
		}

		entries = append(entries, ChangelogEntry{
			Tag:         label,
			Date:        date,
			CommitCount: len(commits),
			Breaking:    toLines(cat.Breaking),
			Features:    toLines(cat.Features),
			Fixes:       toLines(cat.Fixes),
			Other:       toLines(cat.Other),
		})
	}

	// If no tags exist, grab all commits.
	if len(tags) == 0 {
		commits, err := logBetween(root, "", "HEAD")
		if err != nil {
			return nil, fmt.Errorf("reading git log: %w", err)
		}
		cat := categorize(commits)
		toLine2 := func(c Commit) string {
			short := c.Hash
			if len(short) > 7 {
				short = short[:7]
			}
			return fmt.Sprintf("- %s (`%s`)", c.Subject, short)
		}
		toLines2 := func(cs []Commit) []string {
			out := make([]string, len(cs))
			for i, c := range cs {
				out[i] = toLine2(c)
			}
			return out
		}
		entries = []ChangelogEntry{{
			Tag:         "Unreleased",
			Date:        time.Now().Format("2006-01-02"),
			CommitCount: len(commits),
			Breaking:    toLines2(cat.Breaking),
			Features:    toLines2(cat.Features),
			Fixes:       toLines2(cat.Fixes),
			Other:       toLines2(cat.Other),
		}}
	}

	res := &ChangelogResult{
		RepoPath: root,
		Releases: entries,
	}
	res.Markdown = buildChangelogMarkdown(res)
	return res, nil
}

func buildChangelogMarkdown(r *ChangelogResult) string {
	var b strings.Builder
	b.WriteString("# Changelog\n\nAll notable changes to this project will be documented in this file.\n\n")

	for _, e := range r.Releases {
		if e.Tag == "Unreleased" {
			fmt.Fprintf(&b, "## [Unreleased] — %s\n\n", e.Date)
		} else {
			fmt.Fprintf(&b, "## [%s] — %s\n\n", e.Tag, e.Date)
		}

		section := func(heading string, lines []string) {
			if len(lines) == 0 {
				return
			}
			fmt.Fprintf(&b, "### %s\n\n", heading)
			for _, l := range lines {
				fmt.Fprintf(&b, "%s\n", l)
			}
			b.WriteString("\n")
		}

		section("Breaking Changes", e.Breaking)
		section("Features", e.Features)
		section("Bug Fixes", e.Fixes)
		section("Other", e.Other)
	}

	return b.String()
}

// ----- Agents ---------------------------------------------------------------

// AgentsOptions configures AGENTS.md generation.
type AgentsOptions struct {
	RepoPath string
}

// AgentTask represents a detected automation task in the repo.
type AgentTask struct {
	Name        string `json:"name"`
	Trigger     string `json:"trigger"`
	Description string `json:"description"`
}

// AgentsResult is the structured result of the agents command.
type AgentsResult struct {
	RepoPath   string      `json:"repo_path"`
	RecentWork []string    `json:"recent_work"`
	Authors    []string    `json:"authors"`
	Tasks      []AgentTask `json:"tasks"`
	Markdown   string      `json:"markdown"`
}

// GenerateAgents produces an AGENTS.md document from git metadata.
func GenerateAgents(opts AgentsOptions) (*AgentsResult, error) {
	root, err := gitRoot(opts.RepoPath)
	if err != nil {
		return nil, fmt.Errorf("not a git repo: %w", err)
	}

	// Get last 20 commit subjects for recent work.
	rawLog, err := runGit(root, "log", "--oneline", "-20")
	if err != nil {
		return nil, fmt.Errorf("reading git log: %w", err)
	}
	var recentWork []string
	if rawLog != "" {
		for _, line := range strings.Split(rawLog, "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				recentWork = append(recentWork, line)
			}
		}
	}

	// Get contributors.
	rawShortlog, _ := runGit(root, "shortlog", "-sn", "--no-merges", "HEAD")
	authorSet := make(map[string]bool)
	var authors []string
	if rawShortlog != "" {
		for _, line := range strings.Split(rawShortlog, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			// Format: "  N\tAuthor Name"
			parts := strings.SplitN(line, "\t", 2)
			if len(parts) == 2 {
				author := strings.TrimSpace(parts[1])
				if !authorSet[author] {
					authorSet[author] = true
					authors = append(authors, author)
				}
			}
		}
	}

	// Detect automation tasks from commit history patterns.
	tasks := detectTasks(root)

	res := &AgentsResult{
		RepoPath:   root,
		RecentWork: recentWork,
		Authors:    authors,
		Tasks:      tasks,
	}
	res.Markdown = buildAgentsMarkdown(res)
	return res, nil
}

// detectTasks looks for common CI/automation patterns in the repo.
func detectTasks(root string) []AgentTask {
	var tasks []AgentTask

	// Check for CI config files.
	ciChecks := []struct {
		glob    string
		name    string
		trigger string
		desc    string
	}{
		{".github/workflows", "GitHub Actions", "push/PR", "Runs CI via GitHub Actions workflows"},
		{".circleci/config.yml", "CircleCI", "push/PR", "Runs CI via CircleCI"},
		{"Jenkinsfile", "Jenkins", "push/PR", "Runs CI via Jenkins pipeline"},
		{"Makefile", "Make", "manual", "Build, test, and install targets via Makefile"},
		{"Dockerfile", "Docker Build", "manual/CI", "Containerize the application"},
		{"docker-compose.yml", "Docker Compose", "manual", "Run multi-container services"},
		{"fastlane/Fastfile", "Fastlane", "CI/manual", "Mobile deployment automation via Fastlane"},
		{".gitlab-ci.yml", "GitLab CI", "push/MR", "Runs CI via GitLab CI"},
	}

	for _, c := range ciChecks {
		out, err := runGit(root, "ls-files", "--error-unmatch", c.glob)
		if err == nil && out != "" {
			tasks = append(tasks, AgentTask{Name: c.name, Trigger: c.trigger, Description: c.desc})
			continue
		}
		// Also try checking if the path exists directly.
		cmd := exec.Command("test", "-e", root+"/"+c.glob)
		if cmd.Run() == nil {
			tasks = append(tasks, AgentTask{Name: c.name, Trigger: c.trigger, Description: c.desc})
		}
	}

	// Check for release-notes automation mentions in recent commits.
	rawLog, _ := runGit(root, "log", "--oneline", "-50", "--grep=release")
	if rawLog != "" {
		tasks = append(tasks, AgentTask{
			Name:        "Release Notes Automation",
			Trigger:     "tag push",
			Description: "Detected release-related commits — integrate docsctl release-notes into CI",
		})
	}

	return tasks
}

func buildAgentsMarkdown(r *AgentsResult) string {
	var b strings.Builder
	b.WriteString("# AGENTS.md\n\n")
	b.WriteString("> Auto-generated by docsctl from git history.\n\n")

	fmt.Fprintf(&b, "**Repository:** `%s`\n\n", r.RepoPath)

	if len(r.Authors) > 0 {
		b.WriteString("## Contributors\n\n")
		for _, a := range r.Authors {
			fmt.Fprintf(&b, "- %s\n", a)
		}
		b.WriteString("\n")
	}

	if len(r.Tasks) > 0 {
		b.WriteString("## Automation Tasks\n\n")
		b.WriteString("| Name | Trigger | Description |\n")
		b.WriteString("|------|---------|-------------|\n")
		for _, t := range r.Tasks {
			fmt.Fprintf(&b, "| %s | %s | %s |\n", t.Name, t.Trigger, t.Description)
		}
		b.WriteString("\n")
	}

	if len(r.RecentWork) > 0 {
		b.WriteString("## Recent Work (last 20 commits)\n\n")
		for _, w := range r.RecentWork {
			fmt.Fprintf(&b, "- %s\n", w)
		}
		b.WriteString("\n")
	}

	b.WriteString("## Pipeline Integration\n\n")
	b.WriteString("This repository uses `docsctl` for documentation generation.\n\n")
	b.WriteString("```sh\n")
	b.WriteString("# Generate release notes for the latest tag\n")
	b.WriteString("docsctl release-notes --json\n\n")
	b.WriteString("# Generate full changelog\n")
	b.WriteString("docsctl changelog --json\n\n")
	b.WriteString("# Regenerate this file\n")
	b.WriteString("docsctl agents --path . > AGENTS.md\n")
	b.WriteString("```\n")

	return b.String()
}

// ----- Diag -----------------------------------------------------------------

// DiagCheck returns diagnostic results for all required tools.
func DiagCheck() []DiagResult {
	var results []DiagResult

	// Check git.
	out, err := exec.Command("git", "--version").Output()
	if err != nil {
		results = append(results, DiagResult{Name: "git", OK: false, Error: err.Error()})
	} else {
		results = append(results, DiagResult{
			Name:    "git",
			OK:      true,
			Version: strings.TrimSpace(string(out)),
		})
	}

	return results
}
