package tint

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func FuzzPipeline(f *testing.F) {
	for _, text := range []string{
		"", "x", "Go tint\n a b c\nxyz\n", "\n\n a", "a\tb\x00\r\nc\r", "A🔥ア\n\xff\xfeb\xc3", "\x1b[31mred\x1b[0m\n.",
	} {
		f.Add(text, 0)
		f.Add(text, -3)
	}
	f.Fuzz(func(t *testing.T, text string, frame int) {
		// Grid size grows with the square of the text, so keep it small.
		if len(text) > 256 {
			return
		}
		g := ParseGrid(text)
		if g == nil {
			return
		}
		for _, name := range []string{"solid", "rainbow", "fire", "matrix"} {
			factory, ok := Get(name)
			if !ok {
				t.Fatalf("shader %q not registered", name)
			}
			shader := factory(len(g[0]), len(g))
			for i := range 16 {
				checkFrame(t, name, g, Render(g, shader, frame+i))
			}
		}
	})
}

// checkFrame checks that a rendered frame encodes to one line per grid row
// and, for every shader but matrix, still shows the text of the grid.
func checkFrame(t *testing.T, name string, g [][]rune, out [][]Output) {
	t.Helper()

	var buf bytes.Buffer
	if err := EncodeANSI(&buf, out); err != nil {
		t.Fatal(err)
	}
	encoded := buf.String()
	if got := strings.Count(encoded, "\n"); got != len(g) {
		t.Fatalf("%s: %d output lines for %d rows", name, got, len(g))
	}
	if name == "matrix" {
		return
	}

	var text strings.Builder
	for y, row := range g {
		for x, ch := range row {
			if out[y][x].Char != ch {
				t.Fatalf("%s: cell (%d,%d) = %q, want %q", name, x, y, out[y][x].Char, ch)
			}
		}
		text.WriteString(string(row) + "\n")
	}
	// Escapes in the text itself cannot be told apart from the encoder's.
	if strings.Contains(text.String(), "\x1b") {
		return
	}
	if got := sgr.ReplaceAllString(encoded, ""); got != text.String() {
		t.Fatalf("%s: output without escapes = %q, want %q", name, got, text.String())
	}
}
