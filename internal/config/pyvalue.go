package config

import (
	"math/big"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// A few broken shapes exit 4 as they did in the Python core, where they ended
// in a TypeError or AttributeError. These helpers keep that: they panic with
// PyError, and the callers recover.

// PyError names the Python exception that the same input raises.
type PyError string

func (e PyError) Error() string { return string(e) }

func raise(name string) { panic(PyError(name)) }

// truthy is Python's bool(v).
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case *big.Int:
		return t.Sign() != 0
	case float64:
		return t != 0
	case []any:
		return len(t) > 0
	case *strictjson.Object:
		return t.Len() > 0
	}
	return true
}

// iterate is list(v or []).
func iterate(v any) []any {
	if !truthy(v) {
		return []any{}
	}
	switch t := v.(type) {
	case []any:
		return t
	case string:
		var out []any
		for _, r := range t {
			out = append(out, string(r))
		}
		return out
	case *strictjson.Object:
		out := []any{}
		for _, k := range t.Keys {
			out = append(out, k)
		}
		return out
	}
	raise("TypeError")
	return nil
}

// contains is `item in v`.
func contains(v any, item string) bool {
	switch t := v.(type) {
	case []any:
		for _, e := range t {
			if e == item {
				return true
			}
		}
		return false
	case string:
		return strings.Contains(t, item)
	case *strictjson.Object:
		return t.Has(item)
	}
	raise("TypeError")
	return false
}

func number(v any) (*big.Float, bool) {
	switch t := v.(type) {
	case bool:
		if t {
			return big.NewFloat(1), true
		}
		return big.NewFloat(0), true
	case *big.Int:
		return new(big.Float).SetInt(t), true
	case float64:
		return big.NewFloat(t), true
	}
	return nil, false
}

// equal is Python's ==.
func equal(a, b any) bool {
	if x, ok := number(a); ok {
		y, ok := number(b)
		return ok && x.Cmp(y) == 0
	}
	switch t := a.(type) {
	case []any:
		u, ok := b.([]any)
		if !ok || len(t) != len(u) {
			return false
		}
		for i := range t {
			if !equal(t[i], u[i]) {
				return false
			}
		}
		return true
	case *strictjson.Object:
		u, ok := b.(*strictjson.Object)
		if !ok || t.Len() != u.Len() {
			return false
		}
		for _, k := range t.Keys {
			if v, ok := u.Get(k); !ok || !equal(t.Value(k), v) {
				return false
			}
		}
		return true
	case nil, string:
		return a == b
	}
	return false
}

// unique is list(dict.fromkeys(items)).
func unique(items []any) []any {
	out := []any{}
next:
	for _, item := range items {
		switch item.(type) {
		case []any, *strictjson.Object:
			raise("TypeError") // unhashable
		}
		for _, have := range out {
			if equal(have, item) {
				continue next
			}
		}
		out = append(out, item)
	}
	return out
}

func object(v any) *strictjson.Object {
	o, _ := v.(*strictjson.Object)
	return o
}

func anys(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

// The same helpers for `init` and `doctor`, which read the config as Python does.

// Truthy is Python's bool(v).
func Truthy(v any) bool { return truthy(v) }

// Iterate is list(v or []). It panics with PyError.
func Iterate(v any) []any { return iterate(v) }

// Contains is `item in v`. It panics with PyError.
func Contains(v any, item string) bool { return contains(v, item) }

// Section is `(v or {})` before a `.get`. It panics with PyError.
func Section(v any) *strictjson.Object {
	if !truthy(v) {
		return strictjson.NewObject()
	}
	o, ok := v.(*strictjson.Object)
	if !ok {
		raise("AttributeError")
	}
	return o
}
