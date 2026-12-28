// Package patch is factory/patch.py: a strict parser for the patches `factory
// agent` writes (6.7, 12.8).
//
// Format: `git diff --cached --binary --full-index --no-renames`. Anything the
// parser does not expect is an error, and the check fails. It never guesses.
package patch

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

// FileChange is one changed file. Added and Removed hold the lines without
// their sign. A mode is "" if the patch names none.
type FileChange struct {
	Path, Status     string // added, modified, deleted
	OldMode, NewMode string
	Binary           bool
	Added, Removed   []string
}

const (
	noNewline = `\ No newline at end of file`
	mode      = `([0-7]{6})`
)

var (
	newMode     = regexp.MustCompile(`\Anew file mode ` + mode + `\z`)
	deletedMode = regexp.MustCompile(`\Adeleted file mode ` + mode + `\z`)
	oldMode     = regexp.MustCompile(`\Aold mode ` + mode + `\z`)
	changedMode = regexp.MustCompile(`\Anew mode ` + mode + `\z`)
	index       = regexp.MustCompile(`\Aindex ([0-9a-f]{40})\.\.([0-9a-f]{40})(?: ` + mode + `)?\z`)
	// ASCII digits only: Git ends the file section at any other digit (ADR-0050).
	hunk = regexp.MustCompile(`\A@@ -[0-9]+(?:,([0-9]+))? \+[0-9]+(?:,([0-9]+))? @@.*\z`)
	zero = strings.Repeat("0", 40)
)

// count reads a hunk line count. A count that is larger than any patch stays
// large, so the hunk ends early.
func count(digits string) int {
	if digits == "" {
		return 1
	}
	n := 0
	for _, r := range digits {
		n = min(n*10+int(r-'0'), 1<<40)
	}
	return n
}

func fail(format string, a ...any) error { return fmt.Errorf(format, a...) }

func pathFromHeader(line string) (string, error) {
	rest := line[len("diff --git "):]
	// Git reads a `"` as the start of a second, quoted name (ADR-0050).
	if strings.Contains(rest, `"`) {
		return "", fail("quoted path in %s: unusual characters are refused", pycompat.Repr(line))
	}
	// No renames, so `a/<p> b/<p>` holds the same path twice. Python counts
	// characters, not bytes.
	runes := []rune(rest)
	n := len(runes) - len("a/ b/")
	if n <= 0 || n%2 != 0 {
		return "", fail("bad diff header %s", pycompat.Repr(line))
	}
	p := string(runes[2 : 2+n/2])
	if rest != "a/"+p+" b/"+p {
		return "", fail("diff header names two paths: %s", pycompat.Repr(line))
	}
	// Git ends a name at a TAB or CR: it would change another file than the one checked (ADR-0049).
	if strings.ContainsFunc(p, unicode.IsControl) {
		return "", fail("control character in path %s", pycompat.Repr(p))
	}
	return p, nil
}

func isHeader(line string) bool {
	for _, start := range []string{"diff --git ", "--- ", "@@ ", "GIT binary patch", "Binary files "} {
		if strings.HasPrefix(line, start) {
			return true
		}
	}
	return false
}

// Parse returns the changes, or one line that says why it cannot read them.
func Parse(data []byte) ([]FileChange, error) {
	if !utf8.Valid(data) {
		return nil, fail("the patch is not UTF-8")
	}
	text := string(data)
	if text == "" {
		return nil, nil
	}
	if !strings.HasSuffix(text, "\n") {
		return nil, fail("the patch does not end with a newline")
	}
	lines := strings.Split(text[:len(text)-1], "\n")
	var out []FileChange
	seen := map[string]bool{}
	for i := 0; i < len(lines); {
		line := lines[i]
		if !strings.HasPrefix(line, "diff --git ") {
			return nil, fail("line %d: expected a diff header", i+1)
		}
		path, err := pathFromHeader(line)
		if err != nil {
			return nil, err
		}
		if seen[path] {
			return nil, fail("%s: changed twice", path)
		}
		seen[path] = true
		i++
		ch := FileChange{Path: path, Status: "modified"}
		// Extended header lines.
		for ; i < len(lines) && !isHeader(lines[i]); i++ {
			h := lines[i]
			if m := newMode.FindStringSubmatch(h); m != nil {
				ch.Status, ch.NewMode = "added", m[1]
			} else if m := deletedMode.FindStringSubmatch(h); m != nil {
				ch.Status, ch.OldMode = "deleted", m[1]
			} else if m := oldMode.FindStringSubmatch(h); m != nil {
				ch.OldMode = m[1]
			} else if m := changedMode.FindStringSubmatch(h); m != nil {
				ch.NewMode = m[1]
			} else if m := index.FindStringSubmatch(h); m != nil {
				if m[3] != "" {
					if ch.OldMode == "" {
						ch.OldMode = m[3]
					}
					if ch.NewMode == "" {
						ch.NewMode = m[3]
					}
				}
				if (ch.Status == "added") != (m[1] == zero) || (ch.Status == "deleted") != (m[2] == zero) {
					return nil, fail("%s: index line does not fit the change", path)
				}
			} else {
				return nil, fail("%s: unexpected header line %s", path, pycompat.Repr(h))
			}
		}
		if ch.Status == "modified" && ch.OldMode == "" {
			return nil, fail("%s: no mode for a changed file", path)
		}
		switch {
		case i < len(lines) && (strings.HasPrefix(lines[i], "GIT binary patch") ||
			strings.HasPrefix(lines[i], "Binary files ")):
			ch.Binary = true
			for i++; i < len(lines) && !strings.HasPrefix(lines[i], "diff --git "); i++ {
			}
		case i < len(lines) && strings.HasPrefix(lines[i], "--- "):
			if i, err = hunks(lines, i, &ch); err != nil {
				return nil, err
			}
		case ch.Status == "modified" && ch.OldMode == ch.NewMode:
			return nil, fail("%s: a change with no content", path)
		}
		out = append(out, ch)
	}
	return out, nil
}

// hunks reads the file lines and the hunks at i, and returns the next line.
func hunks(lines []string, i int, ch *FileChange) (int, error) {
	// Git ends these lines with a tab when the path holds a space.
	tab := ""
	if strings.Contains(ch.Path, " ") {
		tab = "\t"
	}
	wantOld, wantNew := "--- a/"+ch.Path+tab, "+++ b/"+ch.Path+tab
	if ch.Status == "added" {
		wantOld = "--- /dev/null"
	}
	if ch.Status == "deleted" {
		wantNew = "+++ /dev/null"
	}
	if lines[i] != wantOld || i+1 >= len(lines) || lines[i+1] != wantNew {
		return 0, fail("%s: file lines do not match the header", ch.Path)
	}
	i += 2
	if i >= len(lines) || !strings.HasPrefix(lines[i], "@@ ") {
		return 0, fail("%s: no hunk", ch.Path)
	}
	ended := false // a side of the file has had its last line
	for i < len(lines) && strings.HasPrefix(lines[i], "@@ ") {
		if ended {
			return 0, fail("%s: a hunk after the end of the file", ch.Path)
		}
		m := hunk.FindStringSubmatch(lines[i])
		if m == nil {
			return 0, fail("%s: bad hunk header", ch.Path)
		}
		oldN, newN := count(m[1]), count(m[2])
		for i++; oldN > 0 || newN > 0; {
			if i >= len(lines) {
				return 0, fail("%s: hunk ends early", ch.Path)
			}
			body := lines[i]
			switch {
			case strings.HasPrefix(body, " "):
				oldN--
				newN--
			case strings.HasPrefix(body, "-"):
				oldN--
				ch.Removed = append(ch.Removed, body[1:])
			case strings.HasPrefix(body, "+"):
				newN--
				ch.Added = append(ch.Added, body[1:])
			default:
				return 0, fail("%s: bad hunk line", ch.Path)
			}
			if oldN < 0 || newN < 0 {
				return 0, fail("%s: hunk counts do not match", ch.Path)
			}
			i++
			// Git joins lines around this mark anywhere else (ADR-0050).
			if i < len(lines) && lines[i] == noNewline {
				if (body[0] != '+' && oldN > 0) || (body[0] != '-' && newN > 0) {
					return 0, fail("%s: a line without a newline is not the last one", ch.Path)
				}
				ended = true
				i++
			}
		}
	}
	return i, nil
}
