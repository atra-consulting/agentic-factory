package roles

import (
	"math"
	"math/big"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// A cap has no upper bound in the config, so a huge one must not wrap round.
func TestIntStaysAtTheLargestNumber(t *testing.T) {
	huge := new(big.Int).Lsh(big.NewInt(1), 64)
	for value, want := range map[any]int{
		big.NewInt(7): 7, big.NewInt(math.MaxInt64): math.MaxInt, huge: math.MaxInt,
		new(big.Int).Add(huge, big.NewInt(5)): math.MaxInt, new(big.Int).Neg(huge): math.MinInt,
		"7": 0, nil: 0, 3: 3,
	} {
		o := strictjson.NewObject()
		o.Set("n", value)
		if got := Int(o, "n"); got != want {
			t.Errorf("Int(%v) = %d, want %d", value, got, want)
		}
	}
	if Int(nil, "n") != 0 {
		t.Error("no section")
	}
}

// A config group may be named like a built-in set. Its members are its own.
func TestAGroupDoesNotMeetTheBuiltInSetOfItsName(t *testing.T) {
	for _, name := range []string{"write", "codeowners"} {
		tracker := strictjson.NewObject()
		tracker.Set("comment_authors", []any{"group:" + name})
		cfg := strictjson.NewObject()
		cfg.Set("tracker", tracker)
		members := Members{"group:" + name: {"1001": true}, name: {"1001": true, "6666": true}}
		if !IsCommentAuthor(cfg, "1001", members) || IsCommentAuthor(cfg, "6666", members) {
			t.Error("comment authors: group:" + name)
		}
		if !InSpec("1001", "group:"+name, members) || InSpec("6666", "group:"+name, members) {
			t.Error("approvers: group:" + name)
		}
	}
}
