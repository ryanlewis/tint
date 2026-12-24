package matrix

import (
	"math/rand/v2"
	"testing"

	"github.com/ryanlewis/tint/internal/golden"
)

// The seed is chosen so that 14 frames show every branch, including restarted
// drops, without a near foreground trail crossing a space one row behind its
// head: that green is 76.5, where rounding could differ between platforms.
func TestMatrixGolden(t *testing.T) {
	const w, h = 4, 3
	frames := make([]int, 14)
	for i := range frames {
		frames[i] = i
	}
	m := newMatrix(w, h, rand.New(rand.NewPCG(180971, 0)))
	golden.Check(t, "matrix", m, "rain\nx y\nfall", frames...)
}

// The golden grid is too short to show the sweep trail growing with it.
func TestMatrixSweepTrailFollowsHeight(t *testing.T) {
	for h, want := range map[int]int{5: 6, 8: 8} {
		if got := New(1, h).layers[1].trailLen; got != want {
			t.Errorf("height %d: sweep trail = %d, want %d", h, got, want)
		}
	}
}
