//go:build linux

// tty_test.go — laws for what the parent is writing to and what kind of
// claude it is. The parent's /proc directory is stood up in a temporary
// one: its fds are links to a real pty, a pipe, a file and /dev/null, so
// what is asserted is the judgement over what the kernel says each one is.

package term

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"golang.org/x/sys/unix"
)

// standParent stands a parent's /proc directory up: fd 0 and fd 1 linked
// to the given files, and the given environ.
func standParent(t *testing.T, in, out, environ string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "fd"), 0o755); err != nil {
		t.Fatal(err)
	}
	for fd, to := range map[string]string{"0": in, "1": out} {
		if to == "" {
			continue
		}
		if err := os.Symlink(to, filepath.Join(dir, "fd", fd)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "environ"), []byte(environ), 0o644); err != nil {
		t.Fatal(err)
	}
	was := parentProc
	parentProc = func() string { return dir }
	t.Cleanup(func() { parentProc = was })
}

// pty opens a pty and answers its terminal's path, the device a claude in
// a window has on fd 0 and fd 1.
func pty(t *testing.T) string {
	t.Helper()
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pty here: %v", err)
	}
	t.Cleanup(func() { m.Close() })
	if err := unix.IoctlSetPointerInt(int(m.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	n, err := unix.IoctlGetInt(int(m.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	return "/dev/pts/" + strconv.Itoa(n)
}

// A picture goes to the parent's stdout only where that is a terminal.
// Under `claude -p > file` and `claude -p | cat` fd 0 is still the window
// and fd 1 is not, and a picture there is an escape and a box of
// placeholders where the source was. stdin is not the question: `echo … |
// claude -p` writes its reply to the window on fd 1.
func TestAPictureGoesOnlyToATerminal(t *testing.T) {
	window, other := pty(t), pty(t)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	pipe := "/proc/self/fd/" + strconv.Itoa(int(w.Fd()))
	file := filepath.Join(t.TempDir(), "out.md")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		in, out string
		want    bool
	}{
		{"claude in a window", window, window, true},
		{"claude -p > file", window, file, false},
		{"claude -p | cat", window, pipe, false},
		{"echo | claude -p", pipe, window, true},
		{"stdout another window than stdin", window, other, true},
		{"a daemon: both /dev/null, a character device and no terminal", "/dev/null", "/dev/null", false},
		{"an oracle: no fds to read", "", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			standParent(t, c.in, c.out, "")
			if got := ToTerminal(); got != c.want {
				t.Fatalf("ToTerminal() = %v, want %v", got, c.want)
			}
		})
	}
}

// The size is the window's claude draws on: stdout's, and stdin's only
// where stdout is no terminal.
func TestTheSizeIsTheWindowDrawnOn(t *testing.T) {
	sized := func(cols, rows, xpx, ypx uint16) string {
		p := pty(t)
		f, err := os.OpenFile(p, os.O_RDWR|unix.O_NOCTTY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		ws := &unix.Winsize{Col: cols, Row: rows, Xpixel: xpx, Ypixel: ypx}
		if err := unix.IoctlSetWinsize(int(f.Fd()), unix.TIOCSWINSZ, ws); err != nil {
			t.Fatal(err)
		}
		return p
	}
	drawnOn, readFrom := sized(120, 40, 1200, 880), sized(80, 24, 0, 0)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	pipe := "/proc/self/fd/" + strconv.Itoa(int(w.Fd()))
	t.Setenv("COLUMNS", "")
	for _, c := range []struct {
		name    string
		in, out string
		cols    int
		g       Geom
	}{
		{"stdin another window than stdout", readFrom, drawnOn, 120, Geom{CellW: 10, CellH: 22}},
		{"echo | claude -p", pipe, drawnOn, 120, Geom{CellW: 10, CellH: 22}},
		{"claude -p | cat", readFrom, pipe, 80, Geom{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			standParent(t, c.in, c.out, "")
			cols, g, from := Size()
			if cols != c.cols || g != c.g || from != FromTTY {
				t.Fatalf("Size() = %d, %v, %v; want %d, %v, tty", cols, g, from, c.cols, c.g)
			}
		})
	}
}

// A background worker is told by CLAUDE_CODE_SESSION_KIND=bg, which CC
// scrubs from a hook and the worker still carries. Only bg is the answer.
func TestABackgroundWorkerIsReadFromWhereverTheKindSurvives(t *testing.T) {
	for _, c := range []struct {
		name, own, parent string
		want              bool
	}{
		{"scrubbed from the hook, carried by the worker", "", "CLAUDE_CODE_SESSION_KIND=bg", true},
		{"a CC that stops scrubbing it", "bg", "", true},
		{"a foreground claude", "", "TERM=xterm-kitty\x00HOME=/home/r", false},
		{"another kind", "", "CLAUDE_CODE_SESSION_KIND=cli", false},
		{"a name that only starts the same", "", "CLAUDE_CODE_SESSION_KIND_X=bg", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("CLAUDE_CODE_SESSION_KIND", c.own)
			standParent(t, "", "", "PATH=/usr/bin\x00"+c.parent+"\x00")
			if got := Background(); got != c.want {
				t.Fatalf("Background() = %v, want %v", got, c.want)
			}
		})
	}
}

// CLAUDE_CODE_FORCE_TERMINAL_IMAGES is set wherever it is not empty: in
// the hook's own environment, which is where settings.json's env block
// lands, or in claude's.
func TestForcedIsTheVariableSetAnywhereUpTheLine(t *testing.T) {
	for _, c := range []struct {
		name, own, parent string
		want              bool
	}{
		{"settings.json env, reaching the hook", "1", "", true},
		{"claude's own environment", "", "CLAUDE_CODE_FORCE_TERMINAL_IMAGES=1", true},
		{"set to nothing on both", "", "CLAUDE_CODE_FORCE_TERMINAL_IMAGES=", false},
		{"not set at all", "", "TERM=xterm-kitty", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("CLAUDE_CODE_FORCE_TERMINAL_IMAGES", c.own)
			standParent(t, "", "", c.parent+"\x00")
			if got := Forced(); got != c.want {
				t.Fatalf("Forced() = %v, want %v", got, c.want)
			}
		})
	}
}
