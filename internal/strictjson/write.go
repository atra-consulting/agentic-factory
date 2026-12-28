package strictjson

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Style picks the output shape of Python's json.dumps.
type Style struct {
	Indent bool // indent=2
	ASCII  bool // ensure_ascii=True, the Python default
	Width  int  // the indent step; 0 means 2
	Tight  bool // separators=(",", ":")
}

// Dumps writes a value the way Python's json.dumps does. Besides the parser's
// types it takes int, string slices and string maps written as objects.
func Dumps(v any, style Style) string {
	var b strings.Builder
	write(&b, v, style, 0)
	return b.String()
}

func write(b *strings.Builder, v any, style Style, level int) {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(t))
	case string:
		writeString(b, t, style.ASCII)
	case int:
		b.WriteString(strconv.Itoa(t))
	case *big.Int:
		b.WriteString(t.String())
	case float64:
		b.WriteString(FloatRepr(t))
	case []string:
		list := make([]any, len(t))
		for i, e := range t {
			list[i] = e
		}
		write(b, list, style, level)
	case []any:
		writeItems(b, '[', ']', len(t), style, level, func(i int) { write(b, t[i], style, level+1) })
	case *Object:
		writeItems(b, '{', '}', t.Len(), style, level, func(i int) {
			writeString(b, t.Keys[i], style.ASCII)
			b.WriteByte(':')
			if !style.Tight {
				b.WriteByte(' ')
			}
			write(b, t.m[t.Keys[i]], style, level+1)
		})
	default:
		panic(fmt.Sprintf("strictjson: cannot write %T", v))
	}
}

func writeItems(b *strings.Builder, open, close byte, n int, style Style, level int, item func(int)) {
	width := style.Width
	if width == 0 {
		width = 2
	}
	b.WriteByte(open)
	for i := range n {
		if i > 0 {
			b.WriteByte(',')
			if !style.Indent && !style.Tight {
				b.WriteByte(' ')
			}
		}
		if style.Indent {
			b.WriteByte('\n')
			b.WriteString(strings.Repeat(" ", width*(level+1)))
		}
		item(i)
	}
	if style.Indent && n > 0 {
		b.WriteByte('\n')
		b.WriteString(strings.Repeat(" ", width*level))
	}
	b.WriteByte(close)
}

func writeString(b *strings.Builder, s string, ascii bool) {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		// The parser keeps a lone surrogate as its three bytes. Python writes
		// it as an escape (ensure_ascii), or unchanged, which then fails to
		// encode.
		if r == utf8.RuneError && n == 1 && i+2 < len(s) && s[i] == 0xed && s[i+1]&0xe0 == 0xa0 && s[i+2]&0xc0 == 0x80 {
			if ascii {
				fmt.Fprintf(b, `\u%04x`, 0xd000|int(s[i+1]&0x3f)<<6|int(s[i+2]&0x3f))
			} else {
				b.WriteString(s[i : i+3])
			}
			i += 3
			continue
		}
		i += n
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			switch {
			case r < 0x20 || (ascii && r > 0x7E && r <= 0xFFFF):
				fmt.Fprintf(b, `\u%04x`, r)
			case ascii && r > 0xFFFF:
				hi, lo := utf16.EncodeRune(r)
				fmt.Fprintf(b, `\u%04x\u%04x`, hi, lo)
			default:
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

// FloatRepr is Python's repr of a finite float.
func FloatRepr(f float64) string {
	e := strconv.FormatFloat(f, 'e', -1, 64)
	exp, err := strconv.Atoi(e[strings.IndexByte(e, 'e')+1:])
	if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
		return e
	}
	if exp < -4 || exp >= 16 {
		return e // Go and Python both write at least two exponent digits
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}
