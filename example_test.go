package tint_test

import (
	"bytes"
	"fmt"

	"github.com/ryanlewis/tint"
)

// invertShader shows text in reverse video.
type invertShader struct{}

func (invertShader) Shade(c tint.Cell) tint.Output {
	return tint.Output{Char: c.Char, Style: tint.Reverse}
}

// A registered shader can be used by name in the program that registers it.
func ExampleRegister() {
	tint.Register("invert", func(_, _ int) tint.Shader {
		return invertShader{}
	})

	var buf bytes.Buffer
	if err := tint.Apply(&buf, "HELLO", "invert", 0); err != nil {
		fmt.Println(err)
	}
	fmt.Printf("%q\n", buf.String())
	// Output: "\x1b[7mHELLO\x1b[0m\n"
}
