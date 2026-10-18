// size.go — the parent's terminal: how big it is, what it is called,
// where its output goes, and what kind of claude is writing to it.
//
// The one genuinely awkward part of standing here. A command hook has no
// controlling terminal: fds 0/1/2 are pipes and /dev/tty fails. But the
// parent process is `claude`, which does have one, so the window size is
// readable through it — /proc on Linux, the device ps names on macOS — and
// falls to COLUMNS, then 100, rather than quietly drawing at 80.
// TIOCGWINSZ's answer is rows, columns and the window's pixel size, which
// kitty fills in and most terminals leave at zero. x/sys/unix makes the
// call: the struct layout and the syscall number are then its business on
// every platform this ships to, and not a thing written here for a machine
// nobody in this fleet runs.
//
// Read-only, and it knows nothing about what it is being measured for.

package term

import (
	"context"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// Geom is how big a cell is in pixels, measured from the terminal itself:
// TIOCGWINSZ carries the window's pixel size beside its cell size, so the
// answer is already there and does not have to be asked for with an escape
// and waited on. Zero means the terminal did not answer — an ordinary thing
// for a terminal to do — and a picture is then cut for an assumed cell.
type Geom struct{ CellW, CellH int }

// OK says the terminal answered with a cell size. Zero on either axis is
// no answer, and a picture is then cut for pixel.AssumedCell.
func (g Geom) OK() bool { return g.CellW > 0 && g.CellH > 0 }

// WidthFrom says which of the three answers the column count is. A drawing
// too wide for the window is nearly always a window nobody found, and the
// difference between the terminal's own number and the one nobody chose is
// the first thing worth knowing about it.
type WidthFrom uint8

const (
	FromDefault WidthFrom = iota // nothing answered, so 100
	FromTTY                      // the window itself, through TIOCGWINSZ
	FromCOLUMNS                  // the variable, where there was no window
)

// String names the answer the way -doctor prints it: tty, COLUMNS, or
// default.
func (f WidthFrom) String() string {
	switch f {
	case FromTTY:
		return "tty"
	case FromCOLUMNS:
		return "COLUMNS"
	}
	return "default"
}

// Size is what the window says about itself: its columns, the pixel size of
// a cell where the terminal reports one, and which of the three answers the
// columns are. The window is the one claude draws on, its stdout, and its
// stdin where stdout answers nothing: `echo … | claude -p` draws on a
// window it reads no size from on fd 0, and `claude -p > file` has a
// window on fd 0 whose width is still the one the source was written for.
func Size() (cols int, g Geom, from WidthFrom) {
	for _, tty := range []string{TTYOut(), parentTTY()} {
		// Only a device is opened: opening a pipe or a fifo by its /proc
		// link is joining it.
		if fi, err := os.Stat(tty); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
			continue
		}
		f, err := os.Open(tty)
		if err != nil {
			continue
		}
		if ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ); err == nil && ws.Col > 0 {
			cols, from = int(ws.Col), FromTTY
			if ws.Xpixel > 0 && ws.Ypixel > 0 && ws.Row > 0 {
				g = Geom{CellW: int(ws.Xpixel) / cols, CellH: int(ws.Ypixel) / int(ws.Row)}
			}
		}
		f.Close()
		if from == FromTTY {
			break
		}
	}
	if cols == 0 {
		if v, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && v > 0 {
			cols, from = v, FromCOLUMNS
		}
	}
	if cols == 0 {
		cols, from = 100, FromDefault
	}
	return cols, g, from
}

// Name names the terminal. TERM survives CC's scrub of a hook's environment
// (measured); when it does not, the parent's environment is readable where
// there is a /proc and says the same thing.
//
// Under tmux TERM is tmux's own and names no terminal at all, so the answer
// is the terminal behind it — asked of tmux, which knows which client is
// attached to this pane; mux.go says how, and why a mark in the environment
// is not that. The name that comes back is that client's own TERM, which
// -doctor prints; nothing that draws reads it. The walk that asks is also the one
// that finds every level of tmux, which is why it is asked before Levels.
// The context is the run's: asking tmux is running somebody else's
// program, and it is bounded by the same deadline the drawing is.
func Name(ctx context.Context) string {
	if Tmux() {
		if n := behindTmux(ctx); n != "" {
			return n
		}
	}
	// TERM's rule is its own and not env's: a TERM set to nothing names no
	// terminal, so it is not an answer and the parent is asked. env stops at
	// a variable somebody set to nothing, which is what TMUX needs.
	if t := os.Getenv("TERM"); t != "" {
		return t
	}
	return parentEnv("TERM")
}

// Background says the parent is a background job's worker: `claude --bg`,
// /bg, the job `claude attach` shows. Its terminal is a pty CC's
// bg-pty-host owns, and what reaches a real window is whatever attach
// copies across at the time. The worker carries CLAUDE_CODE_SESSION_KIND=bg
// and CC scrubs it from a hook's environment; measured 2026-10-08, CC
// 2.1.293, read from the worker's environ, a fresh worker's and one
// claimed from the daemon's bg-spare both. The hook's own environment is
// asked first, for a CC that stops scrubbing it.
func Background() bool {
	const k = "CLAUDE_CODE_SESSION_KIND"
	return os.Getenv(k) == "bg" || parentEnv(k) == "bg"
}

// Forced says CLAUDE_CODE_FORCE_TERMINAL_IMAGES is set: CC draws its own
// Image where it would otherwise refuse to, a background job among them.
// Measured 2026-10-08, CC 2.1.293: set in settings.json's env block, or
// on claude's own command line, it reaches the hook's own environment,
// a background worker's hook among them. claude's environ is read after,
// for a CC that scrubs it the way it scrubs the session kind.
func Forced() bool {
	const k = "CLAUDE_CODE_FORCE_TERMINAL_IMAGES"
	return os.Getenv(k) != "" || parentEnv(k) != ""
}

// ModuleMark is DRAWER_MODULE as this process holds it: the pid of the
// claude whose hooks module draws its live turn, set by hooks/render.tsx
// at session.start where the session is interactive on a terminal. The
// module sets it in claude's environment while claude runs, so a hook
// started after has it in its own; measured 2026-10-18, CC 2.1.302. The
// parent's environ is claude's environment as it started, and is not
// asked.
func ModuleMark() string { return os.Getenv("DRAWER_MODULE") }

// Module says the mark names this process's parent: the module draws this
// claude's live turn. A claude started under another inherits the other's
// mark, and the pid tells them apart.
func Module() bool {
	m := ModuleMark()
	return m != "" && m == strconv.Itoa(os.Getppid())
}

// Screen says GNU screen is between claude and the terminal: STY, which
// screen sets in every window it opens. Claude Code draws no Image where
// it is set, read from the 2.1.283 binary, and drawer has no wrap for
// screen's passthrough. Nothing is measured under screen: none is on the
// rig.
func Screen() bool { return env("STY") != "" }
