// Package intake finds a complete section in the ticket and copies it word for
// word (7.7, 7.8), as factory/intake.py with the content rules it takes from
// factory/check.py.
package intake

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

// Python's `\s`, and `[a-z]` under IGNORECASE, which also matches İ ı ſ K.
const (
	space  = `[\t-\r\x1c-\x20\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}]`
	letter = `a-zA-Z\x{130}\x{131}\x{17f}\x{212a}`

	// No backtick and no `$`: a code or math span binds before the brackets.
	alt        = "[^\\[\\]\\\\<>\"&`$\\n]*"
	hex4       = `[0-9a-fA-F]{4}`
	attachment = `https://github\.com/user-attachments/assets/` + hex4 + hex4 + `-` + hex4 + `-` + hex4 + `-` +
		hex4 + `-` + hex4 + hex4 + hex4
	plainPath = `[A-Za-z0-9._~#-][A-Za-z0-9._~/#-]*` // no leading `/`
)

var (
	fence     = regexp.MustCompile("\\A {0,3}(`{3,}|~{3,})")
	atx       = regexp.MustCompile(`\A {0,3}(#{1,6})[ \t]+(.*?)[ \t]*#*[ \t]*\z`)
	htmlBlock = regexp.MustCompile(`\A {0,3}<`)
	linkDef   = regexp.MustCompile(`\[[^\]]*\]:`)
	rawHTML   = regexp.MustCompile(`<` + space + `*/?` + space + `*[` + letter + `!?][^>]*>`)
	tagOpen   = regexp.MustCompile(`<[` + letter + `/!?]`)
	// The only images a copied section may hold (ADR-0046). Exact forms, so no
	// URL is ever parsed: a GitHub attachment or a plain relative path in
	// Markdown, and the `<img>` tag GitHub writes for a pasted image.
	safeImage = regexp.MustCompile(`!\[` + alt + `\]\((?:` + attachment + `|` + plainPath + `)\)` +
		`|<img(?: width="[0-9]+")?(?: height="[0-9]+")? alt="` + alt + `" src="` + attachment + `" />`)
)

var texts = map[string]string{
	"no_intent_section":   "The ticket has no section headed {heading}.",
	"two_intent_sections": "The ticket has more than one section headed {heading}.",
	"empty_intent":        "The {heading} section is empty.",
	"intent_too_long":     "The {heading} section is longer than {cap} characters.",
	"intent_bad_content": "The {heading} section holds HTML, a link definition, an image in another form, invisible " +
		"characters or a marker-like line.",
	"intent_dod_failed": "The intent fails a line of .factory/dod/intent.md.",
	"model_no_answer":   "The intent review gave no clear answer.",
	"model_not_ready":   "The intent review found the intent incomplete.",
}

// ReasonText is the fixed text of a reason ID.
func ReasonText(reason, heading string, limit int) string {
	text, ok := texts[reason]
	if !ok {
		text = "The intent check did not pass."
	}
	return strings.NewReplacer("{heading}", heading, "{cap}", strconv.Itoa(limit)).Replace(text)
}

// outside says for each line whether it is outside code fences and HTML blocks.
func outside(lines []string) []bool {
	out := make([]bool, len(lines))
	open, html := "", false
	for i, line := range lines {
		m := fence.FindStringSubmatch(line)
		switch {
		case open != "":
			if m != nil && m[1][0] == open[0] && len(m[1]) >= len(open) {
				open = ""
			}
		case m != nil:
			open = m[1]
		case html:
			html = pycompat.Strip(line) != ""
		case htmlBlock.MatchString(line):
			html = true
		default:
			out[i] = true
		}
	}
	return out
}

// badChar says whether text holds a control, format or private character.
func badChar(text string) bool {
	for _, r := range text {
		if r != '\t' && r != '\n' && r != '\r' &&
			(unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Zl, unicode.Zp) || r == '\u00ad') {
			return true
		}
	}
	return false
}

// badMarkup says whether text holds HTML, a comment or an image that is not in
// one of the allowed forms.
func badMarkup(section string) bool {
	rest := safeImage.ReplaceAllLiteralString(section, "")
	// A removed tag may have held the `>` that made other text a tag. So next
	// to an image, no text may even open one.
	return rawHTML.MatchString(rest) || strings.Contains(rest, "<!--") || strings.Contains(rest, "![") ||
		rest != section && tagOpen.MatchString(rest)
}

// Extract returns the section, or a reason ID.
func Extract(body, heading string, limit int) (section, reason string) {
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n"), "\n")
	free := outside(lines)
	want := pycompat.Casefold(pycompat.Strip(heading))
	var hits []int
	level := 0
	for i, line := range lines {
		if m := atx.FindStringSubmatch(line); free[i] && m != nil && pycompat.Casefold(pycompat.Strip(m[2])) == want {
			hits = append(hits, i)
			level = len(m[1])
		}
	}
	switch {
	case len(hits) == 0:
		return "", "no_intent_section"
	case len(hits) > 1:
		return "", "two_intent_sections"
	}
	start, end := hits[0], len(lines)
	for i := start + 1; i < len(lines); i++ {
		if m := atx.FindStringSubmatch(lines[i]); free[i] && m != nil && len(m[1]) <= level {
			end = i
			break
		}
	}
	part := strings.Split(strings.Trim(strings.Join(lines[start+1:end], "\n"), "\n"), "\n")
	for i := range part {
		part[i] = pycompat.RStrip(part[i])
	}
	section = pycompat.Strip(strings.Join(part, "\n"))
	if section == "" {
		return "", "empty_intent"
	}
	if utf8.RuneCountInString(section) > limit {
		return "", "intent_too_long"
	}
	bad := badMarkup(section) || linkDef.MatchString(section) || badChar(section)
	for _, line := range strings.Split(section, "\n") {
		bad = bad || markers.StartsLikeMarker(line) || strings.HasPrefix(pycompat.LStrip(line), "[AI]")
	}
	if bad {
		return "", "intent_bad_content"
	}
	return section, ""
}
