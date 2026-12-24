package adapters

// Strict readers for API responses. A shape the code does not expect is a
// transport error (exit 5), never a guess.
//
// A reader keeps the first failure in a *shape and returns a zero value after
// it, so an adapter reads all fields and checks once.

import (
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// ValueError is a bad input or a value out of range: a bug of the caller, not
// an answer of the API. It ends a command with exit 1.
type ValueError string

func (e ValueError) Error() string { return string(e) }

var (
	timestampShape = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,6})?Z$`)
	shaShape       = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func shapeError(what string) error {
	return &httpclient.Error{Kind: httpclient.KindShape, Message: "unexpected response shape: " + what}
}

type shape struct{ err error }

func (s *shape) fail(what string) {
	if s.err == nil {
		s.err = shapeError(what)
	}
}

func (s *shape) obj(v any, what string) *strictjson.Object {
	o, ok := v.(*strictjson.Object)
	if !ok {
		s.fail(what + " is not an object")
		return strictjson.NewObject()
	}
	return o
}

func (s *shape) list(v any, what string) []any {
	l, ok := v.([]any)
	if !ok {
		s.fail(what + " is not a list")
	}
	return l
}

func (s *shape) str(o *strictjson.Object, key, what string) string {
	v, ok := o.Value(key).(string)
	if !ok {
		s.fail(what + "." + key + " is not a string")
	}
	return v
}

func (s *shape) optStr(o *strictjson.Object, key, what string) *string {
	if o.Value(key) == nil {
		return nil
	}
	v := s.str(o, key, what)
	return &v
}

func (s *shape) integer(o *strictjson.Object, key, what string) int64 {
	v, ok := o.Value(key).(*big.Int)
	if !ok || !v.IsInt64() {
		s.fail(what + "." + key + " is not an integer")
		return 0
	}
	return v.Int64()
}

var digitsOnly = regexp.MustCompile(`^[0-9]+$`)

// bigInt reads a GraphQL BigInt: a string of digits, or an integer.
func (s *shape) bigInt(o *strictjson.Object, key, what string) int64 {
	switch v := o.Value(key).(type) {
	case string:
		if digitsOnly.MatchString(v) {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				return n
			}
		}
	case *big.Int:
		if v.IsInt64() {
			return v.Int64()
		}
	}
	s.fail(what + "." + key + " is not an ID number")
	return 0
}

func (s *shape) boolean(o *strictjson.Object, key, what string) bool {
	v, ok := o.Value(key).(bool)
	if !ok {
		s.fail(what + "." + key + " is not a boolean")
	}
	return v
}

func (s *shape) time(o *strictjson.Object, key, what string) time.Time {
	v, ok := o.Value(key).(string)
	if !ok || !timestampShape.MatchString(v) {
		s.fail(what + "." + key + " is not a UTC timestamp")
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, v)
	if (err != nil || t.Year() < 1) && s.err == nil {
		s.err = ValueError("time data " + v + " is out of range")
	}
	return t.UTC()
}

func (s *shape) optTime(o *strictjson.Object, key, what string) *time.Time {
	if o.Value(key) == nil {
		return nil
	}
	v := s.time(o, key, what)
	return &v
}

func (s *shape) sha(o *strictjson.Object, key, what string) string {
	v := s.str(o, key, what)
	if !shaShape.MatchString(v) {
		s.fail(what + "." + key + " is not a commit SHA")
	}
	return v
}

func (s *shape) optSHA(o *strictjson.Object, key, what string) *string {
	if o.Value(key) == nil {
		return nil
	}
	v := s.sha(o, key, what)
	return &v
}

func kind(v any) ActorKind {
	name, _ := v.(string)
	if k := ActorKind(name); slices.Contains([]ActorKind{User, Bot, Organization, Mannequin}, k) {
		return k
	}
	return Other
}

func ghost() Actor { return Actor{Login: "ghost", Kind: Ghost} }

// restActor reads a REST Simple User. Null or `ghost` means a deleted account.
func (s *shape) restActor(v any, what string) Actor {
	if v == nil {
		return ghost()
	}
	o := s.obj(v, what)
	login := s.str(o, "login", what)
	id := strconv.FormatInt(s.integer(o, "id", what), 10)
	if login == "ghost" {
		return ghost()
	}
	return Actor{&id, login, kind(o.Value("type"))}
}

// graphqlActor reads a GraphQL Actor with __typename, login and databaseId.
func (s *shape) graphqlActor(v any, what string) Actor {
	if v == nil {
		return ghost()
	}
	o := s.obj(v, what)
	login := s.str(o, "login", what)
	k := kind(o.Value("__typename"))
	db := o.Value("databaseId")
	if k == Other || db == nil {
		return Actor{Login: login, Kind: Other}
	}
	n, ok := db.(*big.Int)
	if !ok {
		s.fail(what + ".databaseId is not an integer")
		return Actor{Login: login, Kind: Other}
	}
	if login == "ghost" {
		return ghost()
	}
	id := n.String()
	return Actor{&id, login, k}
}

// object builds a request body or a variables object from key, value pairs.
func object(pairs ...any) *strictjson.Object {
	o := strictjson.NewObject()
	for i := 0; i < len(pairs); i += 2 {
		o.Set(pairs[i].(string), pairs[i+1])
	}
	return o
}
