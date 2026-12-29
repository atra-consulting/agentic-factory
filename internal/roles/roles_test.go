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
