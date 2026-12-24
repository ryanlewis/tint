package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ryanlewis/tint"
)

// runMainEnv makes the test binary behave as the tint command, so the tests
// can drive the real main in a subprocess.
const runMainEnv = "TINT_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) != "" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// input is the text most tests pipe to tint. The lines differ in length so
// that the squaring-off of the grid shows in the output.
const input = "Hi\nyou\n"

// solidFrame is input rendered by the solid shader.
const solidFrame = "\x1b[38;2;255;0;0mHi\x1b[0m \x1b[0m\n" +
	"\x1b[38;2;255;0;0myou\x1b[0m\n"

// usage is the --help text, which kong also prints to stdout, with an extra
// newline, when it rejects the command line.
const usage = `Usage: tint <shader> [flags]

Apply visual shaders to text.

Shaders: fire, matrix, rainbow, solid

Arguments:
  <shader>    Shader to apply.

Flags:
  -h, --help           Show context-sensitive help.
      --once           Render a single frame and exit, even on a terminal.
      --animate        Force animation even when stdout is not a terminal.
      --fps=10         Animation frame rate.
      --timeout=INT    Stop animation after N seconds (0 = no limit).
      --pad=INT        Add N cells of margin around the text.
      --version        Show version and exit.
`

type result struct {
	stdout string
	stderr string
	code   int
}

// tintCmd returns a command that runs tint with the given space-separated
// arguments and with input on stdin. It is killed if it runs for far longer
// than any test needs.
func tintCmd(t *testing.T, args string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], strings.Fields(args)...)
	cmd.Env = append(os.Environ(),
		runMainEnv+"=1",
		"COLUMNS=80",               // kong wraps its usage text to this
		"GORACE=atexit_sleep_ms=0", // by default, -race adds 1s to every exit
	)
	cmd.Stdin = strings.NewReader(input)
	return cmd
}

// run runs cmd to completion, capturing whichever of stdout and stderr the
// caller has not redirected.
func run(t *testing.T, cmd *exec.Cmd) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if cmd.Stdout == nil {
		cmd.Stdout = &stdout
	}
	cmd.Stderr = &stderr
	var exitErr *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running tint: %v", err)
	}
	return result{stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()}
}

func checkResult(t *testing.T, got, want result) {
	t.Helper()
	if got.code != want.code {
		t.Errorf("exit code: got %d, want %d", got.code, want.code)
	}
	if got.stdout != want.stdout {
		t.Errorf("stdout:\n got %q\nwant %q", got.stdout, want.stdout)
	}
	if got.stderr != want.stderr {
		t.Errorf("stderr:\n got %q\nwant %q", got.stderr, want.stderr)
	}
}

// renderInput returns one frame of input as rendered by the library.
func renderInput(t *testing.T, shader string, frame int) string {
	t.Helper()
	var buf bytes.Buffer
	if err := tint.Apply(&buf, input, shader, frame); err != nil {
		t.Fatalf("rendering expected frame: %v", err)
	}
	return buf.String()
}

// checkAnimation checks that out hides the cursor, shows consecutive frames of
// input starting from frame 0, each on a cleared screen, and then restores the
// cursor. It accepts any number of frames, as that depends on timing.
func checkAnimation(t *testing.T, out, shader string) {
	t.Helper()
	body, ok := strings.CutPrefix(out, tint.ANSIHideCursor)
	if !ok {
		t.Errorf("output does not start by hiding the cursor: %q", out)
	}
	body, ok = strings.CutSuffix(body, tint.ANSIShowCursor+tint.ANSIReset)
	if !ok {
		t.Errorf("output does not end by restoring the cursor: %q", out)
	}
	frames := strings.Split(body, tint.ANSIClearScreen)
	if frames[0] != "" {
		t.Errorf("output before the first clear screen: %q", frames[0])
	}
	for i, got := range frames[1:] {
		if want := renderInput(t, shader, i); got != want {
			t.Fatalf("frame %d:\n got %q\nwant %q", i, got, want)
		}
	}
}

func TestSingleFrame(t *testing.T) {
	tests := []struct {
		name  string
		args  string
		stdin string
		want  string
	}{
		{"default when stdout is a pipe", "solid", input, solidFrame},
		{"once", "solid --once", input, solidFrame},
		{"rainbow", "rainbow", input, renderInput(t, "rainbow", 0)},
		{"fire", "fire", input, renderInput(t, "fire", 0)},
		{
			"pad",
			"solid --pad 1",
			input,
			"     \x1b[0m\n" +
				" \x1b[0m\x1b[38;2;255;0;0mHi\x1b[0m  \x1b[0m\n" +
				" \x1b[0m\x1b[38;2;255;0;0myou\x1b[0m \x1b[0m\n" +
				"     \x1b[0m\n",
		},
		{"negative pad is ignored", "solid --pad=-1", input, solidFrame},
		{"empty stdin", "solid", "", ""},
		{"empty stdin with pad", "solid --pad 1", "", ""},
		{"empty stdin with animate", "solid --animate", "", ""},
		{"only newlines on stdin", "solid --once", "\n\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cmd := tintCmd(t, tt.args)
			cmd.Stdin = strings.NewReader(tt.stdin)
			checkResult(t, run(t, cmd), result{stdout: tt.want})
		})
	}
}

// The matrix shader is random, but it panics if it is built for a grid smaller
// than the one it renders, so this pins that the shader gets the padded size.
func TestMatrixPad(t *testing.T) {
	t.Parallel()
	got := run(t, tintCmd(t, "matrix --pad 2"))
	lines := strings.Count(got.stdout, "\n")
	if got.code != 0 || got.stderr != "" || lines != 6 {
		t.Errorf("got exit code %d, %d lines, stderr %q; want 0, 6 lines, none", got.code, lines, got.stderr)
	}
}

// TestExitsBeforeReadingStdin covers the command lines that tint answers
// without rendering anything, and which answer wins when several apply. Stdin
// stays open throughout, so a run that tried to read it first would hang.
func TestExitsBeforeReadingStdin(t *testing.T) {
	const (
		badFPS     = "--fps must be greater than 0\n"
		badShader  = "unknown shader: \"nope\"\navailable: fire, matrix, rainbow, solid\n"
		badMode    = "tint: error: --once and --animate can't be used together\n"
		noShader   = "tint: error: expected \"<shader>\"\n"
		badFlag    = "tint: error: unknown flag --bogus\n"
		versionOut = "tint dev (none, built unknown)\n"
	)
	tests := []struct {
		name string
		args string
		want result
	}{
		{"unknown shader", "nope", result{"", badShader, 1}},
		{"zero fps", "solid --fps 0", result{"", badFPS, 1}},
		{"negative fps", "solid --fps=-3", result{"", badFPS, 1}},
		{"once and animate", "solid --once --animate", result{usage + "\n", badMode, 80}},
		{"missing shader", "", result{usage + "\n", noShader, 80}},
		{"unknown flag", "solid --bogus", result{usage + "\n", badFlag, 80}},
		{"version", "--version", result{versionOut, "", 0}},
		{"help", "--help", result{usage, "", 0}},

		{"fps before shader", "nope --fps 0", result{"", badFPS, 1}},
		{"mode before fps and shader", "nope --fps 0 --once --animate", result{usage + "\n", badMode, 80}},
		{"missing shader before fps", "--fps 0", result{usage + "\n", noShader, 80}},
		{"version before all of them", "nope --fps 0 --once --animate --version", result{versionOut, "", 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cmd := tintCmd(t, tt.args)
			cmd.Stdin = nil
			if _, err := cmd.StdinPipe(); err != nil {
				t.Fatal(err)
			}
			checkResult(t, run(t, cmd), tt.want)
		})
	}
}

func TestAnimateTimeout(t *testing.T) {
	t.Parallel()
	start := time.Now()
	got := run(t, tintCmd(t, "rainbow --animate --timeout 1 --fps 50"))
	elapsed := time.Since(start)

	checkResult(t, got, result{stdout: got.stdout})
	checkAnimation(t, got.stdout, "rainbow")
	if elapsed < time.Second {
		t.Errorf("stopped after %v, before the 1s timeout", elapsed)
	}
}

func TestAnimateInterrupt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("os.Interrupt cannot be sent to another process on Windows")
	}
	t.Parallel()

	cmd := tintCmd(t, "rainbow --animate --fps 2")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}

	want := tint.ANSIHideCursor
	for i := range 3 {
		want += tint.ANSIClearScreen + renderInput(t, "rainbow", i)
	}
	head := make([]byte, len(want))
	n, err := io.ReadFull(stdout, head)
	if err != nil || string(head) != want {
		t.Fatalf("first three frames (read error: %v):\n got %q\nwant %q", err, head[:n], want)
	}
	// Two frame intervals at 2 fps. The time to the first frame is not counted.
	if elapsed := time.Since(start); elapsed < time.Second {
		t.Errorf("three frames at 2 fps took only %v", elapsed)
	}

	if err = cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	tail, err := io.ReadAll(stdout)
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Wait(); err != nil {
		t.Errorf("exit after interrupt: got %v, want exit code 0", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr: got %q, want none", stderr.String())
	}
	checkAnimation(t, string(head)+string(tail), "rainbow")
}

// skipWithoutSignals skips a test that has to send tint a signal.
func skipWithoutSignals(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("signals cannot be sent to another process on Windows")
	}
}

// animateUntil runs tint --animate until it has shown the given number of frames, sends
// it sig, and checks that it then restores the cursor and exits with code 0.
// It returns the time from starting tint to reading the last of those frames.
func animateUntil(t *testing.T, frames int, sig os.Signal, shader, flags string) time.Duration {
	t.Helper()
	skipWithoutSignals(t)
	cmd := tintCmd(t, shader+" --animate "+flags)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}

	size := len(tint.ANSIHideCursor)
	for i := range frames {
		size += len(tint.ANSIClearScreen + renderInput(t, shader, i))
	}
	head := make([]byte, size)
	n, err := io.ReadFull(stdout, head)
	elapsed := time.Since(start)
	if err != nil {
		waitErr := cmd.Wait()
		t.Fatalf("tint stopped before showing %d frames (%v)\nstdout: %q\nstderr: %s", frames, waitErr, head[:n], stderr.String())
	}

	if err = cmd.Process.Signal(sig); err != nil {
		t.Fatal(err)
	}
	tail, err := io.ReadAll(stdout)
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Wait(); err != nil {
		t.Errorf("exit after %v: got %v, want exit code 0", sig, err)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr: got %q, want none", stderr.String())
	}
	checkAnimation(t, string(head)+string(tail), shader)
	return elapsed
}

func TestAnimateTerminate(t *testing.T) {
	t.Parallel()
	animateUntil(t, 1, syscall.SIGTERM, "fire", "")
}

// A frame too big for the pipe leaves tint blocked in a write that nothing will
// ever read, so it cannot restore the cursor. A signal must still end it.
func TestAnimateTerminateWhenStalled(t *testing.T) {
	skipWithoutSignals(t)
	t.Parallel()
	cmd := tintCmd(t, "rainbow --animate")
	cmd.Stdin = strings.NewReader(strings.Repeat("x", 1<<20))
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err = io.ReadFull(stdout, make([]byte, len(tint.ANSIHideCursor))); err != nil {
		t.Fatal(err)
	}
	if err = cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	err = cmd.Wait()
	if code := cmd.ProcessState.ExitCode(); code != 1 {
		t.Errorf("exit after SIGTERM: got %v, want exit code 1", err)
	}
}

// Each frame here is too big for the pipe, so tint is part-way through writing
// frame 0 until the test reads the rest, by which time the next tick is due. A
// Ctrl-C must let that frame finish, however long it takes, and then stop tint
// rather than lose to the tick. That could go right by luck, hence the repeats.
func TestAnimateInterruptSlowOutput(t *testing.T) {
	skipWithoutSignals(t)
	text := strings.Repeat("x", 1<<18)
	var frame bytes.Buffer
	if err := tint.Apply(&frame, text, "rainbow", 0); err != nil {
		t.Fatal(err)
	}
	if frame.Len() < 1<<17 {
		t.Fatalf("a frame of %d bytes may fit in the pipe", frame.Len())
	}
	want := tint.ANSIHideCursor + tint.ANSIClearScreen + frame.String() + tint.ANSIShowCursor + tint.ANSIReset

	stalls := append(slices.Repeat([]time.Duration{500 * time.Millisecond}, 10), 2500*time.Millisecond)
	for _, stall := range stalls {
		t.Run(stall.String(), func(t *testing.T) {
			t.Parallel()
			cmd := tintCmd(t, "rainbow --animate --fps 1000")
			cmd.Stdin = strings.NewReader(text)
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}
			head := make([]byte, len(tint.ANSIHideCursor+tint.ANSIClearScreen)+1)
			if _, err = io.ReadFull(stdout, head); err != nil {
				t.Fatal(err)
			}
			if err = cmd.Process.Signal(os.Interrupt); err != nil {
				t.Fatal(err)
			}
			time.Sleep(stall)
			tail, err := io.ReadAll(stdout)
			if err != nil {
				t.Fatal(err)
			}
			if err = cmd.Wait(); err != nil {
				t.Errorf("exit after interrupt: got %v, want exit code 0", err)
			}
			if got := string(head) + string(tail); got != want {
				t.Errorf("got %d bytes with %d frames started, ending %q; want exactly one whole frame, then the cursor restored",
					len(got), strings.Count(got, tint.ANSIClearScreen), got[max(0, len(got)-20):])
			}
		})
	}
}

// A frame interval of less than 1ns must not round down to zero.
func TestAnimateHugeFPS(t *testing.T) {
	t.Parallel()
	animateUntil(t, 3, os.Interrupt, "rainbow", "--fps 2000000000")
}

// A timeout too long for a time.Duration must not wrap round and stop tint.
func TestAnimateHugeTimeout(t *testing.T) {
	t.Parallel()
	animateUntil(t, 3, os.Interrupt, "rainbow", "--fps 50 --timeout 9999999999")
}

// At 1 fps, tint can only show a frame within a second of starting if it does
// not wait for the first tick. One slow run proves nothing on a busy machine,
// so any one of several fast runs will do.
func TestAnimateFirstFrameIsImmediate(t *testing.T) {
	t.Parallel()
	const attempts = 5
	for range attempts {
		if animateUntil(t, 1, os.Interrupt, "rainbow", "--fps 1") < time.Second {
			return
		}
	}
	t.Errorf("the first frame took at least 1s in all %d runs", attempts)
}
