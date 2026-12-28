// Package strictjson reads and writes JSON like the Python core (factory/jsonio.py).
//
// Duplicate keys, NaN, Infinity, a byte order mark, lone surrogates and more
// than 64 levels fail. Object keys keep their file order. Whole numbers and
// numbers with a fraction or exponent stay apart. encoding/json does none of
// that, so this package has its own parser.
//
// Values are nil, bool, string, *big.Int, float64, []any and *Object.
package strictjson

import (
	"errors"
	"math"
	"math/big"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

const (
	maxDepth   = 64
	maxNesting = 10000 // the parser's own limit
	maxDigits  = 4300  // Python's limit for whole numbers
)

// Object is a JSON object that remembers the order of its keys.
type Object struct {
	Keys []string
	m    map[string]any
}

// NewObject returns an empty object.
func NewObject() *Object { return &Object{m: map[string]any{}} }

// Get returns the value of key and whether the key is there.
func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.m[key]
	return v, ok
}

// Value returns the value of key, or nil.
func (o *Object) Value(key string) any {
	v, _ := o.Get(key)
	return v
}

// Has says whether the key is there.
func (o *Object) Has(key string) bool {
	_, ok := o.Get(key)
	return ok
}

// Set adds or replaces a key. A new key goes last.
func (o *Object) Set(key string, v any) {
	if _, ok := o.m[key]; !ok {
		o.Keys = append(o.Keys, key)
	}
	o.m[key] = v
}

// Delete removes a key, if it is there.
func (o *Object) Delete(key string) {
	if _, ok := o.m[key]; !ok {
		return
	}
	delete(o.m, key)
	o.Keys = slices.DeleteFunc(o.Keys, func(k string) bool { return k == key })
}

// Len is the number of keys.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.Keys)
}

// Copy returns a deep copy of a value.
func Copy(v any) any {
	switch t := v.(type) {
	case *Object:
		out := NewObject()
		for _, k := range t.Keys {
			out.Set(k, Copy(t.m[k]))
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = Copy(e)
		}
		return out
	}
	return v
}

type parser struct {
	s       string
	i       int
	depth   int
	lenient bool // as Python json.loads
}

func syntax(msg string) error { return errors.New("not valid JSON: " + msg) }

// errorAt is a syntax error at the byte offset at, placed as Python places it.
func (p *parser) errorAt(at int, msg string) error {
	before := p.s[:at]
	line := strings.Count(before, "\n") + 1
	column := utf8.RuneCountInString(before[strings.LastIndexByte(before, '\n')+1:]) + 1
	return syntax(msg + " at line " + strconv.Itoa(line) + ", column " + strconv.Itoa(column))
}

func (p *parser) space() {
	for p.i < len(p.s) && strings.IndexByte(" \t\n\r", p.s[p.i]) >= 0 {
		p.i++
	}
}

func (p *parser) value() (any, error) {
	if p.i >= len(p.s) {
		return nil, p.errorAt(p.i, "Expecting value")
	}
	rest := p.s[p.i:]
	switch c := p.s[p.i]; {
	case c == '{':
		return p.object()
	case c == '[':
		return p.array()
	case c == '"':
		return p.str()
	case strings.HasPrefix(rest, "null"):
		p.i += 4
		return nil, nil
	case strings.HasPrefix(rest, "true"):
		p.i += 4
		return true, nil
	case strings.HasPrefix(rest, "false"):
		p.i += 5
		return false, nil
	}
	for _, name := range []string{"NaN", "Infinity", "-Infinity"} {
		if strings.HasPrefix(rest, name) {
			if p.lenient {
				p.i += len(name)
				return math.NaN(), nil
			}
			return nil, errors.New(name + " is not allowed")
		}
	}
	return p.number()
}

func (p *parser) digits() int {
	start := p.i
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
	}
	return p.i - start
}

func (p *parser) number() (any, error) {
	start := p.i
	if p.i < len(p.s) && p.s[p.i] == '-' {
		p.i++
	}
	switch {
	case p.i < len(p.s) && p.s[p.i] == '0':
		p.i++
	case p.digits() == 0:
		return nil, p.errorAt(start, "Expecting value")
	}
	whole := true
	if p.i+1 < len(p.s) && p.s[p.i] == '.' && isDigit(p.s[p.i+1]) {
		p.i++
		p.digits()
		whole = false
	}
	if p.i < len(p.s) && (p.s[p.i] == 'e' || p.s[p.i] == 'E') {
		mark := p.i
		p.i++
		if p.i < len(p.s) && (p.s[p.i] == '+' || p.s[p.i] == '-') {
			p.i++
		}
		if p.digits() == 0 {
			p.i = mark
		} else {
			whole = false
		}
	}
	text := p.s[start:p.i]
	if whole {
		if len(strings.TrimPrefix(text, "-")) > maxDigits {
			return nil, syntax("ValueError")
		}
		n, ok := new(big.Int).SetString(text, 10)
		if !ok {
			return nil, syntax("ValueError")
		}
		return n, nil
	}
	f, err := strconv.ParseFloat(text, 64)
	if !p.lenient && math.IsInf(f, 0) || (err != nil && !errors.Is(err, strconv.ErrRange)) {
		return nil, errors.New("number " + pycompat.Truncate(text, 20) + " is out of range")
	}
	return f, nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func (p *parser) hex4(at int) (rune, bool) {
	if at+4 > len(p.s) {
		return 0, false
	}
	n, err := strconv.ParseUint(p.s[at:at+4], 16, 32)
	return rune(n), err == nil
}

func (p *parser) str() (string, error) {
	open := p.i
	p.i++ // the opening quote
	var b strings.Builder
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == '"':
			p.i++
			return b.String(), nil
		case c < 0x20:
			return "", p.errorAt(p.i, "Invalid control character at")
		case c != '\\':
			b.WriteByte(c)
			p.i++
			continue
		}
		if p.i+1 >= len(p.s) {
			break
		}
		esc := p.s[p.i+1]
		p.i += 2
		if k := strings.IndexByte(`"\/bfnrt`, esc); k >= 0 {
			b.WriteByte("\"\\/\b\f\n\r\t"[k])
			continue
		}
		if esc != 'u' {
			return "", p.errorAt(p.i-2, "Invalid \\escape")
		}
		r, ok := p.hex4(p.i)
		if !ok || p.i+4 >= len(p.s) { // Python wants a character after the digits
			return "", p.errorAt(p.i-1, "Invalid \\uXXXX escape")
		}
		p.i += 4
		if r >= 0xD800 && r <= 0xDBFF && strings.HasPrefix(p.s[p.i:], `\u`) {
			if low, ok := p.hex4(p.i + 2); ok && low >= 0xDC00 && low <= 0xDFFF {
				r = 0x10000 + (r-0xD800)<<10 + (low - 0xDC00)
				p.i += 6
			}
		}
		if r >= 0xD800 && r <= 0xDFFF {
			// A lone surrogate: keep its three bytes, which are not valid UTF-8.
			b.Write([]byte{0xE0 | byte(r>>12), 0x80 | byte(r>>6)&0x3F, 0x80 | byte(r)&0x3F})
			continue
		}
		b.WriteRune(r)
	}
	return "", p.errorAt(open, "Unterminated string starting at")
}

func (p *parser) array() (any, error) {
	if p.depth++; p.depth > maxNesting {
		return nil, syntax("RecursionError")
	}
	defer func() { p.depth-- }()
	p.i++
	out := []any{}
	p.space()
	if p.i < len(p.s) && p.s[p.i] == ']' {
		p.i++
		return out, nil
	}
	for {
		p.space()
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		p.space()
		if p.i < len(p.s) && p.s[p.i] == ',' {
			if err := p.comma(']', "array"); err != nil {
				return nil, err
			}
			continue
		}
		if p.i < len(p.s) && p.s[p.i] == ']' {
			p.i++
			return out, nil
		}
		return nil, p.errorAt(p.i, "Expecting ',' delimiter")
	}
}

func (p *parser) object() (any, error) {
	if p.depth++; p.depth > maxNesting {
		return nil, syntax("RecursionError")
	}
	defer func() { p.depth-- }()
	p.i++
	out := NewObject()
	duplicate := ""
	found := false
	p.space()
	if p.i < len(p.s) && p.s[p.i] == '}' {
		p.i++
		return out, nil
	}
	for {
		p.space()
		if p.i >= len(p.s) || p.s[p.i] != '"' {
			return nil, p.errorAt(p.i, "Expecting property name enclosed in double quotes")
		}
		key, err := p.str()
		if err != nil {
			return nil, err
		}
		p.space()
		if p.i >= len(p.s) || p.s[p.i] != ':' {
			return nil, p.errorAt(p.i, "Expecting ':' delimiter")
		}
		p.i++
		p.space()
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		if out.Has(key) && !found {
			duplicate, found = key, true
		}
		out.Set(key, v)
		p.space()
		if p.i < len(p.s) && p.s[p.i] == ',' {
			if err := p.comma('}', "object"); err != nil {
				return nil, err
			}
			continue
		}
		if p.i < len(p.s) && p.s[p.i] == '}' {
			p.i++
			// Python reports a duplicate when the object is complete.
			if found && !p.lenient {
				return nil, errors.New("duplicate key " + pycompat.Repr(duplicate))
			}
			return out, nil
		}
		return nil, p.errorAt(p.i, "Expecting ',' delimiter")
	}
}

// comma steps over a comma and refuses a trailing one, as Python 3.13 does.
func (p *parser) comma(closing byte, what string) error {
	at := p.i
	p.i++
	p.space()
	if p.i < len(p.s) && p.s[p.i] == closing {
		return p.errorAt(at, "Illegal trailing comma before end of "+what)
	}
	return nil
}

func checkStrings(v any, depth int) error {
	if depth > maxDepth {
		return errors.New("nested deeper than 64 levels")
	}
	switch t := v.(type) {
	case string:
		if !utf8.ValidString(t) {
			return errors.New("holds a lone surrogate (\\ud800 to \\udfff)")
		}
	case *Object:
		for _, k := range t.Keys {
			if err := checkStrings(k, depth+1); err != nil {
				return err
			}
			if err := checkStrings(t.m[k], depth+1); err != nil {
				return err
			}
		}
	case []any:
		for _, e := range t {
			if err := checkStrings(e, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// Parse reads one JSON value from text.
func Parse(text string) (any, error) {
	p := &parser{s: text}
	p.space()
	v, err := p.value()
	if err != nil {
		return nil, err
	}
	p.space()
	if p.i < len(p.s) {
		return nil, p.errorAt(p.i, "Extra data")
	}
	if err := checkStrings(v, 0); err != nil {
		return nil, err
	}
	return v, nil
}

// ParseLenient reads one value as Python's json.loads does: NaN, Infinity,
// duplicate keys (the last one counts) and lone surrogates pass. Only for
// files that are data and that a rule must still read.
func ParseLenient(text string) (any, error) {
	p := &parser{s: text, lenient: true}
	p.space()
	v, err := p.value()
	if err != nil {
		return nil, err
	}
	p.space()
	if p.i < len(p.s) {
		return nil, p.errorAt(p.i, "Extra data")
	}
	return v, nil
}

// LoadFile reads a JSON file.
func LoadFile(path string) (any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("cannot read " + path + ": " + err.Error())
	}
	if !utf8.Valid(raw) {
		return nil, errors.New(path + " is not UTF-8")
	}
	if strings.HasPrefix(string(raw), "\ufeff") {
		return nil, errors.New(path + " starts with a byte order mark")
	}
	return Parse(string(raw))
}
