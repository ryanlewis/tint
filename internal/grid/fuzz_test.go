package grid

import (
	"slices"
	"strings"
	"testing"
)

// maxFuzzText bounds the input: one long line and many short ones make a grid
// that grows with the square of the text.
const maxFuzzText = 1 << 10

func addSeeds(add func(text string)) {
	for _, text := range []string{
		"", "\n\n", "x", "ab\nlong line\n\nx\n", "\n\n a", "abc\nアア", "a\tb\x00\r\nc\r", "A🔥ア\n\xff\xfeb\xc3", "\x1b[31mred\x1b[0m\n.",
	} {
		add(text)
	}
}

func FuzzParse(f *testing.F) {
	addSeeds(func(text string) { f.Add(text) })
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > maxFuzzText {
			return
		}
		g := Parse(text)

		trimmed := strings.TrimRight(text, "\n")
		if trimmed == "" {
			if g != nil {
				t.Fatalf("Parse(%q) = %q, want nil", text, g)
			}
			return
		}

		lines := strings.Split(trimmed, "\n")
		width := 0
		for _, line := range lines {
			width = max(width, len([]rune(line)))
		}
		if len(g) != len(lines) {
			t.Fatalf("got %d rows, want %d", len(g), len(lines))
		}
		for y, line := range lines {
			want := []rune(line)
			for len(want) < width {
				want = append(want, ' ')
			}
			if !slices.Equal(g[y], want) {
				t.Fatalf("row %d = %q, want %q", y, g[y], want)
			}
		}
	})
}

func FuzzPad(f *testing.F) {
	addSeeds(func(text string) {
		f.Add(text, int8(1))
		f.Add(text, int8(-1))
	})
	f.Fuzz(func(t *testing.T, text string, m int8) {
		if len(text) > maxFuzzText {
			return
		}
		g, margin := Parse(text), int(m)%9
		padded := Pad(g, margin)
		if g == nil {
			if padded != nil {
				t.Fatalf("padding a nil grid gave %q", padded)
			}
			return
		}

		margin = max(margin, 0)
		w, h := len(g[0]), len(g)
		if len(padded) != h+2*margin {
			t.Fatalf("got %d rows, want %d", len(padded), h+2*margin)
		}
		for y, row := range padded {
			if len(row) != w+2*margin {
				t.Fatalf("row %d is %d wide, want %d", y, len(row), w+2*margin)
			}
			for x, got := range row {
				want := ' '
				if gy, gx := y-margin, x-margin; gy >= 0 && gy < h && gx >= 0 && gx < w {
					want = g[gy][gx]
				}
				if got != want {
					t.Fatalf("cell (%d,%d) = %q, want %q", x, y, got, want)
				}
			}
		}
	})
}
