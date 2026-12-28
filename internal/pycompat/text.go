package pycompat

// The text rules of Python that `init` and `doctor` depend on: how it splits
// and decodes a file, and how it orders and lowers a path.

import (
	"slices"
	"strings"
	"unicode/utf8"

	"fmt"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"unicode"
)

// SplitLinesKeep is str.splitlines(keepends=True).
func SplitLinesKeep(s string) []string {
	var out []string
	start := 0
	for i, r := range s {
		switch r {
		case '\r':
			if i+1 < len(s) && s[i+1] == '\n' {
				continue // the LF ends the line
			}
		case '\n', '\v', '\f', '\x1c', '\x1d', '\x1e', '\u0085', '\u2028', '\u2029':
		default:
			continue
		}
		end := i + utf8.RuneLen(r)
		out = append(out, s[start:end])
		start = end
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// Newlines is what reading a text file does to line ends: CR LF and CR become LF.
func Newlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// DecodeReplace is bytes.decode("utf-8", "replace"): one U+FFFD for each
// broken sequence, not for each byte.
func DecodeReplace(raw []byte) string {
	var out strings.Builder
	for len(raw) > 0 {
		r, n := utf8.DecodeRune(raw)
		if r == utf8.RuneError && n == 1 {
			n = brokenLength(raw)
		}
		out.WriteRune(r)
		raw = raw[n:]
	}
	return out.String()
}

// brokenLength is how many bytes of an invalid sequence belong together.
func brokenLength(raw []byte) int {
	lead, low, high, size := raw[0], byte(0x80), byte(0xbf), 0
	switch {
	case lead >= 0xc2 && lead <= 0xdf:
		size = 2
	case lead >= 0xe0 && lead <= 0xef:
		size = 3
	case lead >= 0xf0 && lead <= 0xf4:
		size = 4
	}
	switch lead {
	case 0xe0:
		low = 0xa0
	case 0xed:
		high = 0x9f
	case 0xf0:
		low = 0x90
	case 0xf4:
		high = 0x8f
	}
	n := 1
	for n < size && n < len(raw) && raw[n] >= low && raw[n] <= high {
		n, low, high = n+1, 0x80, 0xbf
	}
	return n
}

// PathRunes are the characters of a path as Python reads it: a byte that is
// not UTF-8 becomes the surrogate U+DC80 to U+DCFF (surrogateescape).
func PathRunes(s string) []rune {
	out := make([]rune, 0, len(s))
	for len(s) > 0 {
		r, n := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && n == 1 {
			r = 0xdc00 + rune(s[0])
		}
		out = append(out, r)
		s = s[n:]
	}
	return out
}

// Printable is printable() in factory/paths.py: repo text for a line a person
// reads (ADR-0056). Control, format, private and line separator characters,
// surrogates and invalid bytes become \u escapes.
func Printable(s string) string {
	var out strings.Builder
	for _, r := range PathRunes(s) {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Zl, unicode.Zp) || r >= 0xd800 && r <= 0xdfff {
			fmt.Fprintf(&out, `\u%04x`, r)
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

// ComparePaths orders two paths as Python orders their strings.
func ComparePaths(a, b string) int { return slices.Compare(PathRunes(a), PathRunes(b)) }

// LowerFull is str.lower with the final sigma. Bytes that are not UTF-8 stay.
func LowerFull(s string) string {
	lower := func(part string) string { return cases.Lower(language.Und).String(part) }
	if utf8.ValidString(s) {
		return lower(s)
	}
	var out strings.Builder
	start := 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			out.WriteString(lower(s[start:i]))
			out.WriteByte(s[i])
			start = i + 1
		}
		i += n
	}
	out.WriteString(lower(s[start:]))
	return out.String()
}

// PathJoin is str(pathlib.Path(base) / rel) on POSIX: empty and "." parts go,
// ".." stays, because a link before it decides what it means.
func PathJoin(base string, rel ...string) string {
	var parts []string
	root := ""
	for _, path := range append([]string{base}, rel...) {
		if strings.HasPrefix(path, "/") {
			root, parts = "/", nil
			if strings.HasPrefix(path, "//") && !strings.HasPrefix(path, "///") {
				root = "//"
			}
		}
		for _, part := range strings.Split(path, "/") {
			if part != "" && part != "." {
				parts = append(parts, part)
			}
		}
	}
	if out := root + strings.Join(parts, "/"); out != "" {
		return out
	}
	return "."
}
