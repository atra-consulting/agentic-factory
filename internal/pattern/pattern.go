// Package pattern handles config regexes: the syntax Python `re` and RE2 read
// the same way (factory/regexsubset.py is the twin), and matching as Python
// does it.
package pattern

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// ShippedLookahead is the one lookahead allowed, checked in code.
const ShippedLookahead = "^openspec/changes/(?!archive/)"

const (
	maxRepeat = 1000
	// MaxLen is the longest config regex, in characters.
	MaxLen = 1000
)

var repeatRE = regexp.MustCompile(`\A\{(0|[1-9][0-9]{0,8})(,(0|[1-9][0-9]{0,8})?)?\}`)

func isPunct(c rune) bool {
	return c >= ' ' && c <= '~' && !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z')
}

func isHex(c rune) bool { return strings.ContainsRune("0123456789abcdefABCDEF", c) }

func at(p []rune, i int) rune {
	if i < len(p) {
		return p[i]
	}
	return 0
}

func slice(p []rune, i, n int) string { return string(p[i:min(i+n, len(p))]) }

// escape returns the index after the escape at p[i], or -1.
func escape(p []rune, i int) int {
	c := at(p, i+1)
	switch {
	case i+1 < len(p) && (isPunct(c) || strings.ContainsRune("nrtfv", c)):
		return i + 2
	case c == 'x' && len(p) >= i+4 && isHex(p[i+2]) && isHex(p[i+3]):
		return i + 4
	}
	return -1
}

func noEscape(p []rune, i int) string { return "the escape `" + slice(p, i, 2) + "`" }

// code is the character that the literal or the allowed escape at p[i] stands
// for.
func code(p []rune, i int) rune {
	if p[i] != '\\' {
		return p[i]
	}
	switch c := p[i+1]; c {
	case 'x':
		n, _ := strconv.ParseUint(string(p[i+2:i+4]), 16, 8)
		return rune(n)
	case 'n':
		return '\n'
	case 'r':
		return '\r'
	case 't':
		return '\t'
	case 'f':
		return '\f'
	case 'v':
		return '\v'
	default:
		return c
	}
}

// class scans the class that opens at p[i].
func class(p []rune, i int) (int, string) {
	i++
	if at(p, i) == '^' {
		i++
	}
	first := true
	low := rune(-1) // the member a `-` would start a range at
	for i < len(p) {
		c := p[i]
		if c == ']' && !first {
			return i + 1, ""
		}
		first = false
		two := slice(p, i, 2)
		switch {
		case c == '-' && low >= 0 && i+1 < len(p) && !strings.ContainsRune("]-[", p[i+1]):
			end := i + 2
			if p[i+1] == '\\' {
				if end = escape(p, i+1); end < 0 {
					return i + 1, noEscape(p, i+1)
				}
			}
			// ADR-0043: İ and ı are mapped to i before a case-insensitive match.
			// A reversed range counts too: after the mapping it can be a valid one.
			if high := code(p, i+1); min(low, high) <= 0x131 && max(low, high) >= 0x130 {
				return i, "a class range that holds İ or ı (write the letters one by one)"
			}
			i, low = end, -1
		case c == '\\':
			end := escape(p, i)
			if end < 0 {
				return i, noEscape(p, i)
			}
			low, i = code(p, i), end
		case c == '[':
			return i, "`[` inside a class (write `\\[`)"
		case two == "&&" || two == "--" || two == "~~" || two == "||":
			return i, "`" + two + "` inside a class"
		default:
			low, i = c, i+1
		}
	}
	return i, ""
}

// dollarIsLast says whether nothing can follow the `$` before p[i] (ADR-0043).
func dollarIsLast(p []rune, i int) bool {
	for i < len(p) {
		switch p[i] {
		case ')':
			i++
		case '|': // skip the other branches of this group
			for depth := 0; i < len(p) && (depth > 0 || p[i] != ')'); {
				switch p[i] {
				case '\\':
					i += 2
					continue
				case '[':
					i, _ = class(p, i)
					continue
				case '(':
					depth++
				case ')':
					depth--
				}
				i++
			}
		default:
			return false
		}
	}
	return true
}

func scan(p []rune) string {
	i := 0
	atom := 0 // repeat weight of the atom a quantifier may follow; 0: none
	groups := []int{1}
	keep := func() { groups[len(groups)-1] = max(groups[len(groups)-1], atom) }
	for i < len(p) {
		switch c := p[i]; c {
		case '\\':
			end := escape(p, i)
			if end < 0 {
				return noEscape(p, i)
			}
			i, atom = end, 1
		case '[':
			next, why := class(p, i)
			if why != "" {
				return why
			}
			i, atom = next, 1
		case '(':
			if at(p, i+1) == '?' {
				if at(p, i+2) != ':' {
					return "`" + slice(p, i, 3) + "` (only `(?:` is allowed)"
				}
				i += 3
			} else {
				i++
			}
			groups = append(groups, 1)
			atom = 0
			continue
		case ')':
			atom = 1
			if len(groups) > 1 {
				atom = groups[len(groups)-1]
				groups = groups[:len(groups)-1]
			}
			i++
		case '*', '+', '?', '{':
			count := 1
			if c == '{' {
				m := repeatRE.FindStringSubmatch(string(p[i:]))
				if m == nil {
					return "`{` that is not a repeat such as {2}, {2,} or {2,5} (write `\\{`)"
				}
				low, _ := strconv.Atoi(m[1])
				high, _ := strconv.Atoi(m[3])
				count = max(low, high, 1)
				i += len(m[0])
			} else {
				i++
			}
			if atom == 0 {
				return "`" + string(c) + "` with nothing to repeat"
			}
			atom *= count
			if atom > maxRepeat {
				return "a repeat count over " + strconv.Itoa(maxRepeat)
			}
			if at(p, i) == '?' { // lazy
				i++
			} else if at(p, i) == '+' {
				return "a possessive repeat"
			}
			if n := at(p, i); n == '*' || n == '+' || n == '?' || n == '{' {
				return "a repeat of a repeat"
			}
			keep()
			atom = 0
			continue
		case '^', '$', '|':
			if c == '$' && !dollarIsLast(p, i+1) {
				return "`$` with more after it (write it last in the pattern, group or branch)"
			}
			i, atom = i+1, 0
			continue
		default:
			i, atom = i+1, 1
		}
		keep()
	}
	return ""
}

func hasTopLevelBar(p []rune) bool {
	depth, i := 0, 0
	for i < len(p) {
		switch p[i] {
		case '\\':
			i += 2
			continue
		case '[':
			i, _ = class(p, i)
			continue
		case '(':
			depth++
		case ')':
			depth--
		case '|':
			if depth == 0 {
				return true
			}
		}
		i++
	}
	return false
}

// Problem says why p is outside the shared subset, or "" when it is inside.
func Problem(p string) string {
	rest, lookahead := strings.CutPrefix(p, ShippedLookahead)
	repeated := lookahead && rest != "" && strings.IndexByte("*+?{", rest[0]) >= 0
	if lookahead {
		rest = "^openspec/changes/" + rest
	}
	why := scan([]rune(rest))
	if why == "" && repeated {
		why = "a repeat of the archive lookahead"
	}
	if why == "" && lookahead && hasTopLevelBar([]rune(rest)) {
		why = "`|` outside a group next to the archive lookahead"
	}
	if why == "" {
		return ""
	}
	return "regex uses " + why + "; Go and Python do not both read it the same way"
}

// Regex is a compiled config regex.
type Regex struct {
	search, full *regexp.Regexp
	prefix       *regexp.Regexp
	archive      *regexp.Regexp // set for the shipped lookahead
	ignoreCase   bool
	// Groups is the number of capture groups.
	Groups int
}

// Python's IGNORECASE also lets İ and ı match i. RE2 does not.
var dotless = strings.NewReplacer("İ", "i", "ı", "i")

// endOfText turns `$` into Python's meaning: the end, or before a last newline.
func endOfText(p []rune) string {
	var b strings.Builder
	for i := 0; i < len(p); {
		next := i + 1
		switch p[i] {
		case '\\':
			next = min(i+2, len(p))
		case '[':
			next, _ = class(p, i)
		case '$':
			b.WriteString(`(?:\n?\z)`)
			i = next
			continue
		}
		b.WriteString(string(p[i:next]))
		i = next
	}
	return b.String()
}

// Compile checks p and compiles it. The second result is the problem text of
// `config validate`, or "".
func Compile(p string, ignoreCase bool) (*Regex, string) {
	if utf8.RuneCountInString(p) > MaxLen {
		return nil, "regex is longer than " + strconv.Itoa(MaxLen) + " characters"
	}
	if why := Problem(p); why != "" {
		return nil, why
	}
	flag := ""
	if ignoreCase {
		flag = "(?i)"
		p = dotless.Replace(p)
	}
	r := &Regex{ignoreCase: ignoreCase}
	if rest, ok := strings.CutPrefix(p, ShippedLookahead); ok {
		p = "^openspec/changes/" + rest
		r.archive = regexp.MustCompile(flag + "^openspec/changes/archive/")
	}
	compiled, err := regexp.Compile(flag + p)
	if err != nil {
		return nil, "regex does not compile: " + err.Error()
	}
	r.Groups = compiled.NumSubexp()
	if r.search, err = regexp.Compile(flag + endOfText([]rune(p))); err == nil {
		r.full, err = regexp.Compile(flag + `\A(?:` + p + `)\z`)
	}
	if err == nil {
		r.prefix, err = regexp.Compile(flag + `\A(?:` + endOfText([]rune(p)) + `)`)
	}
	if err != nil {
		return nil, "regex does not compile: " + err.Error()
	}
	return r, ""
}

func (r *Regex) prepare(s string) (string, bool) {
	if r.ignoreCase {
		s = dotless.Replace(s)
	}
	return s, r.archive == nil || !r.archive.MatchString(s)
}

// Search is Python's re.search.
func (r *Regex) Search(s string) bool {
	s, ok := r.prepare(s)
	return ok && r.search.MatchString(s)
}

// FullMatch is Python's re.fullmatch.
func (r *Regex) FullMatch(s string) bool {
	s, ok := r.prepare(s)
	return ok && r.full.MatchString(s)
}

// MatchPrefix is Python's re.match: at the start of s only. It returns the
// first group and the text after the match, both as s spells them.
func (r *Regex) MatchPrefix(s string) (group, rest string, ok bool) {
	prepared, allowed := r.prepare(s)
	if !allowed {
		return "", "", false
	}
	at := r.prefix.FindStringSubmatchIndex(prepared)
	if at == nil {
		return "", "", false
	}
	// prepare changes bytes but keeps the number of characters.
	original := []rune(s)
	offset := func(i int) int { return utf8.RuneCountInString(prepared[:i]) }
	if len(at) >= 4 && at[2] >= 0 {
		group = string(original[offset(at[2]):offset(at[3])])
	}
	return group, string(original[offset(at[1]):]), true
}

// MatchesAny is factory/paths.py: search every pattern in the NFKC form.
func MatchesAny(path string, patterns []*Regex) bool {
	path = norm.NFKC.String(path)
	for _, p := range patterns {
		if p.Search(path) {
			return true
		}
	}
	return false
}

// IsSafeRelative says whether path is a repo-relative file name with no `..`,
// no leading slash and no backslash.
func IsSafeRelative(path string) bool {
	if path == "" || strings.HasPrefix(path, "/") || strings.ContainsAny(path, "\\\x00") {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}
