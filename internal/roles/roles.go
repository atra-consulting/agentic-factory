// Package roles says who holds which role, as factory/roles.py. The guard and
// fetch share it, so both apply one rule.
//
// Members maps `group:<name>`, `codeowners` or `write` to the account IDs the
// adapters resolved. Groups keep their prefix, so a group named `write` never
// meets the built-in `write` set. An unknown group is empty: fail closed.
package roles

import (
	"math"
	"math/big"
	"slices"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/approvers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// Members are the resolved sets.
type Members map[string]map[string]bool

// Section returns an object in cfg, or nil.
func Section(cfg *strictjson.Object, keys ...string) *strictjson.Object {
	for _, k := range keys {
		if cfg == nil {
			return nil
		}
		cfg, _ = cfg.Value(k).(*strictjson.Object)
	}
	return cfg
}

// Text is a string or integer value as text, or "".
func Text(o *strictjson.Object, key string) string {
	if o == nil {
		return ""
	}
	switch v := o.Value(key).(type) {
	case string:
		return v
	case *big.Int:
		return v.String()
	}
	return ""
}

// Int is a whole number of the config or a run file, or 0. A config has no
// upper bound for a cap, so a number beyond `int` stays at the largest one with
// its sign. It must not wrap round.
func Int(o *strictjson.Object, key string) int {
	if o == nil {
		return 0
	}
	switch v := o.Value(key).(type) {
	case *big.Int:
		if v.IsInt64() && v.Int64() >= math.MinInt && v.Int64() <= math.MaxInt {
			return int(v.Int64())
		}
		if v.Sign() < 0 {
			return math.MinInt
		}
		return math.MaxInt
	case int:
		return v
	}
	return 0
}

// Strings are the string items of a list value.
func Strings(o *strictjson.Object, key string) []string {
	if o == nil {
		return nil
	}
	var out []string
	switch v := o.Value(key).(type) {
	case []any:
		for _, e := range v {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	case []string:
		out = v
	}
	return out
}

// InSpec says whether user is named by an approver spec.
func InSpec(user, spec string, members Members) bool {
	parsed, err := approvers.Parse(spec)
	if err != nil {
		return false
	}
	if parsed.Group == "" {
		return slices.Contains(parsed.Users, user)
	}
	return members["group:"+parsed.Group][user]
}

// InRole says whether user holds role: gate1_actors, reporters or an approver role.
func InRole(cfg *strictjson.Object, user, role string, members Members) bool {
	switch role {
	case "gate1_actors":
		return InSpec(user, Text(Section(cfg, "tracker"), role), members)
	case "intent_approvers", "spec_approvers", "plan_approvers":
		return InSpec(user, Text(Section(cfg, "gates"), role), members)
	case "reporters":
		spec := Text(Section(cfg, "tracker"), role)
		if spec == "gate1_actors" {
			return InRole(cfg, user, "gate1_actors", members)
		}
		return InSpec(user, spec, members)
	}
	return false
}

// IsCommentAuthor says whether the user's comments count as input.
func IsCommentAuthor(cfg *strictjson.Object, user string, members Members) bool {
	for _, entry := range Strings(Section(cfg, "tracker"), "comment_authors") {
		switch {
		case strings.HasPrefix(entry, "group:"):
			if InSpec(user, entry, members) {
				return true
			}
		case entry == "gate1_actors" || entry == "intent_approvers" || entry == "spec_approvers" || entry == "plan_approvers":
			if InRole(cfg, user, entry, members) {
				return true
			}
		case members[entry][user]:
			// `codeowners` and `write` need host data; the caller resolves them.
			return true
		}
	}
	return false
}
