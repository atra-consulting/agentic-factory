// Package workflow is the workflow templates (11.4, 12.6) and their text lint
// (`doctor`), as factory/workflow.py.
//
// The lint reads text, not YAML. Its warnings are not a boundary. Its failures
// are: an unpinned `uses:`, an expression inside `run:`, a placeholder left
// over, and a job that names a secret its step may not hold (11.4).
package workflow

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/envcheck"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
)

// JobMargin: a job runs this much longer than the factory's own limit. A job
// that reaches its limit is `cancelled`, and the failure job does not run
// (ADR-0047).
const JobMargin = 5

const space = "[" + pycompat.SpaceClass + "]"

const image = `[a-z0-9][a-z0-9./_-]{0,200}(:[A-Za-z0-9._-]{1,128})?@sha256:[0-9a-f]{64}`

var valueSources = map[string]string{
	"core_url":       `https://[A-Za-z0-9.-]+(:[0-9]{1,5})?/[A-Za-z0-9._~/%+-]*`,
	"core_sha256":    `[0-9a-f]{64}`,
	"harness_image":  image,
	"proxy_image":    image,
	"test_image":     image,
	"default_branch": `[A-Za-z0-9._/-]{1,100}`,
	"label_prefix":   `[A-Za-z0-9 ._:/-]{1,40}`,
	"step_minutes":   `[1-9][0-9]{0,2}`,
	"job_minutes":    `[1-9][0-9]{0,3}`, // derived: step_minutes plus JobMargin
}

var values = func() map[string]*regexp.Regexp {
	out := map[string]*regexp.Regexp{}
	for name, source := range valueSources {
		out[name] = whole(source)
	}
	return out
}()

func whole(p string) *regexp.Regexp {
	return regexp.MustCompile(`\A(?:` + p + `)\z`)
}

var (
	placeholder = regexp.MustCompile(`\{\{` + space + `*([a-z0-9_]+)` + space + `*\}\}`)
	usesLine    = regexp.MustCompile(`\A` + space + `*(?:- )?uses:` + space + `*['"]?([^` + pycompat.SpaceClass + `'"#]+)`)
	pinned      = whole(`[A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+@[0-9a-f]{40}`)
	runLine     = regexp.MustCompile(`\A(` + space + `*)(?:- )?run:` + space + `*(.*)\z`)
	blockHeader = whole(`[|>][+-]?[0-9]?`)
	jobsKey     = regexp.MustCompile(`\Ajobs:` + space + `*\z`)
	topKey      = regexp.MustCompile(`\A[^` + pycompat.SpaceClass + `]`)
	jobName     = regexp.MustCompile(`\A  ([A-Za-z0-9_-]+):` + space + `*\z`)
	secretName  = regexp.MustCompile(`secrets\.([A-Za-z0-9_]+)`)
	environment = regexp.MustCompile(`(?m)^` + space + `+environment:` + space + `*([^` + pycompat.SpaceClass + `]+)`)
)

// findPlaceholder is Python's search for `(?<!\$)\{\{\s*name\s*\}\}` from at.
// It gives the match as [start, end, nameStart, nameEnd], or nil.
func findPlaceholder(s string, at int) []int {
	for {
		m := placeholder.FindStringSubmatchIndex(s[at:])
		if m == nil {
			return nil
		}
		for i := range m {
			m[i] += at
		}
		if m[0] == 0 || s[m[0]-1] != '$' {
			return m
		}
		at = m[0] + 1
	}
}

func placeholders(s string) [][]int {
	var out [][]int
	for m := findPlaceholder(s, 0); m != nil; m = findPlaceholder(s, m[1]) {
		out = append(out, m)
	}
	return out
}

// FirstMismatch is the first line that differs from the shipped template, or 0
// (ADR-0054). Only the placeholders differ. Each takes a value the renderer
// accepts, and one name holds one value. jobMinutes is "" when no config says
// it.
func FirstMismatch(name, text, jobMinutes string) (int, error) {
	shippedText, ok := shipped.Template(name)
	if !ok {
		return 0, fmt.Errorf("no template %s", pycompat.Repr(name))
	}
	split := func(s string) []string { return strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") }
	want, got := split(shippedText), split(text)
	held := map[string]string{}
	if jobMinutes != "" {
		held["job_minutes"] = jobMinutes
	}
	for i := range min(len(want), len(got)) {
		var pattern strings.Builder
		end := 0
		for _, m := range placeholders(want[i]) {
			key := want[i][m[2]:m[3]]
			pattern.WriteString(regexp.QuoteMeta(want[i][end:m[0]]) + "(?P<" + key + ">" + valueSources[key] + ")")
			end = m[1]
		}
		pattern.WriteString(regexp.QuoteMeta(want[i][end:]))
		line, err := regexp.Compile(`\A(?:` + pattern.String() + `)\z`)
		if err != nil {
			return 0, err
		}
		match := line.FindStringSubmatch(got[i])
		if match == nil {
			return i + 1, nil
		}
		for group, key := range line.SubexpNames() {
			if key == "" {
				continue
			}
			if value, seen := held[key]; seen && value != match[group] {
				return i + 1, nil
			}
			held[key] = match[group]
		}
	}
	if len(want) != len(got) {
		return min(len(want), len(got)) + 1, nil
	}
	return 0, nil
}

// Render fills a template. Every value must match its strict pattern: values
// land inside shell single quotes and YAML, so no quotes, no newlines. The
// error text is Python's ValueError.
func Render(name string, given map[string]any) (string, error) {
	text, ok := shipped.Template(name)
	if !ok {
		return "", fmt.Errorf("no template %s", pycompat.Repr(name))
	}
	found := placeholders(text)
	var wanted, unknown []string
	for _, m := range found {
		key := text[m[2]:m[3]]
		if !slices.Contains(wanted, key) {
			wanted = append(wanted, key)
			if values[key] == nil {
				unknown = append(unknown, pycompat.Repr(key))
			}
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return "", fmt.Errorf("template %s names unknown values [%s]", name, strings.Join(unknown, ", "))
	}
	valid := func(key string, value any) (string, error) {
		s, ok := value.(string)
		if !ok || !values[key].MatchString(s) {
			return "", fmt.Errorf("%s: %s is not a valid value", key, repr(value))
		}
		return s, nil
	}
	filled := map[string]string{}
	if slices.Contains(wanted, "job_minutes") {
		step, err := valid("step_minutes", given["step_minutes"])
		if err != nil {
			return "", err
		}
		n, err := strconv.Atoi(step)
		if err != nil {
			return "", err
		}
		given = maps.Clone(given)
		given["job_minutes"] = strconv.Itoa(n + JobMargin)
	}
	slices.Sort(wanted)
	for _, key := range wanted {
		s, err := valid(key, given[key])
		if err != nil {
			return "", err
		}
		filled[key] = s
	}
	var out strings.Builder
	end := 0
	for _, m := range found {
		out.WriteString(text[end:m[0]] + filled[text[m[2]:m[3]]])
		end = m[1]
	}
	out.WriteString(text[end:])
	return out.String(), nil
}

// repr is repr() of the values a caller can pass.
func repr(v any) string {
	switch x := v.(type) {
	case string:
		return pycompat.Repr(x)
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	}
	return fmt.Sprint(v)
}

// Report is the lint of one workflow file.
type Report struct{ Failures, Warnings []string }

type script struct {
	line int
	text string
}

func indent(line string) int {
	return utf8.RuneCountInString(line) - utf8.RuneCountInString(pycompat.LStrip(line))
}

// runScripts gives the script text of every `run:` value.
func runScripts(lines []string) []script {
	var out []script
	for i := 0; i < len(lines); {
		m := runLine.FindStringSubmatch(lines[i])
		if m == nil {
			i++
			continue
		}
		column := utf8.RuneCountInString(lines[i][:strings.Index(lines[i], "run:")])
		rest := pycompat.Strip(m[2])
		if !blockHeader.MatchString(rest) {
			out = append(out, script{i + 1, rest})
			i++
			continue
		}
		j := i + 1
		for j < len(lines) && (pycompat.Strip(lines[j]) == "" || indent(lines[j]) > column) {
			j++
		}
		out = append(out, script{i + 1, strings.Join(lines[i+1:j], "\n")})
		i = j
	}
	return out
}

type job struct {
	name string
	body []string
}

// jobs are the jobs in the order of their first line. A later job of the same
// name replaces the body.
func jobs(lines []string) []job {
	var out []job
	inJobs, current := false, -1
	for _, line := range lines {
		if jobsKey.MatchString(line) {
			inJobs = true
			continue
		}
		if inJobs && topKey.MatchString(line) {
			inJobs = false
		}
		if !inJobs {
			continue
		}
		if m := jobName.FindStringSubmatch(line); m != nil {
			current = slices.IndexFunc(out, func(j job) bool { return j.name == m[1] })
			if current < 0 {
				current = len(out)
				out = append(out, job{name: m[1]})
			}
			out[current].body = nil
		} else if current >= 0 {
			out[current].body = append(out[current].body, line)
		}
	}
	return out
}

// hasWord finds word with no word character before it, as Python's `\b`.
func hasWord(line, word string) bool {
	for at := 0; ; {
		i := strings.Index(line[at:], word)
		if i < 0 {
			return false
		}
		i += at
		r, _ := utf8.DecodeLastRuneInString(line[:i])
		if i == 0 || !(r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)) {
			return true
		}
		at = i + 1
	}
}

// Lint reads the text of a workflow. factory adds the rules for factory.yml.
func Lint(text string, factory bool) Report {
	var r Report
	fail := func(format string, a ...any) { r.Failures = append(r.Failures, fmt.Sprintf(format, a...)) }
	lines := pycompat.SplitLines(text)
	for i, line := range lines {
		n := i + 1
		if m := findPlaceholder(line, 0); m != nil {
			fail("line %d: template placeholder left: %s", n, line[m[0]:m[1]])
		}
		m := usesLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		switch ref := m[1]; {
		case strings.HasPrefix(ref, "./"):
		case strings.HasPrefix(ref, "docker://"):
			if !strings.Contains(ref, "@sha256:") {
				fail("line %d: docker action not pinned by digest: %s", n, ref)
			}
		case !pinned.MatchString(ref):
			fail("line %d: action not pinned by commit SHA: %s", n, ref)
		}
	}
	for _, s := range runScripts(lines) {
		if strings.Contains(s.text, "${{") {
			fail("line %d: expression inside run: (pass it through env:)", s.line)
		}
	}
	if slices.ContainsFunc(lines, func(l string) bool { return hasWord(l, "pattern:") }) {
		fail("artifact download by pattern: name each artifact, so no job can shadow another's")
	}
	if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "permissions:") }) {
		r.Warnings = append(r.Warnings, "no top-level permissions: block")
	}
	if slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "pull_request_target") }) {
		r.Warnings = append(r.Warnings, "pull_request_target runs with secrets on outside code")
	}
	if !factory {
		return r
	}
	for _, j := range jobs(lines) {
		body := strings.Join(j.body, "\n")
		// A job has the name of its step; another job may hold no secret.
		allowed := envcheck.JobSecrets(j.name)
		var held []string
		for _, m := range secretName.FindAllStringSubmatch(body, -1) {
			held = append(held, m[1])
		}
		slices.Sort(held)
		for _, name := range slices.Compact(held) {
			if !slices.Contains(allowed, name) {
				fail("job %s: holds secret %s, which its step may not hold (11.4)", j.name, name)
			}
		}
		switch j.name {
		case "guard", "fetch", "agent", "publish", "failure":
			env := environment.FindStringSubmatch(body)
			if env == nil || env[1] != "factory-"+j.name {
				fail("job %s: must use environment factory-%s", j.name, j.name)
			}
		}
	}
	return r
}
