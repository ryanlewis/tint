package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// runOnTerminal runs tint with stdout connected to a pseudo-terminal and
// returns what it wrote, with the terminal's CRLF line endings undone.
func runOnTerminal(t *testing.T, args string) string {
	t.Helper()
	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer ptmx.Close()

	var unlock, num int32
	ioctl(t, ptmx, syscall.TIOCSPTLCK, &unlock)
	ioctl(t, ptmx, syscall.TIOCGPTN, &num)
	tty, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", num), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer tty.Close()

	cmd := tintCmd(t, args)
	cmd.Stdout = tty
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Once tint has the only open handle, reads fail with EIO when it exits.
	tty.Close()
	out, err := io.ReadAll(ptmx)
	if waitErr := cmd.Wait(); waitErr != nil {
		t.Errorf("tint failed: %v (terminal read: %v)", waitErr, err)
	}
	return strings.ReplaceAll(string(out), "\r\n", "\n")
}

func ioctl(t *testing.T, f *os.File, req uintptr, arg *int32) {
	t.Helper()
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), req, uintptr(unsafe.Pointer(arg))); errno != 0 {
		t.Fatalf("ioctl %#x on %s: %v", req, f.Name(), errno)
	}
}

func TestTerminalAnimatesByDefault(t *testing.T) {
	t.Parallel()
	checkAnimation(t, runOnTerminal(t, "rainbow --timeout 1"), "rainbow")
}

func TestTerminalOnce(t *testing.T) {
	t.Parallel()
	if got := runOnTerminal(t, "solid --once"); got != solidFrame {
		t.Errorf("output:\n got %q\nwant %q", got, solidFrame)
	}
}

func TestReadError(t *testing.T) {
	t.Parallel()
	dir, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	cmd := tintCmd(t, "solid")
	cmd.Stdin = dir
	checkResult(t, run(t, cmd), result{stderr: "reading stdin: read /dev/stdin: is a directory\n", code: 1})
}

func TestWriteError(t *testing.T) {
	tests := []struct {
		name string
		args string
		want result
	}{
		{"single frame", "solid", result{stderr: "write error: write /dev/stdout: no space left on device\n", code: 1}},
		{"animation stops quietly", "solid --animate", result{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer full.Close()
			cmd := tintCmd(t, tt.args)
			cmd.Stdout = full
			checkResult(t, run(t, cmd), tt.want)
		})
	}
}
