package check

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

// Python's `\s`, and `[a-z]` under IGNORECASE, which also matches İ ı ſ K.
const (
	space  = `\t-\r\x1c-\x20\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`
	letter = `a-zA-Z\x{130}\x{131}\x{17f}\x{212a}`
	ws     = `[` + space + `]*`
)

func re(expr string) *regexp.Regexp { return regexp.MustCompile(expr) }

var (
	// Known token shapes (Secret scan). Public formats only.
	secretPatterns = []*regexp.Regexp{
		re(`gh[pousr]_[A-Za-z0-9]{36,}`), re(`github_pat_[A-Za-z0-9_]{60,}`), re(`sk-ant-[A-Za-z0-9_-]{20,}`),
		re(`AKIA[0-9A-Z]{16}`), re(`ASIA[0-9A-Z]{16}`), re(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
		re(`xox[abposr]-[A-Za-z0-9-]{10,}`), re(`AIza[0-9A-Za-z_-]{35}`), re(`glpat-[A-Za-z0-9_-]{20,}`),
		re(`ATATT[A-Za-z0-9_=-]{20,}`), re(`sk-[A-Za-z0-9]{32,}`), re(`npm_[A-Za-z0-9]{36}`),
	}

	// Rendered content (spec, plan): what a Markdown viewer would fetch or hide.
	remoteImage  = re(`!\[[^\]]*\]\(` + ws + `<?` + ws + `(?://|\\\\|[` + letter + `][` + letter + `0-9+.-]*:)`)
	remoteLink   = re(`\]\(` + ws + `<?` + ws + `(?://|\\\\)`)
	linkDest     = re(`\]\(` + ws + `<?` + ws + `([^)>` + space + `]*)`)
	safeRelative = re(`\A[A-Za-z0-9._~/#-]*\z`) // and no leading `/`
	strictGithub = re(`\Ahttps://github\.com/[A-Za-z0-9._~/#=-]*`)
	entity       = re(`&(?:#[0-9]+|#[xX][0-9a-fA-F]+|[` + letter + `][` + letter + `0-9]*);`)
	wwwAutolink  = re(`(?:^|[` + space + `(*_~])[wW]{3}\.`)
	rawHTML      = re(`<` + ws + `/?` + ws + `[` + letter + `!?][^>]*>`)
	// A tag may span lines. No space after `<`, so "a < b" and a later ">" stay legal.
	splitHTML = re(`<(?:/?[` + letter + `][` + letter + `0-9-]*(?:>|[` + space + `/][^>]*>)|[!?][^>]*>)`)
	// CommonMark opens an HTML block without any ">", also inside quotes and lists.
	htmlOpener = re(`(?m)^(?:[ \t>*+-]|\p{Nd}+[.)])*</?[` + letter + `!?]`)
	// Posted fields are joined into one comment, so no field may even open a tag.
	postedTag     = re(`<[` + letter + `/!?]`)
	linkDefLine   = re(`\A {0,3}\[[^\]]+\]:` + ws + `[^` + space + `]`)
	linkDefInside = re(`\[[^\]]*\]:`)
	codeFence     = re(`\A` + ws + "(?:```|~~~)")
	checkbox      = re(`\A([` + space + `]*[-*] )\[( |x|X)\](.*)\z`)
)

const shellMeta = ";&|<>$`(){}[]*?!~#\\'\"\n"

// badChar names the first control, format or private character, or "".
func badChar(text string) string {
	for _, r := range text {
		if r != '\t' && r != '\n' && r != '\r' &&
			(unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Zl, unicode.Zp) || r == '\u00ad') {
			const hex = "0123456789ABCDEF"
			code := ""
			for v := r; v > 0 || len(code) < 4; v >>= 4 {
				code = string(hex[v&15]) + code
			}
			return "U+" + code
		}
	}
	return ""
}

func isSecret(text string, tokens []string) bool {
	return slices.ContainsFunc(secretPatterns, func(p *regexp.Regexp) bool { return p.MatchString(text) }) ||
		slices.ContainsFunc(tokens, func(t string) bool { return strings.Contains(text, t) })
}

// The classes of `scheme:`, as the lookbehind and the scheme of ANY_SCHEME.
func isLetter(r rune) bool {
	// The last one is the Kelvin sign, not the letter K.
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == 'İ' || r == 'ı' || r == 'ſ' || r == '\u212a'
}

func isSchemeRune(r rune) bool {
	return isLetter(r) || r >= '0' && r <= '9' || r == '+' || r == '.' || r == '-'
}

func isWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) }

var scriptSchemes = re(`(?:[jJ][aA][vV][aA][sSſ][cC][rR][iIİı][pP][tT]|[dD][aA][tT][aA]|` +
	`[vV][bB][sSſ][cC][rR][iIİı][pP][tT]):\z`)

// schemeRuns are the start and end of each longest run of scheme characters.
func schemeRuns(text string) [][2]int {
	var out [][2]int
	start := -1
	for i, r := range text {
		if isSchemeRune(r) {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			out = append(out, [2]int{start, i})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, [2]int{start, len(text)})
	}
	return out
}

// schemes returns where each match of ANY_SCHEME starts: a scheme with `:/` or
// `:\`, or a script scheme.
func schemes(text string) []int {
	var out []int
	for _, run := range schemeRuns(text) {
		first, _ := utf8.DecodeRuneInString(text[run[0]:])
		if !isLetter(first) || run[1] >= len(text) || text[run[1]] != ':' {
			continue
		}
		after := pycompat.LStrip(text[run[1]+1:])
		if strings.HasPrefix(after, "/") || strings.HasPrefix(after, `\`) ||
			scriptSchemes.MatchString(text[run[0]:run[1]+1]) {
			out = append(out, run[0])
		}
	}
	return out
}

// hasURL is URL.search: `\b<scheme>://<host>`.
func hasURL(text string) bool {
	for _, run := range schemeRuns(text) {
		rest, found := strings.CutPrefix(text[run[1]:], "://")
		if !found || rest == "" {
			continue
		}
		if next, _ := utf8.DecodeRuneInString(rest); pycompat.IsSpace(next) || strings.ContainsRune(`/)>]"'`, next) {
			continue
		}
		before, size := utf8.DecodeLastRuneInString(text[:run[0]])
		word := size > 0 && isWord(before)
		for _, r := range text[run[0]:run[1]] {
			if isLetter(r) && !word {
				return true
			}
			word = isWord(r)
		}
	}
	return false
}

// hasWWW is `\bwww\.` under IGNORECASE.
func hasWWW(text string) bool {
	for i := 0; i+4 <= len(text); i++ {
		if strings.EqualFold(text[i:i+4], "www.") {
			if before, size := utf8.DecodeLastRuneInString(text[:i]); size == 0 || !isWord(before) {
				return true
			}
		}
	}
	return false
}

// lf: Markdown also ends a line at a bare CR; the line rules must see it too.
func lf(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

func hasSplitHTML(text string) bool {
	return splitHTML.MatchString(text) || htmlOpener.MatchString(text)
}

// linkRules: link syntax may span lines (CommonMark allows a newline after
// `](`), so these rules run on a file's added text as one block.
func linkRules(text, where string, r *report) {
	if remoteImage.MatchString(text) {
		r.fail("rendered_content", where+": remote image")
	}
	if linkDefInside.MatchString(text) { // also inside quotes and lists; definitions are document-wide
		r.fail("rendered_content", where+": link reference definition")
	}
	if remoteLink.MatchString(text) {
		r.fail("rendered_content", where+": link to another host")
	}
	for _, m := range linkDest.FindAllStringSubmatch(text, -1) {
		dest := m[1]
		plain := !strings.HasPrefix(dest, "/") && safeRelative.MatchString(dest)
		if !plain && strictGithub.FindString(dest) != dest {
			r.fail("rendered_content", where+": link destination is not a plain path or github.com")
		}
	}
}

func postedText(t string, tokens []string, r *report) {
	if bad := badChar(t); bad != "" {
		r.fail("invisible_characters", "posted text: "+bad)
	}
	if hasURL(t) || len(schemes(t)) > 0 || strings.Contains(t, "](") || entity.MatchString(t) || hasWWW(t) {
		r.fail("posted_text", "posted text holds a link")
	}
	lines := strings.Split(t, "\n")
	if slices.ContainsFunc(lines, codeFence.MatchString) {
		r.fail("posted_text", "posted text holds a code fence")
	}
	if postedTag.MatchString(t) || rawHTML.MatchString(t) {
		r.fail("posted_text", "posted text holds HTML")
	}
	if slices.ContainsFunc(lines, linkDefLine.MatchString) {
		r.fail("posted_text", "posted text holds a link definition")
	}
	if slices.ContainsFunc(lines, func(line string) bool {
		return markers.StartsLikeMarker(line) || strings.HasPrefix(pycompat.LStrip(line), "[AI]")
	}) {
		r.fail("marker_forgery", "posted text starts a line like a factory marker")
	}
	if isSecret(t, tokens) {
		r.fail("secret_scan", "posted text looks like it holds a secret")
	}
}

// The copy detector takes this many characters without white space.
const copyWindow = 40

func squeeze(line string) string { return strings.Join(pycompat.Fields(line), "") }

func squeezedLines(data string) string {
	lines := strings.Split(data, "\n")
	for i := range lines {
		lines[i] = squeeze(lines[i])
	}
	return strings.Join(lines, "\n")
}

// copyWindows adds every window of each squeezed line.
func copyWindows(text string, out map[string]bool) {
	for _, line := range strings.Split(text, "\n") {
		squeezed := []rune(squeeze(line))
		for j := 0; j+copyWindow <= len(squeezed); j++ {
			out[string(squeezed[j:j+copyWindow])] = true
		}
	}
}

// LooksSecret says whether text holds a known token shape.
func LooksSecret(text string) bool { return isSecret(text, nil) }
