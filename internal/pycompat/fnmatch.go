package pycompat

// fnmatch.fnmatchcase as CPython 3.13 translates a pattern: `*` and `?` cross
// `/`, `[!...]` negates, a backslash is a plain character, and a `[` without
// its `]` is one too. Strings are read as PathRunes.

import "slices"

type token struct {
	kind   byte // '*', '?', 'c' (one character), 's' (a set)
	char   rune
	set    []rune
	ranges [][2]rune
	negate bool
}

// parseSet reads the text between `[` and `]`.
func parseSet(stuff []rune) token {
	var chunks [][]rune
	start, k := 0, 1
	if len(stuff) > 0 && stuff[0] == '!' {
		k = 2
	}
	// The hyphens that make a range split the set into chunks.
	if slices.Contains(stuff, '-') {
		for k < len(stuff) {
			at := slices.Index(stuff[k:], '-')
			if at < 0 {
				break
			}
			chunks = append(chunks, slices.Clone(stuff[start:k+at]))
			start = k + at + 1
			k += at + 3
		}
		if rest := stuff[start:]; len(rest) > 0 {
			chunks = append(chunks, slices.Clone(rest))
		} else {
			chunks[len(chunks)-1] = append(chunks[len(chunks)-1], '-')
		}
		// An empty range, such as z-a, goes away with its two ends.
		for i := len(chunks) - 1; i > 0; i-- {
			if left := chunks[i-1]; left[len(left)-1] > chunks[i][0] {
				chunks[i-1] = append(left[:len(left)-1], chunks[i][1:]...)
				chunks = slices.Delete(chunks, i, i+1)
			}
		}
	} else {
		chunks = [][]rune{stuff}
	}
	t := token{kind: 's'}
	if len(chunks[0]) > 0 && chunks[0][0] == '!' {
		t.negate, chunks[0] = true, chunks[0][1:]
	}
	for i, chunk := range chunks {
		t.set = append(t.set, chunk...)
		if i > 0 && len(chunks[i-1]) > 0 && len(chunk) > 0 {
			t.ranges = append(t.ranges, [2]rune{chunks[i-1][len(chunks[i-1])-1], chunk[0]})
		}
	}
	return t
}

func parsePattern(pat []rune) []token {
	var out []token
	for i := 0; i < len(pat); {
		c := pat[i]
		i++
		switch c {
		case '*':
			if len(out) == 0 || out[len(out)-1].kind != '*' {
				out = append(out, token{kind: '*'})
			}
		case '?':
			out = append(out, token{kind: '?'})
		case '[':
			j := i
			if j < len(pat) && pat[j] == '!' {
				j++
			}
			if j < len(pat) && pat[j] == ']' {
				j++
			}
			for j < len(pat) && pat[j] != ']' {
				j++
			}
			if j >= len(pat) {
				out = append(out, token{kind: 'c', char: '['})
				continue
			}
			out = append(out, parseSet(pat[i:j]))
			i = j + 1
		default:
			out = append(out, token{kind: 'c', char: c})
		}
	}
	return out
}

func (t token) matches(r rune) bool {
	switch t.kind {
	case '?':
		return true
	case 'c':
		return t.char == r
	}
	in := slices.Contains(t.set, r) ||
		slices.ContainsFunc(t.ranges, func(p [2]rune) bool { return p[0] <= r && r <= p[1] })
	return in != t.negate
}

// FnMatch is fnmatch.fnmatchcase(name, pattern).
func FnMatch(name, pattern string) bool {
	tokens, text := parsePattern(PathRunes(pattern)), PathRunes(name)
	// The usual glob loop: on a mismatch, give the last `*` one more character.
	i, j, star, mark := 0, 0, -1, 0
	for i < len(text) {
		switch {
		case j < len(tokens) && tokens[j].kind == '*':
			star, mark = j, i
			j++
		case j < len(tokens) && tokens[j].matches(text[i]):
			i, j = i+1, j+1
		case star >= 0:
			mark++
			i, j = mark, star+1
		default:
			return false
		}
	}
	for j < len(tokens) && tokens[j].kind == '*' {
		j++
	}
	return j == len(tokens)
}
