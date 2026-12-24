package ansi

import (
	"bytes"
	"testing"

	"github.com/ryanlewis/tint/internal/core"
)

func TestEncodeExact(t *testing.T) {
	fg, bg := core.RGB(1, 20, 255), core.RGB(30, 4, 100)
	tests := []struct {
		name string
		row  []core.Output
		want string
	}{
		{"empty row", nil, "\x1b[0m\n"},
		{"transparent", []core.Output{{Char: 'a', Fg: core.RGBA(1, 2, 3, 0), Bg: core.RGBA(4, 5, 6, 0)}}, "a\x1b[0m\n"},
		{"fg", []core.Output{{Char: 'a', Fg: fg}}, "\x1b[38;2;1;20;255ma\x1b[0m\n"},
		{"bg", []core.Output{{Char: 'a', Bg: bg}}, "\x1b[48;2;30;4;100ma\x1b[0m\n"},
		{"lowest visible alpha", []core.Output{{Char: 'a', Fg: core.RGBA(1, 2, 3, 1), Bg: core.RGBA(4, 5, 6, 1)}}, "\x1b[38;2;1;2;3m\x1b[48;2;4;5;6ma\x1b[0m\n"},
		{"bold", []core.Output{{Char: 'a', Style: core.Bold}}, "\x1b[1ma\x1b[0m\n"},
		{"dim", []core.Output{{Char: 'a', Style: core.Dim}}, "\x1b[2ma\x1b[0m\n"},
		{"italic", []core.Output{{Char: 'a', Style: core.Italic}}, "\x1b[3ma\x1b[0m\n"},
		{"underline", []core.Output{{Char: 'a', Style: core.Underline}}, "\x1b[4ma\x1b[0m\n"},
		{"blink", []core.Output{{Char: 'a', Style: core.Blink}}, "\x1b[5ma\x1b[0m\n"},
		{"reverse", []core.Output{{Char: 'a', Style: core.Reverse}}, "\x1b[7ma\x1b[0m\n"},
		{"strikethrough", []core.Output{{Char: 'a', Style: core.Strikethrough}}, "\x1b[9ma\x1b[0m\n"},
		{
			"every attribute",
			[]core.Output{{Char: 'ｱ', Fg: fg, Bg: bg, Style: 0x7f}},
			"\x1b[1m\x1b[2m\x1b[3m\x1b[4m\x1b[5m\x1b[7m\x1b[9m\x1b[38;2;1;20;255m\x1b[48;2;30;4;100mｱ\x1b[0m\n",
		},
		{
			// Each cell from c on changes one attribute.
			"changes mid-row",
			[]core.Output{
				{Char: 'a', Fg: fg},
				{Char: 'b', Fg: fg},
				{Char: 'c', Fg: fg, Bg: bg},
				{Char: 'd', Fg: fg, Bg: bg},
				{Char: 'e', Fg: fg, Bg: bg, Style: core.Bold},
				{Char: 'f', Fg: fg, Bg: bg, Style: core.Bold},
				{Char: 'g', Bg: bg, Style: core.Bold},
			},
			"\x1b[38;2;1;20;255mab" +
				"\x1b[0m\x1b[38;2;1;20;255m\x1b[48;2;30;4;100mcd" +
				"\x1b[0m\x1b[1m\x1b[38;2;1;20;255m\x1b[48;2;30;4;100mef" +
				"\x1b[0m\x1b[1m\x1b[48;2;30;4;100mg\x1b[0m\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The row is encoded twice: no state may carry over between rows.
			var buf bytes.Buffer
			if err := Encode(&buf, [][]core.Output{tt.row, tt.row}); err != nil {
				t.Fatal(err)
			}
			if got, want := buf.String(), tt.want+tt.want; got != want {
				t.Errorf("\n got: %q\nwant: %q", got, want)
			}
		})
	}
}
