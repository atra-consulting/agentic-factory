package blackbox

import (
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func writeFile(t testing.TB, path, text string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(text), 0o644))
}

func readFile(t testing.TB, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	return string(data)
}

// obj is a JSON object in this key order, from pairs.
func obj(pairs ...any) *strictjson.Object {
	o := strictjson.NewObject()
	for i := 0; i < len(pairs); i += 2 {
		o.Set(pairs[i].(string), pairs[i+1])
	}
	return o
}

func arr(items ...any) []any {
	if items == nil {
		return []any{}
	}
	return items
}

// set changes one value of a config. Missing objects on the way are made.
func set(o *strictjson.Object, value any, path ...string) *strictjson.Object {
	node := o
	for _, key := range path[:len(path)-1] {
		next, ok := node.Value(key).(*strictjson.Object)
		if !ok {
			next = strictjson.NewObject()
			node.Set(key, next)
		}
		node = next
	}
	node.Set(path[len(path)-1], value)
	return o
}

// dig is the value at a path of objects and lists, or nil.
func dig(v any, path ...any) any {
	for _, step := range path {
		switch node := v.(type) {
		case *strictjson.Object:
			v = node.Value(step.(string))
		case map[string]any:
			v = node[step.(string)]
		case []any:
			v = node[step.(int)]
		default:
			return nil
		}
	}
	return v
}

// toJSON writes test data as Python's json.dumps does. An ordered object
// keeps its order, a map is written with sorted keys.
func toJSON(t testing.TB, v any) string {
	return strictjson.Dumps(normal(v, false), strictjson.Style{ASCII: true})
}

// canon is a value as text with sorted keys, to compare. It keeps lone
// surrogates apart.
func canon(v any) string {
	return strictjson.Dumps(normal(v, true), strictjson.Style{ASCII: true})
}

// normal turns any test value into the types strictjson writes.
func normal(v any, sorted bool) any {
	switch d := v.(type) {
	case *strictjson.Object:
		keys := d.Keys
		if sorted {
			keys = slices.Sorted(slices.Values(keys))
		}
		o := strictjson.NewObject()
		for _, k := range keys {
			o.Set(k, normal(d.Value(k), sorted))
		}
		return o
	case map[string]any:
		o := strictjson.NewObject()
		for _, k := range slices.Sorted(maps.Keys(d)) {
			o.Set(k, normal(d[k], sorted))
		}
		return o
	case map[string]string:
		o := strictjson.NewObject()
		for _, k := range slices.Sorted(maps.Keys(d)) {
			o.Set(k, d[k])
		}
		return o
	case []any:
		out := make([]any, len(d))
		for i, e := range d {
			out[i] = normal(e, sorted)
		}
		return out
	case []string:
		out := make([]any, len(d))
		for i, e := range d {
			out[i] = e
		}
		return out
	case int:
		return big.NewInt(int64(d))
	case int64:
		return big.NewInt(d)
	}
	return v
}

// parseJSON reads any JSON text the program wrote.
func parseJSON(t testing.TB, text string) any {
	t.Helper()
	v, err := strictjson.ParseLenient(text)
	if err != nil {
		t.Fatalf("not JSON: %v: %q", err, text)
	}
	return v
}

func equal(t testing.TB, got, want any) {
	t.Helper()
	if g, w := canon(got), canon(want); g != w {
		t.Errorf("got  %s\nwant %s", g, w)
	}
}

func same[T comparable](t testing.TB, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}
}

func contains(t testing.TB, text, part string) {
	t.Helper()
	if !strings.Contains(text, part) {
		t.Errorf("%q is not in:\n%s", part, text)
	}
}

func lacks(t testing.TB, text, part string) {
	t.Helper()
	if strings.Contains(text, part) {
		t.Errorf("%q must not be in:\n%s", part, text)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
