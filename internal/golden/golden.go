// Package golden pins the exact output of a shader in a readable text file.
// It is imported only by tests.
package golden

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryanlewis/tint/internal/core"
	"github.com/ryanlewis/tint/internal/grid"
)

var update = flag.Bool("update", false, "rewrite golden files")

// Check shades text at each frame in order and compares every cell with
// testdata/<name>.golden, which `go test <package> -update` rewrites.
func Check(t *testing.T, name string, s core.Shader, text string, frames ...int) {
	t.Helper()

	got := render(s, grid.Parse(text), frames)
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got == string(want) {
		return
	}
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(string(want), "\n")
	for i := range min(len(gotLines), len(wantLines)) {
		if gotLines[i] != wantLines[i] {
			t.Fatalf("%s:%d differs\n got: %s\nwant: %s", path, i+1, gotLines[i], wantLines[i])
		}
	}
	t.Fatalf("%s: got %d lines, want %d", path, len(gotLines), len(wantLines))
}

// render writes one line per row and one column per cell.
func render(s core.Shader, g [][]rune, frames []int) string {
	var b strings.Builder
	for _, frame := range frames {
		fmt.Fprintf(&b, "frame %d\n", frame)
		for y, row := range g {
			var line strings.Builder
			for x, ch := range row {
				out := s.Shade(core.Cell{X: x, Y: y, Char: ch, Frame: frame, W: len(row), H: len(g)})
				fmt.Fprintf(&line, "%-23s", formatCell(out))
			}
			b.WriteString(strings.TrimRight(line.String(), " ") + "\n")
		}
	}
	return b.String()
}

// formatCell renders a cell such as `A fg=00ff00ff style=1`, with colors as
// RRGGBBAA. Zero attributes are left out and a space is written as `_`.
func formatCell(o core.Output) string {
	s := string(o.Char)
	if o.Char == ' ' {
		s = "_"
	}
	if o.Fg != (core.Color{}) {
		s += fmt.Sprintf(" fg=%02x%02x%02x%02x", o.Fg.R, o.Fg.G, o.Fg.B, o.Fg.A)
	}
	if o.Bg != (core.Color{}) {
		s += fmt.Sprintf(" bg=%02x%02x%02x%02x", o.Bg.R, o.Bg.G, o.Bg.B, o.Bg.A)
	}
	if o.Style != 0 {
		s += fmt.Sprintf(" style=%d", o.Style)
	}
	return s
}
