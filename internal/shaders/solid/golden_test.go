package solid

import (
	"testing"

	"github.com/ryanlewis/tint/internal/golden"
)

func TestSolidGolden(t *testing.T) {
	golden.Check(t, "solid", New(), "Go tint\n a b c\nxyz", 0, 1, 60)
}
