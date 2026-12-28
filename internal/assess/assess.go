// Package assess is the project assessment (13.6): a deterministic scan of
// committed files, as factory/assess.py.
//
// No model call, no score. Findings only: `blocker` (the factory cannot go
// live; `doctor` fails), `gap` (a person decides), `info` (a measurement).
// Same commit, answers and version: same report.
package assess

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/check"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pattern"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/repoblob"
)

// end is Python's `$`: the end, or before a last newline.
const end = `(?:\n?\z)`

// maxCounted is the largest file whose lines are counted and whose text is
// scanned for secrets.
const maxCounted = 200_000

var (
	vendored = regexp.MustCompile(`(^|/)(node_modules|vendor|third_party|dist|build|target|out|\.venv|venv)/|\.min\.(js|css)` + end)
	testFile = regexp.MustCompile(`(^|/)(tests?|spec|__tests__)/|(^|/)test_[^/]+\.py` + end + `|_test\.(py|go)` + end +
		`|\.(test|spec)\.[jt]sx?` + end + `|Tests?\.(java|kt|cs)` + end + `|_spec\.rb` + end)
	lintFile = regexp.MustCompile(`(^|/)(\.eslintrc[^/]*|eslint\.config\.[^/]+|\.prettierrc[^/]*|prettier\.config\.[^/]+|` +
		`ruff\.toml|\.ruff\.toml|\.flake8|\.pylintrc|\.golangci\.ya?ml|\.rubocop\.yml|biome\.jsonc?|` +
		`checkstyle[^/]*\.xml|\.editorconfig|\.clang-format|rustfmt\.toml|\.swiftlint\.yml)` + end)
	// The factory's own workflows are no CI definition: see isCI.
	ciFile = regexp.MustCompile(`\A(\.github/workflows/[^/]+\.ya?ml|\.gitlab-ci\.yml|Jenkinsfile|bitbucket-pipelines\.yml|` +
		`\.circleci/config\.yml|azure-pipelines\.yml)` + end)
	docFile = regexp.MustCompile(`(?i)(^|/)(README[^/]*|ARCHITECTURE[^/]*)` + end + `|^docs?/|(^|/)(adr|adrs|decisions)/`)
	// Python's IGNORECASE also lets İ and ı match i. RE2 does not.
	dotless = strings.NewReplacer("İ", "i", "ı", "i")

	lockfiles = []string{"package-lock.json", "yarn.lock", "pnpm-lock.yaml", "poetry.lock", "uv.lock", "Pipfile.lock",
		"go.sum", "Cargo.lock", "Gemfile.lock", "gradle.lockfile", "composer.lock", "bun.lockb", "mix.lock"}
	buildFiles = []string{"Makefile", "package.json", "pyproject.toml", "setup.py", "go.mod", "Cargo.toml", "pom.xml",
		"build.gradle", "build.gradle.kts", "Gemfile", "composer.json", "CMakeLists.txt", "mix.exs"}
	frameworkDirs = [][2]string{{"openspec/", "openspec"}, {".specify/", "speckit"}, {"_bmad/", "bmad"},
		{"_bmad-output/", "bmad"}, {"aidlc/", "aidlc"}, {".kittify/", "spec-kitty"}, {".kiro/", "kiro"}}
	frameworkGap = map[string]string{
		"speckit":    "Spec Kit artifacts found; its config block is not filled yet (10.3).",
		"bmad":       "BMad artifacts found; BMad cannot run yet (OQ 43).",
		"aidlc":      "AWS AI-DLC artifacts found; out of scope (3).",
		"spec-kitty": "Spec Kitty artifacts found; no adapter.",
		"kiro":       "Kiro artifacts found; no adapter."}
	levels = []string{"blocker", "gap", "info"}
)

// CodeownersPaths are where the host reads CODEOWNERS from, in its order.
var CodeownersPaths = []string{".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"}

// Finding is one line of the report. Path and Text may hold bytes that are not
// UTF-8.
type Finding struct{ Level, Dimension, Path, Text string }

// Escape turns control, format and separator characters and invalid bytes into
// \u escapes (13.5).
func Escape(path string) string {
	var out strings.Builder
	for _, r := range pycompat.PathRunes(path) {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Zl, unicode.Zp) ||
			r >= 0xd800 && r <= 0xdfff || r == '`' || r == '\\' {
			fmt.Fprintf(&out, `\u%04x`, r)
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func isCI(path string) bool {
	return !strings.HasPrefix(path, ".github/workflows/factory") && ciFile.MatchString(path)
}

func base(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

// lookaround opens a group that Python reads and RE2 does not.
var lookaround = regexp.MustCompile(`\(\?<?[=!]`)

// pythonReads guesses whether only the lookarounds stop RE2.
func pythonReads(p string) bool {
	if !lookaround.MatchString(p) {
		return false
	}
	_, err := regexp.Compile(lookaround.ReplaceAllString(p, "(?:"))
	return err == nil
}

// buildPatterns compiles the build paths. A pattern that Go cannot compile ends
// the run, as it does in Python. A lookaround is the exception: Python reads it,
// and `doctor` then reports the schema problem. A build path only drives a
// `gap`, never a blocker.
func buildPatterns(v any) []func(string) bool {
	var out []func(string) bool
	for _, item := range config.Iterate(v) {
		p, ok := item.(string)
		if !ok {
			continue
		}
		if shared, why := pattern.Compile(p, true); why == "" {
			out = append(out, shared.Search)
			continue
		}
		rx, err := regexp.Compile("(?i)" + dotless.Replace(p))
		if err != nil {
			if pythonReads(p) {
				continue
			}
			panic(config.PyError("re.error"))
		}
		out = append(out, func(s string) bool { return rx.MatchString(dotless.Replace(s)) })
	}
	return out
}

type extension struct {
	name  string
	count int
}

// Assess scans the commit. cfg is the parsed config, or nil. A shape that
// Python cannot read panics with config.PyError.
func Assess(blobs *repoblob.Blobs, raw any) ([]Finding, error) {
	cfg := config.Section(raw)
	var out []Finding
	add := func(level, dimension, path, text string) { out = append(out, Finding{level, dimension, path, text}) }
	files := blobs.Files()
	var paths, own = []string{}, []repoblob.Entry{}
	present, names := map[string]bool{}, map[string]bool{}
	for _, e := range files {
		paths = append(paths, e.Path)
		present[e.Path], names[base(e.Path)] = true, true
		if !vendored.MatchString(e.Path) {
			own = append(own, e)
		}
	}
	read := func(path string, max int) ([]byte, error) {
		data, _, err := blobs.Read(path, max)
		return data, err
	}

	// Size: info only (OQ 46).
	lines := 0
	for _, e := range own {
		if e.Size <= maxCounted {
			data, err := read(e.Path, maxCounted)
			if err != nil {
				return nil, err
			}
			if !strings.ContainsRune(string(data[:min(len(data), 8000)]), 0) {
				lines += strings.Count(string(data), "\n")
			}
		}
	}
	counts := map[string]int{}
	for _, e := range own {
		if name := base(e.Path); strings.Contains(name, ".") {
			counts[pycompat.LowerFull(name[strings.LastIndexByte(name, '.')+1:])]++
		}
	}
	var langs []extension
	for name, n := range counts {
		langs = append(langs, extension{name, n})
	}
	slices.SortFunc(langs, func(a, b extension) int {
		return cmp.Or(cmp.Compare(b.count, a.count), pycompat.ComparePaths(a.name, b.name))
	})
	var top []string
	for _, l := range langs[:min(len(langs), 5)] {
		top = append(top, fmt.Sprintf(".%s %d", Escape(l.name), l.count))
	}
	add("info", "size", "-", fmt.Sprintf("%d files, %d lines in non-vendored text files.", len(files), lines))
	if len(top) > 0 {
		add("info", "size", "-", "Most common extensions: "+strings.Join(top, ", ")+".")
	}

	// Build and tests.
	if !config.Truthy(cfg.Value("test_command")) {
		add("blocker", "build", "-", "No test command.")
	}
	if !config.Truthy(cfg.Value("build_paths")) {
		add("blocker", "build", "-", "No build paths.")
	}
	anyName := func(list []string) bool { return slices.ContainsFunc(list, func(n string) bool { return names[n] }) }
	if !slices.ContainsFunc(paths, testFile.MatchString) {
		add("gap", "build", "-", "No test files found.")
	}
	if anyName(buildFiles) && !anyName(lockfiles) {
		add("gap", "build", "-", "Build files but no lockfile.")
	}
	if !slices.ContainsFunc(paths, lintFile.MatchString) {
		add("gap", "build", "-", "No linter or formatter config found.")
	}
	if !slices.ContainsFunc(paths, isCI) {
		add("gap", "build", "-", "No CI definition found.")
	}

	// Application documentation: info only (OQ 46).
	docs := 0
	for _, p := range paths {
		if docFile.MatchString(dotless.Replace(p)) {
			docs++
		}
	}
	add("info", "docs", "-", fmt.Sprintf("%d documentation files (README, docs, architecture and decision records).", docs))

	// Agent instructions (Claude Code; bare mode skips CLAUDE.md, 9.3).
	var claude []string
	for _, p := range []string{"CLAUDE.md", ".claude/CLAUDE.md"} {
		if present[p] {
			claude = append(claude, p)
		}
	}
	text := func(path string) (string, error) {
		s, _, err := blobs.ReadText(path)
		return s, err
	}
	if present["AGENTS.md"] {
		linked := false
		for _, p := range claude {
			s, err := text(p)
			if err != nil {
				return nil, err
			}
			if linked = strings.Contains(s, "AGENTS.md"); linked {
				break
			}
		}
		if !linked {
			add("gap", "instructions", "AGENTS.md", "Claude Code skips it: CLAUDE.md does not import or link it.")
		}
	}
	for _, p := range claude {
		s, err := text(p)
		if err != nil {
			return nil, err
		}
		if n := strings.Count(s, "\n"); n >= 200 {
			add("gap", "instructions", p, fmt.Sprintf("%d lines; the vendor target is under 200.", n))
		}
	}
	add("gap", "instructions", "-", "The factory run loads no instruction file: bare mode skips CLAUDE.md (9.3).")

	// Existing SDD artifacts.
	under := func(prefix string) bool {
		return slices.ContainsFunc(paths, func(p string) bool { return strings.HasPrefix(p, prefix) })
	}
	var found []string
	for _, d := range frameworkDirs {
		if under(d[0]) && !slices.Contains(found, d[1]) && !(d[1] == "kiro" && under("aidlc/")) {
			found = append(found, d[1])
		}
	}
	for _, fw := range found {
		if fw == "openspec" {
			changes := map[string]bool{}
			for _, p := range paths {
				if parts := strings.Split(p, "/"); strings.HasPrefix(p, "openspec/changes/") && len(parts) >= 4 && parts[2] != "archive" {
					changes[parts[2]] = true
				}
			}
			add("info", "sdd", "openspec/", fmt.Sprintf("OpenSpec found; %d open changes.", len(changes)))
			continue
		}
		dir := frameworkDirs[slices.IndexFunc(frameworkDirs, func(d [2]string) bool { return d[1] == fw })][0]
		add("gap", "sdd", dir, frameworkGap[fw])
	}
	if len(found) >= 2 {
		add("gap", "sdd", "-", "Artifacts of two or more frameworks: two sources of specs.")
	}

	// Factory fit.
	tracker := config.Section(cfg.Value("tracker")).Value("type")
	host := config.Section(cfg.Value("git_host")).Value("type")
	if tracker != nil && tracker != "github-issues" && tracker != "youtrack" {
		add("blocker", "fit", "-", "Only GitHub Issues and YouTrack trackers are built (4.3, OQ 45).")
	}
	if host != nil && host != "github" {
		add("blocker", "fit", "-", "Only GitHub runs in the first slice (12.4).")
	}
	authors := config.Section(cfg.Value("tracker")).Value("comment_authors")
	hasOwners := slices.ContainsFunc(CodeownersPaths, func(p string) bool { return present[p] })
	if config.Truthy(authors) && config.Contains(authors, "codeowners") && !hasOwners {
		add("blocker", "fit", "-", "comment_authors names codeowners, but there is no CODEOWNERS file (8.2).")
	}
	for _, e := range blobs.Entries {
		var data []byte
		isFile := false
		if e.Regular() {
			var err error
			if data, isFile, err = blobs.Read(e.Path, repoblob.MaxBlob); err != nil {
				return nil, err
			}
		}
		if check.Loosens(e.Path, data, isFile) {
			add("blocker", "fit", e.Path, "Harness config that the 12.8 scan rejects: it loosens permissions.")
		}
	}
	for _, e := range blobs.Entries {
		if (e.Mode == "120000" || e.Mode == "160000") && check.IsClaudeFolder(e.Path) {
			add("blocker", "fit", e.Path, "A link or submodule named .claude hides harness config (12.8).")
		}
	}
	if harness := config.Section(cfg.Value("harness")).Value("type"); harness != nil && harness != "claude-code" {
		add("gap", "fit", "-", "A harness outside the first slice.")
	}
	var build []func(string) bool
	if v := cfg.Value("build_paths"); config.Truthy(v) {
		build = buildPatterns(v)
	}
	for _, e := range blobs.Entries {
		if (e.Mode == "120000" || e.Mode == "160000") &&
			slices.ContainsFunc(build, func(search func(string) bool) bool { return search(e.Path) }) {
			kind := "submodule"
			if e.Mode == "120000" {
				kind = "symlink"
			}
			add("gap", "fit", e.Path, "A "+kind+" in build paths (12.8).")
		}
	}
	for _, e := range own {
		if e.Size <= maxCounted {
			data, err := read(e.Path, maxCounted)
			if err != nil {
				return nil, err
			}
			if check.LooksSecret(string(data)) {
				add("gap", "fit", e.Path, "Matches a secret pattern. Value not shown.")
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(slices.Index(levels, a.Level), slices.Index(levels, b.Level)),
			cmp.Compare(a.Dimension, b.Dimension), pycompat.ComparePaths(a.Path, b.Path),
			pycompat.ComparePaths(a.Text, b.Text))
	})
	return out, nil
}

// Blockers are the findings that stop the factory.
func Blockers(findings []Finding) []Finding {
	return slices.DeleteFunc(slices.Clone(findings), func(f Finding) bool { return f.Level != "blocker" })
}

// Report is the assessment text (`.factory/assessment.md`). No timestamps.
func Report(findings []Finding) string {
	count := map[string]int{}
	for _, f := range findings {
		count[f.Level]++
	}
	lines := []string{"# Project Assessment", "",
		fmt.Sprintf("blockers: %d  gaps: %d  not assessed: whether tests pass offline (run `factory run-tests --trial`)",
			count["blocker"], count["gap"]), "", "```"}
	for _, f := range findings {
		path := "-"
		if f.Path != "-" {
			path = "`" + Escape(f.Path) + "`"
		}
		lines = append(lines, fmt.Sprintf("%-8s %-13s %-30s %s", f.Level, f.Dimension, path, f.Text))
	}
	return strings.Join(append(lines, "```", ""), "\n")
}
