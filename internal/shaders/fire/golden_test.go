package fire

import (
	"testing"

	"github.com/ryanlewis/tint/internal/golden"
)

func TestFireGolden(t *testing.T) {
	golden.Check(t, "fire", New(), "Go tint\n a b c\nxyz", 0, 1, 60)
}
