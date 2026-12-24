// Package dod reads definition-of-done files (factory/dod.py, design 7.9).
package dod

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

// autoChecks: name to number of arguments.
var autoChecks = map[string]int{"file-exists": 1, "one-sentence": 0, "max-chars": 1, "has-heading": 1}

var maxCharsArg = regexp.MustCompile(`\A[1-9][0-9]{0,6}\z`)

// Line is one `[auto]` or `[review]` line.
type Line struct {
	Number int
	Kind   string // "auto" or "review"
	Check  string // auto only
	Args   []string
	Text   string // review only
}

func fail(line int, format string, args ...any) error {
	return fmt.Errorf("line %d: %s", line, fmt.Sprintf(format, args...))
}

// Parse reads the whole file.
func Parse(text string) ([]Line, error) {
	var out []Line
	for i, raw := range pycompat.SplitLines(text) {
		n := i + 1
		line := pycompat.RStrip(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "- [auto] "); ok {
			parts, err := pycompat.ShlexSplit(rest)
			if err != nil {
				return nil, fail(n, "cannot split arguments: %s", err)
			}
			if len(parts) == 0 {
				return nil, fail(n, "an [auto] line names no check")
			}
			name, args := parts[0], parts[1:]
			want, known := autoChecks[name]
			if !known {
				return nil, fail(n, "unknown check %s", pycompat.Repr(name))
			}
			if len(args) != want {
				return nil, fail(n, "%s takes %d argument(s), got %d", name, want, len(args))
			}
			if name == "max-chars" && !maxCharsArg.MatchString(args[0]) {
				return nil, fail(n, "max-chars needs a positive whole number")
			}
			out = append(out, Line{Number: n, Kind: "auto", Check: name, Args: args})
		} else if rest, ok := strings.CutPrefix(line, "- [review] "); ok {
			part := pycompat.Strip(rest)
			if part == "" {
				return nil, fail(n, "a [review] line has no text")
			}
			out = append(out, Line{Number: n, Kind: "review", Args: []string{}, Text: part})
		} else {
			return nil, fail(n, "must start with `- [auto] `, `- [review] ` or `#`")
		}
	}
	if len(out) == 0 {
		return nil, fail(0, "has no [auto] or [review] line")
	}
	return out, nil
}

// EvaluateAuto runs the `[auto]` lines on one deliverable and returns the
// failed lines.
func EvaluateAuto(lines []Line, text string, files []string) []string {
	failed := []string{}
	body := pycompat.Strip(text)
	for _, ln := range lines {
		if ln.Kind != "auto" {
			continue
		}
		ok := false
		switch ln.Check {
		case "file-exists":
			ok = slices.Contains(files, ln.Args[0])
		case "one-sentence":
			flat := strings.Join(pycompat.Fields(body), " ")
			end := func(s string) bool { return strings.ContainsAny(s, ".!?") }
			ok = flat != "" && !strings.Contains(body, "\n\n") && end(flat[len(flat)-1:]) &&
				!strings.Contains(flat, ". ") && !strings.Contains(flat, "! ") && !strings.Contains(flat, "? ")
		case "max-chars":
			limit, err := strconv.Atoi(ln.Args[0])
			ok = err == nil && utf8.RuneCountInString(body) <= limit
		case "has-heading":
			space := "[" + pycompat.SpaceClass + "]"
			heading := regexp.MustCompile(`\A#{1,6}` + space + `+` + regexp.QuoteMeta(ln.Args[0]) +
				space + `*#*` + space + `*\z`)
			ok = slices.ContainsFunc(pycompat.SplitLines(body), func(x string) bool {
				return heading.MatchString(pycompat.Strip(x))
			})
		}
		if !ok {
			failed = append(failed, pycompat.RStrip(fmt.Sprintf("line %d: %s %s", ln.Number, ln.Check,
				strings.Join(ln.Args, " "))))
		}
	}
	return failed
}
