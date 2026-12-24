package rainbow

import (
	"testing"

	"github.com/ryanlewis/tint/internal/golden"
)

func TestRainbowGolden(t *testing.T) {
	golden.Check(t, "rainbow", New(), "Go tint\n a b c\nxyz", 0, 1, 60)
}
