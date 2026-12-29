// Package pycompat gives the few Python string rules the factory's answers
// depend on. The Python core that this program replaced set the contract (ADR-0035,
// ADR-0059): markers, hashes and outputs depend on these rules.
package pycompat

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
)

// SpaceClass is Python's `\s` as the inside of an RE2 character class.
const SpaceClass = `\t-\r\x1c-\x20\x85\xa0\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`

// IsSpace is Python's str.isspace for one character.
func IsSpace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }

// Strip is str.strip().
func Strip(s string) string { return strings.TrimFunc(s, IsSpace) }

// LStrip is str.lstrip().
func LStrip(s string) string { return strings.TrimLeftFunc(s, IsSpace) }

// RStrip is str.rstrip().
func RStrip(s string) string { return strings.TrimRightFunc(s, IsSpace) }

// Fields is str.split() without arguments.
func Fields(s string) []string { return strings.FieldsFunc(s, IsSpace) }

// Truncate is s[:n] in characters.
func Truncate(s string, n int) string {
	i := 0
	for at := range s {
		if i == n {
			return s[:at]
		}
		i++
	}
	return s
}

// SplitLines is str.splitlines().
func SplitLines(s string) []string {
	var out []string
	start := 0
	skip := false
	for i, r := range s {
		if skip { // the LF of a CR LF pair
			skip = false
			start = i + 1
			continue
		}
		switch r {
		case '\n', '\v', '\f', '\x1c', '\x1d', '\x1e', '\u0085', '\u2028', '\u2029':
		case '\r':
			skip = i+1 < len(s) && s[i+1] == '\n'
		default:
			continue
		}
		out = append(out, s[start:i])
		start = i + len(string(r))
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// Lower is str.lower: unlike strings.ToLower it keeps the dot of U+0130.
func Lower(s string) string { return strings.ToLower(strings.ReplaceAll(s, "\u0130", "i\u0307")) }

// Casefold is str.casefold().
func Casefold(s string) string { return cases.Fold().String(s) }

// Repr is Python's repr of a string.
func Repr(s string) string {
	quote := '\''
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var b strings.Builder
	b.WriteRune(quote)
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if c, ok := loneSurrogate(s[i:]); ok {
			fmt.Fprintf(&b, `\u%04x`, c)
			i += 3
			continue
		}
		i += n
		switch {
		case r == quote || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case unicode.IsPrint(r):
			b.WriteRune(r)
		case r <= 0xff:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r <= 0xffff:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
	}
	b.WriteRune(quote)
	return b.String()
}

// loneSurrogate reads the three bytes that internal/strictjson keeps for a lone
// surrogate at the start of s. They are not valid UTF-8.
func loneSurrogate(s string) (rune, bool) {
	if len(s) < 3 || s[0] != 0xed || s[1] < 0xa0 || s[1] > 0xbf || s[2]&0xc0 != 0x80 {
		return 0, false
	}
	return 0xd000 | rune(s[1]&0x3f)<<6 | rune(s[2]&0x3f), true
}

// Quote is urllib.parse.quote(s, safe="-._~").
func Quote(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_.-~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// ShlexSplit is shlex.split(s): POSIX rules, no comments.
func ShlexSplit(s string) ([]string, error) {
	const (
		between = iota
		word
	)
	out := []string{}
	var tok strings.Builder
	state := between
	var quote rune
	escaped := false
	for _, r := range s {
		switch {
		case escaped:
			// Inside quotes a backslash only escapes the quote and itself.
			if quote != 0 && r != quote && r != '\\' {
				tok.WriteByte('\\')
			}
			tok.WriteRune(r)
			escaped = false
		case quote != 0:
			switch {
			case r == quote:
				quote = 0
			case r == '\\' && quote == '"':
				escaped = true
			default:
				tok.WriteRune(r)
			}
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			if state == word {
				out = append(out, tok.String())
				tok.Reset()
				state = between
			}
		case r == '\\':
			escaped, state = true, word
		case r == '\'' || r == '"':
			quote, state = r, word
		default:
			tok.WriteRune(r)
			state = word
		}
	}
	if escaped {
		return nil, errors.New("No escaped character")
	}
	if quote != 0 {
		return nil, errors.New("No closing quotation")
	}
	if state == word {
		out = append(out, tok.String())
	}
	return out, nil
}

// Field is one replacement field of a format string.
type Field struct {
	Name, Spec string
	Conversion string // "" means none
}

// FormatFields lists the replacement fields that string.Formatter().parse
// finds, or its error.
func FormatFields(s string) ([]Field, error) {
	var out []Field
	r := []rune(s)
	i := 0
	for i < len(r) {
		c := r[i]
		i++
		if c != '{' && c != '}' {
			continue
		}
		if i < len(r) && r[i] == c { // {{ or }}
			i++
			continue
		}
		if c == '}' {
			return nil, errors.New("Single '}' encountered in format string")
		}
		if i >= len(r) {
			return nil, errors.New("Single '{' encountered in format string")
		}
		start := i
		var end rune
	name:
		for i < len(r) {
			c = r[i]
			i++
			switch c {
			case '{':
				return nil, errors.New("unexpected '{' in field name")
			case '[':
				for i < len(r) && r[i] != ']' {
					i++
				}
			case '}', ':', '!':
				end = c
				break name
			}
		}
		if end == 0 {
			return nil, errors.New("expected '}' before end of string")
		}
		f := Field{Name: string(r[start : i-1])}
		if end == '!' {
			if i >= len(r) {
				return nil, errors.New("end of string while looking for conversion specifier")
			}
			f.Conversion = string(r[i])
			i++
			if i < len(r) {
				c = r[i]
				i++
				if c == '}' {
					out = append(out, f)
					continue
				}
				if c != ':' {
					return nil, errors.New("expected ':' after conversion specifier")
				}
			}
		}
		if end != '}' {
			start = i
			depth := 1
			for i < len(r) && depth > 0 {
				switch r[i] {
				case '{':
					depth++
				case '}':
					depth--
				}
				i++
			}
			if depth > 0 {
				return nil, errors.New("unmatched '{' in format spec")
			}
			f.Spec = string(r[start : i-1])
		}
		out = append(out, f)
	}
	return out, nil
}

// ShlexJoin is shlex.join: one shell-quoted line.
func ShlexJoin(argv []string) string {
	const safe = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_@%+=:,./-"
	out := make([]string, len(argv))
	for i, a := range argv {
		if a != "" && strings.Trim(a, safe) == "" {
			out[i] = a
		} else {
			out[i] = "'" + strings.ReplaceAll(a, "'", `'"'"'`) + "'"
		}
	}
	return strings.Join(out, " ")
}
