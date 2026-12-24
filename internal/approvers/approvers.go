// Package approvers parses approver specs (factory/approvers.py).
package approvers

import (
	"errors"
	"regexp"
	"strings"
)

var (
	group = regexp.MustCompile(`\Agroup:([A-Za-z0-9._/-]+)\z`)
	users = regexp.MustCompile(`\Ausers:([A-Za-z0-9._:@-]+(?:,[A-Za-z0-9._:@-]+)*)\z`)
)

// Spec is "group:<name>" or "users:<id>,<id>".
type Spec struct {
	Group string
	Users []string
}

// Parse reads a spec from a config value.
func Parse(value any) (Spec, error) {
	s, ok := value.(string)
	if !ok {
		return Spec{}, errors.New("must be a string")
	}
	if m := group.FindStringSubmatch(s); m != nil {
		return Spec{Group: m[1]}, nil
	}
	if m := users.FindStringSubmatch(s); m != nil {
		ids := strings.Split(m[1], ",")
		seen := map[string]bool{}
		for _, id := range ids {
			if seen[id] {
				return Spec{}, errors.New("lists a user twice")
			}
			seen[id] = true
		}
		return Spec{Users: ids}, nil
	}
	return Spec{}, errors.New("must be `group:<name>` or `users:<id>,<id>`, with no spaces")
}
