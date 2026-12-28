package pycompat

// A port of the parts of CPython's difflib that `init` prints: SequenceMatcher
// without a junk function, but with its "popular element" rule, and
// unified_diff with three lines of context and no dates.

import (
	"slices"
	"strconv"
	"strings"
)

type match struct{ a, b, size int }

type opcode struct {
	tag            byte // 'e'qual, 'r'eplace, 'd'elete, 'i'nsert
	i1, i2, j1, j2 int
}

type matcher struct {
	a, b []string
	b2j  map[string][]int
}

func newMatcher(a, b []string) *matcher {
	m := &matcher{a: a, b: b, b2j: map[string][]int{}}
	for i, line := range b {
		m.b2j[line] = append(m.b2j[line], i)
	}
	// From 200 lines on, a line that is too common no longer starts a match.
	if n := len(b); n >= 200 {
		most := n/100 + 1
		for line, at := range m.b2j {
			if len(at) > most {
				delete(m.b2j, line)
			}
		}
	}
	return m
}

func (m *matcher) longest(alo, ahi, blo, bhi int) match {
	besti, bestj, bestsize := alo, blo, 0
	lengths := map[int]int{}
	for i := alo; i < ahi; i++ {
		next := map[int]int{}
		for _, j := range m.b2j[m.a[i]] {
			if j < blo {
				continue
			}
			if j >= bhi {
				break
			}
			k := lengths[j-1] + 1
			next[j] = k
			if k > bestsize {
				besti, bestj, bestsize = i-k+1, j-k+1, k
			}
		}
		lengths = next
	}
	for besti > alo && bestj > blo && m.a[besti-1] == m.b[bestj-1] {
		besti, bestj, bestsize = besti-1, bestj-1, bestsize+1
	}
	for besti+bestsize < ahi && bestj+bestsize < bhi && m.a[besti+bestsize] == m.b[bestj+bestsize] {
		bestsize++
	}
	return match{besti, bestj, bestsize}
}

func (m *matcher) blocks() []match {
	type span struct{ alo, ahi, blo, bhi int }
	queue := []span{{0, len(m.a), 0, len(m.b)}}
	var found []match
	for len(queue) > 0 {
		s := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		x := m.longest(s.alo, s.ahi, s.blo, s.bhi)
		if x.size == 0 {
			continue
		}
		found = append(found, x)
		if s.alo < x.a && s.blo < x.b {
			queue = append(queue, span{s.alo, x.a, s.blo, x.b})
		}
		if x.a+x.size < s.ahi && x.b+x.size < s.bhi {
			queue = append(queue, span{x.a + x.size, s.ahi, x.b + x.size, s.bhi})
		}
	}
	slices.SortFunc(found, func(x, y match) int { return slices.Compare([]int{x.a, x.b, x.size}, []int{y.a, y.b, y.size}) })
	var out []match
	var last match
	for _, x := range found {
		if last.a+last.size == x.a && last.b+last.size == x.b {
			last.size += x.size
			continue
		}
		if last.size > 0 {
			out = append(out, last)
		}
		last = x
	}
	if last.size > 0 {
		out = append(out, last)
	}
	return append(out, match{len(m.a), len(m.b), 0})
}

func (m *matcher) opcodes() []opcode {
	var out []opcode
	i, j := 0, 0
	for _, x := range m.blocks() {
		switch {
		case i < x.a && j < x.b:
			out = append(out, opcode{'r', i, x.a, j, x.b})
		case i < x.a:
			out = append(out, opcode{'d', i, x.a, j, x.b})
		case j < x.b:
			out = append(out, opcode{'i', i, x.a, j, x.b})
		}
		i, j = x.a+x.size, x.b+x.size
		if x.size > 0 {
			out = append(out, opcode{'e', x.a, i, x.b, j})
		}
	}
	return out
}

func (m *matcher) groups(n int) [][]opcode {
	codes := m.opcodes()
	if len(codes) == 0 {
		codes = []opcode{{'e', 0, 1, 0, 1}}
	}
	if first := &codes[0]; first.tag == 'e' {
		first.i1, first.j1 = max(first.i1, first.i2-n), max(first.j1, first.j2-n)
	}
	if last := &codes[len(codes)-1]; last.tag == 'e' {
		last.i2, last.j2 = min(last.i2, last.i1+n), min(last.j2, last.j1+n)
	}
	var out [][]opcode
	var group []opcode
	for _, c := range codes {
		if c.tag == 'e' && c.i2-c.i1 > n+n {
			group = append(group, opcode{'e', c.i1, min(c.i2, c.i1+n), c.j1, min(c.j2, c.j1+n)})
			out = append(out, group)
			group = nil
			c.i1, c.j1 = max(c.i1, c.i2-n), max(c.j1, c.j2-n)
		}
		group = append(group, c)
	}
	if len(group) > 0 && !(len(group) == 1 && group[0].tag == 'e') {
		out = append(out, group)
	}
	return out
}

func unifiedRange(start, stop int) string {
	beginning, length := start+1, stop-start
	if length == 1 {
		return strconv.Itoa(beginning)
	}
	if length == 0 {
		beginning--
	}
	return strconv.Itoa(beginning) + "," + strconv.Itoa(length)
}

// UnifiedDiff is "".join(difflib.unified_diff(a, b, from, to)) for two lists of
// lines that keep their line ends.
func UnifiedDiff(a, b []string, from, to string) string {
	var out strings.Builder
	for i, group := range newMatcher(a, b).groups(3) {
		if i == 0 {
			out.WriteString("--- " + from + "\n+++ " + to + "\n")
		}
		first, last := group[0], group[len(group)-1]
		out.WriteString("@@ -" + unifiedRange(first.i1, last.i2) + " +" + unifiedRange(first.j1, last.j2) + " @@\n")
		for _, c := range group {
			if c.tag == 'e' {
				for _, line := range a[c.i1:c.i2] {
					out.WriteString(" " + line)
				}
				continue
			}
			if c.tag == 'r' || c.tag == 'd' {
				for _, line := range a[c.i1:c.i2] {
					out.WriteString("-" + line)
				}
			}
			if c.tag == 'r' || c.tag == 'i' {
				for _, line := range b[c.j1:c.j2] {
					out.WriteString("+" + line)
				}
			}
		}
	}
	return out.String()
}
