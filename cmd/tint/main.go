// Command tint applies visual shaders to text read from stdin and writes
// truecolor ANSI to stdout. See tint --help for usage.
package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alecthomas/kong"
	"github.com/ryanlewis/tint"
	"golang.org/x/term"
)

// Build-time version information, populated via ldflags.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// CLI describes the tint command-line interface.
//
// Animation behavior: by default, tint animates when stdout is a terminal
// and renders a single frame otherwise (e.g. when piped to a file or another
// command). --once forces a single frame even on a terminal. --animate forces
// animation even when stdout is not a terminal, for cases where you want to
// stream frames to another tool.
type CLI struct {
	Shader  string           `arg:""               help:"Shader to apply."                                                          placeholder:"SHADER"`
	Once    bool             `                     help:"Render a single frame and exit, even on a terminal."                       xor:"mode"`
	Animate bool             `                     help:"Force animation even when stdout is not a terminal."                       xor:"mode"`
	FPS     int              `default:"10"         help:"Animation frame rate."`
	Timeout int              `                     help:"Stop animation after N seconds (0 = no limit)."`
	Pad     int              `                     help:"Add N cells of margin around the text."`
	Version kong.VersionFlag `                     help:"Show version and exit."`
}

func main() {
	cli := CLI{}
	versionStr := fmt.Sprintf("tint %s (%s, built %s)", version, commit, date)

	kong.Parse(&cli,
		kong.Name("tint"),
		kong.Description("Apply visual shaders to text.\n\nShaders: "+strings.Join(tint.Names(), ", ")),
		kong.Vars{"version": versionStr},
		kong.UsageOnError(),
	)

	if cli.FPS <= 0 {
		fmt.Fprintln(os.Stderr, "--fps must be greater than 0")
		os.Exit(1)
	}

	factory, ok := tint.Get(cli.Shader)
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown shader: %q\navailable: %s\n", cli.Shader, strings.Join(tint.Names(), ", "))
		os.Exit(1)
	}

	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "reading stdin: %v\n", err)
		os.Exit(1)
	}

	grid := tint.ParseGrid(string(input))
	if grid == nil {
		return
	}
	grid = tint.PadGrid(grid, cli.Pad)

	shader := factory(len(grid[0]), len(grid))

	if shouldAnimate(cli) {
		runAnimation(grid, shader, cli.FPS, cli.Timeout)
		return
	}

	out := tint.Render(grid, shader, 0)
	if err := tint.EncodeANSI(os.Stdout, out); err != nil {
		fmt.Fprintf(os.Stderr, "write error: %v\n", err)
		os.Exit(1)
	}
}

// shouldAnimate decides whether to animate based on the flags and whether
// stdout is a terminal. --once and --animate are mutually exclusive overrides
// (enforced by kong via the xor tag); without either flag, tint animates when
// stdout is a TTY and renders one frame otherwise.
func shouldAnimate(cli CLI) bool {
	switch {
	case cli.Once:
		return false
	case cli.Animate:
		return true
	default:
		return term.IsTerminal(int(os.Stdout.Fd()))
	}
}

// runAnimation draws the first frame at once and then renders frames at the
// given FPS until Ctrl-C or SIGTERM, the timeout expires, or a write fails. A
// timeout of 0 means no limit. Whichever ends it, the frame in progress is
// finished first, except that a SIGTERM exits the process with code 1 if that
// takes too long.
func runAnimation(grid [][]rune, shader tint.Shader, fps, timeoutSec int) {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// The loop cannot see a signal while a write is blocked, for example by a
	// pager that has stopped reading. SIGTERM has to end tint even then.
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	go func() {
		<-term
		time.Sleep(2 * time.Second)
		os.Exit(1)
	}()

	fmt.Fprint(os.Stdout, tint.ANSIHideCursor)
	defer fmt.Fprint(os.Stdout, tint.ANSIShowCursor+tint.ANSIReset)

	// Above 1e9 fps the interval rounds down to 0, which NewTicker rejects.
	ticker := time.NewTicker(max(time.Second/time.Duration(fps), 1))
	defer ticker.Stop()

	var deadline <-chan time.Time
	if timeoutSec > 0 {
		// Cap the timeout so that converting it to a Duration cannot overflow.
		const maxSec = int64(math.MaxInt64 / time.Second)
		deadline = time.After(time.Duration(min(int64(timeoutSec), maxSec)) * time.Second)
	}

	var buf bytes.Buffer
	for frame := 0; ; frame++ {
		out := tint.Render(grid, shader, frame)
		// Clear and draw in one write: a gap between two would show as flicker.
		buf.WriteString(tint.ANSIClearScreen)
		_ = tint.EncodeANSI(&buf, out) // writing to a bytes.Buffer cannot fail
		if _, err := buf.WriteTo(os.Stdout); err != nil {
			return
		}

		select {
		case <-ctx.Done():
			return
		case <-deadline:
			return
		case <-ticker.C:
		}

		// When a tick is due as well, select picks at random. Stopping wins.
		select {
		case <-ctx.Done():
			return
		case <-deadline:
			return
		default:
		}
	}
}
